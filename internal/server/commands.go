package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fujimagine/internal/link"
	"fujimagine/internal/project"
)

// The agent has no network, so its commands are files. .fujimagine/fujimagine
// (template/) writes requests/ID, one argument per line, and waits for
// replies/ID, whose first line is "ok" or "error".
const (
	commandDir  = ".fujimagine"
	maxRequest  = 8 << 10
	pollEvery   = 200 * time.Millisecond
	previewFile = commandDir + "/preview.png"
	buildLog    = commandDir + "/build.log"
	maxOutput   = 6 << 10 // of a build, in the reply
	planLines   = 6       // of the Atari's screen
)

// watchCommands answers the agent's commands until ctx ends. The folder is the
// agent's to write, so it is only touched through os.Root.
func (s *Server) watchCommands(ctx context.Context, p *project.Project) {
	root, err := os.OpenRoot(p.AppDir())
	if err != nil {
		log.Printf("%s: %v", p.ID, err)
		return
	}
	defer root.Close()
	for {
		s.answerCommands(ctx, root, p)
		select {
		case <-ctx.Done():
			return
		case <-time.After(pollEvery):
		}
	}
}

func (s *Server) answerCommands(ctx context.Context, root *os.Root, p *project.Project) {
	dir, err := root.Open(filepath.Join(commandDir, "requests"))
	if err != nil {
		return
	}
	names, _ := dir.Readdirnames(20)
	dir.Close()
	for _, id := range names {
		if strings.HasPrefix(id, ".") {
			continue // still being written
		}
		request := filepath.Join(commandDir, "requests", id)
		data, err := p.ReadApp(request)
		root.Remove(request)
		if err != nil || len(data) > maxRequest {
			continue
		}
		args := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
		text, err := s.command(ctx, root, p, args)
		reply := "ok\n" + text
		if err != nil {
			reply = "error\n" + err.Error()
		}
		if err := writeFile(root, filepath.Join(commandDir, "replies", id), []byte(reply+"\n")); err != nil {
			log.Printf("%s: cannot answer %q: %v", p.ID, args[0], err)
		}
	}
}

// writeFile puts a whole file in place; os.Root has no rename in this Go
// version, so the script waits for the final newline instead.
func writeFile(root *os.Root, name string, data []byte) error {
	root.Remove(name)
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(data)
	return err
}

// locked refuses to build what the user has not approved.
func (s *Server) locked(p *project.Project) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.plan != "" {
		return errors.New("the user has to approve your plan first; end the turn now")
	}
	if !p.Approved {
		return errors.New("the user has not approved a plan yet; ask your questions, or call plan, and end the turn")
	}
	return nil
}

func (s *Server) command(ctx context.Context, root *os.Root, p *project.Project, args []string) (string, error) {
	switch args[0] {
	case "build", "preview", "publish":
		if err := s.locked(p); err != nil {
			return "", err
		}
	}
	rest := strings.TrimSpace(strings.Join(args[1:], " "))
	switch args[0] {
	case "status":
		if rest == "" {
			return "", errors.New("usage: status TEXT")
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.add(p, project.System, link.Line(rest, 2*link.LineWidth))
		s.save(p)
		return "shown on the Atari", nil

	case "plan":
		// Agents also write line breaks as \n, which the shell leaves alone.
		text := strings.TrimSpace(strings.ReplaceAll(strings.Join(args[1:], "\n"), `\n`, "\n"))
		if text == "" {
			return "", errors.New("usage: plan TEXT")
		}
		if n := len(link.Wrap(text, link.LineWidth)); n > planLines {
			return "", fmt.Errorf("that takes %d lines on the Atari; say it in at most %d of %d characters", n, planLines, link.LineWidth)
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.plan = text
		return "end the turn now; the user sees the plan and answers it", nil

	case "name":
		name := link.Line(rest, nameWidth)
		if name == "" {
			return "", errors.New("usage: name TEXT")
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		p.Name = name
		s.save(p)
		s.each(p, s.showChat)
		return "the app is now called " + name, nil

	case "build":
		target := "atari"
		if len(args) == 2 {
			target = args[1]
		} else if len(args) > 2 {
			return "", errors.New("usage: build [TARGET]")
		}
		if s.Build == nil {
			return "", errors.New("run make here; this computer has the tools")
		}
		out, err := s.Build(ctx, p.AppDir(), target)
		if out != "" {
			if err := writeFile(root, buildLog, []byte(out)); err != nil {
				return "", err
			}
		}
		if len(out) > maxOutput {
			out = "(the start is in " + buildLog + ")\n" + out[len(out)-maxOutput:]
		}
		if err != nil {
			return "", fmt.Errorf("%s\nbuild failed: %w", out, err)
		}
		return out, nil

	case "publish":
		keeps, noHelp, bad := false, false, len(args) < 2
		for _, a := range args[min(2, len(args)):] {
			switch a {
			case "--keeps-disk":
				keeps = true
			case "--no-help":
				noHelp = true
			default:
				bad = true
			}
		}
		if bad {
			return "", errors.New("usage: publish FILE [--keeps-disk] [--no-help]")
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		b, err := p.Publish(args[1], keeps, noHelp)
		if err != nil {
			return "", err
		}
		s.each(p, func(c *conn) { c.send(buildRecord(p)) })
		return fmt.Sprintf("build %d is ready to run on the Atari", b.N), nil

	case "preview":
		if len(args) < 2 {
			return "", errors.New("usage: preview FILE [STEP...]")
		}
		if s.Preview == nil {
			return "", errors.New("no emulator is installed here; publish without a preview")
		}
		data, err := p.ReadApp(args[1])
		if err != nil {
			return "", err
		}
		kind, err := project.Check(data)
		if err != nil {
			return "", err
		}
		png, text, err := s.Preview(ctx, data, kind, args[2:])
		if err != nil {
			return "", err
		}
		if err := writeFile(root, previewFile, png); err != nil {
			return "", err
		}
		return "screenshot: " + previewFile + "\n" + text, nil
	}
	return "", fmt.Errorf("unknown command %q (name, status, plan, build, preview, publish)", args[0])
}
