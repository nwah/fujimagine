package project

import "bytes"

// helpTag marks the HELP key handler (template/dev/help_key.s) in a program.
// The byte after it says how the handler gets back to the editor.
const helpTag = "FUJIMAGINE-HELP:"

// helpByte finds that byte in a build, or returns -1.
func helpByte(data []byte, kind string) int {
	if kind != "atr" {
		if at := bytes.Index(data, []byte(helpTag)); at >= 0 && at+len(helpTag) < len(data) {
			return at + len(helpTag)
		}
		return -1
	}
	// A file on a disk is cut into sectors that end with three bytes of
	// links; the tag may lie across two of them.
	const header, sector, links = 16, 128, 3
	var text []byte
	for at := header; at+sector <= len(data); at += sector {
		text = append(text, data[at:at+sector-links]...)
	}
	if at := bytes.Index(text, []byte(helpTag)); at >= 0 && at+len(helpTag) < len(text) {
		at += len(helpTag)
		return header + at/(sector-links)*sector + at%(sector-links)
	}
	return -1
}

// SetHelp tells the HELP key handler in a build whether the FujiNet starts the
// editor in place of CONFIG, or only finds it in drive 1.
func SetHelp(data []byte, file string, bootsEditor bool) {
	kind := "xex"
	if len(file) > 4 && file[len(file)-4:] == ".atr" {
		kind = "atr"
	}
	if at := helpByte(data, kind); at >= 0 {
		data[at] = 0
		if bootsEditor {
			data[at] = 1
		}
	}
}
