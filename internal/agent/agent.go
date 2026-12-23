// Package agent runs a coding agent's command line tool for one turn at a time
// and reports what it does.
package agent

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// TempDir is where in the app folder the agent's temporary files go.
const TempDir = ".fujimagine/tmp"

type Kind int

const (
	Session  Kind = iota // Text is the id to resume the conversation with
	Activity             // Text says briefly what the agent is doing, or did last
	Text                 // Text is something the agent wrote
	Failure              // Text is why the turn failed
)

type Event struct {
	Kind Kind
	Text string
}

// Turn is one message to the agent and the conversation it belongs to.
type Turn struct {
	Dir     string // the app folder, the only one the agent may write to
	Session string // empty for a new conversation
	Prompt  string
	Model   string // empty for the agent's default
	// Readable are folders outside Dir the agent may read: the build tools and
	// the user's reference folders. Codex can read everything anyway.
	Readable []string
	// NoShell is for a computer on which Claude Code cannot confine shell
	// commands. Claude then gets none, only its file tools and those of Commands,
	// the command line of an MCP server.
	NoShell  bool
	Commands []string
}

type Agent interface {
	Name() string
	// Args returns the program and its arguments. The prompt goes to stdin.
	Args(t Turn) ([]string, error)
	// Parse turns one line of output into events.
	Parse(line []byte) []Event
}

// ByName returns the agent called name.
func ByName(name string) (Agent, error) {
	for _, a := range []Agent{Claude{}, Codex{}} {
		if a.Name() == name {
			return a, nil
		}
	}
	return nil, fmt.Errorf("unknown agent %q (use claude or codex)", name)
}

// Run gives the agent one turn and returns the last thing it wrote. Cancelling
// ctx stops the agent and everything it started.
func Run(ctx context.Context, a Agent, t Turn, report func(Event)) (string, error) {
	args, err := a.Args(t)
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = t.Dir
	// Shells and compilers need a folder for temporary files, and the shared
	// ones are closed to the agent. zsh has its own variable.
	tmp := filepath.Join(t.Dir, TempDir)
	cmd.Env = append(os.Environ(), "TMPDIR="+tmp, "TMP="+tmp, "TEMP="+tmp, "TMPPREFIX="+filepath.Join(tmp, "zsh"))
	cmd.Stdin = strings.NewReader(t.Prompt)
	ownGroup(cmd)
	cmd.Cancel = func() error { return killGroup(cmd) }
	cmd.WaitDelay = 5 * time.Second
	stderr := &tail{}
	cmd.Stderr = stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return "", fmt.Errorf("%s is not installed on the server", a.Name())
		}
		return "", err
	}
	last, failure := "", ""
	r := bufio.NewReader(stdout)
	for {
		line, err := r.ReadBytes('\n')
		for _, ev := range a.Parse(bytes.TrimSpace(line)) {
			switch ev.Kind {
			case Text:
				last = ev.Text
			case Failure:
				failure = ev.Text
			}
			report(ev)
		}
		if err != nil {
			break
		}
	}
	err = cmd.Wait()
	killGroup(cmd) // whatever it left running
	switch {
	case ctx.Err() != nil:
		return last, ctx.Err()
	case failure != "":
		return last, errors.New(failure)
	case err != nil:
		if s := stderr.lastLine(); s != "" {
			return last, errors.New(s)
		}
		return last, fmt.Errorf("%s stopped: %w", a.Name(), err)
	}
	return last, nil
}

// tail keeps the end of what is written to it.
type tail struct{ buf []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if len(t.buf) > 4096 {
		t.buf = t.buf[len(t.buf)-4096:]
	}
	return len(p), nil
}

func (t *tail) lastLine() string {
	lines := strings.Split(strings.TrimSpace(string(t.buf)), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

var _ io.Writer = (*tail)(nil)

// describe says what a shell command does, for people who don't care how.
// about is the agent's own description of it, if it gave one.
func describe(command, about string) string {
	for _, c := range []struct{ part, text string }{
		{"fujimagine plan", "Writing the plan"},
		{"fujimagine build", "Compiling"},
		{"fujimagine publish", "Publishing a build"},
		{"fujimagine preview", "Trying it in an emulator"},
		{"fujimagine ", ""}, // name and status show themselves
		{"make", "Compiling"},
		{"cl65", "Compiling"},
	} {
		if strings.Contains(command, c.part) {
			return c.text
		}
	}
	if about != "" {
		return about
	}
	f := strings.Fields(command)
	if len(f) == 0 {
		return ""
	}
	switch name := filepath.Base(f[0]); name {
	case "cat", "ls", "grep", "rg", "sed", "head", "tail", "find", "wc", "cd":
		return "Reading"
	default:
		return "Running " + name
	}
}
