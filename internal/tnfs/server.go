// Package tnfs is a read-only TNFS server for in-memory files, over UDP and
// TCP. FujiNet host slots cannot carry a port, so it normally has to listen on
// the standard port, 16384.
package tnfs

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"path"
	"strings"
	"sync"
	"time"
)

// Port is the standard TNFS port, the only one FujiNet connects to.
const Port = 16384

const (
	cmdMount     = 0x00
	cmdUnmount   = 0x01
	cmdOpenDir   = 0x10
	cmdReadDir   = 0x11
	cmdCloseDir  = 0x12
	cmdMkDir     = 0x13
	cmdRmDir     = 0x14
	cmdTellDir   = 0x15
	cmdSeekDir   = 0x16
	cmdOpenDirX  = 0x17
	cmdReadDirX  = 0x18
	cmdRead      = 0x21
	cmdWrite     = 0x22
	cmdClose     = 0x23
	cmdStat      = 0x24
	cmdLSeek     = 0x25
	cmdUnlink    = 0x26
	cmdChmod     = 0x27
	cmdRename    = 0x28
	cmdOpen      = 0x29
	cmdSize      = 0x30
	cmdFree      = 0x31
	cmdSizeBytes = 0x32
	cmdFreeBytes = 0x33
)

const (
	stOK       = 0x00
	stNotFound = 0x02
	stBadFile  = 0x06
	stIsDir    = 0x0D
	stInvalid  = 0x0E
	stTooMany  = 0x10
	stReadOnly = 0x14
	stNoSys    = 0x16
	stEOF      = 0x21
	stSession  = 0xFF
)

const (
	headerSize  = 4
	maxPacket   = 532
	maxReply    = maxPacket - headerSize - 1 // after the status byte
	maxRead     = 512
	maxHandles  = 16
	maxSessions = 16
	idleTimeout = 6 * time.Hour
	openWrite   = 0x0002
	openCreate  = 0x0100
	openTrunc   = 0x0200
	diropDirPat = 0x08
	direntDir   = 0x01
	dirstatEOF  = 0x01
	modeFile    = 0o100444
	modeDir     = 0o040555
)

// Server serves FS to the addresses Allow accepts.
type Server struct {
	FS *FS
	// Allow reports whether a client may use the server; nil allows all.
	Allow func(netip.Addr) bool
	// OnRead, if set, is called after each successful READ with the file's
	// path, the offset just past the data returned, and the file's size.
	OnRead func(path string, end, size int)

	mu       sync.Mutex
	sessions map[uint16]*session
	udp      *net.UDPConn
	tcp      net.Listener
	conns    map[net.Conn]struct{}
	closed   bool
	wg       sync.WaitGroup
}

type session struct {
	addr  netip.Addr
	last  time.Time
	files [maxHandles]*handle
	dirs  [maxHandles]*dirHandle
	// The last request and its reply, so a retry gets the same answer rather
	// than, say, the next block of the file.
	lastReq, lastReply []byte
}

type handle struct {
	f   *file
	pos int
}

type dirHandle struct {
	entries []entry
	pos     int
}

// Listen binds addr ("host:port") on UDP and TCP and starts serving.
func (s *Server) Listen(addr string) error {
	ln, err := net.Listen("tcp4", addr)
	if err != nil {
		return fmt.Errorf("tnfs: %w", err)
	}
	ua, err := net.ResolveUDPAddr("udp4", ln.Addr().String())
	if err != nil {
		ln.Close()
		return fmt.Errorf("tnfs: %w", err)
	}
	uc, err := net.ListenUDP("udp4", ua)
	if err != nil {
		ln.Close()
		return fmt.Errorf("tnfs: %w", err)
	}
	s.tcp, s.udp = ln, uc
	s.conns = map[net.Conn]struct{}{}
	s.wg.Add(2)
	go s.serveUDP()
	go s.serveTCP()
	return nil
}

// Addr is the bound address.
func (s *Server) Addr() net.Addr { return s.tcp.Addr() }

// Close stops the server and drops its connections.
func (s *Server) Close() {
	s.mu.Lock()
	s.closed = true
	for c := range s.conns {
		c.Close()
	}
	s.mu.Unlock()
	s.tcp.Close()
	s.udp.Close()
	s.wg.Wait()
}

func (s *Server) allowed(a netip.Addr) bool {
	return s.Allow == nil || s.Allow(a.Unmap())
}

func (s *Server) serveUDP() {
	defer s.wg.Done()
	buf := make([]byte, maxPacket)
	for {
		n, from, err := s.udp.ReadFromUDPAddrPort(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		if !s.allowed(from.Addr()) {
			continue
		}
		if reply := s.handle(from.Addr().Unmap(), buf[:n]); reply != nil {
			s.udp.WriteToUDPAddrPort(reply, from)
		}
	}
}

func (s *Server) serveTCP() {
	defer s.wg.Done()
	for {
		c, err := s.tcp.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(50 * time.Millisecond)
			continue
		}
		from := c.RemoteAddr().(*net.TCPAddr).AddrPort().Addr().Unmap()
		s.mu.Lock()
		if s.closed || !s.allowed(from) {
			s.mu.Unlock()
			c.Close()
			continue
		}
		s.conns[c] = struct{}{}
		s.mu.Unlock()
		s.wg.Add(1)
		go s.serveConn(c, from)
	}
}

// serveConn relies on the protocol's lockstep: TCP carries no message lengths,
// and a client never sends a request before the last one was answered.
func (s *Server) serveConn(c net.Conn, from netip.Addr) {
	defer s.wg.Done()
	defer func() {
		c.Close()
		s.mu.Lock()
		delete(s.conns, c)
		s.mu.Unlock()
	}()
	buf := make([]byte, maxPacket)
	for {
		n, err := c.Read(buf)
		if err != nil {
			return
		}
		if reply := s.handle(from, buf[:n]); reply != nil {
			c.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if _, err := c.Write(reply); err != nil {
				return
			}
		}
	}
}

func reply(sid uint16, req []byte, status byte, body ...byte) []byte {
	out := make([]byte, 0, headerSize+1+len(body))
	out = binary.LittleEndian.AppendUint16(out, sid)
	out = append(out, req[2], req[3], status)
	return append(out, body...)
}

// handle answers one request; nil means no answer.
func (s *Server) handle(from netip.Addr, req []byte) []byte {
	if len(req) < headerSize {
		return nil
	}
	var ev *readEvent
	s.mu.Lock()
	out := s.dispatch(from, req, &ev)
	s.mu.Unlock()
	if ev != nil && s.OnRead != nil {
		s.OnRead(ev.path, ev.end, ev.size)
	}
	return out
}

type readEvent struct {
	path      string
	end, size int
}

func (s *Server) dispatch(from netip.Addr, req []byte, ev **readEvent) []byte {
	sid := binary.LittleEndian.Uint16(req)
	cmd, body := req[3], req[headerSize:]
	if cmd == cmdMount {
		return s.mount(from, req, body)
	}
	se := s.sessions[sid]
	if se == nil || se.addr != from {
		return reply(sid, req, stSession)
	}
	se.last = time.Now()
	if se.lastReply != nil && string(se.lastReq) == string(req) {
		return se.lastReply
	}
	if cmd == cmdUnmount {
		delete(s.sessions, sid)
		return reply(sid, req, stOK)
	}
	status, data := s.command(se, cmd, body, ev)
	out := reply(sid, req, status, data...)
	se.lastReq = append(se.lastReq[:0], req...)
	se.lastReply = out
	return out
}

func (s *Server) mount(from netip.Addr, req, body []byte) []byte {
	version := []byte{0x02, 0x01} // 1.2
	if len(body) < 3 {
		return reply(0, req, stInvalid, version...)
	}
	root, _, ok := strings.Cut(string(body[2:]), "\x00")
	if !ok || !s.FS.isDir(root) || clean(root) != "/" {
		return reply(0, req, stNotFound, version...)
	}
	if s.sessions == nil {
		s.sessions = map[uint16]*session{}
	}
	var oldest uint16
	for id, se := range s.sessions {
		if time.Since(se.last) > idleTimeout {
			delete(s.sessions, id)
		} else if oldest == 0 || se.last.Before(s.sessions[oldest].last) {
			oldest = id
		}
	}
	if len(s.sessions) >= maxSessions {
		delete(s.sessions, oldest)
	}
	var sid uint16
	for sid == 0 || s.sessions[sid] != nil {
		var b [2]byte
		rand.Read(b[:])
		sid = binary.LittleEndian.Uint16(b[:])
	}
	s.sessions[sid] = &session{addr: from, last: time.Now()}
	slog.Debug("tnfs mount", "from", from, "session", sid)
	return reply(sid, req, stOK, 0x02, 0x01, 0xE8, 0x03) // retry after 1000 ms
}

// cstring takes a NUL-terminated string off the front of b.
func cstring(b []byte) (string, []byte, bool) {
	for i, c := range b {
		if c == 0 {
			return string(b[:i]), b[i+1:], true
		}
	}
	return "", nil, false
}

func (se *session) fileHandle(b []byte) *handle {
	if len(b) < 1 || int(b[0]) >= maxHandles {
		return nil
	}
	return se.files[b[0]]
}

func (se *session) dirHandle(b []byte) *dirHandle {
	if len(b) < 1 || int(b[0]) >= maxHandles {
		return nil
	}
	return se.dirs[b[0]]
}

func (s *Server) command(se *session, cmd byte, b []byte, ev **readEvent) (byte, []byte) {
	le := binary.LittleEndian
	switch cmd {
	case cmdOpen:
		if len(b) < 5 {
			return stInvalid, nil
		}
		name, _, ok := cstring(b[4:])
		if !ok {
			return stInvalid, nil
		}
		if le.Uint16(b)&(openWrite|openCreate|openTrunc) != 0 {
			return stReadOnly, nil
		}
		f := s.FS.file(name)
		if f == nil {
			if s.FS.isDir(name) {
				return stIsDir, nil
			}
			return stNotFound, nil
		}
		for i := range se.files {
			if se.files[i] == nil {
				se.files[i] = &handle{f: f}
				slog.Debug("tnfs open", "path", f.path)
				return stOK, []byte{byte(i)}
			}
		}
		return stTooMany, nil

	case cmdRead:
		h := se.fileHandle(b)
		if h == nil {
			return stBadFile, nil
		}
		if len(b) < 3 {
			return stInvalid, nil
		}
		size := len(h.f.data)
		if h.pos >= size {
			return stEOF, nil
		}
		n := min(int(le.Uint16(b[1:])), maxRead, size-h.pos)
		out := le.AppendUint16(make([]byte, 0, n+2), uint16(n))
		out = append(out, h.f.data[h.pos:h.pos+n]...)
		h.pos += n
		*ev = &readEvent{h.f.path, h.pos, size}
		return stOK, out

	case cmdLSeek:
		h := se.fileHandle(b)
		if h == nil {
			return stBadFile, nil
		}
		if len(b) < 6 {
			return stInvalid, nil
		}
		pos := int64(int32(le.Uint32(b[2:])))
		switch b[1] {
		case 0:
		case 1:
			pos += int64(h.pos)
		case 2:
			pos += int64(len(h.f.data))
		default:
			return stInvalid, nil
		}
		if pos < 0 || pos > 1<<31-1 {
			return stInvalid, nil
		}
		h.pos = int(pos)
		return stOK, le.AppendUint32(nil, uint32(pos))

	case cmdClose:
		if se.fileHandle(b) == nil {
			return stBadFile, nil
		}
		se.files[b[0]] = nil
		return stOK, nil

	case cmdStat:
		name, _, ok := cstring(b)
		if !ok {
			return stInvalid, nil
		}
		mode, size, mod := uint16(modeDir), 0, time.Now()
		if f := s.FS.file(name); f != nil {
			mode, size, mod = modeFile, len(f.data), f.mod
		} else if !s.FS.isDir(name) {
			return stNotFound, nil
		}
		out := le.AppendUint16(nil, mode)
		out = append(out, 0, 0, 0, 0) // uid, gid
		out = le.AppendUint32(out, uint32(size))
		for range 3 { // atime, mtime, ctime
			out = le.AppendUint32(out, uint32(mod.Unix()))
		}
		return stOK, out

	case cmdOpenDir, cmdOpenDirX:
		return s.openDir(se, cmd, b)

	case cmdReadDir:
		d := se.dirHandle(b)
		if d == nil {
			return stBadFile, nil
		}
		if d.pos >= len(d.entries) {
			return stEOF, nil
		}
		name := d.entries[d.pos].name
		d.pos++
		return stOK, append([]byte(name), 0)

	case cmdReadDirX:
		return readDirX(se.dirHandle(b), b)

	case cmdTellDir:
		d := se.dirHandle(b)
		if d == nil {
			return stBadFile, nil
		}
		return stOK, le.AppendUint32(nil, uint32(d.pos))

	case cmdSeekDir:
		d := se.dirHandle(b)
		if d == nil {
			return stBadFile, nil
		}
		if len(b) < 5 {
			return stInvalid, nil
		}
		d.pos = int(min(le.Uint32(b[1:]), uint32(len(d.entries))))
		return stOK, nil

	case cmdCloseDir:
		if se.dirHandle(b) == nil {
			return stBadFile, nil
		}
		se.dirs[b[0]] = nil
		return stOK, nil

	case cmdSize:
		return stOK, le.AppendUint32(nil, 1024) // kilobytes
	case cmdSizeBytes:
		return stOK, le.AppendUint64(nil, 1<<20)
	case cmdFree:
		return stOK, le.AppendUint32(nil, 0)
	case cmdFreeBytes:
		return stOK, le.AppendUint64(nil, 0)

	case cmdWrite, cmdMkDir, cmdRmDir, cmdUnlink, cmdChmod, cmdRename:
		return stReadOnly, nil
	}
	return stNoSys, nil
}

func (s *Server) openDir(se *session, cmd byte, b []byte) (byte, []byte) {
	var opts byte
	var limit int
	var pattern string
	ok := true
	if cmd == cmdOpenDirX {
		if len(b) < 6 {
			return stInvalid, nil
		}
		opts, limit = b[0], int(binary.LittleEndian.Uint16(b[2:]))
		pattern, b, ok = cstring(b[4:])
	}
	var dir string
	if ok {
		dir, _, ok = cstring(b)
	}
	if !ok {
		return stInvalid, nil
	}
	if !s.FS.isDir(dir) {
		return stNotFound, nil
	}
	d := &dirHandle{}
	for _, e := range s.FS.list(dir) {
		if pattern != "" && (!e.dir || opts&diropDirPat != 0) {
			match, err := path.Match(strings.ToLower(pattern), strings.ToLower(e.name))
			if err != nil || !match {
				continue
			}
		}
		d.entries = append(d.entries, e)
		if limit > 0 && len(d.entries) == limit {
			break
		}
	}
	for i := range se.dirs {
		if se.dirs[i] == nil {
			se.dirs[i] = d
			out := []byte{byte(i)}
			if cmd == cmdOpenDirX {
				out = binary.LittleEndian.AppendUint16(out, uint16(len(d.entries)))
			}
			return stOK, out
		}
	}
	return stTooMany, nil
}

func readDirX(d *dirHandle, b []byte) (byte, []byte) {
	if d == nil {
		return stBadFile, nil
	}
	if len(b) < 2 {
		return stInvalid, nil
	}
	if d.pos >= len(d.entries) {
		return stEOF, nil
	}
	le := binary.LittleEndian
	out := le.AppendUint16([]byte{0, 0}, uint16(d.pos))
	for d.pos < len(d.entries) && (b[1] == 0 || out[0] < b[1]) && out[0] < 255 {
		e := d.entries[d.pos]
		if len(out)+14+len(e.name) > maxReply {
			break
		}
		var flags byte
		if e.dir {
			flags = direntDir
		}
		out = append(out, flags)
		out = le.AppendUint32(out, uint32(e.size))
		out = le.AppendUint32(out, uint32(e.mod.Unix()))
		out = le.AppendUint32(out, uint32(e.mod.Unix()))
		out = append(append(out, e.name...), 0)
		out[0]++
		d.pos++
	}
	if d.pos >= len(d.entries) {
		out[1] = dirstatEOF
	}
	return stOK, out
}
