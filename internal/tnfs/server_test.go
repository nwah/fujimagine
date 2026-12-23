package tnfs

import (
	"bytes"
	"encoding/binary"
	"math/rand"
	"net"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type client struct {
	t    *testing.T
	c    net.Conn
	sid  uint16
	seq  byte
	last []byte
}

func start(t *testing.T, fs *FS) *Server {
	t.Helper()
	return listen(t, &Server{FS: fs})
}

func listen(t *testing.T, s *Server) *Server {
	t.Helper()
	if err := s.Listen("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func dial(t *testing.T, s *Server, network string) *client {
	t.Helper()
	c, err := net.Dial(network, s.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return &client{t: t, c: c}
}

func (c *client) raw(req []byte) []byte {
	c.t.Helper()
	c.c.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := c.c.Write(req); err != nil {
		c.t.Fatal(err)
	}
	buf := make([]byte, 2048)
	n, err := c.c.Read(buf)
	if err != nil {
		c.t.Fatal(err)
	}
	return buf[:n]
}

func (c *client) cmd(cmd byte, body ...byte) (byte, []byte) {
	c.t.Helper()
	req := binary.LittleEndian.AppendUint16(nil, c.sid)
	req = append(append(req, c.seq, cmd), body...)
	c.last = req
	r := c.raw(req)
	if len(r) < 5 || r[2] != c.seq || r[3] != cmd {
		c.t.Fatalf("bad reply header % x to % x", r, req)
	}
	if len(r) > maxPacket {
		c.t.Fatalf("reply of %d bytes does not fit FujiNet's buffer", len(r))
	}
	c.seq++
	if cmd == cmdMount {
		c.sid = binary.LittleEndian.Uint16(r)
	}
	return r[4], r[5:]
}

func (c *client) mount() {
	c.t.Helper()
	st, b := c.cmd(cmdMount, 0, 1, '/', 0, 0, 0)
	if st != stOK || c.sid == 0 || len(b) != 4 {
		c.t.Fatalf("mount: status %x sid %x body % x", st, c.sid, b)
	}
}

func (c *client) open(p string) byte {
	c.t.Helper()
	st, b := c.cmd(cmdOpen, append([]byte{1, 0, 0, 0}, p+"\x00"...)...)
	if st != stOK {
		c.t.Fatalf("open %s: status %x", p, st)
	}
	return b[0]
}

func TestReadWholeFile(t *testing.T) {
	data := make([]byte, 92176)
	rand.New(rand.NewSource(1)).Read(data)
	fs := NewFS()
	fs.Put("/builds/game/1.xex", data)
	for _, network := range []string{"udp", "tcp"} {
		t.Run(network, func(t *testing.T) {
			var end, size atomic.Int64
			s := listen(t, &Server{FS: fs, OnRead: func(_ string, e, n int) {
				end.Store(int64(e))
				size.Store(int64(n))
			}})
			c := dial(t, s, network)
			c.mount()
			fd := c.open("/builds/game/1.xex")
			var got []byte
			for {
				st, b := c.cmd(cmdRead, fd, 0, 2)
				if st == stEOF {
					break
				}
				if st != stOK {
					t.Fatalf("read: status %x", st)
				}
				got = append(got, b[2:2+int(binary.LittleEndian.Uint16(b))]...)
			}
			if !bytes.Equal(got, data) {
				t.Fatal("contents differ")
			}
			if end.Load() != int64(len(data)) || size.Load() != int64(len(data)) {
				t.Fatalf("OnRead ended at %d of %d", end.Load(), size.Load())
			}
		})
	}
}

func TestRetryGetsSameBlock(t *testing.T) {
	fs := NewFS()
	fs.Put("/a", bytes.Repeat([]byte("0123456789abcdef"), 100))
	fs.Put("/b", []byte("x"))
	c := dial(t, start(t, fs), "udp")
	c.mount()
	fd := c.open("/a")
	_, first := c.cmd(cmdRead, fd, 3, 0)
	again := c.raw(c.last)[5:]
	if !bytes.Equal(first, again) {
		t.Fatalf("retry returned % x, want % x", again, first)
	}
	if _, next := c.cmd(cmdRead, fd, 3, 0); string(next[2:]) != "345" {
		t.Fatalf("next block %q", next[2:])
	}
}

func TestSeek(t *testing.T) {
	fs := NewFS()
	fs.Put("/a", []byte("0123456789"))
	c := dial(t, start(t, fs), "udp")
	c.mount()
	fd := c.open("/a")
	for _, tc := range []struct {
		whence byte
		off    int32
		want   uint32
	}{{0, 4, 4}, {1, 3, 7}, {1, -2, 5}, {2, -1, 9}, {0, 20, 20}} {
		st, b := c.cmd(cmdLSeek, append([]byte{fd, tc.whence},
			binary.LittleEndian.AppendUint32(nil, uint32(tc.off))...)...)
		if st != stOK || binary.LittleEndian.Uint32(b) != tc.want {
			t.Fatalf("seek %+v: status %x, % x", tc, st, b)
		}
	}
	if st, _ := c.cmd(cmdRead, fd, 1, 0); st != stEOF {
		t.Fatalf("read past end: %x", st)
	}
	if st, _ := c.cmd(cmdLSeek, fd, 0, 0xFF, 0xFF, 0xFF, 0xFF); st != stInvalid {
		t.Fatalf("negative seek: %x", st)
	}
}

func TestDirectory(t *testing.T) {
	fs := NewFS()
	fs.Put("/fujimagine.atr", make([]byte, 100))
	for i := range 60 {
		fs.Put("/builds/"+strings.Repeat("n", 20)+string(rune('A'+i))+"/1.xex", []byte("x"))
	}
	c := dial(t, start(t, fs), "udp")
	c.mount()
	read := func(pattern, dir string) (names []string) {
		st, b := c.cmd(cmdOpenDirX, append([]byte{0, 0, 0, 0}, pattern+"\x00"+dir+"\x00"...)...)
		if st != stOK {
			t.Fatalf("opendirx %s: %x", dir, st)
		}
		h, total := b[0], int(binary.LittleEndian.Uint16(b[1:]))
		for {
			st, b := c.cmd(cmdReadDirX, h, 32)
			if st == stEOF {
				break
			}
			if st != stOK {
				t.Fatalf("readdirx: %x", st)
			}
			n, eof := int(b[0]), b[1]&dirstatEOF != 0
			for b = b[4:]; n > 0; n-- {
				name, rest, _ := cstring(b[13:])
				names, b = append(names, name), rest
			}
			if eof {
				break
			}
		}
		if len(names) != total {
			t.Fatalf("%s: %d names, header said %d", dir, len(names), total)
		}
		c.cmd(cmdCloseDir, h)
		return names
	}
	if got := read("", "/"); len(got) != 2 || got[0] != "builds" || got[1] != "fujimagine.atr" {
		t.Fatalf("root: %v", got)
	}
	if got := read("", "/builds/"); len(got) != 60 {
		t.Fatalf("builds: %d entries", len(got))
	}
	if got := read("*.ATR", "/"); len(got) != 2 {
		t.Fatalf("pattern should keep directories: %v", got)
	}
}

func TestReadOnlyAndErrors(t *testing.T) {
	fs := NewFS()
	fs.Put("/d/a", []byte("x"))
	c := dial(t, start(t, fs), "udp")
	if st, _ := c.cmd(cmdStat, '/', 0); st != stSession {
		t.Fatalf("no session: %x", st)
	}
	c.mount()
	name := func(p string, pre ...byte) []byte { return append(pre, p+"\x00"...) }
	for _, tc := range []struct {
		what string
		cmd  byte
		body []byte
		want byte
	}{
		{"open for write", cmdOpen, name("/d/a", 3, 0, 0, 0), stReadOnly},
		{"create", cmdOpen, name("/new", 1, 1, 0, 0), stReadOnly},
		{"open missing", cmdOpen, name("/nope", 1, 0, 0, 0), stNotFound},
		{"open dir", cmdOpen, name("/d", 1, 0, 0, 0), stIsDir},
		{"escape", cmdOpen, name("/../../etc/passwd", 1, 0, 0, 0), stNotFound},
		{"unlink", cmdUnlink, name("/d/a"), stReadOnly},
		{"bad handle", cmdRead, []byte{200, 1, 0}, stBadFile},
		{"unknown", 0x77, nil, stNoSys},
		{"stat missing", cmdStat, name("/nope"), stNotFound},
		{"stat dir", cmdStat, name("/d"), stOK},
	} {
		if st, _ := c.cmd(tc.cmd, tc.body...); st != tc.want {
			t.Errorf("%s: status %x, want %x", tc.what, st, tc.want)
		}
	}
}

func TestAllow(t *testing.T) {
	s := start(t, NewFS())
	s.Close()
	s = &Server{FS: NewFS(), Allow: func(netip.Addr) bool { return false }}
	if err := s.Listen("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c, err := net.Dial("tcp", s.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	c.Write([]byte{0, 0, 0, 0, 0, 1, '/', 0})
	if n, err := c.Read(make([]byte, 16)); err == nil {
		t.Fatalf("refused client got %d bytes", n)
	}
}

// Any packet at all must leave the server standing.
func FuzzHandle(f *testing.F) {
	for cmd := range 0x40 {
		f.Add(byte(cmd), []byte{0, 0, 0, 0, 0, 0})
		f.Add(byte(cmd), []byte{0})
		f.Add(byte(cmd), []byte{})
	}
	fs := NewFS()
	fs.Put("/a/b", []byte("hello"))
	s := &Server{FS: fs}
	from := netip.MustParseAddr("10.0.0.1")
	f.Fuzz(func(t *testing.T, cmd byte, body []byte) {
		sid := binary.LittleEndian.Uint16(s.handle(from, []byte{0, 0, 0, 0, 0, 1, '/', 0}))
		req := binary.LittleEndian.AppendUint16(nil, sid)
		out := s.handle(from, append(append(req, 1, cmd), body...))
		if len(out) < 5 || len(out) > maxPacket {
			t.Fatalf("cmd %x: reply of %d bytes", cmd, len(out))
		}
	})
}
