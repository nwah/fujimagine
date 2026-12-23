package app

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"fujimagine/internal/fujinet"
	"fujimagine/internal/fujinet/fake"
)

func config(t *testing.T, d *fake.Device) *Config {
	t.Helper()
	t.Setenv("FUJIMAGINE_CONFIG", t.TempDir())
	s := httptest.NewServer(d)
	t.Cleanup(s.Close)
	return &Config{FujiNet: s.URL, Agent: "claude", Projects: t.TempDir()}
}

func TestSetupAndRestore(t *testing.T) {
	ctx, d := context.Background(), fake.New()
	d.Hosts[0], d.Alt = "SD", "/mine.atr"
	d.Drives[0].Path = "/game.atr"
	c := config(t, d)
	if err := c.Setup(ctx, 0, false); err != nil {
		t.Fatal(err)
	}
	if c.HostSlot != 2 || d.Hosts[1] != "127.0.0.1" || d.Alt != "/fujimagine.atr" {
		t.Errorf("slot %d, hosts %q, boots %q", c.HostSlot, d.Hosts, d.Alt)
	}
	saved, err := Load()
	if err != nil || saved.Before == nil {
		t.Fatalf("what to undo is not saved: %v", err)
	}
	if err := saved.Setup(ctx, 0, false); err != nil { // again, as after an update
		t.Fatal(err)
	}
	if _, err := saved.Restore(ctx); err != nil {
		t.Fatal(err)
	}
	if d.Hosts[1] != "" || d.Alt != "/mine.atr" || d.Drives[0].Path != "/game.atr" || saved.Before != nil {
		t.Errorf("not as before: hosts %q, boots %q, drive 1 %q", d.Hosts, d.Alt, d.Drives[0].Path)
	}
}

func TestSetupNeedsAnswers(t *testing.T) {
	ctx, d := context.Background(), fake.New()
	for i := range d.Hosts {
		d.Hosts[i] = "used"
	}
	d.NoSD = true
	c := config(t, d)
	if err := c.Setup(ctx, 0, false); !errors.Is(err, ErrSlotsFull) {
		t.Fatalf("full slots: %v", err)
	}
	if err := c.Setup(ctx, 3, false); !errors.Is(err, fujinet.ErrNoSD) {
		t.Fatalf("no card: %v", err)
	}
	if d.Hosts[2] != "used" || d.Alt != "" {
		t.Error("a failed setup changed the FujiNet")
	}
	if err := c.Setup(ctx, 3, true); err != nil {
		t.Fatal(err)
	}
	if d.Hosts[2] != "127.0.0.1" || d.Enabled != "0" || d.Drives[0].Path != "/fujimagine.atr" {
		t.Errorf("hosts %q, enabled %s, drive 1 %q", d.Hosts, d.Enabled, d.Drives[0].Path)
	}
	if _, err := c.Restore(ctx); err != nil || d.Hosts[2] != "used" || d.Enabled != "1" {
		t.Errorf("restore: %v, hosts %q", err, d.Hosts)
	}
}
