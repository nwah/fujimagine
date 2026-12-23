package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os/exec"

	"fujimagine"
	"fujimagine/internal/agent"
	"fujimagine/internal/fujinet"
	"fujimagine/internal/server"
)

const sdName = "fujimagine.atr"

var slotMark = []byte("FUJIMAGINE-SLOT:")

// frontend returns the frontend's disk with the host slot it must read set.
func frontend(slot int) ([]byte, error) {
	at := bytes.Index(fujimagine.Frontend, slotMark)
	if at < 0 || bytes.Count(fujimagine.Frontend, slotMark) != 1 {
		return nil, errors.New("this build's frontend disk has no place for the host slot")
	}
	disk := bytes.Clone(fujimagine.Frontend)
	disk[at+len(slotMark)] = byte(slot - 1)
	return disk, nil
}

// Connect finds the FujiNet and opens a session if it wants a password.
func (c *Config) Connect(ctx context.Context) (*fujinet.Client, error) {
	addrs := []string{"fujinet.local", "fujinet", "localhost:8000"}
	if c.FujiNet != "" {
		addrs = []string{c.FujiNet}
	}
	client, _, err := fujinet.Find(ctx, addrs)
	if errors.Is(err, fujinet.ErrPassword) && c.Password != "" {
		if err := client.Login(ctx, c.Password); err != nil {
			return nil, err
		}
		_, err = client.Status(ctx)
	}
	if errors.Is(err, fujinet.ErrPassword) {
		return client, err
	}
	return client, err
}

// ownAddress is what the FujiNet must call this computer.
func ownAddress(ctx context.Context, c *Config, client *fujinet.Client) (string, error) {
	if c.Address != "" {
		return c.Address, nil
	}
	addrs, err := client.Addrs(ctx)
	if err != nil {
		return "", err
	}
	if len(addrs) == 0 {
		return "", errors.New("the FujiNet has no IPv4 address")
	}
	addr, err := fujinet.LocalAddr(addrs[0])
	return addr.String(), err
}

// ErrSlotsFull means that setup needs to be told which host slot to replace.
var ErrSlotsFull = errors.New("all of the FujiNet's host slots are in use")

// pickSlot chooses a host slot without giving up one that is in use.
func pickSlot(hosts []fujinet.Host, own string, ours, asked int) (int, error) {
	free := 0
	for _, h := range hosts {
		switch {
		case h.Slot == asked || asked == 0 && (h.Name == own || h.Slot == ours):
			return h.Slot, nil
		case h.Name == "" && free == 0:
			free = h.Slot
		}
	}
	if asked != 0 {
		return 0, fmt.Errorf("the FujiNet has no host slot %d", asked)
	}
	if free == 0 {
		return 0, ErrSlotsFull
	}
	return free, nil
}

// PickAgent chooses an installed agent unless the user has chosen one.
func (c *Config) PickAgent() error {
	if c.Agent == "" {
		for _, name := range agent.Names {
			if _, err := exec.LookPath(name); err == nil {
				c.Agent = name
				return nil
			}
		}
		return errors.New("neither claude nor codex is installed")
	}
	_, err := agent.ByName(c.Agent)
	return err
}

// Setup points the FujiNet at this computer and makes the frontend what it
// boots. asked is the host slot to use even if it is taken, or 0. Without an SD
// card (noSD) the frontend comes from this computer.
func (c *Config) Setup(ctx context.Context, asked int, noSD bool) error {
	if err := c.PickAgent(); err != nil {
		return err
	}
	client, err := c.Connect(ctx)
	if err != nil {
		return err
	}
	c.FujiNet = client.Base
	own, err := ownAddress(ctx, c, client)
	if err != nil {
		return err
	}
	hosts, err := client.Hosts(ctx)
	if err != nil {
		return err
	}
	ours := 0
	if c.Before != nil {
		ours = c.HostSlot
	}
	slot, err := pickSlot(hosts, own, ours, asked)
	if err != nil {
		return err
	}
	if c.Before != nil && slot != c.HostSlot {
		return fmt.Errorf("already set up on host slot %d; run restore first to move", c.HostSlot)
	}
	disk, err := frontend(slot)
	if err != nil {
		return err
	}
	boot, err := client.GetBootConfig(ctx)
	if err != nil {
		return err
	}
	if c.Before == nil {
		b := &Before{Boot: boot}
		for _, h := range hosts {
			if h.Slot == slot && h.Name != own {
				b.Host = h.Name
			}
		}
		if b.Drive, err = client.GetDrive(ctx, 1); err != nil {
			return err
		}
		c.Before = b
	}
	c.HostSlot = slot

	// From here on the FujiNet changes, so what to undo is saved first.
	if err := c.Save(); err != nil {
		return err
	}
	if !noSD {
		if err := client.Upload(ctx, sdName, disk); err != nil {
			return err
		}
	}
	if err := client.SetHost(ctx, slot, own); err != nil {
		return err
	}
	if noSD {
		err = client.Mount(ctx, 1, slot, server.Frontend, "r")
		if err == nil {
			err = client.SetBootConfig(ctx, fujinet.BootConfig{AltConfig: boot.AltConfig})
		}
	} else {
		err = client.SetBootConfig(ctx, fujinet.BootConfig{AltConfig: "/" + sdName, ConfigEnabled: true})
	}
	if err != nil {
		return err
	}
	c.Before.OnSD = !noSD
	return c.Save()
}

// Restore undoes Setup. The notes say what could not be put back.
func (c *Config) Restore(ctx context.Context) (notes []string, err error) {
	if c.Before == nil {
		return nil, errors.New("setup has not been run, so there is nothing to undo")
	}
	client, err := c.Connect(ctx)
	if err != nil {
		return nil, err
	}
	b := c.Before
	if b.Drive.Path != "" {
		err = client.Mount(ctx, 1, b.Drive.HostSlot+1, b.Drive.Path, b.Drive.Mode)
		if err != nil {
			notes = append(notes, fmt.Sprintf("Drive 1 held %s, which cannot be mounted now (%v); it is empty.", b.Drive.Path, err))
		}
	}
	if b.Drive.Path == "" || err != nil {
		if err := client.Eject(ctx, 1); err != nil {
			return nil, err
		}
	}
	if err := client.SetHost(ctx, c.HostSlot, b.Host); err != nil {
		return nil, err
	}
	if err := client.SetBootConfig(ctx, b.Boot); err != nil {
		return nil, err
	}
	c.Before, c.HostSlot = nil, 0
	if err := c.Save(); err != nil {
		return nil, err
	}
	if b.OnSD {
		notes = append(notes, sdName+" is still on the SD card; you can delete it.")
	}
	return notes, nil
}

// isLoopback tells whether the FujiNet is FujiNet-PC on this computer.
func isLoopback(addrs []netip.Addr) bool {
	for _, a := range addrs {
		if a.IsLoopback() {
			return true
		}
	}
	return false
}
