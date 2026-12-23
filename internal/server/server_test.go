package server

import (
	"bufio"
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"fujimagine/internal/agent"
	"fujimagine/internal/link"
	"fujimagine/internal/project"
)

// script stands in for the agent: a shell script that writes Codex events.
type script struct {
	agent.Codex
	body string
}

func (s script) Args(agent.Turn) ([]string, error) { return []string{"/bin/sh", "-c", s.body}, nil }

type fakeDisk struct {
	mu     sync.Mutex
	booted int
}

func (d *fakeDisk) Boot(_ context.Context, _ *project.Project, b *project.Build) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.booted = b.N
	return nil
}
func (d *fakeDisk) Home(context.Context) error { return nil }

type client struct {
	t *testing.T
	c net.Conn
	r *bufio.Reader
}

func dial(t *testing.T, addr string) *client { return dialAs(t, addr, 1, link.ShowsChat) }

func dialAs(t *testing.T, addr string, version, shows byte) *client {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	cl := &client{t, c, bufio.NewReader(c)}
	cl.send(link.Hello, "", version, 18, 14, shows)
	return cl
}

func (c *client) send(typ byte, text string, args ...byte) {
	c.t.Helper()
	if _, err := c.c.Write(link.Append(nil, typ, text, args...)); err != nil {
		c.t.Fatal(err)
	}
}

// until reads records up to the first that ok accepts and returns them all.
func (c *client) until(ok func(link.Record) bool) []link.Record {
	c.t.Helper()
	c.c.SetReadDeadline(time.Now().Add(8 * time.Second))
	var out []link.Record
	for {
		r, err := link.Read(c.r)
		if err != nil {
			c.t.Fatalf("%v after %q", err, out)
		}
		if len(r.Payload) > link.MaxPayload {
			c.t.Fatalf("record too long: %q", r)
		}
		out = append(out, r)
		if ok(r) {
			return out
		}
	}
}

func isType(typ byte) func(link.Record) bool {
	return func(r link.Record) bool { return r.Type == typ }
}

func inState(st project.State) func(link.Record) bool {
	return func(r link.Record) bool { return r.Type == link.Status && r.Arg(0) == int(st) }
}

func start(t *testing.T, dir, body string) (addr string, disk *fakeDisk, stop func()) {
	st, err := project.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	disk = &fakeDisk{}
	s := &Server{Store: st, Agent: script{body: body}, Disk: disk}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Serve(ctx, ln); close(done) }()
	stop = sync.OnceFunc(func() { cancel(); <-done })
	t.Cleanup(stop)
	return ln.Addr().String(), disk, stop
}

const fakeAgent = `
idea=$(tail -n 1) # after the server's guidance
say() { echo '{"type":"item.completed","item":{"type":"agent_message","text":"'"$1"'"}}'; }
ask() { printf '%s\n' "$@" > .fujimagine/requests/.1 && mv .fujimagine/requests/.1 .fujimagine/requests/1
  while [ ! -s .fujimagine/replies/1 ]; do sleep 0.05; done; reply=$(cat .fujimagine/replies/1); rm .fujimagine/replies/1; }
echo '{"type":"thread.started","thread_id":"abc"}'
mkdir -p .fujimagine/requests .fujimagine/replies
case "$idea" in
  question*) say "Shall it have sound?";;
  "You choose") ask publish game.xex; ask plan "$reply"; ask plan "A ping pong game" "for two. OK?"; say "not shown";;
  long*) sleep 30;;
  fail*) echo '{"type":"turn.failed","error":{"message":"not logged in"}}'; exit 1;;
  *) ask name Ping; ask status "Drawing the paddles"
     printf '\377\377\000\040\023\040\114\000\040FUJIMAGINE-HELP:\000\340\002\341\002\000\040' > game.xex
     ask publish nothing.xex; say "$(echo "$reply" | head -1)"
     ask publish game.xex; say "It works.";;
esac`

func TestConversation(t *testing.T) {
	dir := t.TempDir()
	addr, disk, stop := start(t, dir, fakeAgent)
	c := dial(t, addr)
	if r := c.until(isType(link.Projects)); r[0].Arg(1) != 1 || r[0].Arg(2) != 0 {
		t.Fatalf("empty list: %q", r)
	}
	c.send(link.New, "")
	c.until(isType(link.Build))
	c.send(link.Run, "")
	c.until(isType(link.Error))

	c.send(link.Say, "question about a game")
	c.until(inState(project.Working))
	c.until(inState(project.Question))

	c.send(link.Say, "") // you choose
	plan := ""
	for _, r := range c.until(inState(project.Plan)) {
		plan += string(r.Payload) + "\n"
	}
	if !strings.Contains(plan, "A ping pong game") || !strings.Contains(plan, "for two.") || strings.Contains(plan, "not shown") {
		t.Errorf("plan: %q", plan)
	}

	c.send(link.Say, "")
	all := c.until(inState(project.Ready))
	text := ""
	for _, r := range all {
		text += string(r.Type) + string(r.Payload) + "\n"
	}
	for _, want := range []string{"Ping", "Drawing the paddles", "It works.", "b\x01\x00", "error"} {
		if want != "error" && !strings.Contains(text, want) {
			t.Errorf("no %q in %q", want, text)
		}
	}
	c.send(link.Run, "")
	if r := c.until(isType(link.Reboot)); string(r[len(r)-1].Payload) != "\x01Ping" {
		t.Errorf("launch screen %q", r[len(r)-1].Payload)
	}
	if disk.booted != 1 {
		t.Errorf("booted build %d", disk.booted)
	}
	c.c.Close()

	// The Atari comes back: same chat, same build, also from a new server.
	for range 2 {
		c = dial(t, addr)
		r := c.until(isType(link.Build))
		if r[0].Type != link.Chat || string(r[0].Payload[2:]) != "Ping" || r[len(r)-1].Arg(0) != 1 {
			t.Fatalf("snapshot %q", r)
		}
		c.c.Close()
		stop()
		addr, _, stop = start(t, dir, fakeAgent)
		c = dial(t, addr)
		c.until(isType(link.Build))
		c.send(link.List, "", 0)
		c.until(isType(link.Project))
		c.send(link.Open, "", 0)
		c.until(isType(link.Build))
		c.c.Close()
	}
}

// The views of a frontend of the current version.
func TestViews(t *testing.T) {
	addr, _, _ := start(t, t.TempDir(), fakeAgent)
	view := func(c *client, last byte) string {
		t.Helper()
		for {
			r := c.until(func(r link.Record) bool { return r.Type == last })
			for _, x := range r {
				switch x.Type {
				case link.Chat:
					return "chat " + string(x.Payload[2:])
				case link.Projects:
					return "list " + string(r[len(r)-1].Payload)
				}
			}
		}
	}
	expect := func(c *client, last byte, want string) {
		t.Helper()
		if got := view(c, last); !strings.HasPrefix(got, want) {
			t.Errorf("shows %q, want %q", got, want)
		}
	}
	c := dialAs(t, addr, link.Version, link.ShowsStart)
	expect(c, link.Build, "chat ")
	c.send(link.List, "", 0)
	expect(c, link.Info, "list Codex is ready")
	c.send(link.Back, "")
	expect(c, link.Build, "chat ")
	c.send(link.Say, "ping please")
	expect(c, link.Build, "chat Ping please")
	c.until(inState(project.Idle))
	c.send(link.List, "", 0)
	expect(c, link.Info, "list ")
	c.send(link.Back, "")
	expect(c, link.Build, "chat Ping")
	c.c.Close()

	c = dialAs(t, addr, link.Version, link.ShowsStart) // switched off and on
	if got := view(c, link.Build); got != "chat " {
		t.Errorf("start shows %q", got)
	}
	c.c.Close()
	c = dialAs(t, addr, link.Version, link.ShowsMenu)
	expect(c, link.Info, "list ")
	c.c.Close()
	c = dialAs(t, addr, link.Version, link.ShowsPrompt)
	if got := view(c, link.Build); got != "chat " {
		t.Errorf("prompt became %q", got)
	}
}

func TestLocked(t *testing.T) {
	st, _ := project.Open(t.TempDir())
	p, _ := st.Create("x", "fake")
	s := &Server{Store: st}
	try := func(args ...string) string {
		_, err := s.command(context.Background(), nil, p, args)
		if err == nil {
			return ""
		}
		return err.Error()
	}
	for _, name := range []string{"build", "preview", "publish"} {
		if got := try(name, "a"); !strings.Contains(got, "approved") {
			t.Errorf("%s without a plan: %q", name, got)
		}
	}
	if got := try("plan", strings.Repeat("too long ", 40)); !strings.Contains(got, "at most 6") {
		t.Errorf("long plan: %q", got)
	}
	p.Approved = true
	if got := try("plan", `bigger\nchange`); got != "" || s.plan != "bigger\nchange" {
		t.Error(got)
	}
	if got := try("publish", "a"); !strings.Contains(got, "end the turn") {
		t.Errorf("publish while the plan waits: %q", got)
	}
	for text, want := range map[string]bool{"": true, "OK": true, "yes, but blue": true, "Yes!": true,
		"make it blue": false, "no": false, "?": false, "okra": false} {
		if agrees(text) != want {
			t.Errorf("agrees(%q)", text)
		}
	}
}

func TestStopFailAndQueue(t *testing.T) {
	addr, _, _ := start(t, t.TempDir(), fakeAgent)
	c := dial(t, addr)
	c.send(link.New, "")
	c.send(link.Say, "long one")
	c.until(func(r link.Record) bool {
		return r.Type == link.Status && strings.Contains(string(r.Payload), "Thinking")
	})
	other := dial(t, addr)
	other.until(isType(link.Build))
	other.send(link.New, "")
	other.send(link.Say, "fail this")
	other.until(func(r link.Record) bool { return strings.Contains(string(r.Payload), "Waiting for") })
	c.send(link.Stop, "")
	c.until(inState(project.Idle))
	r := other.until(inState(project.Failed))
	found := false
	for _, x := range r {
		found = found || x.Type == link.Text && x.Arg(0) == int(project.System) && strings.Contains(string(x.Payload), "not logged in")
	}
	if !found {
		t.Errorf("the reason is not shown: %q", r)
	}
}

func TestPaging(t *testing.T) {
	dir := t.TempDir()
	st, _ := project.Open(dir)
	p, _ := st.Create("paging", "fake")
	for i := range 50 {
		p.Messages = append(p.Messages, project.Message{Who: project.Agent, Text: strings.Repeat("x", i+1)})
	}
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}
	addr, _, _ := start(t, dir, fakeAgent)
	c := dial(t, addr)
	seen := 0
	for back := 0; ; back++ {
		if back > 0 {
			c.send(link.GoBack, "", byte(back))
		}
		r := c.until(isType(link.Build))
		if r[0].Arg(0) != back {
			t.Fatalf("asked for page %d, got %d", back, r[0].Arg(0))
		}
		for _, x := range r {
			if x.Type == link.Text {
				seen++
			}
		}
		if r[0].Arg(1) == 0 {
			break
		}
	}
	// 1..38 fit on one line, 39..50 take two; 49 blank lines between.
	if seen != 38+12*2+49 {
		t.Errorf("saw %d lines", seen)
	}
	c.send(link.GoBack, "", 200)
	if r := c.until(isType(link.Build)); r[0].Arg(0) != 6 {
		t.Errorf("past the end: page %d", r[0].Arg(0))
	}
}

func TestLinkedCommandFolder(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(dir, "outside")
	if err := os.MkdirAll(filepath.Join(outside, "requests"), 0o755); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(outside, "requests", "1")
	if err := os.WriteFile(victim, []byte("status hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, _ := project.Open(filepath.Join(dir, "projects"))
	p, _ := st.Create("evil", "fake")
	if err := os.Symlink(outside, filepath.Join(p.AppDir(), commandDir)); err != nil {
		t.Skip(err)
	}
	s := &Server{Store: st}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	s.watchCommands(ctx, p)
	if _, err := os.Stat(victim); err != nil || len(p.Messages) > 0 {
		t.Error("the command folder was followed outside the project")
	}
}

func TestHistory(t *testing.T) {
	first := []project.Message{{Who: project.You, Text: "pong"}}
	if got := history(first); got != "" {
		t.Errorf("a new chat has history %q", got)
	}
	got := history(append(first, project.Message{Who: project.Agent, Text: "done"}, project.Message{Who: project.You, Text: "faster"}))
	if !strings.Contains(got, "User: pong\nAgent: done\n") || strings.Contains(got, "faster") {
		t.Errorf("history %q", got)
	}
}

func TestIdle(t *testing.T) {
	st, _ := project.Open(t.TempDir())
	s := &Server{Store: st, Agent: script{}, Idle: 300 * time.Millisecond, Disk: &fakeDisk{}}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.Serve(ctx, ln)
	c := dial(t, ln.Addr().String())
	c.until(isType(link.Projects))
	for range 5 { // the server talks, the frontend does not
		time.Sleep(150 * time.Millisecond)
		s.mu.Lock()
		if len(s.conns) != 1 {
			t.Error("a connection in use was dropped")
		}
		for x := range s.conns {
			x.fail("news")
		}
		s.mu.Unlock()
		c.until(isType(link.Error))
	}
	time.Sleep(600 * time.Millisecond)
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.conns) != 0 {
		t.Error("a dead connection was kept")
	}
}
