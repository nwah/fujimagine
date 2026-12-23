package agent

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Names are the supported agents.
var Names = []string{"claude", "codex"}

// Title is the agent's name as people know it.
func Title(name string) string {
	if name == "claude" {
		return "Claude Code"
	}
	return "Codex"
}

// Fault is what keeps an agent from working.
type Fault int

const (
	None Fault = iota
	NotInstalled
	NotSignedIn
	NoBubblewrap // Claude Code's sandbox on Linux needs bubblewrap and socat
	SandboxFails
)

type Status struct {
	Fault  Fault
	Detail string // what the sandbox said
}

// Check finds out whether the agent can work. It costs no tokens.
func Check(ctx context.Context, name string) Status {
	if _, err := exec.LookPath(name); err != nil {
		return Status{Fault: NotInstalled}
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	login := []string{"auth", "status"}
	if name == "codex" {
		login = []string{"login", "status"}
	}
	if exec.CommandContext(ctx, name, login...).Run() != nil {
		return Status{Fault: NotSignedIn}
	}
	var try []string
	switch {
	case name == "codex" && runtime.GOOS == "windows":
		try = []string{"codex", "sandbox", "cmd", "/c", "exit 0"}
	case name == "codex":
		try = []string{"codex", "sandbox", "true"}
	case runtime.GOOS == "linux":
		for _, p := range []string{"bwrap", "socat"} {
			if _, err := exec.LookPath(p); err != nil {
				return Status{Fault: NoBubblewrap}
			}
		}
		try = []string{"bwrap", "--ro-bind", "/", "/", "--dev", "/dev", "--unshare-net", "--unshare-pid", "--proc", "/proc", "true"}
	default:
		return Status{} // macOS has all it takes; on Windows no shell is used
	}
	if out, err := exec.CommandContext(ctx, try[0], try[1:]...).CombinedOutput(); err != nil {
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		detail := strings.TrimSpace(lines[len(lines)-1])
		if detail == "" {
			detail = err.Error()
		}
		return Status{SandboxFails, detail}
	}
	return Status{}
}

// ExtendPath adds the folders where installers put programs, for a terminal
// that was opened before they ran.
func ExtendPath() {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	dirs := []string{filepath.Join(home, ".local", "bin")}
	switch runtime.GOOS {
	case "darwin":
		dirs = append(dirs, "/opt/homebrew/bin", "/usr/local/bin", "/opt/podman/bin",
			"/Applications/Docker.app/Contents/Resources/bin")
	case "windows":
		dirs = append(dirs, filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "OpenAI", "Codex", "bin"),
			filepath.Join(os.Getenv("ProgramFiles"), "Docker", "Docker", "resources", "bin"),
			filepath.Join(os.Getenv("ProgramFiles"), "RedHat", "Podman"))
	}
	path := os.Getenv("PATH")
	for _, d := range dirs {
		if info, err := os.Stat(d); err == nil && info.IsDir() {
			path += string(os.PathListSeparator) + d
		}
	}
	os.Setenv("PATH", path)
}
