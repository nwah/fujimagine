// Package preview runs a program in a headless AltirraSDL and looks at the
// screen, through the emulator's bridge (a line protocol answered in JSON).
package preview

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	maxSteps  = 40
	maxFrames = 60 * 60 // of the emulated machine, over all steps
	bootTime  = 5 * 60
	timeLimit = 90 * time.Second
)

// Find returns the emulator to use: path if given, else an installed one, else "".
func Find(path string) string {
	for _, p := range []string{path, "AltirraSDL",
		"/Applications/AltirraSDL.app/Contents/MacOS/AltirraSDL",
		"/Applications/AltirraSDL/AltirraSDL.app/Contents/MacOS/AltirraSDL"} {
		if p == "" {
			continue
		}
		if found, err := exec.LookPath(p); err == nil {
			return found
		}
	}
	return ""
}

var directions = map[string]bool{"up": true, "down": true, "left": true, "right": true, "upleft": true,
	"upright": true, "downleft": true, "downright": true, "centre": true}

var keyName = regexp.MustCompile(`^[A-Za-z0-9]{1,12}$`)

// commands turns the agent's steps into bridge commands. Only these forms are
// let through: the bridge could also read and write files.
func commands(steps []string) ([]string, error) {
	if len(steps) > maxSteps {
		return nil, fmt.Errorf("more than %d steps", maxSteps)
	}
	var out []string
	frames := 0
	wait := func(n int) error {
		if frames += n; frames > maxFrames {
			return fmt.Errorf("the steps take more than %d seconds", maxFrames/60)
		}
		out = append(out, "FRAME "+strconv.Itoa(n), "PING")
		return nil
	}
	for _, s := range steps {
		name, arg, _ := strings.Cut(s, ":")
		var err error
		switch {
		case name == "wait":
			seconds, bad := strconv.ParseFloat(arg, 64)
			if bad != nil || !(seconds > 0 && seconds <= maxFrames/60) {
				return nil, fmt.Errorf("bad step %q", s)
			}
			err = wait(int(seconds*60) + 1)
		case name == "key" && keyName.MatchString(arg):
			out = append(out, "KEY "+strings.ToUpper(arg))
			err = wait(10)
		case name == "joy":
			dir, fire := strings.CutSuffix(arg, "+fire")
			if !directions[dir] {
				return nil, fmt.Errorf("bad step %q", s)
			}
			if fire {
				dir += " fire"
			}
			out = append(out, "JOY 0 "+dir)
			err = wait(2)
		case s == "start" || s == "select" || s == "option":
			out = append(out, "CONSOL "+s)
			if err = wait(10); err == nil {
				out = append(out, "CONSOL")
				err = wait(2)
			}
		default:
			return nil, fmt.Errorf("bad step %q", s)
		}
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Run boots program (kind "xex" or "atr"), performs steps and returns a PNG of
// the screen and the text on it.
func Run(ctx context.Context, emulator string, program []byte, kind string, steps []string) ([]byte, string, error) {
	todo, err := commands(steps)
	if err != nil {
		return nil, "", err
	}
	ctx, cancel := context.WithTimeout(ctx, timeLimit)
	defer cancel()
	// A folder of its own keeps the user's emulator settings out of it, and it
	// out of theirs.
	dir, err := os.MkdirTemp("", "fujimagine")
	if err != nil {
		return nil, "", err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "app."+kind)
	if err := os.WriteFile(file, program, 0o644); err != nil {
		return nil, "", err
	}
	cmd := exec.CommandContext(ctx, emulator, "--bridge=tcp:127.0.0.1:0", "--headless",
		"--pacing=realtime", "--renderer", "sdlrenderer")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "SDL_VIDEODRIVER=dummy", "SDL_RENDER_DRIVER=software", "SDL_AUDIODRIVER=dummy",
		"XDG_CONFIG_HOME="+dir, "TMPDIR="+dir, "TMP="+dir, "TEMP="+dir)
	if err := cmd.Start(); err != nil {
		return nil, "", err
	}
	exited := make(chan struct{})
	go func() { cmd.Wait(); close(exited) }()
	defer func() { cmd.Process.Kill(); <-exited }()

	b, err := connect(ctx, dir, exited)
	if err != nil {
		return nil, "", err
	}
	defer b.conn.Close()
	setup := []string{"CONFIG machine 800XL", "CONFIG memory 64K", "CONFIG basic false",
		"BOOT " + file, "FRAME " + strconv.Itoa(bootTime), "PING"}
	for _, c := range append(setup, todo...) {
		if _, err := b.do(c); err != nil {
			return nil, "", err
		}
	}
	shot, err := b.do("SCREENSHOT inline=true")
	if err != nil {
		return nil, "", err
	}
	png, err := base64.StdEncoding.DecodeString(shot.Data)
	if err != nil {
		return nil, "", err
	}
	// Older versions of the emulator cannot read the text; the picture will do.
	text, err := b.do("SCREEN_TEXT")
	if err != nil {
		return png, "(this emulator cannot tell the screen's text; look at the screenshot)", nil
	}
	return png, strings.Join(text.Lines, "\n"), nil
}

type bridge struct {
	conn net.Conn
	r    *bufio.Reader
}

type answer struct {
	OK    bool     `json:"ok"`
	Error string   `json:"error"`
	Data  string   `json:"data"`
	Lines []string `json:"lines"`
}

// connect waits for the token file the emulator writes when it is ready: the
// address on the first line and the session token on the second.
func connect(ctx context.Context, dir string, exited <-chan struct{}) (*bridge, error) {
	for {
		found, _ := filepath.Glob(filepath.Join(dir, "altirra-bridge-*.token"))
		if len(found) > 0 {
			data, err := os.ReadFile(found[0])
			if err != nil {
				return nil, err
			}
			if f := strings.Fields(string(data)); len(f) >= 2 && strings.HasSuffix(string(data), "\n") {
				conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", strings.TrimPrefix(f[0], "tcp:"))
				if err != nil {
					return nil, err
				}
				if t, ok := ctx.Deadline(); ok {
					conn.SetDeadline(t)
				}
				b := &bridge{conn, bufio.NewReader(conn)}
				_, err = b.do("HELLO " + f[1])
				return b, err
			}
		}
		select {
		case <-ctx.Done():
			return nil, errors.New("the emulator did not start in time")
		case <-exited:
			return nil, errors.New("the emulator stopped at once")
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (b *bridge) do(command string) (answer, error) {
	var a answer
	if _, err := fmt.Fprintln(b.conn, command); err != nil {
		return a, fmt.Errorf("emulator: %w", err)
	}
	line, err := b.r.ReadBytes('\n')
	if err != nil {
		return a, fmt.Errorf("emulator: %w", err)
	}
	if err := json.Unmarshal(line, &a); err != nil {
		return a, fmt.Errorf("emulator: %w", err)
	}
	if !a.OK {
		return a, fmt.Errorf("emulator: %s", a.Error)
	}
	return a, nil
}
