package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"fujimagine/internal/agent"
	"fujimagine/internal/app"
	"fujimagine/internal/builder"
	"fujimagine/internal/fujinet"
)

func on(os string, programs ...string) system {
	return system{os, func(p string) bool { return slices.Contains(programs, p) }}
}

func commands(st step) string {
	var out []string
	for _, a := range st.actions {
		if a.fix != nil {
			out = append(out, a.fix.text())
		}
	}
	return strings.Join(out, "\n")
}

func known() *facts {
	return &facts{agents: map[string]agent.Status{"claude": {}, "codex": {}}, builderKnown: true,
		emulatorKnown: true, fujinetKnown: true, fujinet: "http://fujinet.local"}
}

func TestAdvice(t *testing.T) {
	native := []string{"make", "cl65", "dir2atr", "atr"}
	for _, c := range []struct {
		name string
		sys  system
		set  func(*facts)
		step int
		want []string // parts of the commands offered
	}{
		{"new Windows computer", on("windows", "winget"), func(f *facts) {
			f.agents["claude"] = agent.Status{Fault: agent.NotInstalled}
		}, stepAgent, []string{"irm https://claude.ai/install.ps1 | iex"}},
		{"Windows without Docker", on("windows", "winget"), func(f *facts) {
			f.missing, f.container.State = native, builder.NoEngine
		}, stepTools, []string{"winget install -e --id Docker.DockerDesktop", "winget install -e --id RedHat.Podman"}},
		{"Windows, Docker stopped", on("windows", "docker"), func(f *facts) {
			f.container = builder.Container{Engine: "docker", State: builder.Stopped}
		}, stepTools, []string{"docker desktop start"}},
		{"Linux, sandbox parts", on("linux", "sudo", "curl", "apt-get"), func(f *facts) {
			f.agents["claude"] = agent.Status{Fault: agent.NoBubblewrap}
		}, stepAgent, []string{"sudo apt-get install bubblewrap socat"}},
		{"container without curl", on("linux", "apt-get"), func(f *facts) {
			f.agents["claude"] = agent.Status{Fault: agent.NotInstalled}
		}, stepAgent, []string{"apt-get install curl\n"}},
		{"Ubuntu's AppArmor", on("linux", "sudo", "curl", "apt-get"), func(f *facts) {
			f.agents["claude"] = agent.Status{Fault: agent.SandboxFails, Detail: "x"}
		}, stepAgent, []string{"/etc/apparmor.d/bwrap"}},
		{"Fedora", on("linux", "sudo", "curl", "dnf"), func(f *facts) {
			f.missing, f.container.State = native, builder.NoEngine
		}, stepTools, []string{"sudo dnf install moby-engine", "sudo dnf install podman"}},
		{"unknown Linux", on("linux"), func(f *facts) {
			f.missing, f.container.State = native, builder.NoEngine
		}, stepTools, []string{"https://docs.docker.com", "https://podman.io"}},
		{"Linux, no access", on("linux", "docker"), func(f *facts) {
			f.missing, f.container = native, builder.Container{Engine: "docker", State: builder.Denied}
		}, stepTools, []string{"usermod -aG docker"}},
		{"Mac without Homebrew", on("darwin"), func(f *facts) {
			f.missing, f.container.State = native, builder.NoEngine
		}, stepTools, []string{"https://docs.docker.com"}},
		{"Mac, new Podman", on("darwin", "podman"), func(f *facts) {
			f.missing, f.container = native, builder.Container{Engine: "podman", State: builder.NoMachine}
		}, stepTools, []string{"podman machine init --now"}},
		{"image missing", on("darwin", "podman"), func(f *facts) {
			f.missing, f.container = native, builder.Container{Engine: "podman", State: builder.NoImage}
		}, stepTools, []string{"podman pull " + builder.DefaultImage}},
	} {
		f := known()
		c.set(f)
		all := steps(c.sys, &app.Config{}, f)
		if all[c.step].mark != todo || all[stepStart].mark == done {
			t.Errorf("%s: looks finished", c.name)
		}
		for _, want := range c.want {
			if got := commands(all[c.step]); !strings.Contains(got, want) {
				t.Errorf("%s: no %q in\n%s", c.name, want, got)
			}
		}
	}
}

func TestReady(t *testing.T) {
	c := &app.Config{Agent: "claude", Before: &app.Before{}}
	if all := steps(on("linux"), c, known()); all[stepStart].mark != done || all[stepEmulator].mark != optional {
		t.Errorf("%+v", all)
	}
	// Windows never uses its own tools.
	f := known()
	f.container.State = builder.NoEngine
	if steps(on("windows"), c, f)[stepStart].mark == done {
		t.Error("ready on Windows without defoogi")
	}
	f = known()
	f.portsErr = errors.New("port 16384")
	if steps(on("linux"), c, f)[stepStart].mark == done {
		t.Error("ready although a port is taken")
	}
	f = known()
	f.setupErr = app.ErrSlotsFull
	f.hosts = []fujinet.Host{{Slot: 1, Name: "a"}, {Slot: 2, Name: "b"}}
	if st := steps(on("linux"), c, f)[stepFujiNet]; len(st.actions) != 3 || st.actions[0].do == "setup" || st.actions[2].value != "2" {
		t.Errorf("%+v", st.actions)
	}
}

func press(m *model, keys ...string) {
	for _, k := range keys {
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		for typ, name := range map[tea.KeyType]string{tea.KeyEnter: "enter", tea.KeyTab: "tab", tea.KeyDown: "down", tea.KeyEsc: "esc"} {
			if name == k {
				msg = tea.KeyMsg{Type: typ}
			}
		}
		m.Update(msg)
	}
}

func TestScreens(t *testing.T) {
	t.Setenv("FUJIMAGINE_CONFIG", t.TempDir())
	cfg := &app.Config{Projects: "/apps"}
	m := newModel(context.Background(), cfg, 0, on("linux", "sudo", "curl", "apt-get"), &logLines{})
	m.round = 1
	m.Update(agentMsg{1, "claude", agent.Status{}})
	if cfg.Agent != "" {
		t.Error("chose an agent before knowing all")
	}
	m.Update(agentMsg{1, "codex", agent.Status{Fault: agent.NotInstalled}})
	if cfg.Agent != "claude" {
		t.Errorf("did not choose the only agent: %q", cfg.Agent)
	}
	m.Update(agentMsg{0, "codex", agent.Status{}}) // too late
	if m.facts.agents["codex"].Fault != agent.NotInstalled {
		t.Error("took an old answer")
	}
	m.Update(factMsg{1, func(f *facts) { f.builderKnown, f.emulatorKnown = true, true }})
	m.Update(factMsg{1, func(f *facts) { f.fujinetKnown, f.fujinetErr = true, errors.New("no answer") }})
	if m.at != stepFujiNet {
		t.Errorf("shows step %d", m.at)
	}
	m.facts.missing, m.facts.container.State = []string{"cl65"}, builder.NoEngine
	press(m, "2", "jj") // two keys at once
	if m.at != stepTools || m.choice != 2 {
		t.Errorf("step %d, choice %d", m.at, m.choice)
	}
	m.facts.missing, m.facts.container.State = nil, builder.Ready
	press(m, "tab", "down", "enter", "1", "0", ".", "0", ".", "0", ".", "7")
	if !strings.Contains(m.View(), "10.0.0.7") {
		t.Errorf("typing does not show:\n%s", m.View())
	}
	press(m, "enter")
	if cfg.FujiNet != "10.0.0.7" {
		t.Errorf("address %q", cfg.FujiNet)
	}
	for _, size := range [][2]int{{80, 24}, {60, 18}, {200, 60}, {20, 5}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		for at := range m.steps() {
			m.at = at
			if n := strings.Count(m.View(), "\n") + 1; n > size[1] {
				t.Errorf("step %d takes %d lines of %d", at, n, size[1])
			}
		}
	}
}
