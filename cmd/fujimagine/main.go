// Command fujimagine lets someone at an Atari describe an app, has a coding
// agent on this computer build it, and boots it through a FujiNet.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"

	"github.com/mattn/go-isatty"

	"fujimagine/internal/agent"
	"fujimagine/internal/app"
	"fujimagine/internal/ask"
	"fujimagine/internal/builder"
	"fujimagine/internal/fujinet"
	"fujimagine/internal/preview"
	"fujimagine/internal/tnfs"
	"fujimagine/internal/tui"
)

const usage = `usage: fujimagine [COMMAND] [options]

Without a command it helps to install and set up what is needed, then runs the
server. The commands do the same without questions:

  setup     point the FujiNet at this computer and install the frontend
  serve     answer the Atari and run the agent
  restore   undo what setup changed on the FujiNet
  doctor    check that everything needed is in place
  version   print the version

"fujimagine COMMAND --help" lists the options.
`

func main() {
	args := os.Args[1:]
	// The agent uses these two where it has no shell script; see internal/ask.
	if len(args) > 1 && (args[0] == "mcp" || args[0] == "ask") {
		os.Exit(agentSide(args))
	}
	if len(args) > 0 && slices.Contains([]string{"version", "--version", "-version"}, args[0]) {
		fmt.Printf("fujimagine %s (%s/%s)\n", app.Version, runtime.GOOS, runtime.GOARCH)
		return
	}
	agent.ExtendPath()
	commands := map[string]func(context.Context, *app.Config, []string) error{
		"setup": setup, "serve": serve, "restore": restore, "doctor": doctor,
	}
	run := guided
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		run = commands[args[0]]
		args = args[1:]
	}
	if run == nil || slices.Contains(args, "help") {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	cfg, err := app.Load()
	if err == nil {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		err = run(ctx, cfg, args)
		stop()
	}
	if errors.Is(err, flag.ErrHelp) {
		os.Exit(2)
	} else if err != nil {
		fmt.Fprintln(os.Stderr, "fujimagine:", err)
		os.Exit(1)
	}
}

func agentSide(args []string) int {
	dir := filepath.Clean(args[1])
	if args[0] == "mcp" {
		if err := ask.MCP(dir, os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}
	if len(args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: name TEXT, status TEXT, plan TEXT, build [TARGET], preview FILE [STEP...] or publish FILE [--keeps-disk] [--no-help]")
		return 2
	}
	text, err := ask.Do(dir, args[2:])
	if err != nil {
		fmt.Println(err)
		return 1
	}
	fmt.Println(text)
	return 0
}

func guided(ctx context.Context, c *app.Config, args []string) error {
	port := tnfs.Port
	if err := options("fujimagine", c, args, func(fl *flag.FlagSet) { portOption(fl, &port) }); err != nil {
		return err
	}
	if !isatty.IsTerminal(os.Stdin.Fd()) || !isatty.IsTerminal(os.Stdout.Fd()) {
		return errors.New("this needs a terminal; see \"fujimagine help\" for commands that do not")
	}
	return tui.Run(ctx, c, port)
}

func portOption(fl *flag.FlagSet, port *int) {
	fl.IntVar(port, "tnfs-port", *port, "`port` for the disks; the FujiNet always asks for 16384, so something must forward it")
}

func setup(ctx context.Context, c *app.Config, args []string) error {
	asked, noSD := 0, false
	err := options("setup", c, args, func(fl *flag.FlagSet) {
		fl.IntVar(&asked, "host-slot", 0, "host `slot` (1-8) to use, even if it is taken")
		fl.BoolVar(&noSD, "no-sd", false, "boot the frontend from this computer instead of the SD card")
	})
	if err != nil {
		return err
	}
	switch err := c.Setup(ctx, asked, noSD); {
	case errors.Is(err, app.ErrSlotsFull):
		return fmt.Errorf("%w; name one to replace with --host-slot", err)
	case errors.Is(err, fujinet.ErrPassword):
		return fmt.Errorf("%w (--password)", err)
	case errors.Is(err, fujinet.ErrNoSD):
		return errors.New("the FujiNet has no SD card. Insert one, or use --no-sd: the frontend then comes\n" +
			"from this computer, so \"fujimagine serve\" must be running when the Atari is switched on")
	case err != nil:
		return err
	}
	fmt.Printf("FujiNet at %s is set up: host slot %d is this computer, agent %s.\n"+
		"Run \"fujimagine serve\", then restart the FujiNet and the Atari.\n", c.FujiNet, c.HostSlot, c.Agent)
	return nil
}

func serve(ctx context.Context, c *app.Config, args []string) error {
	port := tnfs.Port
	if err := options("serve", c, args, func(fl *flag.FlagSet) { portOption(fl, &port) }); err != nil {
		return err
	}
	service, err := c.Open(ctx, port)
	if err != nil {
		return err
	}
	return service.Run(ctx)
}

func restore(ctx context.Context, c *app.Config, args []string) error {
	if err := options("restore", c, args, nil); err != nil {
		return err
	}
	notes, err := c.Restore(ctx)
	if err != nil {
		return err
	}
	fmt.Println("The FujiNet is as it was before setup. Restart it to boot its own CONFIG.")
	for _, n := range notes {
		fmt.Println(n)
	}
	return nil
}

func doctor(ctx context.Context, c *app.Config, args []string) error {
	port := tnfs.Port
	if err := options("doctor", c, args, func(fl *flag.FlagSet) { portOption(fl, &port) }); err != nil {
		return err
	}
	fmt.Printf("fujimagine %s (%s/%s)\n", app.Version, runtime.GOOS, runtime.GOARCH)
	failed := false
	check := func(what string, err error, hint string) {
		if err == nil {
			fmt.Printf("ok    %s\n", what)
			return
		}
		failed = true
		fmt.Printf("FAIL  %s: %v\n      %s\n", what, err, hint)
	}
	const guide = "run \"fujimagine\", which helps with it"
	err := c.PickAgent()
	if err == nil {
		err = map[agent.Fault]error{agent.NotInstalled: errors.New("not installed"),
			agent.NotSignedIn:  errors.New("not signed in"),
			agent.NoBubblewrap: errors.New("bubblewrap or socat is missing"),
			agent.SandboxFails: errors.New("its sandbox does not start"),
		}[agent.Check(ctx, c.Agent).Fault]
	}
	check("agent "+c.Agent, err, guide)
	if builder.Choose(c.Builder) == builder.Native {
		missing := builder.Missing()
		if err = nil; len(missing) > 0 {
			err = fmt.Errorf("missing %s", strings.Join(missing, ", "))
		}
		check("build tools on this computer", err, "install them, or use --builder defoogi")
	} else {
		box := builder.Find(ctx, c.Engine, c.BuildImage())
		check("build tools in defoogi", box.Err(), guide)
	}
	if emulator := preview.Find(c.Emulator); emulator != "" {
		fmt.Printf("ok    emulator %s\n", emulator)
	} else {
		fmt.Println("note  no AltirraSDL found (--emulator), so the agent cannot try its builds")
	}
	check("ports", app.PortsFree(port), "the FujiNet cannot use others")
	client, err := c.Connect(ctx)
	check("FujiNet", err, "give its address with --fujinet, its password with --password")
	if err == nil {
		fmt.Printf("ok    FujiNet is at %s\n", client.Base)
	}
	if c.Before == nil {
		fmt.Println("note  setup has not been run yet")
	}
	if failed {
		return errors.New("some checks failed")
	}
	return nil
}

// list is a flag that can be given several times.
type list []string

func (l *list) String() string     { return strings.Join(*l, ",") }
func (l *list) Set(s string) error { *l = append(*l, s); return nil }

// oneOf makes a flag that takes only some words; "auto" clears it.
func oneOf(to *string, words ...string) func(string) error {
	return func(s string) error {
		if s == "auto" {
			s = ""
		} else if !slices.Contains(words, s) {
			return fmt.Errorf("use %s or auto", strings.Join(words, ", "))
		}
		*to = s
		return nil
	}
}

// options are the settings all commands accept; given once, they stay.
func options(name string, c *app.Config, args []string, more func(*flag.FlagSet)) error {
	fl := flag.NewFlagSet(name, flag.ContinueOnError)
	fl.StringVar(&c.FujiNet, "fujinet", c.FujiNet, "`address` of the FujiNet's web page")
	fl.StringVar(&c.Password, "password", c.Password, "`password` of the FujiNet's web page")
	fl.StringVar(&c.Address, "address", c.Address, "this computer's `address` for the FujiNet, if the detected one is wrong")
	fl.StringVar(&c.Agent, "agent", c.Agent, "claude or codex")
	fl.StringVar(&c.Model, "model", c.Model, "the agent's `model`, if not its default")
	fl.StringVar(&c.Projects, "projects", c.Projects, "`folder` for the apps")
	fl.StringVar(&c.Emulator, "emulator", c.Emulator, "`path` of the AltirraSDL program, for trying builds")
	fl.Func("builder", "native `or` defoogi: compile with this computer's tools or in the container", oneOf(&c.Builder, builder.Native, builder.Defoogi))
	fl.Func("engine", "docker `or` podman, to run defoogi", oneOf(&c.Engine, builder.Engines...))
	fl.StringVar(&c.Image, "image", c.Image, "container `image` to use for defoogi")
	var refs list
	fl.Var(&refs, "reference", "`folder` the agent may read for examples; repeat for more, \"none\" clears them")
	if more != nil {
		more(fl)
	}
	if err := fl.Parse(args); err != nil {
		return err
	}
	if fl.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fl.Arg(0))
	}
	for _, r := range refs {
		if r == "none" {
			c.References = nil
			continue
		}
		dir, err := filepath.Abs(r)
		if err != nil {
			return err
		}
		if dir, err = filepath.EvalSymlinks(dir); err != nil {
			return err
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return fmt.Errorf("%s is not a folder", r)
		}
		if home, err := os.UserHomeDir(); err == nil {
			if rel, err := filepath.Rel(dir, home); err == nil && !strings.HasPrefix(rel, "..") {
				return fmt.Errorf("%s holds your whole home folder; name the folders you mean", r)
			}
		}
		if !slices.Contains(c.References, dir) {
			c.References = append(c.References, dir)
		}
	}
	return nil
}
