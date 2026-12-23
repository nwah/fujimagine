package server

import (
	"bufio"
	"context"
	"log"
	"net"
	"strings"
	"time"

	"fujimagine/internal/agent"
	"fujimagine/internal/link"
	"fujimagine/internal/project"
)

const (
	blankLine = 3 // "who" of an empty line
	nameWidth = 24
	itemWidth = 30
)

// conn is one frontend. Its fields are guarded by Server.mu.
type conn struct {
	net      net.Conn
	out      chan []byte
	chatRows int
	listRows int

	chat    bool // showing a chat, not the list
	project *project.Project
	back    int                // pages back in the chat
	items   []*project.Project // the list page on screen
	page    int
	before  *project.Project // shown before the list; nil for the prompt
	version int
}

func (s *Server) serveConn(ctx context.Context, nc net.Conn) {
	c := &conn{net: nc, out: make(chan []byte, 256)}
	defer nc.Close()
	go func() {
		for buf := range c.out {
			nc.SetWriteDeadline(time.Now().Add(30 * time.Second))
			if _, err := nc.Write(buf); err != nil {
				nc.Close() // ends the reader too
				continue
			}
			// The frontend only pings when it hears nothing from us.
			nc.SetReadDeadline(time.Now().Add(s.idle()))
		}
		nc.Close()
	}()
	r := bufio.NewReader(nc)
	hello, err := link.Read(r)
	if err != nil || hello.Type != link.Hello {
		close(c.out)
		return
	}
	c.version = hello.Arg(0)
	if v := c.version; v >= 1 && v < link.Version {
		log.Print("the Atari runs an older frontend; restart it to get the current one")
	} else if v != link.Version {
		log.Printf("the frontend speaks protocol %d, this server %d; run setup again", v, link.Version)
		c.send(link.Append(nil, link.Error, "Run \"fujimagine setup\" again."))
		close(c.out)
		return
	}
	c.chatRows = min(max(hello.Arg(1), 1), 40)
	c.listRows = min(max(hello.Arg(2), 1), 40)
	log.Print("frontend connected")

	// The Atari is running the frontend, so a build is no longer wanted in
	// drive 1. This waits for the FujiNet, which must not hold up the screen.
	go func() {
		if err := s.Disk.Home(ctx); err != nil {
			log.Printf("could not put the frontend back in drive 1: %v", err)
		}
	}()

	s.mu.Lock()
	s.conns[c] = true
	s.greet(c, hello.Arg(3))
	s.mu.Unlock()

	for {
		nc.SetReadDeadline(time.Now().Add(s.idle()))
		rec, err := link.Read(r)
		if err != nil {
			break
		}
		s.handle(ctx, c, rec)
	}
	s.mu.Lock()
	delete(s.conns, c)
	close(c.out)
	s.mu.Unlock()
	log.Print("frontend disconnected")
}

// greet shows a frontend what it should go on with.
func (s *Server) greet(c *conn, shows int) {
	var launched *project.Project
	for _, p := range s.Store.List() {
		if p.Launched {
			p.Launched = false
			s.save(p)
			launched = p
		}
	}
	switch {
	case c.version < 3 && s.last != nil || shows == link.ShowsChat && s.last != nil:
		s.openChat(c, s.last)
	case c.version < 3 || shows == link.ShowsMenu:
		c.before = s.last
		s.showList(c, 0)
	case shows == link.ShowsStart && launched != nil: // back from the app
		s.openChat(c, launched)
	case shows == link.ShowsStart && s.running != nil:
		s.openChat(c, s.running)
	default:
		s.openChat(c, nil)
	}
}

func (s *Server) idle() time.Duration {
	if s.Idle != 0 {
		return s.Idle
	}
	return 90 * time.Second
}

// send queues records. A frontend too slow to take them is disconnected; it
// gets the whole state again when it comes back.
func (c *conn) send(buf []byte) {
	if len(buf) == 0 {
		return
	}
	select {
	case c.out <- buf:
	default:
		c.close()
	}
}

func (c *conn) close() { c.net.Close() }

func (c *conn) fail(text string) {
	c.send(link.Append(nil, link.Error, link.Line(text, link.StatusWidth)))
}

func (s *Server) handle(ctx context.Context, c *conn, rec link.Record) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := c.project
	switch rec.Type {
	case link.Ping:
		c.send(link.Append(nil, link.Pong, ""))
	case link.List:
		if c.chat {
			c.before = p
		}
		if c.version < 3 {
			s.last = nil
		}
		s.showList(c, rec.Arg(0))
	case link.Back:
		if !c.chat {
			s.openChat(c, c.before)
		}
	case link.Open:
		if i := rec.Arg(0); !c.chat && i < len(c.items) {
			s.openChat(c, c.items[i])
		}
	case link.New:
		s.openChat(c, nil)
	case link.Say:
		s.heard(c, strings.TrimSpace(string(rec.Payload)))
	case link.Stop:
		if c.chat && p != nil {
			s.stopTurn(p)
		}
	case link.GoBack:
		if c.chat && p != nil {
			c.back = rec.Arg(0)
			s.showChat(c)
		}
	case link.Run:
		if !c.chat || p == nil || p.Latest() == nil {
			c.fail("Nothing to run yet")
			return
		}
		build := *p.Latest()
		go func() {
			err := s.Disk.Boot(ctx, p, &build)
			s.mu.Lock()
			defer s.mu.Unlock()
			if !s.conns[c] {
				return
			}
			if err != nil {
				log.Printf("%s: cannot run build %d: %v", p.ID, build.N, err)
				c.fail("FujiNet: " + err.Error())
				return
			}
			help := byte(0)
			if build.Help {
				help = 1
			}
			p.Launched = true
			s.save(p)
			c.send(link.Append(nil, link.Reboot, link.Line(p.Name, nameWidth), help))
		}()
	}
}

func (s *Server) heard(c *conn, text string) {
	if !c.chat {
		return
	}
	if text == "" { // RETURN alone, which means something only as an answer
		switch {
		case c.project == nil || c.project == s.running:
			return
		case c.project.State == project.Plan:
			text = "Build it"
		case c.project.State == project.Question:
			text = "You choose"
		default:
			return
		}
	}
	if c.project == nil {
		p, err := s.Store.Create(text, s.Agent.Name())
		if err != nil {
			log.Printf("cannot create a project: %v", err)
			c.fail(err.Error())
			return
		}
		// The chat opens with the idea in it, as it slides into view.
		s.say(p, text)
		s.openChat(c, p)
		return
	}
	if c.back > 0 {
		c.back = 0
		s.showChat(c)
	}
	if p := c.project; p.Plan != "" {
		p.Approved = agrees(text)
	}
	s.say(c.project, text)
}

func (s *Server) openChat(c *conn, p *project.Project) {
	c.chat, c.project, c.back, c.items = true, p, 0, nil
	if p != nil {
		s.last = p
	}
	s.showChat(c)
}

func (s *Server) showChat(c *conn) {
	p := c.project
	if p == nil {
		buf := link.Append(nil, link.Chat, "", 0, 0) // no name makes it the prompt
		buf = link.Append(buf, link.Status, "What should I make?", byte(project.Idle))
		c.send(link.Append(buf, link.Build, "", 0, 0))
		return
	}
	lines := tailLines(p.Messages, (c.back+1)*c.chatRows+1)
	for c.back > 0 && len(lines) <= c.back*c.chatRows {
		c.back--
	}
	end := len(lines) - c.back*c.chatRows
	start := max(end-c.chatRows, 0)
	older := byte(0)
	if start > 0 {
		older = 1
	}
	buf := link.Append(nil, link.Chat, link.Line(p.Name, nameWidth), byte(c.back), older)
	for _, l := range lines[start:end] {
		buf = link.Append(buf, link.Text, l.text, l.who)
	}
	buf = append(buf, s.statusRecord(p)...)
	c.send(append(buf, buildRecord(p)...))
}

func buildRecord(p *project.Project) []byte {
	n := 0
	if b := p.Latest(); b != nil {
		n = b.N
	}
	return link.Append(nil, link.Build, "", byte(n), byte(n>>8))
}

func (s *Server) showList(c *conn, page int) {
	all := s.Store.List()
	pages := max((len(all)+c.listRows-1)/c.listRows, 1)
	c.page = min(page, pages-1)
	c.chat, c.project = false, nil
	first := c.page * c.listRows
	c.items = all[first:min(first+c.listRows, len(all))]
	buf := link.Append(nil, link.Projects, "", byte(c.page), byte(pages), byte(len(c.items)))
	for _, p := range c.items {
		buf = link.Append(buf, link.Project, link.Line(p.Name, itemWidth), byte(p.State))
	}
	if c.version >= 3 {
		what := " is ready"
		if s.running != nil {
			what = " works on " + s.running.Name
		}
		buf = link.Append(buf, link.Info, link.Line(agent.Title(s.Agent.Name())+what, link.StatusWidth))
	}
	c.send(buf)
}

type line struct {
	who  byte
	text string
}

// messageLines is message i as shown, with the blank line that sets it off.
func messageLines(all []project.Message, i int) []line {
	var out []line
	if i > 0 {
		out = append(out, line{who: blankLine})
	}
	for _, text := range link.Wrap(all[i].Text, link.LineWidth) {
		out = append(out, line{byte(all[i].Who), text})
	}
	return out
}

// tailLines returns the end of the chat: at least n lines if there are that many.
func tailLines(all []project.Message, n int) []line {
	var parts [][]line
	for i, have := len(all)-1, 0; i >= 0 && have < n; i-- {
		l := messageLines(all, i)
		parts = append(parts, l)
		have += len(l)
	}
	var out []line
	for i := len(parts) - 1; i >= 0; i-- {
		out = append(out, parts[i]...)
	}
	return out
}
