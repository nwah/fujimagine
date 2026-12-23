package fujinet

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// device imitates the parts of the firmware's web server the client uses.
type device struct {
	alt, enabled, password string
	sd                     map[string][]byte
	noSD, corrupt          bool
}

func (d *device) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if d.password != "" && r.URL.Path != "/login" {
		if ck, err := r.Cookie("fnsession"); err != nil || ck.Value != "tok" {
			w.WriteHeader(401)
			return
		}
	}
	switch r.URL.Path {
	case "/login":
		if r.FormValue("password") != d.password {
			w.WriteHeader(401)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "fnsession", Value: "tok", Path: "/"})
		w.Header().Set("Location", "/")
		w.WriteHeader(303)
	case "/api/v1/status":
		io.WriteString(w, `{"version":"v1.6","ip":"10.0.0.2","api_version":2}`)
	case "/config":
		r.ParseForm()
		if d.alt = r.PostForm.Get("alt_cfg"); d.alt == "$" {
			d.alt = ""
		}
		d.enabled = r.PostForm.Get("config_enable")
		w.Header().Set("Location", "/")
		w.WriteHeader(303)
	case "/":
		fmt.Fprintf(w, `var current_config_enabled = "%s"; <input type="text" name="alt_cfg" id="alt_cfg" value="%s">`,
			d.enabled, d.alt)
	case "/files/upload":
		if d.noSD {
			io.WriteString(w, "No SD card is mounted.")
			return
		}
		f, h, err := r.FormFile("file")
		if err != nil {
			w.WriteHeader(400)
			return
		}
		d.sd["/"+h.Filename], _ = io.ReadAll(f)
		if d.corrupt {
			d.sd["/"+h.Filename][0]++
		}
		io.WriteString(w, "Uploaded "+h.Filename)
	case "/files/download":
		w.Write(d.sd[r.URL.Query().Get("path")])
	default:
		w.WriteHeader(404)
	}
}

func serve(t *testing.T, d *device) *Client {
	d.sd = map[string][]byte{}
	s := httptest.NewServer(d)
	t.Cleanup(s.Close)
	return New(s.URL)
}

func TestUpload(t *testing.T) {
	ctx := context.Background()
	if err := serve(t, &device{}).Upload(ctx, "a.atr", []byte("data")); err != nil {
		t.Fatal(err)
	}
	if err := serve(t, &device{noSD: true}).Upload(ctx, "a.atr", []byte("data")); !errors.Is(err, ErrNoSD) {
		t.Fatalf("no SD: %v", err)
	}
	if err := serve(t, &device{corrupt: true}).Upload(ctx, "a.atr", []byte("data")); err == nil {
		t.Fatal("corrupt upload went unnoticed")
	}
}

func TestBootConfig(t *testing.T) {
	ctx := context.Background()
	d := &device{enabled: "1", alt: "/old&amp;1.atr"}
	c := serve(t, d)
	got, err := c.GetBootConfig(ctx)
	if err != nil || got != (BootConfig{"/old&1.atr", true}) {
		t.Fatalf("%+v %v", got, err)
	}
	for _, b := range []BootConfig{{"/fujimagine.atr", true}, {"", false}, {"", true}} {
		if err := c.SetBootConfig(ctx, b); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPassword(t *testing.T) {
	ctx := context.Background()
	c := serve(t, &device{password: "pw"})
	if _, _, err := Find(ctx, []string{"127.0.0.1:1", c.Base}); !errors.Is(err, ErrPassword) {
		t.Fatalf("before login: %v", err)
	}
	if err := c.Login(ctx, "no"); !errors.Is(err, ErrPassword) {
		t.Fatalf("wrong password: %v", err)
	}
	if err := c.Login(ctx, "pw"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Status(ctx); err != nil {
		t.Fatal(err)
	}
}
