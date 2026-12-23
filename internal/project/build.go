package project

import (
	"archive/zip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const maxBuild = 16 << 20

// picoboot, the loader FujiNet puts in front of an XEX, and its sector buffer.
const loaderStart, loaderEnd = 0x0700, 0x097F

// Publish checks a program the agent built and stores it as the next build with
// a copy of its source. file is relative to the app folder.
//
// The agent controls everything in that folder, so it is only read through
// os.Root, which a symbolic link cannot lead out of.
//
// Without noHelp the program must have the HELP key handler.
func (p *Project) Publish(file string, keepsDisk, noHelp bool) (*Build, error) {
	root, err := os.OpenRoot(p.AppDir())
	if err != nil {
		return nil, err
	}
	defer root.Close()
	data, err := readFile(root, file, maxBuild)
	if err != nil {
		return nil, err
	}
	kind, err := Check(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	help := helpByte(data, kind) >= 0
	if !help && !noHelp {
		return nil, errors.New("the HELP key would not bring the user back: src/help_key.s is not linked in. " +
			"Build with that file unchanged. Only if the user asked for a final version without it, add --no-help")
	}
	n := 1
	if last := p.Latest(); last != nil {
		n = last.N + 1
	}
	b := Build{N: n, File: fmt.Sprintf("%d.%s", n, kind), KeepsDisk: keepsDisk || kind == "atr", Help: help, Final: !help, Time: time.Now()}
	if err := p.snapshot(root, fmt.Sprintf("%d-src.zip", n)); err != nil {
		return nil, fmt.Errorf("saving the source: %w", err)
	}
	if err := os.WriteFile(filepath.Join(p.BuildDir(), b.File), data, 0o644); err != nil {
		return nil, err
	}
	p.Builds = append(p.Builds, b)
	return &p.Builds[len(p.Builds)-1], p.Save()
}

// ReadApp reads a file of the app folder.
func (p *Project) ReadApp(file string) ([]byte, error) {
	root, err := os.OpenRoot(p.AppDir())
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return readFile(root, file, maxBuild)
}

func readFile(root *os.Root, name string, limit int64) ([]byte, error) {
	name = filepath.Clean(name)
	if filepath.IsAbs(name) {
		rel, err := filepath.Rel(root.Name(), name)
		if err != nil {
			return nil, err
		}
		name = rel
	}
	// Opening a FIFO would block for good.
	if info, err := root.Stat(name); err != nil {
		return nil, err
	} else if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a file", name)
	} else if info.Size() > limit {
		return nil, fmt.Errorf("%s is too big", name)
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, limit))
}

// Directories that a build recreates or that are not the app's own.
var skipDirs = map[string]bool{"build": true, "r2r": true, "_cache": true, "mekkogx": true,
	".git": true, ".claude": true, ".agents": true, ".fujimagine": true}

func (p *Project) snapshot(root *os.Root, name string) error {
	out, err := os.Create(filepath.Join(p.BuildDir(), name))
	if err != nil {
		return err
	}
	defer out.Close()
	zw := zip.NewWriter(out)
	total := 0
	err = fs.WalkDir(root.FS(), ".", func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipDirs[path.Base(file)] {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		data, err := readFile(root, filepath.FromSlash(file), maxBuild)
		if err != nil {
			return err
		}
		if total += len(data); total > 4*maxBuild {
			return errors.New("the app folder is too big")
		}
		w, err := zw.Create(file)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	})
	if err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return out.Close()
}

// Check says whether data is a program an Atari can boot from FujiNet: "xex" or
// "atr".
func Check(data []byte) (kind string, err error) {
	switch {
	case len(data) >= 16 && data[0] == 0x96 && data[1] == 0x02:
		return "atr", checkATR(data)
	case len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFF:
		return "xex", checkXEX(data)
	}
	return "", errors.New("not an Atari executable or ATR disk image")
}

func checkATR(d []byte) error {
	size := (int(binary.LittleEndian.Uint16(d[2:])) | int(d[6])<<16) * 16
	sector := binary.LittleEndian.Uint16(d[4:])
	if sector != 128 && sector != 256 {
		return fmt.Errorf("sector size %d is not supported", sector)
	}
	if size != len(d)-16 || size < 3*128 {
		return errors.New("the ATR header does not match the file's size")
	}
	return nil
}

func checkXEX(d []byte) error {
	starts := false
	for pos := 0; pos < len(d); {
		if len(d)-pos >= 2 && d[pos] == 0xFF && d[pos+1] == 0xFF {
			pos += 2
		}
		if len(d)-pos < 4 {
			return errors.New("ends in the middle of a segment header")
		}
		first := int(binary.LittleEndian.Uint16(d[pos:]))
		last := int(binary.LittleEndian.Uint16(d[pos+2:]))
		pos += 4
		where := fmt.Sprintf("segment $%04X-$%04X", first, last)
		switch {
		case last < first:
			return errors.New(where + " ends before it starts")
		case len(d)-pos < last-first+1:
			return errors.New(where + " is cut short")
		case first <= loaderEnd && last >= loaderStart:
			return fmt.Errorf("%s overwrites the loader at $%04X-$%04X", where, loaderStart, loaderEnd)
		case first < 0xD800 && last >= 0xD000:
			return errors.New(where + " loads over the hardware registers")
		}
		if first <= 0x2E3 && last >= 0x2E0 {
			starts = true
		}
		pos += last - first + 1
	}
	if !starts {
		return errors.New("has no run or init address ($02E0-$02E3), so nothing would start")
	}
	return nil
}

// InApp turns a path the agent wrote into one relative to the app folder, for
// messages.
func (p *Project) InApp(file string) string {
	if rel, err := filepath.Rel(p.AppDir(), file); err == nil && !strings.HasPrefix(rel, "..") {
		return rel
	}
	return filepath.Base(file)
}
