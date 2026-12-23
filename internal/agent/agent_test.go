package agent

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestRecorded(t *testing.T) {
	for _, a := range []Agent{Claude{}, Codex{}} {
		data, err := os.ReadFile("testdata/" + a.Name() + ".jsonl")
		if err != nil {
			t.Fatal(err)
		}
		var evs []Event
		for _, l := range bytes.Split(data, []byte("\n")) {
			evs = append(evs, a.Parse(l)...)
		}
		if len(evs) < 4 || evs[0].Kind != Session || len(evs[0].Text) != 36 {
			t.Fatalf("%s: %+v", a.Name(), evs)
		}
		if last := evs[len(evs)-1]; last.Kind != Text || !strings.HasPrefix(last.Text, "1. Shell write") {
			t.Errorf("%s: last event %+v", a.Name(), last)
		}
		seen := ""
		for _, e := range evs {
			if e.Kind == Failure {
				t.Errorf("%s: unexpected failure %q", a.Name(), e.Text)
			}
			if e.Kind == Activity {
				seen += e.Text + ";"
			}
		}
		want := map[string]string{"claude": "Write test file in working directory;", "codex": "Running curl;"}
		if !strings.Contains(seen, want[a.Name()]) {
			t.Errorf("%s: activities %q", a.Name(), seen)
		}
	}
}

func TestFailures(t *testing.T) {
	for line, a := range map[string]Agent{
		`{"type":"result","subtype":"success","is_error":true,"result":"why"}`:                  Claude{},
		`{"type":"result","subtype":"error_during_execution","is_error":true,"errors":["why"]}`: Claude{},
		`{"type":"turn.failed","error":{"message":"why"}}`:                                      Codex{},
	} {
		if evs := a.Parse([]byte(line)); len(evs) != 1 || evs[0] != (Event{Failure, "why"}) {
			t.Errorf("%s: %+v", line, evs)
		}
	}
}

// script is an agent that is a shell script writing Codex events.
type script struct {
	Codex
	path string
}

func (s script) Args(Turn) ([]string, error) { return []string{"/bin/sh", s.path}, nil }

func TestRun(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs /bin/sh")
	}
	dir := t.TempDir()
	run := func(body string, timeout time.Duration) (string, error) {
		path := filepath.Join(dir, "agent.sh")
		if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		return Run(ctx, script{path: path}, Turn{Dir: dir, Prompt: "hello"}, func(Event) {})
	}
	out, err := run(`read x; echo '{"type":"item.completed","item":{"type":"agent_message","text":"'$x'"}}'`, 5*time.Second)
	if out != "hello" || err != nil {
		t.Errorf("echo: %q %v", out, err)
	}
	if _, err := run(`echo no login >&2; exit 3`, 5*time.Second); err == nil || err.Error() != "no login" {
		t.Errorf("failure: %v", err)
	}
	// A stopped agent must take its children with it.
	start := time.Now()
	_, err = run(`(sleep 2; touch survived) & sleep 30`, 300*time.Millisecond)
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 2*time.Second {
		t.Errorf("stop: %v after %v", err, time.Since(start))
	}
	time.Sleep(2200 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(dir, "survived")); err == nil {
		t.Error("a child outlived the stopped agent")
	}
}
