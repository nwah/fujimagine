package project

import (
	"bytes"
	"testing"
)

func TestSetHelp(t *testing.T) {
	for _, pad := range []int{0, 5, 100, 109, 110, 124} { // also across two sectors
		file := append(bytes.Repeat([]byte{1}, pad), helpTag+"\x00rest"...)
		disk := make([]byte, 16)
		for len(file) > 0 {
			n := min(125, len(file))
			sector := make([]byte, 128)
			copy(sector, file[:n])
			file = file[n:]
			disk = append(disk, sector...)
		}
		SetHelp(disk, "1.atr", true)
		at := helpByte(disk, "atr")
		if at < 0 || disk[at] != 1 || bytes.Count(disk, []byte{1}) != pad+1 {
			t.Errorf("pad %d: byte at %d", pad, at)
		}
	}
	program := []byte("abc" + helpTag + "\x01")
	SetHelp(program, "1.xex", false)
	if program[len(program)-1] != 0 {
		t.Error("not cleared")
	}
	SetHelp([]byte(helpTag), "1.xex", true) // cut off; must not fail
}
