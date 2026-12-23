// Package server ties the pieces together: it answers the Atari, gives the
// agent its turns and puts disks into the FujiNet's drive 1.
package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"
	"unicode"

	"fujimagine/internal/agent"
	"fujimagine/internal/link"
	"fujimagine/internal/project"
)

// Disk is what the server needs to control drive 1.
type Disk interface {
	// Boot puts a build in drive 1 for the next cold start.
	Boot(ctx context.Context, p *project.Project, b *project.Build) error
	// Home puts the frontend back if a build is in the drive.
	Home(ctx context.Context) error
}

type Server struct {
	Store    *project.Store
	Agent    agent.Agent
	Model    string
	Readable []string // this and the next two: see agent.Turn
	NoShell  bool
	Commands func(dir string) []string
	Disk     Disk
	Allow    func(netip.Addr) bool
	Prepare  func(p *project.Project) error // refreshes the skills before a turn
	// Build compiles the app in dir, if the agent's sandbox cannot do it.
	Build   func(ctx context.Context, dir, target string) (output string, err error)
	Preview func(ctx context.Context, program []byte, kind string, steps []string) (png []byte, text string, err error)

	Idle time.Duration // how long a silent connection lives; 0 for 90 s

	mu      sync.Mutex
	conns   map[*conn]bool
	last    *project.Project // the chat open last, shown when a frontend connects
	running *project.Project
	since   time.Time
	plan    string // the running agent wants approved
	stop    context.CancelFunc
	turns   sync.WaitGroup
	closed  bool
}

// Serve answers frontends on ln until ctx ends, then stops the agent.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	s.conns = map[*conn]bool{}
	if all := s.Store.List(); len(all) > 0 {
		s.last = all[0]
	}
	context.AfterFunc(ctx, func() { ln.Close() })
	go s.tick(ctx)
	for {
		c, err := ln.Accept()
		if ctx.Err() != nil {
			break
		} else if err != nil {
			return err
		}
		from := c.RemoteAddr().(*net.TCPAddr).AddrPort().Addr().Unmap()
		if s.Allow != nil && !s.Allow(from) {
			log.Printf("refused a frontend connection from %s, which is not the FujiNet", from)
			c.Close()
			continue
		}
		go s.serveConn(ctx, c)
	}
	s.mu.Lock()
	s.closed = true
	if s.stop != nil {
		s.stop()
	}
	for c := range s.conns {
		c.close()
	}
	s.mu.Unlock()
	s.turns.Wait()
	return nil
}

// tick keeps the elapsed time on the screen moving.
func (s *Server) tick(ctx context.Context) {
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.mu.Lock()
			if s.running != nil {
				s.showStatus(s.running)
			}
			s.mu.Unlock()
		}
	}
}

// say adds the user's message and starts a turn if the agent is free.
func (s *Server) say(p *project.Project, text string) {
	s.add(p, project.You, text)
	p.Pending = append(p.Pending, text)
	if s.running != nil && s.running != p {
		p.State, p.Status = project.Working, "Waiting for "+s.running.Name
	}
	s.save(p)
	s.showStatus(p)
	s.next()
}

// next starts the longest waiting project's turn if no agent is running.
func (s *Server) next() {
	if s.running != nil || s.closed {
		return
	}
	var p *project.Project
	for _, q := range s.Store.List() {
		if len(q.Pending) > 0 { // the list is newest first
			p = q
		}
	}
	if p == nil {
		return
	}
	prompt := guidance(p) + strings.Join(p.Pending, "\n\n")
	p.Pending, p.Plan, s.plan = nil, "", ""
	p.State, p.Status = project.Working, "Thinking"
	ctx, cancel := context.WithCancel(context.Background())
	s.running, s.stop, s.since = p, cancel, time.Now()
	s.save(p)
	s.showStatus(p)
	s.refreshLists()
	s.turns.Add(1)
	go func() {
		defer s.turns.Done()
		defer cancel()
		s.turn(ctx, p, prompt)
	}()
}

func (s *Server) turn(ctx context.Context, p *project.Project, prompt string) {
	s.mu.Lock()
	builds := len(p.Builds)
	if name := s.Agent.Name(); p.Agent != name {
		// Another agent cannot resume the session, so it gets the chat to read.
		p.Agent, p.Session = name, ""
		prompt = history(p.Messages) + prompt
	}
	t := agent.Turn{Dir: p.AppDir(), Session: p.Session, Prompt: prompt, Model: s.Model, Readable: s.Readable, NoShell: s.NoShell}
	if s.Commands != nil {
		t.Commands = s.Commands(t.Dir)
	}
	s.mu.Unlock()

	var answer string
	var err error
	if s.Prepare != nil {
		err = s.Prepare(p)
	}
	if err == nil {
		commands, stopCommands := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() {
			defer close(done)
			s.watchCommands(commands, p)
		}()
		answer, err = agent.Run(ctx, s.Agent, t, func(ev agent.Event) { s.event(p, ev) })
		stopCommands()
		<-done
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	answer = strings.TrimSpace(answer)
	if err != nil {
		s.plan = ""
	}
	if s.plan != "" { // says it all; the answer would only repeat it
		s.add(p, project.Agent, "PLAN\n"+s.plan)
	} else if answer != "" {
		s.add(p, project.Agent, answer)
	}
	switch {
	case errors.Is(err, context.Canceled):
		p.State, p.Status = project.Idle, "Stopped"
	case err != nil:
		log.Printf("%s: turn failed: %v", p.ID, err)
		p.State, p.Status = project.Failed, "Failed. Say \"continue\" to retry."
		s.add(p, project.System, err.Error())
	case s.plan != "":
		p.Plan, p.Approved = s.plan, false
		p.State, p.Status = project.Plan, "RETURN to build it, or type changes"
	case len(p.Builds) > builds:
		p.State, p.Status = project.Ready, fmt.Sprintf("Build %d is ready. Press START.", p.Latest().N)
	case asks(answer):
		p.State, p.Status = project.Question, "Type an answer, or RETURN: I'll choose"
	default:
		p.State, p.Status = project.Idle, "Done"
	}
	s.running, s.stop, s.plan = nil, nil, ""
	s.save(p)
	s.showStatus(p)
	s.refreshLists()
	s.next()
}

// guidance tells the agent where it stands with the user, before their words.
func guidance(p *project.Project) string {
	switch {
	case !p.Approved:
		return "[Fujimagine: the user has not approved a plan yet, so building is locked. Do not write code now. " +
			"Either ask your questions, or, if the request is clear or the user wants no questions, call the plan command " +
			"and end the turn. Don't mention this note.]\n\n"
	case p.Plan != "":
		return "[Fujimagine: the user has approved your plan. Build it now, with any change they mention.]\n\n"
	}
	return ""
}

// agrees tells whether an answer to a plan approves it, perhaps with additions.
func agrees(text string) bool {
	if text == "" {
		return true
	}
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) })
	if len(words) == 0 {
		return false
	}
	switch words[0] {
	case "y", "yes", "ok", "okay", "yep", "yeah", "sure", "go", "build":
		return true
	}
	return false
}

// history is the chat so far, without the user's last words.
func history(all []project.Message) string {
	end := len(all)
	for end > 0 && all[end-1].Who == project.You {
		end--
	}
	if end == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("You are taking over this app from another agent. Its source is here; this is the chat so far:\n\n")
	for _, m := range all[:end] {
		fmt.Fprintf(&b, "%s: %s\n", map[project.Speaker]string{project.You: "User", project.Agent: "Agent", project.System: "Status"}[m.Who], m.Text)
	}
	b.WriteString("\nThe user now says:\n\n")
	return b.String()
}

// asks tells whether the last paragraph of an answer holds a question.
func asks(answer string) bool {
	parts := strings.Split(answer, "\n\n")
	return strings.Contains(parts[len(parts)-1], "?")
}

func (s *Server) event(p *project.Project, ev agent.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch ev.Kind {
	case agent.Session:
		p.Session = ev.Text
		s.save(p)
	case agent.Activity:
		p.Status = ev.Text
		s.showStatus(p)
	}
}

// stopTurn ends the project's turn, or takes it out of the queue.
func (s *Server) stopTurn(p *project.Project) {
	p.Pending = nil
	if s.running == p {
		p.Status = "Stopping"
		s.stop()
	} else if p.State == project.Working {
		p.State, p.Status = project.Idle, "Stopped"
	}
	s.save(p)
	s.showStatus(p)
}

func (s *Server) save(p *project.Project) {
	if err := p.Save(); err != nil {
		log.Printf("%s: cannot save: %v", p.ID, err)
	}
}

// add appends to the chat, on disk and on the screens showing it.
func (s *Server) add(p *project.Project, who project.Speaker, text string) {
	p.Messages = append(p.Messages, project.Message{Who: who, Text: text, Time: time.Now()})
	var buf []byte
	for _, l := range messageLines(p.Messages, len(p.Messages)-1) {
		buf = link.Append(buf, link.Text, l.text, l.who)
	}
	s.each(p, func(c *conn) {
		if c.back == 0 {
			c.send(buf)
		}
	})
}

func (s *Server) showStatus(p *project.Project) {
	buf := s.statusRecord(p)
	s.each(p, func(c *conn) { c.send(buf) })
}

func (s *Server) statusRecord(p *project.Project) []byte {
	text := link.Line(p.Status, link.StatusWidth)
	if p == s.running {
		el := time.Since(s.since)
		clock := fmt.Sprintf(" %d:%02d", int(el.Minutes()), int(el.Seconds())%60)
		text = link.Line(p.Status, link.StatusWidth-len(clock)) + clock
	}
	return link.Append(nil, link.Status, text, byte(p.State))
}

// refreshLists keeps the states in the menus current.
func (s *Server) refreshLists() {
	for c := range s.conns {
		if !c.chat && c.version >= 3 {
			s.showList(c, c.page)
		}
	}
}

// each calls f for every frontend showing p's chat.
func (s *Server) each(p *project.Project, f func(*conn)) {
	for c := range s.conns {
		if c.chat && c.project == p {
			f(c)
		}
	}
}

// Overview is what the computer's own screen shows about the server.
type Overview struct {
	Frontends int // connected
	Running   string
	Since     time.Time
	Apps      []AppView // newest first
}

type AppView struct {
	Name, Status string
	State        project.State
	Builds       int
}

func (s *Server) Overview() Overview {
	s.mu.Lock()
	defer s.mu.Unlock()
	o := Overview{Frontends: len(s.conns)}
	if s.running != nil {
		o.Running, o.Since = s.running.Name, s.since
	}
	for _, p := range s.Store.List() {
		o.Apps = append(o.Apps, AppView{p.Name, p.Status, p.State, len(p.Builds)})
	}
	return o
}
