// Package fujimagine holds the files that go into the server binary.
package fujimagine

import "embed"

// Frontend is the Atari frontend's disk; `make client` builds it.
//
//go:embed client/r2r/atari/fujimagine.atr
var Frontend []byte

// Files are what a new project is made from: the starter app, the skills, and
// the build system with its libraries, so that builds need no network.
//
//go:embed all:template all:skills all:client/mekkogx
//go:embed all:client/_cache/fujinet-lib/5.1.1-atari
//go:embed client/_cache/atari/picoboot.bin
var Files embed.FS
