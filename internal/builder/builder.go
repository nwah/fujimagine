// Package builder compiles the apps: with the tools on this computer if they
// are there, or in the defoogi container, which has them for every platform
// FujiNet supports and is the same on macOS, Linux and Windows. Docker or Podman
// runs it.
package builder

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const (
	Native  = "native"
	Defoogi = "defoogi"

	// DefaultImage is a download of about 2.6 GB and takes 6.5 GB on disk.
	DefaultImage = "docker.io/fozztexx/defoogi:latest"

	timeLimit = 5 * time.Minute
)

// Missing lists the native tools that are not installed.
func Missing() []string {
	var out []string
	for _, name := range []string{"make", "cl65", "dir2atr", "atr"} {
		_, err := exec.LookPath(name)
		// A Mac without Apple's command line tools has a make that only
		// offers to install them.
		if err == nil && name == "make" && runtime.GOOS == "darwin" {
			err = exec.Command("xcode-select", "-p").Run()
		}
		if err != nil {
			out = append(out, name)
		}
	}
	return out
}

// Choose returns the builder to use: asked if the user chose one, else the
// native tools if they are all there, else defoogi.
func Choose(asked string) string {
	if asked != "" {
		return asked
	}
	if runtime.GOOS != "windows" && len(Missing()) == 0 {
		return Native
	}
	return Defoogi
}

// Engines are the programs that can run the container, best first. OrbStack,
// Colima and Rancher Desktop come with a docker command.
var Engines = []string{"docker", "podman"}

// State is how far the defoogi container is from being usable.
type State int

const (
	Ready State = iota
	NoImage
	Denied      // this user may not talk to Docker
	WindowsMode // Docker Desktop runs Windows containers
	Stopped
	NoMachine // Podman has not made its virtual machine yet
	NoEngine
)

// Container is an engine and its state.
type Container struct {
	Engine string
	State  State
}

func (c Container) Err() error {
	name := Title(c.Engine)
	switch c.State {
	case Ready:
		return nil
	case NoImage:
		return errors.New("the defoogi image is not downloaded")
	case Denied:
		return fmt.Errorf("you may not use %s; your user is not in the docker group", name)
	case WindowsMode:
		return fmt.Errorf("%s runs Windows containers; switch it to Linux containers", name)
	case Stopped:
		return fmt.Errorf("%s is not running", name)
	case NoMachine:
		return fmt.Errorf("%s has no virtual machine yet", name)
	}
	return errors.New("neither Docker nor Podman is installed")
}

func Title(engine string) string {
	if engine == "podman" {
		return "Podman"
	}
	return "Docker"
}

// Find returns the engine closest to being usable, or the one asked for.
func Find(ctx context.Context, asked, image string) Container {
	names := Engines
	if asked != "" {
		names = []string{asked}
	}
	best := Container{State: NoEngine}
	for _, name := range names {
		if st := check(ctx, name, image); st < best.State {
			best = Container{name, st}
		}
	}
	return best
}

func check(ctx context.Context, engine, image string) State {
	if _, err := exec.LookPath(engine); err != nil {
		return NoEngine
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	format := []string{"version", "--format", "{{.Server.Os}}"}
	if engine == "podman" { // it has no server on Linux
		format = []string{"info", "--format", "{{.Host.OS}}"}
	}
	out, err := exec.CommandContext(ctx, engine, format...).CombinedOutput()
	text := strings.ToLower(string(out))
	switch {
	case err != nil && engine == "podman" && runtime.GOOS != "linux":
		names, _ := exec.CommandContext(ctx, engine, "machine", "list", "--quiet").Output()
		if strings.TrimSpace(string(names)) == "" {
			return NoMachine
		}
		return Stopped
	case err != nil && strings.Contains(text, "permission denied"):
		return Denied
	case err != nil:
		return Stopped
	case strings.TrimSpace(text) == "windows":
		return WindowsMode
	}
	if exec.CommandContext(ctx, engine, "image", "inspect", image).Run() != nil {
		return NoImage
	}
	return Ready
}

var targetName = regexp.MustCompile(`^[a-z0-9][a-z0-9/_-]{0,30}$`)

// Run makes target in dir inside the container and returns the output. The
// makefile is the agent's, so the container sees nothing but dir and has no
// network and no privileges.
func Run(ctx context.Context, engine, image, dir, target string) (string, error) {
	if !targetName.MatchString(target) {
		return "", fmt.Errorf("bad build target %q", target)
	}
	found := Find(ctx, engine, image)
	if err := found.Err(); err != nil {
		return "", fmt.Errorf("cannot build: %w. The user has to fix that on the computer running Fujimagine", err)
	}
	ctx, cancel := context.WithTimeout(ctx, timeLimit)
	defer cancel()
	name := "fujimagine-" + strings.ToLower(rand.Text())
	cmd := exec.CommandContext(ctx, found.Engine, arguments(image, dir, target, name, owner(ctx, found.Engine))...)
	cmd.Cancel = func() error {
		// Stopping this command alone would leave the container running.
		exec.Command(found.Engine, "kill", name).Run()
		return cmd.Process.Kill()
	}
	cmd.WaitDelay = 5 * time.Second
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		err = fmt.Errorf("the build took longer than %v", timeLimit)
	}
	return out.String(), err
}

func arguments(image, dir, target, name string, owner []string) []string {
	args := []string{"run", "--rm", "--pull", "never", "--name", name,
		"--network", "none", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"--security-opt", "label=disable", // SELinux would hide the folder
		"--pids-limit", "512", "--memory", "2g",
		"--mount", "type=bind,source=" + filepath.Clean(dir) + ",target=/workspace",
		"--workdir", "/workspace", "--env", "HOME=/tmp"}
	return append(append(args, owner...), "--entrypoint", "make", image, target)
}

// owner makes the results belong to the person running Fujimagine. Windows has
// no such ids, and rootless Docker already maps them.
func owner(ctx context.Context, engine string) []string {
	if os.Getuid() < 0 {
		return nil
	}
	ids := []string{"--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid())}
	if engine == "podman" {
		if os.Getuid() == 0 {
			return ids
		}
		return append([]string{"--userns", "keep-id"}, ids...)
	}
	out, _ := exec.CommandContext(ctx, engine, "info", "--format", "{{.SecurityOptions}}").Output()
	if strings.Contains(string(out), "rootless") {
		return nil
	}
	return ids
}
