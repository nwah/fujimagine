// Package tui is what fujimagine shows on the computer: a checklist that gets
// everything installed and set up, and a view of the running server.
package tui

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"fujimagine/internal/agent"
	"fujimagine/internal/app"
	"fujimagine/internal/builder"
	"fujimagine/internal/preview"
	"fujimagine/internal/server"
)

type model struct {
	ctx  context.Context
	cfg  *app.Config
	port int
	sys  system
	log  *logLines

	facts  facts
	round  int // of checks; answers of earlier rounds are dropped
	at     int // step shown
	choice int // action chosen
	moved  bool
	doing  string // a call in progress
	note   string
	noteOK bool

	asking *question
	input  textinput.Model
	spin   spinner.Model

	service  *app.Service
	stop     context.CancelFunc
	view     server.Overview
	leaving  bool // asked to stop although the agent works
	quitting bool // the server is stopping, then the program ends
	auto     bool // start the server as soon as everything is ready

	width, height int
}

// Run shows the screens until the user quits.
func Run(ctx context.Context, cfg *app.Config, port int) error {
	lines, err := openLog()
	if err != nil {
		return err
	}
	defer lines.file.Close()
	log.SetOutput(lines)
	defer log.SetOutput(os.Stderr)
	m := newModel(ctx, cfg, port, system{runtime.GOOS, installed}, lines)
	m.auto = cfg.Before != nil
	last, err := tea.NewProgram(m, tea.WithAltScreen(), tea.WithContext(ctx)).Run()
	if end, ok := last.(*model); ok && end.service != nil {
		end.stop()
	}
	if errors.Is(err, tea.ErrProgramKilled) && ctx.Err() != nil {
		return nil
	}
	return err
}

func newModel(ctx context.Context, cfg *app.Config, port int, sys system, lines *logLines) *model {
	return &model{ctx: ctx, cfg: cfg, port: port, sys: sys, log: lines, width: 80, height: 24,
		input: textinput.New(), spin: spinner.New(spinner.WithSpinner(spinner.Line))}
}

// Messages from the checks. n is the round they belong to.
type (
	agentMsg struct {
		n      int
		name   string
		status agent.Status
	}
	factMsg struct {
		n   int
		set func(*facts)
	}
	ranMsg struct { // a command has ended
		label string
		err   error
	}
	calledMsg struct { // setup or restore has ended
		what  string
		cfg   *app.Config
		notes []string
		err   error
	}
	openedMsg struct {
		service *app.Service
		cfg     *app.Config
		err     error
	}
	servedMsg struct{ err error }
	tickMsg   struct{}
)

func (m *model) Init() tea.Cmd { return tea.Batch(m.check(), m.spin.Tick) }

// check starts all checks anew. What is known stays on the screen meanwhile.
func (m *model) check() tea.Cmd {
	m.round++
	n, cfg, ctx := m.round, *m.cfg, m.ctx
	var cmds []tea.Cmd
	for _, name := range agent.Names {
		cmds = append(cmds, func() tea.Msg { return agentMsg{n, name, agent.Check(ctx, name)} })
	}
	cmds = append(cmds, func() tea.Msg {
		missing, box := builder.Missing(), builder.Find(ctx, cfg.Engine, cfg.BuildImage())
		return factMsg{n, func(f *facts) { f.builderKnown, f.missing, f.container = true, missing, box }}
	}, func() tea.Msg {
		path := preview.Find(cfg.Emulator)
		return factMsg{n, func(f *facts) { f.emulatorKnown, f.emulator = true, path }}
	}, func() tea.Msg {
		err := app.PortsFree(m.port)
		return factMsg{n, func(f *facts) { f.portsErr = err }}
	}, func() tea.Msg {
		var found facts
		client, err := cfg.Connect(ctx)
		if client != nil {
			found.fujinet = client.Base
		}
		if err == nil {
			st, e := client.Status(ctx)
			found.version, err = st.Version, e
		}
		if err == nil {
			found.hosts, err = client.Hosts(ctx)
		}
		return factMsg{n, func(f *facts) {
			f.fujinetKnown, f.fujinet, f.version, f.fujinetErr, f.hosts = true, found.fujinet, found.version, err, found.hosts
		}}
	})
	return tea.Batch(cmds...)
}

func (m *model) steps() []step { return steps(m.sys, m.cfg, &m.facts) }

// settle goes to the first unfinished step unless the user has gone elsewhere.
func (m *model) settle() tea.Cmd {
	all := m.steps()
	if !m.moved {
		m.at = len(all) - 1
		for i, st := range all {
			if st.mark == todo || st.mark == busy {
				m.at = i
				break
			}
		}
	}
	m.choice = min(m.choice, max(0, len(all[m.at].actions)-1))
	known := len(m.facts.agents) == len(agent.Names) && m.facts.builderKnown && m.facts.fujinetKnown && m.facts.emulatorKnown
	if m.auto && known {
		m.auto = false
		if all[stepStart].mark == done {
			return m.do(action{do: "serve"})
		}
	}
	return nil
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd
	case tea.KeyMsg:
		if m.asking != nil || msg.Type != tea.KeyRunes || len(msg.Runes) < 2 {
			return m, m.key(msg)
		}
		// Keys pressed faster than they are read come together.
		var cmds []tea.Cmd
		for _, r := range msg.Runes {
			cmds = append(cmds, m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}))
		}
		return m, tea.Batch(cmds...)
	case agentMsg:
		if msg.n != m.round {
			return m, nil
		}
		if m.facts.agents == nil {
			m.facts.agents = map[string]agent.Status{}
		}
		m.facts.agents[msg.name] = msg.status
		m.pickAgent()
		return m, m.settle()
	case factMsg:
		if msg.n != m.round {
			return m, nil
		}
		msg.set(&m.facts)
		return m, m.settle()
	case ranMsg:
		m.moved = false
		agent.ExtendPath()
		if msg.err != nil {
			m.say(false, msg.label+" did not finish: "+msg.err.Error())
		} else {
			m.say(true, msg.label+": the command has ended")
		}
		return m, m.check()
	case calledMsg:
		m.doing, m.moved = "", false
		*m.cfg = *msg.cfg
		m.facts.setupErr = nil
		switch {
		case msg.what == "setup" && msg.err != nil:
			m.facts.setupErr = msg.err
			m.moved = true
		case msg.err != nil:
			m.say(false, msg.err.Error())
		case msg.what == "setup":
			m.say(true, "The FujiNet is set up. Restart it after starting the server.")
		default:
			m.moved = true
			m.say(true, strings.Join(append([]string{"The FujiNet is as it was. Restart it."}, msg.notes...), " "))
		}
		m.choice = 0
		return m, tea.Batch(m.check(), m.settle())
	case openedMsg:
		m.doing = ""
		*m.cfg = *msg.cfg
		if msg.err != nil {
			m.say(false, msg.err.Error())
			return m, m.check()
		}
		return m, m.run(msg.service)
	case servedMsg:
		m.stop()
		m.service, m.leaving = nil, false
		if m.quitting {
			return m, tea.Quit
		}
		if msg.err != nil {
			m.say(false, "The server stopped: "+msg.err.Error())
		}
		return m, m.check()
	case tickMsg:
		if m.service == nil {
			return m, nil
		}
		m.view = m.service.Server.Overview()
		return m, tick()
	default:
		if m.asking != nil { // the cursor's blinking
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			return m, cmd
		}
	}
	return m, nil
}

// pickAgent takes the only agent that works if the user has not chosen.
func (m *model) pickAgent() {
	if m.cfg.Agent != "" || len(m.facts.agents) < len(agent.Names) {
		return
	}
	ready := ""
	for _, name := range agent.Names {
		if m.facts.agents[name].Fault == agent.None {
			if ready != "" {
				return
			}
			ready = name
		}
	}
	if ready != "" {
		m.cfg.Agent = ready
		m.save()
	}
}

func (m *model) save() {
	if err := m.cfg.Save(); err != nil {
		m.say(false, "Cannot save the settings: "+err.Error())
	}
}

func (m *model) say(ok bool, text string) { m.note, m.noteOK = text, ok }

func (m *model) key(k tea.KeyMsg) tea.Cmd {
	name := k.String()
	if name == "ctrl+c" {
		return m.quit(true)
	}
	switch {
	case m.asking != nil:
		return m.typed(k)
	case m.service != nil:
		return m.serverKey(name)
	case m.doing != "":
		return nil
	}
	all := m.steps()
	m.auto = false
	switch name {
	case "q", "esc":
		return m.quit(true)
	case "tab", "right", "l":
		m.at, m.choice, m.moved = (m.at+1)%len(all), 0, true
	case "shift+tab", "left", "h":
		m.at, m.choice, m.moved = (m.at+len(all)-1)%len(all), 0, true
	case "down", "j":
		m.choice = min(m.choice+1, max(0, len(all[m.at].actions)-1))
	case "up", "k":
		m.choice = max(m.choice-1, 0)
	case "enter":
		if m.choice < len(all[m.at].actions) {
			m.note = ""
			return m.do(all[m.at].actions[m.choice])
		}
	default:
		if n, err := strconv.Atoi(name); err == nil && n >= 1 && n <= len(all) {
			m.at, m.choice, m.moved = n-1, 0, true
		}
	}
	return nil
}

func (m *model) do(a action) tea.Cmd {
	switch {
	case a.fix != nil:
		return m.fix(*a.fix, a.label)
	case a.ask != nil:
		m.asking = a.ask
		m.input.Reset()
		m.input.EchoMode = textinput.EchoNormal
		if a.ask.secret {
			m.input.EchoMode = textinput.EchoPassword
		}
		return m.input.Focus()
	}
	// Calls work on a copy, because the screen shows the settings meanwhile.
	ctx, own := m.ctx, *m.cfg
	cfg := &own
	switch a.do {
	case "check":
		m.moved, m.facts.setupErr = false, nil
		m.say(true, "Checking again")
		return m.check()
	case "agent":
		m.cfg.Agent = a.value
	case "builder":
		m.cfg.Builder = a.value
	case "engine":
		m.cfg.Engine, m.cfg.Builder = a.value, builder.Defoogi
	case "setup":
		slot, _ := strconv.Atoi(a.value)
		m.doing = "Setting up the FujiNet"
		return func() tea.Msg {
			return calledMsg{what: "setup", cfg: cfg, err: cfg.Setup(ctx, slot, a.value == "nosd")}
		}
	case "restore":
		m.doing = "Undoing the setup"
		return func() tea.Msg {
			notes, err := cfg.Restore(ctx)
			return calledMsg{"restore", cfg, notes, err}
		}
	case "serve":
		m.doing = "Starting the server"
		return func() tea.Msg {
			service, err := cfg.Open(ctx, m.port)
			return openedMsg{service, cfg, err}
		}
	}
	m.save()
	m.moved, m.choice = false, 0
	return tea.Batch(m.check(), m.settle())
}

func (m *model) fix(f fix, label string) tea.Cmd {
	if f.page != "" {
		args := m.sys.open(f.page)
		return func() tea.Msg {
			if err := exec.Command(args[0], args[1:]...).Run(); err != nil {
				err = fmt.Errorf("open %s yourself", f.page)
				return ranMsg{label, err}
			}
			return ranMsg{label, nil}
		}
	}
	return tea.Exec(&shown{ctx: m.ctx, fix: f}, func(err error) tea.Msg { return ranMsg{label, err} })
}

// shown runs a command in the normal terminal, where it can ask for passwords
// and draw its progress, and leaves time to read what it said.
type shown struct {
	ctx         context.Context
	fix         fix
	in          io.Reader
	out, errOut io.Writer
}

func (s *shown) SetStdin(r io.Reader)  { s.in = r }
func (s *shown) SetStdout(w io.Writer) { s.out = w }
func (s *shown) SetStderr(w io.Writer) { s.errOut = w }

func (s *shown) Run() error {
	fmt.Fprintf(s.out, "\n%s\n\n  $ %s\n\n", s.fix.label, s.fix.text())
	cmd := exec.CommandContext(s.ctx, s.fix.run[0], s.fix.run[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = s.in, s.out, s.errOut
	err := cmd.Run()
	result := "Done."
	if err != nil {
		result = "This did not work (" + err.Error() + ")."
	}
	fmt.Fprintf(s.out, "\n%s Press Enter to go back to Fujimagine. ", result)
	bufio.NewReader(s.in).ReadString('\n')
	return err
}

func (m *model) typed(k tea.KeyMsg) tea.Cmd {
	switch k.String() {
	case "esc":
		m.asking = nil
		return nil
	case "enter":
		key, text := m.asking.key, strings.TrimSpace(m.input.Value())
		if text == "" {
			return nil
		}
		m.asking = nil
		return m.answer(key, text)
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(k)
	return cmd
}

func (m *model) answer(key, text string) tea.Cmd {
	switch key {
	case "fujinet":
		m.cfg.FujiNet, m.facts.fujinetKnown = text, false
	case "password":
		m.cfg.Password, m.facts.fujinetKnown = text, false
	case "emulator":
		text = strings.Trim(text, `"'`) // as dropped from a file manager
		if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(text, "~/") {
			text = filepath.Join(home, text[2:])
		}
		m.cfg.Emulator = text
	}
	m.save()
	m.choice = 0
	return m.check()
}

// run starts serving. The model hears when it ends.
func (m *model) run(service *app.Service) tea.Cmd {
	ctx, stop := context.WithCancel(m.ctx)
	m.service, m.stop, m.note = service, stop, ""
	m.view = service.Server.Overview()
	return tea.Batch(tick(), func() tea.Msg { return servedMsg{service.Run(ctx)} })
}

func tick() tea.Cmd {
	return tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m *model) serverKey(name string) tea.Cmd {
	if m.leaving {
		m.leaving = false
		if name == "y" {
			m.stop()
		} else {
			m.quitting = false
		}
		return nil
	}
	switch name {
	case "q":
		return m.quit(false)
	case "s":
		m.moved, m.at, m.choice = true, stepAgent, 0
		return m.halt()
	case "o":
		args := m.sys.open(m.cfg.Projects)
		return func() tea.Msg { exec.Command(args[0], args[1:]...).Run(); return nil }
	}
	return nil
}

// halt stops the server, after asking if that would interrupt the agent.
func (m *model) halt() tea.Cmd {
	if m.view.Running != "" && !m.leaving {
		m.leaving = true
		return nil
	}
	m.stop()
	return nil
}

func (m *model) quit(now bool) tea.Cmd {
	if m.service == nil {
		return tea.Quit
	}
	m.quitting = true
	if now {
		m.stop()
		return nil
	}
	return m.halt()
}

// logLines keeps the end of the log for the screen; all of it goes to a file.
type logLines struct {
	file *os.File
	mu   sync.Mutex
	last []string
}

func openLog() (*logLines, error) {
	dir, err := app.Dir()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "fujimagine.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	return &logLines{file: f}, err
}

func (l *logLines) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	line := strings.TrimSpace(string(p))
	if _, rest, ok := strings.Cut(line, " "); ok { // the time is enough
		line = rest
	}
	l.last = append(l.last, line)
	if len(l.last) > 50 {
		l.last = l.last[1:]
	}
	if l.file == nil {
		return len(p), nil
	}
	return l.file.Write(p)
}

func (l *logLines) tail(n int) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string{}, l.last[max(0, len(l.last)-n):]...)
}
