package tui

import (
	"os/exec"
	"strings"
)

// system is the computer to give advice for; tests make up their own.
type system struct {
	os  string // as runtime.GOOS
	has func(program string) bool
}

func installed(program string) bool {
	_, err := exec.LookPath(program)
	return err == nil
}

// fix is something that solves a problem: a command to run, or a page to read
// where no command would do.
type fix struct {
	label string
	about string
	run   []string
	page  string
}

// works tells whether there is anything to do or read.
func (f fix) works() bool { return f.run != nil || f.page != "" }

// text is the command as one would type it.
func (f fix) text() string {
	if f.page != "" {
		return f.page
	}
	if len(f.run) == 3 && f.run[0] == "sh" {
		return f.run[2]
	}
	return strings.Join(f.run, " ")
}

func shell(script string) []string { return []string{"sh", "-c", script} }

func powershell(script string) []string {
	return []string{"powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", script}
}

// The agents' makers recommend these installers.
func (s system) installAgent(name string) fix {
	f := fix{label: "Install Claude Code", about: "Anthropic's installer; needs a Claude or Console account"}
	script, windows := "curl -fsSL https://claude.ai/install.sh | bash", "irm https://claude.ai/install.ps1 | iex"
	if name == "codex" {
		f = fix{label: "Install Codex", about: "OpenAI's installer; needs a ChatGPT account or an API key"}
		script, windows = "curl -fsSL https://chatgpt.com/codex/install.sh | sh", "irm https://chatgpt.com/codex/install.ps1 | iex"
	}
	f.run = shell(script)
	if s.os == "windows" {
		f.run = powershell(windows)
	}
	return f
}

func signIn(name string) fix {
	if name == "codex" {
		return fix{label: "Sign in to Codex", about: "opens your browser", run: []string{"codex", "login"}}
	}
	return fix{label: "Sign in to Claude Code", about: "opens your browser", run: []string{"claude", "auth", "login"}}
}

// asRoot starts a command that changes the system. Without sudo the user is
// root already, as in a container.
func (s system) asRoot() []string {
	if s.has("sudo") {
		return []string{"sudo"}
	}
	return nil
}

func (s system) curl() fix {
	const name = "curl"
	return fix{label: "Install curl", about: "the agents' installers need it",
		run: s.packages(map[string]string{"apt-get": name, "dnf": name, "pacman": name, "zypper": name})}
}

// packages installs what is called names[manager], with the manager found.
func (s system) packages(names map[string]string) []string {
	for _, m := range [][]string{
		{"apt-get", "install"}, {"dnf", "install"}, {"pacman", "-S", "--needed"}, {"zypper", "install"},
	} {
		if names[m[0]] != "" && s.has(m[0]) {
			return append(append(s.asRoot(), m...), strings.Fields(names[m[0]])...)
		}
	}
	return nil
}

func (s system) bubblewrap() fix {
	const both = "bubblewrap socat"
	f := fix{label: "Install bubblewrap and socat", about: "Claude Code's sandbox is made of them"}
	f.run = s.packages(map[string]string{"apt-get": both, "dnf": both, "pacman": both, "zypper": both})
	if f.run == nil {
		f.page = "https://code.claude.com/docs/en/sandbox-setup"
	}
	return f
}

// appArmor is Claude Code's documented cure for Ubuntu 24.04 and later.
func (s system) appArmor() fix {
	return fix{label: "Let bubblewrap run", about: "Ubuntu's AppArmor blocks it; this adds a profile for it",
		run: shell(`printf '%s\n' 'abi <abi/4.0>,' 'include <tunables/global>' 'profile bwrap /usr/bin/bwrap flags=(unconfined) {' '  userns,' '  include if exists <local/bwrap>' '}' | sudo tee /etc/apparmor.d/bwrap >/dev/null && sudo systemctl reload apparmor`)}
}

func (s system) installDocker() fix {
	f := fix{label: "Install Docker", about: "Docker Desktop; its licence is free for personal use and small companies"}
	switch s.os {
	case "darwin":
		if s.has("brew") {
			f.run = []string{"brew", "install", "--cask", "docker-desktop"}
		}
	case "windows":
		if s.has("winget") {
			f.run = []string{"winget", "install", "-e", "--id", "Docker.DockerDesktop"}
		}
	default:
		f.about = "from your Linux distribution"
		f.run = s.packages(map[string]string{"apt-get": "docker.io", "dnf": "moby-engine", "pacman": "docker", "zypper": "docker"})
	}
	if f.run == nil {
		f.page = "https://docs.docker.com/get-started/get-docker/"
	}
	return f
}

func (s system) installPodman() fix {
	f := fix{label: "Install Podman", about: "free alternative to Docker, runs without administrator rights"}
	switch s.os {
	case "darwin":
		if s.has("brew") {
			f.run = []string{"brew", "install", "podman"}
		}
	case "windows":
		if s.has("winget") {
			f.run = []string{"winget", "install", "-e", "--id", "RedHat.Podman"}
		}
	default:
		f.run = s.packages(map[string]string{"apt-get": "podman", "dnf": "podman", "pacman": "podman", "zypper": "podman"})
	}
	if f.run == nil {
		f.page = "https://podman.io/docs/installation"
	}
	return f
}

func (s system) start(engine string) fix {
	if engine == "podman" {
		return fix{label: "Start Podman", run: []string{"podman", "machine", "start"}}
	}
	f := fix{label: "Start Docker", about: "takes up to a minute; then check again"}
	switch s.os {
	case "darwin":
		f.run = []string{"open", "-a", "Docker"}
	case "windows":
		f.run = []string{"docker", "desktop", "start"}
	default:
		f.run = append(s.asRoot(), "systemctl", "enable", "--now", "docker")
	}
	return f
}

func podmanMachine() fix {
	return fix{label: "Set up Podman", about: "makes and starts its virtual machine",
		run: []string{"podman", "machine", "init", "--now"}}
}

func dockerGroup() fix {
	return fix{label: "Let me use Docker", about: "as good as administrator rights for your user; log out and in afterwards",
		run: shell(`sudo usermod -aG docker "$(id -un)"`)}
}

func pull(engine, image string) fix {
	return fix{label: "Download defoogi", about: "compilers for all FujiNet computers; 2.6 GB, 6.5 GB on disk",
		run: []string{engine, "pull", image}}
}

// open is the command that shows a page or folder.
func (s system) open(what string) []string {
	switch s.os {
	case "darwin":
		return []string{"open", what}
	case "windows":
		return []string{"rundll32", "url.dll,FileProtocolHandler", what}
	}
	return []string{"xdg-open", what}
}
