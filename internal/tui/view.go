package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"fujimagine/internal/agent"
	"fujimagine/internal/app"
	"fujimagine/internal/builder"
	"fujimagine/internal/project"
)

// The terminal's own 16 colours fit both dark and light backgrounds.
var (
	strong = lipgloss.NewStyle().Bold(true)
	faint  = lipgloss.NewStyle().Faint(true)
	good   = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	warn   = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	bad    = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	accent = lipgloss.NewStyle().Foreground(lipgloss.Color("6")).Bold(true)
)

const maxWidth = 88

func (m *model) View() string {
	width := min(m.width, maxWidth) - 4
	if width < 30 || m.height < 12 {
		return "Please make the window larger."
	}
	var lines []string
	add := func(s string) { lines = append(lines, strings.Split(s, "\n")...) }
	var keys string
	if m.service != nil {
		keys = m.serverView(width, add)
	} else {
		keys = m.setupView(width, add)
	}
	// The keys stay in view even if the window is low.
	room := m.height - 3
	if len(lines) > room {
		lines = append(lines[:room-1], faint.Render("(more in a taller window)"))
	}
	lines = append(lines, "", faint.Render(ansi.Truncate(keys, width, "")))
	for i, l := range lines {
		lines[i] = "  " + ansi.Truncate(l, width, "…")
	}
	return "\n" + strings.Join(lines, "\n")
}

func (m *model) setupView(width int, add func(string)) (keys string) {
	wrap := lipgloss.NewStyle().Width(width)
	add(accent.Render("FUJIMAGINE") + faint.Render("  "+app.Version+"  setup"))
	add("")
	all := m.steps()
	for i, st := range all {
		sign, short := warn.Render("!"), st.short
		switch st.mark {
		case done:
			sign = good.Render("✓")
		case optional:
			sign = faint.Render("-")
		case busy:
			sign = m.spin.View()
		}
		pointer, title := "  ", fmt.Sprintf("%d %-14s", i+1, st.title)
		if i == m.at {
			pointer, title = accent.Render("▸ "), strong.Render(title)
		}
		add(pointer + sign + " " + title + faint.Render(short))
	}
	st := all[m.at]
	add("")
	add(faint.Render(strings.Repeat("─", width)))
	add(strong.Render(st.title))
	if st.text != "" {
		add(wrap.Render(st.text))
	}
	add("")
	switch {
	case m.doing != "":
		add(m.spin.View() + " " + m.doing + " ...")
		return "ctrl+c quit"
	case m.asking != nil:
		m.input.Width = width - 4
		add(m.asking.prompt + ":")
		add(m.input.View())
		return "enter ok   esc cancel"
	}
	for i, a := range st.actions {
		about := ""
		if a.about != "" {
			about = faint.Render("  " + a.about)
		}
		if i != m.choice {
			add("  " + a.label + about)
			continue
		}
		add(accent.Render("> "+a.label) + about)
		if a.fix != nil {
			add(faint.Render(lipgloss.NewStyle().Width(width).PaddingLeft(4).Render(a.fix.text())))
		}
	}
	m.showNote(wrap, add)
	return "↑↓ choose   enter do it   tab next step   q quit"
}

func (m *model) showNote(wrap lipgloss.Style, add func(string)) {
	if m.note == "" {
		return
	}
	style := bad
	if m.noteOK {
		style = good
	}
	add("")
	add(style.Render(wrap.Render(m.note)))
}

func (m *model) serverView(width int, add func(string)) (keys string) {
	add(accent.Render("FUJIMAGINE") + faint.Render("  "+app.Version+"  running"))
	add("")
	row := func(name, value string) { add(fmt.Sprintf("%-10s", name) + value) }
	atari := warn.Render("not connected") + faint.Render("  switch it on; restart the FujiNet first if you just set it up")
	if m.view.Frontends > 0 {
		atari = good.Render("connected")
	} else if m.view.Running == "" && len(m.view.Apps) > 0 {
		atari = faint.Render("not connected, or running an app")
	}
	row("Atari", atari)
	row("FujiNet", strings.TrimPrefix(m.service.FujiNet, "http://")+faint.Render("  this computer is "+m.service.Own))
	how := "this computer's tools"
	if b := builder.Choose(m.cfg.Builder); b == builder.Defoogi || m.service.Server.NoShell {
		how = "defoogi"
	}
	row("Agent", agent.Title(m.cfg.Agent)+faint.Render("  builds with "+how))
	add("")
	add(strong.Render("Apps") + faint.Render("  in "+m.cfg.Projects))
	const logs = 5
	room := max(3, m.height-3-9-logs-3)
	if len(m.view.Apps) == 0 {
		add(faint.Render("None yet. Type an idea on the Atari."))
	}
	for i, a := range m.view.Apps {
		if i == room-1 && len(m.view.Apps) > room {
			add(faint.Render(fmt.Sprintf("and %d more", len(m.view.Apps)-i)))
			break
		}
		status := a.Status
		sign := " "
		switch {
		case a.Name == m.view.Running && a.State == project.Working:
			el := time.Since(m.view.Since)
			status += fmt.Sprintf(" %d:%02d", int(el.Minutes()), int(el.Seconds())%60)
			sign = m.spin.View()
		case a.State == project.Ready:
			sign = good.Render("✓")
		case a.State == project.Question || a.State == project.Plan:
			sign = warn.Render("?")
		case a.State == project.Failed:
			sign = bad.Render("!")
		}
		add(sign + " " + fmt.Sprintf("%-25s", ansi.Strip(a.Name)) + faint.Render(ansi.Strip(status)))
	}
	add("")
	add(strong.Render("Log"))
	for _, l := range m.log.tail(logs) {
		add(faint.Render(ansi.Strip(l)))
	}
	if m.leaving {
		add("")
		add(warn.Render("The agent is working on " + m.view.Running + ". Stop it? (y/n)"))
	}
	m.showNote(lipgloss.NewStyle().Width(width), add)
	return "o open the apps folder   s setup   q quit"
}
