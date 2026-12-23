package project

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var goodXEX = []byte{0xFF, 0xFF, 0x00, 0x20, 0x02, 0x20, 0x4C, 0x00, 0x20, 0xE0, 0x02, 0xE1, 0x02, 0x00, 0x20}

func TestCheck(t *testing.T) {
	for name, c := range map[string]struct {
		data []byte
		want string
	}{
		"good":     {goodXEX, ""},
		"empty":    {nil, "not an Atari"},
		"text":     {[]byte("hello"), "not an Atari"},
		"cut":      {goodXEX[:8], "cut short"},
		"no run":   {goodXEX[:9], "no run"},
		"header":   {append(append([]byte{}, goodXEX...), 1, 2), "middle"},
		"reversed": {[]byte{0xFF, 0xFF, 2, 0x20, 1, 0x20, 0}, "before"},
		"loader":   {[]byte{0xFF, 0xFF, 0, 8, 0, 8, 0}, "loader"},
		"hardware": {[]byte{0xFF, 0xFF, 0, 0xD0, 0, 0xD0, 0}, "hardware"},
		"atr":      {append([]byte{0x96, 2, 0x18, 0, 128, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, make([]byte, 384)...), ""},
		"bad atr":  {append([]byte{0x96, 2, 0x18, 0, 128, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, make([]byte, 383)...), "size"},
	} {
		_, err := Check(c.data)
		if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

func FuzzCheck(f *testing.F) {
	f.Add(goodXEX)
	f.Fuzz(func(t *testing.T, d []byte) { Check(d) })
}

func TestPublishAndReopen(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.Create("Make me a two-player Pong game with sound", "fake")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "Two player Pong game" || p.ID != "two-player-pong-game" {
		t.Fatalf("name %q id %q", p.Name, p.ID)
	}
	if q, err := s.Create("a two player pong game", "fake"); err != nil || q.ID == p.ID {
		t.Fatalf("second project: %v %v", q, err)
	}
	app := p.AppDir()
	secret := filepath.Join(dir, "secret.xex")
	for name, data := range map[string][]byte{secret: goodXEX, filepath.Join(app, "game.xex"): goodXEX,
		filepath.Join(app, "main.c"): []byte("int main;")} {
		if err := os.WriteFile(name, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(secret, filepath.Join(app, "link.xex")); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"link.xex", "../../secret.xex", secret, ".", "main.c", "none.xex"} {
		if _, err := p.Publish(bad, false, true); err == nil {
			t.Errorf("published %s", bad)
		}
	}
	if _, err := p.Publish("game.xex", false, false); err == nil || !strings.Contains(err.Error(), "HELP") {
		t.Errorf("published without the HELP key: %v", err)
	}
	for want := 1; want <= 2; want++ {
		b, err := p.Publish(filepath.Join(app, "game.xex"), false, true)
		if err != nil || b.N != want || b.KeepsDisk || b.Help || !b.Final {
			t.Fatalf("build %+v: %v", b, err)
		}
	}
	zr, err := zip.OpenReader(filepath.Join(p.BuildDir(), "2-src.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name == "link.xex" {
			t.Error("a link was followed into the source archive")
		}
	}
	p.State = Working
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.List()[0]; got.ID != p.ID || got.State != Failed || got.Latest().N != 2 {
		t.Fatalf("reopened %+v", got)
	}
}
