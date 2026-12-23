package tui

import (
	"errors"
	"fmt"
	"strings"

	"fujimagine/internal/agent"
	"fujimagine/internal/app"
	"fujimagine/internal/builder"
	"fujimagine/internal/fujinet"
)

// facts is what the checks have found out. A nil or false "known" field means
// that the check is still running.
type facts struct {
	agents map[string]agent.Status

	builderKnown bool
	missing      []string // native tools
	container    builder.Container

	emulatorKnown bool
	emulator      string

	fujinetKnown bool
	fujinet      string // its address
	version      string
	fujinetErr   error
	hosts        []fujinet.Host

	setupErr error // why the last try to set the FujiNet up failed
	portsErr error
}

type mark int

const (
	busy mark = iota
	todo
	optional
	done
)

// step is one line of the checklist with what can be done about it.
type step struct {
	title   string
	mark    mark
	short   string
	text    string
	actions []action
}

// action is one of: a fix, a question to the user, or a call.
type action struct {
	label, about string
	fix          *fix
	ask          *question
	do           string // see model.do
	value        string
}

type question struct {
	prompt string
	key    string // which setting the answer is for, see model.answer
	secret bool
}

const (
	stepAgent = iota
	stepTools
	stepFujiNet
	stepEmulator
	stepStart
)

func fixAction(f fix) action { return action{label: f.label, about: f.about, fix: &f} }

var again = action{label: "Check again", do: "check"}

// steps works out the checklist. It only looks at its arguments.
func steps(s system, c *app.Config, f *facts) []step {
	list := []step{agentStep(s, c, f), toolsStep(s, c, f), fujinetStep(c, f), emulatorStep(s, c, f)}
	start := step{title: "Start", mark: todo, short: "finish the steps above first",
		text: "Once the steps above are done, the server can start."}
	ready := true
	for _, st := range list {
		ready = ready && (st.mark == done || st.mark == optional)
	}
	switch {
	case f.portsErr != nil:
		start.short = "a port is taken"
		start.text = "The FujiNet always calls the same ports of this computer, and one is in use:\n\n" + f.portsErr.Error()
		start.actions = []action{again}
	case ready:
		start.mark, start.short = done, "ready"
		start.text = "Everything is in place. Keep the server running while you use the Atari. " +
			"If you have just set the FujiNet up, restart it and then the Atari.\n\n" +
			"The first time, your computer may ask whether Fujimagine may accept connections. Allow it, " +
			"at least for private networks."
		start.actions = []action{{label: "Start the server", do: "serve"}}
	}
	return append(list, start)
}

func agentStep(s system, c *app.Config, f *facts) step {
	st := step{title: "Coding agent", mark: todo,
		text: "The agent writes your apps, using your own account with its maker. Either one will do."}
	if len(f.agents) < len(agent.Names) {
		st.mark, st.short = busy, "checking"
		return st
	}
	var notes []string
	if curl := s.curl(); s.os == "linux" && !s.has("curl") && curl.works() {
		st.actions = append(st.actions, fixAction(curl))
	}
	for _, name := range agent.Names {
		title, a := agent.Title(name), f.agents[name]
		switch a.Fault {
		case agent.None:
			if name == c.Agent {
				st.mark, st.short = done, title
				notes = append(notes, title+" is ready and builds your apps.")
				continue
			}
			notes = append(notes, title+" is ready.")
			st.actions = append(st.actions, action{label: "Use " + title, do: "agent", value: name})
		case agent.NotInstalled:
			notes = append(notes, title+" is not installed.")
			st.actions = append(st.actions, fixAction(s.installAgent(name)))
		case agent.NotSignedIn:
			notes = append(notes, title+" is installed, but not signed in.")
			st.actions = append(st.actions, fixAction(signIn(name)))
		case agent.NoBubblewrap:
			notes = append(notes, title+" lacks the parts of its sandbox, which keeps it inside the app's folder.")
			st.actions = append(st.actions, fixAction(s.bubblewrap()))
		case agent.SandboxFails:
			notes = append(notes, title+"'s sandbox does not start: "+a.Detail)
			if name == "claude" {
				st.actions = append(st.actions, fixAction(s.appArmor()))
			} else {
				st.actions = append(st.actions, action{label: "Read about Codex's sandbox",
					fix: &fix{page: "https://developers.openai.com/codex/agent-approvals-security"}})
			}
		}
	}
	if st.mark != done {
		st.short = "choose one"
		if c.Agent != "" && f.agents[c.Agent].Fault != agent.None {
			st.short = agent.Title(c.Agent) + " needs attention"
		}
	}
	st.text += "\n\n" + strings.Join(notes, "\n")
	if c.Agent == "codex" {
		st.text += "\n\nCodex can read all your files; its sandbox only limits writing and the network."
	}
	st.actions = append(st.actions, again)
	return st
}

func toolsStep(s system, c *app.Config, f *facts) step {
	st := step{title: "Build tools", mark: todo}
	if !f.builderKnown {
		st.mark, st.short = busy, "checking"
		return st
	}
	native := s.os != "windows" && len(f.missing) == 0
	useNative := c.Builder == builder.Native || c.Builder == "" && native
	box := f.container
	st.text = "Apps are compiled in defoogi, a container with the compilers for all FujiNet computers. " +
		"It runs in Docker or Podman, without a network and with only the app's folder in view."
	if useNative {
		if native {
			st.mark, st.short = done, "installed here"
			st.text = "make, cl65, dir2atr and atr are installed on this computer, so apps are compiled with those."
		} else {
			st.short = "missing " + strings.Join(f.missing, ", ")
			st.text = "You chose the tools on this computer, but these are missing: " + strings.Join(f.missing, ", ") + "."
		}
		st.actions = []action{{label: "Use defoogi instead", about: "the same compilers on every computer", do: "builder", value: builder.Defoogi}, again}
		return st
	}
	engine := builder.Title(box.Engine)
	switch box.State {
	case builder.Ready:
		st.mark, st.short = done, "defoogi in "+engine
		st.text += "\n\nIt is ready."
	case builder.NoEngine:
		st.short = "needs Docker or Podman"
		st.text += "\n\nNeither is installed. OrbStack, Colima and Rancher Desktop work too."
		st.actions = append(st.actions, fixAction(s.installDocker()), fixAction(s.installPodman()))
	case builder.NoImage:
		st.short = "defoogi is not downloaded"
		st.text += "\n\n" + engine + " is ready, but defoogi has to be downloaded once."
		st.actions = append(st.actions, fixAction(pull(box.Engine, c.BuildImage())))
	case builder.Denied:
		st.short = "no access to Docker"
		st.text += "\n\nDocker is installed, but your user may not use it."
		st.actions = append(st.actions, fixAction(dockerGroup()), fixAction(s.installPodman()))
	case builder.WindowsMode:
		st.short = "Docker is in Windows mode"
		st.text += "\n\nChoose \"Switch to Linux containers\" in Docker Desktop's menu, then check again."
	case builder.NoMachine:
		st.short = "Podman is not set up"
		st.text += "\n\nPodman is installed, but has no virtual machine to run containers in yet."
		st.actions = append(st.actions, fixAction(podmanMachine()))
	case builder.Stopped:
		st.short = engine + " is not running"
		st.text += "\n\n" + engine + " is installed, but not running."
		st.actions = append(st.actions, fixAction(s.start(box.Engine)))
	}
	for _, e := range builder.Engines {
		if e != box.Engine && box.State != builder.NoEngine && s.has(e) {
			st.actions = append(st.actions, action{label: "Use " + builder.Title(e) + " instead", do: "engine", value: e})
		}
	}
	if native {
		st.actions = append(st.actions, action{label: "Use this computer's own tools instead", do: "builder", value: builder.Native})
	}
	st.actions = append(st.actions, again)
	return st
}

func fujinetStep(c *app.Config, f *facts) step {
	st := step{title: "FujiNet", mark: todo}
	if !f.fujinetKnown {
		st.mark, st.short, st.text = busy, "looking for it", "Looking for your FujiNet in the network."
		return st
	}
	address := action{label: "Enter its address", about: "CONFIG on the Atari shows it", ask: &question{prompt: "Address of the FujiNet", key: "fujinet"}}
	where := strings.TrimPrefix(f.fujinet, "http://")
	switch {
	case errors.Is(f.fujinetErr, fujinet.ErrPassword):
		st.short = "wants its password"
		st.text = "The FujiNet at " + where + " is protected with a password."
		st.actions = []action{{label: "Enter the password", ask: &question{prompt: "Password of the FujiNet", key: "password", secret: true}}, address}
	case f.fujinetErr != nil:
		st.short = "not found"
		st.text = "Switch the FujiNet on and make sure that it is in the same network as this computer.\n\n" + f.fujinetErr.Error()
		st.actions = []action{{label: "Search again", do: "check"}, address}
	case errors.Is(f.setupErr, app.ErrSlotsFull):
		st.short = "all host slots are in use"
		st.text = "Fujimagine needs one of the FujiNet's 8 host slots, but all are in use. Which one may it replace? " +
			"Undoing the setup brings it back."
		// First, so that a second Enter by mistake replaces nothing.
		st.actions = []action{{label: "None of them", do: "check"}}
		for _, h := range f.hosts {
			st.actions = append(st.actions, action{label: fmt.Sprintf("Replace %d: %s", h.Slot, h.Name), do: "setup", value: fmt.Sprint(h.Slot)})
		}
	case errors.Is(f.setupErr, fujinet.ErrNoSD):
		st.short = "has no SD card"
		st.text = "The FujiNet has no SD card to put the Atari program on. Insert one and try again. Or go without: " +
			"then the Atari only starts while the server on this computer is running."
		st.actions = []action{{label: "Try again", do: "setup"}, {label: "Go without an SD card", do: "setup", value: "nosd"}}
	case c.Before == nil || f.setupErr != nil:
		st.short = "found, not set up"
		st.text = "Found your FujiNet at " + where + ", firmware " + f.version + ".\n\nSetting it up puts the Fujimagine program " +
			"on its SD card, starts that instead of CONFIG, and enters this computer in a free host slot. You can undo it here."
		if f.setupErr != nil {
			st.text += "\n\nThat failed: " + f.setupErr.Error()
		}
		st.actions = []action{{label: "Set up this FujiNet", do: "setup"}, address}
		if c.Before != nil {
			st.actions = append(st.actions, action{label: "Undo the setup", do: "restore"})
		}
	default:
		st.mark, st.short = done, "set up, "+where
		st.text = fmt.Sprintf("The FujiNet at %s is set up; this computer is in host slot %d.", where, c.HostSlot)
		st.actions = []action{{label: "Set it up again", about: "after a new version of Fujimagine or a new SD card", do: "setup"},
			{label: "Undo the setup", about: "the FujiNet starts CONFIG again", do: "restore"}, {label: "Check again", do: "check"}}
	}
	return st
}

func emulatorStep(s system, c *app.Config, f *facts) step {
	st := step{title: "Emulator", mark: optional, short: "optional, not installed",
		text: "With AltirraSDL on this computer the agent can try each build and look at the screen before you get it. " +
			"Without it, apps have more mistakes at first.\n\nDownload it, then enter where the program is if it is not found by itself."}
	if !f.emulatorKnown {
		st.mark, st.short = busy, "checking"
		return st
	}
	path := action{label: "Enter where it is", ask: &question{prompt: "The AltirraSDL program", key: "emulator"}}
	if f.emulator != "" {
		st.mark, st.short = done, "AltirraSDL"
		st.text = "The agent tries its builds in " + f.emulator + "."
		st.actions = []action{path}
		return st
	}
	if c.Emulator != "" {
		st.text += "\n\nThere is no program at " + c.Emulator + "."
	}
	st.actions = []action{fixAction(fix{label: "Get AltirraSDL", page: "https://github.com/ilmenit/AltirraSDL/releases/tag/nightly"}), path, again}
	return st
}
