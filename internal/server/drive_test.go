package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"fujimagine/internal/fujinet"
	"fujimagine/internal/project"
	"fujimagine/internal/tnfs"
)

func TestDriveSwap(t *testing.T) {
	mounted := make(chan string, 10)
	var d *Drive1
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m struct{ Path string }
		json.NewDecoder(r.Body).Decode(&m)
		d.OnRead(m.Path, 128, 1000) // the FujiNet looks into a disk it mounts
		mounted <- m.Path
		w.Write([]byte("{}"))
	}))
	defer ts.Close()
	d = NewDrive1(fujinet.New(ts.URL), tnfs.NewFS(), 2)
	d.Settle = 100 * time.Millisecond
	st, err := project.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p, err := st.Create("game", "fake")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.BuildDir(), "1.xex"), make([]byte, 1000), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	want := func(path string) {
		t.Helper()
		select {
		case got := <-mounted:
			if got != path {
				t.Fatalf("mounted %s, want %s", got, path)
			}
		case <-time.After(400 * time.Millisecond):
			if path != "" {
				t.Fatalf("%s was not mounted", path)
			}
		}
	}
	const game = "/builds/game/1.xex"
	boot := func(keeps bool) {
		t.Helper()
		if err := d.Boot(ctx, p, &project.Build{N: 1, File: "1.xex", KeepsDisk: keeps}); err != nil {
			t.Fatal(err)
		}
		want(game)
	}
	if err := d.Home(ctx); err != nil {
		t.Fatal(err)
	}
	want(Frontend)

	boot(false)
	d.OnRead(game, 500, 1000)
	want("") // not all of it was read
	d.OnRead(game, 1000, 1000)
	want(Frontend)

	boot(true)
	d.OnRead(game, 1000, 1000)
	want("")

	boot(false)
	d.OnRead(game, 1000, 1000)
	if err := d.Home(ctx); err != nil { // the frontend was back first
		t.Fatal(err)
	}
	want(Frontend)
	want("")
}
