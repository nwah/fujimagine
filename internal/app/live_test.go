package app

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"fujimagine/internal/agent"
	"fujimagine/internal/builder"
	"fujimagine/internal/link"
	"fujimagine/internal/project"
)

type noDisk struct{}

func (noDisk) Boot(context.Context, *project.Project, *project.Build) error { return nil }
func (noDisk) Home(context.Context) error                                   { return nil }

// Set FUJIMAGINE_LIVE to have the agent (FUJIMAGINE_AGENT, or claude) change and
// publish the starter app, compiled in defoogi. With FUJIMAGINE_NO_SHELL Claude
// works as it does on Windows. It uses your account.
func TestLiveBuild(t *testing.T) {
	if os.Getenv("FUJIMAGINE_LIVE") == "" {
		t.Skip("uses the agent's account")
	}
	name := os.Getenv("FUJIMAGINE_AGENT")
	if name == "" {
		name = "claude"
	}
	coder, err := agent.ByName(name)
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(t.TempDir(), "fujimagine")
	if out, err := exec.Command("go", "build", "-o", program, "fujimagine/cmd/fujimagine").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	// Not the usual temporary folder, which the agents' sandboxes may open.
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(home, ".fujimagine-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	store, err := project.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(context.Background(), 4*time.Minute)
	defer stop()
	c := &Config{Agent: name, Builder: builder.Defoogi, Model: os.Getenv("FUJIMAGINE_MODEL"), Emulator: "none"}
	s, _ := c.newServer(ctx, coder, store, program)
	s.Disk = noDisk{}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan error, 1)
	go func() { served <- s.Serve(ctx, ln) }()
	conn, err := net.Dial("tcp4", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	go func() { // the Atari's screen
		for buf := make([]byte, 1024); ; {
			if _, err := conn.Read(buf); err != nil {
				return
			}
		}
	}()
	said := link.Append(nil, link.Hello, "", link.Version, 18, 17)
	said = link.Append(said, link.New, "")
	said = link.Append(said, link.Say, "Change the starter app so that it only shows HELLO PELICAN in the middle of the screen. No questions, no preview, just build and publish.")
	if _, err := conn.Write(said); err != nil {
		t.Fatal(err)
	}
	for ctx.Err() == nil {
		time.Sleep(time.Second)
		o := s.Overview()
		if len(o.Apps) == 1 && (o.Apps[0].State == project.Plan || o.Apps[0].State == project.Question) {
			t.Logf("%s %q", o.Apps[0].Status, store.List()[0].Plan)
			if _, err := conn.Write(link.Append(nil, link.Say, "")); err != nil { // RETURN alone
				t.Fatal(err)
			}
			continue
		}
		if len(o.Apps) == 1 && o.Running == "" && o.Apps[0].State != project.Working {
			t.Logf("%s: %d builds, %q", o.Apps[0].Name, o.Apps[0].Builds, o.Apps[0].Status)
			if _, err := os.Stat(filepath.Join(store.List()[0].AppDir(), ".fujimagine", "build.log")); err != nil {
				t.Errorf("not built in the container: %v", err)
			}
			if o.Apps[0].Builds == 0 {
				for _, m := range store.List()[0].Messages {
					t.Log(m.Text)
				}
				t.Error("nothing was published")
			}
			break
		}
	}
	if ctx.Err() != nil {
		t.Error("took too long")
	}
	stop()
	if err := <-served; err != nil {
		t.Error(err)
	}
}
