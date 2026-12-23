package server

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"fujimagine/internal/fujinet"
	"fujimagine/internal/project"
	"fujimagine/internal/tnfs"
)

// Frontend is where the TNFS server offers the frontend's disk.
const Frontend = "/fujimagine.atr"

// settle is how long a program must have been read to its end before drive 1
// goes back to the frontend.
const settle = 10 * time.Second

// Drive1 swaps drive 1 of the FujiNet between the frontend and builds.
//
// A build is only needed there while it loads. Putting the frontend back
// afterwards makes the next power cycle return to it, even when the FujiNet
// has its own power and does not restart with the Atari.
type Drive1 struct {
	Client *fujinet.Client
	FS     *tnfs.FS
	Slot   int // host slot that names this computer, from 1
	Settle time.Duration
	// BootsEditor tells whether the FujiNet starts the frontend in place of
	// CONFIG, which the HELP key in the apps can then use to get back.
	BootsEditor bool

	// op admits one mount at a time. While the FujiNet mounts a disk it reads
	// from it, so OnRead must not need op.
	op   sync.Mutex
	away bool // a build may be in the drive; guarded by op

	mu      sync.Mutex
	loading string // path of a build to take out again once it is loaded
	timer   *time.Timer
}

func NewDrive1(c *fujinet.Client, fs *tnfs.FS, slot int) *Drive1 {
	// A build may be left there from before this server started.
	return &Drive1{Client: c, FS: fs, Slot: slot, Settle: settle, away: true}
}

func (d *Drive1) Boot(ctx context.Context, p *project.Project, b *project.Build) error {
	data, err := os.ReadFile(filepath.Join(p.BuildDir(), b.File))
	if err != nil {
		return err
	}
	project.SetHelp(data, b.File, d.BootsEditor)
	name := fmt.Sprintf("/builds/%s/%s", p.ID, b.File)
	d.op.Lock()
	defer d.op.Unlock()
	d.expect("")
	d.FS.Put(name, data)
	d.away = true
	if err := d.Client.Mount(ctx, 1, d.Slot, name, "r"); err != nil {
		return err
	}
	if !b.KeepsDisk {
		d.expect(name)
	}
	return nil
}

func (d *Drive1) Home(ctx context.Context) error {
	d.op.Lock()
	defer d.op.Unlock()
	d.expect("")
	return d.home(ctx)
}

// expect sets the build whose loading OnRead watches for, "" for none.
func (d *Drive1) expect(name string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.loading = name
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
}

func (d *Drive1) home(ctx context.Context) error {
	if !d.away {
		return nil
	}
	if err := d.Client.Mount(ctx, 1, d.Slot, Frontend, "r"); err != nil {
		return err
	}
	d.away = false
	return nil
}

// loaded runs when the build name has been left alone for a while.
func (d *Drive1) loaded(name string) {
	d.op.Lock()
	defer d.op.Unlock()
	d.mu.Lock()
	current := d.loading == name
	d.mu.Unlock()
	if !current {
		return // another build or the frontend went in meanwhile
	}
	d.expect("")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := d.home(ctx); err != nil {
		log.Printf("could not put the frontend back in drive 1: %v", err)
		return
	}
	log.Print("program loaded; the frontend is back in drive 1")
}

// OnRead follows the TNFS reads. The FujiNet reads a program in order, so a
// read that reaches the end is the last; any later read restarts the wait.
func (d *Drive1) OnRead(path string, end, size int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.loading == "" || path != d.loading {
		return
	}
	if d.timer != nil {
		d.timer.Reset(d.Settle)
		return
	}
	if end < size {
		return
	}
	d.timer = time.AfterFunc(d.Settle, func() { d.loaded(path) })
}
