package link

import (
	"bufio"
	"io"
)

const (
	Port = 6580
	// Version 2 added the plan state, empty answers and the launch screen, version
	// 3 the start prompt and the menu. The server still talks to older frontends.
	Version = 3
	// MaxPayload is the most a record can carry.
	MaxPayload = 250
)

// Record types, from docs/protocol.md.
const (
	Hello  = 'H'
	List   = 'L'
	Open   = 'O'
	New    = 'N'
	Say    = 'S'
	Stop   = 'X'
	Run    = 'R'
	GoBack = 'G'
	Ping   = 'K'
	Back   = 'M'

	Projects = 'P'
	Project  = 'p'
	Chat     = 'C'
	Text     = 'l'
	Status   = 's'
	Build    = 'b'
	Reboot   = 'r'
	Error    = 'e'
	Pong     = 'k'
	Info     = 'i'
)

// What a frontend shows when it says hello.
const (
	ShowsChat  = iota
	ShowsStart // it was just switched on
	ShowsMenu
	ShowsPrompt // for a new app
)

type Record struct {
	Type    byte
	Payload []byte
}

// Arg returns byte i of the payload, or 0 if it is shorter.
func (r Record) Arg(i int) int {
	if i < len(r.Payload) {
		return int(r.Payload[i])
	}
	return 0
}

func Read(r *bufio.Reader) (Record, error) {
	var head [2]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return Record{}, err
	}
	rec := Record{Type: head[0], Payload: make([]byte, head[1])}
	_, err := io.ReadFull(r, rec.Payload)
	return rec, err
}

// Append adds a record made of the bytes in args and then text to buf.
func Append(buf []byte, typ byte, text string, args ...byte) []byte {
	if n := MaxPayload - len(args); len(text) > n {
		text = text[:n]
	}
	buf = append(buf, typ, byte(len(args)+len(text)))
	buf = append(buf, args...)
	return append(buf, text...)
}
