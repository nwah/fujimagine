package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"

	"fujimagine"
	"fujimagine/internal/agent"
	"fujimagine/internal/builder"
	"fujimagine/internal/fujinet"
	"fujimagine/internal/link"
	"fujimagine/internal/preview"
	"fujimagine/internal/project"
	"fujimagine/internal/server"
	"fujimagine/internal/tnfs"
	"fujimagine/internal/workspace"
)

// guard admits only the FujiNet to the two open ports. It looks the address up
// again when a stranger calls, because the router may have given the FujiNet a
// new one.
type guard struct {
	client *fujinet.Client

	mu    sync.Mutex
	addrs []netip.Addr
	asked time.Time
}

func (g *guard) allow(from netip.Addr) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !slices.Contains(g.addrs, from) && time.Since(g.asked) > 10*time.Second {
		g.asked = time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if addrs, err := g.client.Addrs(ctx); err == nil {
			g.addrs = addrs
		}
	}
	return slices.Contains(g.addrs, from) || from.IsLoopback() && isLoopback(g.addrs)
}

// toolFolders are the installation folders of the build tools, which the
// agent's sandbox must let it read.
func toolFolders() []string {
	var out []string
	for _, name := range []string{"cl65", "dir2atr", "atr", "make"} {
		path, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		dirs := []string{filepath.Dir(path)}
		if real, err := filepath.EvalSymlinks(path); err == nil {
			dirs = append(dirs, filepath.Dir(real))
			if name == "cl65" { // its libraries are next to bin
				dirs = append(dirs, filepath.Dir(filepath.Dir(real)))
			}
		}
		for _, d := range dirs {
			if home, _ := os.UserHomeDir(); d != home && !slices.Contains(out, d) {
				out = append(out, d)
			}
		}
	}
	return out
}

// Service is the running server.
type Service struct {
	Server  *server.Server
	Own     string // this computer's address
	FujiNet string

	disks *tnfs.Server
	ln    net.Listener
}

// PortsFree returns an error if another program has a port the server needs.
func PortsFree(tnfsPort int) error {
	disks := &tnfs.Server{FS: tnfs.NewFS()}
	if err := disks.Listen(fmt.Sprintf(":%d", tnfsPort)); err != nil {
		return portError(tnfsPort, err)
	}
	disks.Close()
	ln, err := net.Listen("tcp4", fmt.Sprintf(":%d", link.Port))
	if err != nil {
		return fmt.Errorf("port %d is taken; is Fujimagine already running? (%w)", link.Port, err)
	}
	return ln.Close()
}

func portError(port int, err error) error {
	return fmt.Errorf("cannot serve disks on port %d; stop any other TNFS server (tnfsd) on this computer: %w", port, err)
}

// Open gets everything ready for Run: the FujiNet, the ports and the apps.
func (c *Config) Open(ctx context.Context, port int) (*Service, error) {
	if c.Before == nil {
		return nil, errors.New("run \"fujimagine setup\" first")
	}
	if err := c.PickAgent(); err != nil {
		return nil, err
	}
	coder, err := agent.ByName(c.Agent)
	if err != nil {
		return nil, err
	}
	client, err := c.Connect(ctx)
	if err != nil {
		return nil, err
	}
	own, err := ownAddress(ctx, c, client)
	if err != nil {
		return nil, err
	}
	disk, err := frontend(c.HostSlot)
	if err != nil {
		return nil, err
	}
	store, err := project.Open(c.Projects)
	if err != nil {
		return nil, err
	}
	addrs, err := client.Addrs(ctx)
	if err != nil {
		return nil, err
	}
	g := &guard{client: client, addrs: addrs}

	files := tnfs.NewFS()
	files.Put(server.Frontend, disk)
	drive := server.NewDrive1(client, files, c.HostSlot)
	drive.BootsEditor = c.Before.OnSD
	disks := &tnfs.Server{FS: files, Allow: g.allow, OnRead: drive.OnRead}
	if err := disks.Listen(fmt.Sprintf(":%d", port)); err != nil {
		return nil, portError(port, err)
	}
	opened := false
	defer func() {
		if !opened {
			disks.Close()
		}
	}()
	ln, err := net.Listen("tcp4", fmt.Sprintf(":%d", link.Port))
	if err != nil {
		return nil, err
	}
	defer func() {
		if !opened {
			ln.Close()
		}
	}()
	// The computer's address may have changed since setup.
	hosts, err := client.Hosts(ctx)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(hosts, func(h fujinet.Host) bool { return h.Slot == c.HostSlot && h.Name == own }) {
		if err := client.SetHost(ctx, c.HostSlot, own); err != nil {
			return nil, err
		}
	}
	if err := c.Save(); err != nil {
		return nil, err
	}
	if c.Before.OnSD {
		// The card may hold the frontend of an earlier version.
		if changed, err := client.Update(ctx, sdName, disk); err != nil {
			log.Printf("cannot update the Atari program on the SD card: %v", err)
		} else if changed {
			log.Print("updated the Atari program on the SD card; restart the Atari to use it")
		}
	}
	program, err := os.Executable()
	if err != nil {
		return nil, err
	}
	s, how := c.newServer(ctx, coder, store, program)
	s.Disk, s.Allow = drive, g.allow
	log.Printf("ready: %s builds in %s with %s tools; this computer is %s for the FujiNet at %s",
		c.Agent, c.Projects, how, own, client.Base)
	opened = true
	return &Service{Server: s, Own: own, FujiNet: client.Base, disks: disks, ln: ln}, nil
}

// Run answers the Atari until ctx ends.
func (s *Service) Run(ctx context.Context) error {
	defer s.disks.Close()
	return s.Server.Serve(ctx, s.ln)
}

// newServer puts the agent, the builder and the emulator together. program is
// this program, which the agent may have to call.
func (c *Config) newServer(ctx context.Context, coder agent.Agent, store *project.Store, program string) (s *server.Server, how string) {
	// Claude Code cannot confine shell commands on Windows itself.
	noShell := coder.Name() == "claude" && (runtime.GOOS == "windows" || os.Getenv("FUJIMAGINE_NO_SHELL") != "")
	emulator := preview.Find(c.Emulator)
	how = builder.Choose(c.Builder)
	if noShell {
		how = builder.Defoogi
	}
	space := &workspace.Workspace{Files: fujimagine.Files, References: c.References, CanPreview: emulator != "",
		Builder: how, NoShell: noShell}
	if runtime.GOOS == "windows" {
		space.Program = program
	}
	s = &server.Server{
		Store: store, Agent: coder, Model: c.Model,
		Readable: append([]string{}, c.References...), NoShell: noShell,
		Commands: func(dir string) []string { return []string{program, "mcp", dir} },
		Prepare: func(p *project.Project) error {
			last := p.Latest()
			return space.Prepare(p.AppDir(), last == nil || !last.Final)
		},
	}
	if how == builder.Defoogi {
		s.Build = func(ctx context.Context, dir, target string) (string, error) {
			return builder.Run(ctx, c.Engine, c.BuildImage(), dir, target)
		}
		if err := builder.Find(ctx, c.Engine, c.BuildImage()).Err(); err != nil {
			log.Printf("apps cannot be built yet: %v", err)
		}
	} else {
		s.Readable = append(toolFolders(), s.Readable...)
	}
	if emulator != "" {
		s.Preview = func(ctx context.Context, program []byte, kind string, steps []string) ([]byte, string, error) {
			return preview.Run(ctx, emulator, program, kind, steps)
		}
	}
	return s, how
}
