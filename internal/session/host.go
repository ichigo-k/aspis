package session

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Terminal is the shell side of a session. The real one is a PTY (see
// StartPTY); tests use a fake.
type Terminal interface {
	io.ReadWriteCloser
	Resize(cols, rows uint16) error
	// Wait blocks until the shell exits and returns its exit code.
	Wait() (int, error)
}

const (
	scrollbackBytes = 64 * 1024
	clientQueue     = 256 // frames a client may fall behind before it is dropped
)

// Host serves one session.
type Host struct {
	Name, Owner string
	Created     time.Time

	term Terminal

	mu      sync.Mutex // guards clients, scroll, closed
	clients map[*client]struct{}
	scroll  ring
	closed  bool
	banned  map[string]bool // guests the owner kicked; they cannot rejoin this session
	noGuest bool            // set by unshare: no guest may attach until the next share

	wmu sync.Mutex // serializes writes into the terminal
}

// NewHost wraps term in a host. Call Run to serve it.
func NewHost(name, owner string, term Terminal) *Host {
	return &Host{
		Name: name, Owner: owner, Created: time.Now(), term: term,
		clients: map[*client]struct{}{},
		banned:  map[string]bool{},
		scroll:  ring{max: scrollbackBytes},
	}
}

type client struct {
	conn     net.Conn
	guest    bool
	name     string
	readOnly bool

	out  chan frame
	quit chan struct{} // closed by finish; the write loop then drains out and stops
	once sync.Once

	// guest line tracking, touched only by that client's read loop
	line   []byte
	edited bool
	esc    int // 0 none, 1 after ESC, 2 inside a CSI/SS3 sequence
}

func newClient(conn net.Conn, guest bool, name string, readOnly bool) *client {
	return &client{conn: conn, guest: guest, name: name, readOnly: readOnly,
		out: make(chan frame, clientQueue), quit: make(chan struct{})}
}

// slowGrace is how long a full client queue holds up the terminal before that
// client is dropped. A slow link slows the shell down (normal terminal flow
// control); a dead one cannot hold the session hostage.
var slowGrace = 10 * time.Second

// writeTimeout bounds one write to a client socket.
const writeTimeout = 30 * time.Second

func (c *client) send(f frame, wait time.Duration) bool {
	select {
	case <-c.quit:
		return false
	default:
	}
	select {
	case c.out <- f:
		return true
	default:
	}
	if wait <= 0 {
		return false
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case c.out <- f:
		return true
	case <-c.quit:
		return false
	case <-t.C:
		return false
	}
}

// finish stops the client after its queued frames (and last, if any) are written.
func (c *client) finish(last *frame) {
	c.once.Do(func() {
		if last != nil {
			select {
			case c.out <- *last:
			default:
			}
		}
		close(c.quit)
	})
}

// abort drops the client at once.
func (c *client) abort() {
	c.finish(nil)
	c.conn.Close()
}

func (c *client) writeLoop() {
	defer c.conn.Close()
	write := func(f frame) bool {
		_ = c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
		if err := writeFrame(c.conn, f); err != nil {
			c.finish(nil)
			return false
		}
		return true
	}
	for {
		select {
		case f := <-c.out:
			if !write(f) {
				return
			}
		case <-c.quit:
			for {
				select {
				case f := <-c.out:
					if !write(f) {
						return
					}
				default:
					return
				}
			}
		}
	}
}

// broadcast queues f for every client and records terminal output for replay.
// Recording and the client list are read under one lock, so a client that joins
// at the same moment gets the frame either in its replay or live, never both.
func (h *Host) broadcast(f frame) {
	h.mu.Lock()
	if f.typ == fData {
		h.scroll.write(f.data)
	}
	cs := make([]*client, 0, len(h.clients))
	for c := range h.clients {
		cs = append(cs, c)
	}
	h.mu.Unlock()
	for _, c := range cs {
		if !c.send(f, slowGrace) {
			c.abort()
		}
	}
}

// Run serves ln until the shell exits or ctx ends. It returns the shell's exit code.
func (h *Host) Run(ctx context.Context, ln net.Listener) (int, error) {
	exit := make(chan int, 1)
	go func() {
		code, _ := h.term.Wait()
		exit <- code
	}()

	pumped := make(chan struct{})
	go func() {
		defer close(pumped)
		buf := make([]byte, 32*1024)
		for {
			n, err := h.term.Read(buf)
			if n > 0 {
				h.broadcast(frame{fData, append([]byte(nil), buf[:n]...)})
			}
			if err != nil {
				return
			}
		}
	}()

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go h.serve(conn)
		}
	}()

	var code int
	select {
	case code = <-exit:
	case <-ctx.Done():
		h.term.Close()
		code = <-exit
	}
	select { // let the last output reach the clients
	case <-pumped:
	case <-time.After(time.Second):
	}

	ln.Close()
	h.mu.Lock()
	h.closed = true
	exitFrame := frame{fExit, make([]byte, 4)}
	binary.BigEndian.PutUint32(exitFrame.data, uint32(int32(code)))
	for c := range h.clients {
		c.finish(&exitFrame)
	}
	h.mu.Unlock()
	h.term.Close()
	return code, nil
}

func (h *Host) info() Info {
	h.mu.Lock()
	defer h.mu.Unlock()
	in := Info{Name: h.Name, Owner: h.Owner, Created: h.Created, Attached: len(h.clients)}
	seen := map[string]bool{}
	for c := range h.clients {
		if c.guest && !seen[c.name] {
			seen[c.name] = true
			in.Guests = append(in.Guests, c.name)
		}
	}
	sort.Strings(in.Guests)
	return in
}

func (h *Host) kick(guest string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.banned[guest] = true // sticky: the same certificate cannot attach again
	k := frame{typ: fKicked}
	for c := range h.clients {
		if c.guest && c.name == guest {
			c.finish(&k)
		}
	}
}

// kickAll disconnects every guest now attached.
func (h *Host) kickAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	k := frame{typ: fKicked}
	for c := range h.clients {
		if c.guest {
			c.finish(&k)
		}
	}
}

func refuse(conn net.Conn, msg string) {
	_ = writeFrame(conn, frame{fError, []byte(msg)})
}

func (h *Host) serve(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	f, err := readFrame(conn)
	if err != nil || f.typ != fHello {
		return
	}
	_ = conn.SetReadDeadline(time.Time{})
	var hello Hello
	if json.Unmarshal(f.data, &hello) != nil {
		refuse(conn, "bad hello")
		return
	}

	switch hello.Mode {
	case ModeInfo:
		_ = writeFrame(conn, jsonFrame(fInfo, h.info()))
		return
	case ModeKick:
		h.kick(hello.Target)
		_ = writeFrame(conn, jsonFrame(fInfo, h.info()))
		return
	case ModeClose, ModeOpen:
		h.mu.Lock()
		h.noGuest = hello.Mode == ModeClose
		h.mu.Unlock()
		if hello.Mode == ModeClose {
			h.kickAll()
		}
		_ = writeFrame(conn, jsonFrame(fInfo, h.info()))
		return
	case ModeKill:
		_ = writeFrame(conn, jsonFrame(fInfo, h.info()))
		h.term.Close()
		return
	case ModeDetach:
		// Only the owner can reach this socket, so this is the owner asking.
		// Guests stay: they leave with their own connection.
		h.mu.Lock()
		d := frame{typ: fDetach}
		for c := range h.clients {
			if !c.guest {
				c.finish(&d)
			}
		}
		h.mu.Unlock()
		_ = writeFrame(conn, jsonFrame(fInfo, h.info()))
		return
	case "", ModeAttach:
	default:
		refuse(conn, "unknown mode")
		return
	}

	if hello.Guest && !guestRe.MatchString(hello.Name) {
		refuse(conn, "bad guest name")
		return
	}
	c := newClient(conn, hello.Guest, hello.Name, hello.ReadOnly)

	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		refuse(conn, "session ended")
		return
	}
	if c.guest && h.noGuest {
		h.mu.Unlock()
		refuse(conn, "this session is no longer shared")
		return
	}
	if c.guest && h.banned[c.name] {
		h.mu.Unlock()
		refuse(conn, "you were removed from this session")
		return
	}
	// Guests join the live session only: they never see what was typed before.
	if snap := h.scroll.snapshot(); len(snap) > 0 && !c.guest {
		c.out <- frame{fData, snap}
	}
	h.clients[c] = struct{}{}
	h.mu.Unlock()
	go c.writeLoop()
	defer func() {
		h.mu.Lock()
		delete(h.clients, c)
		h.mu.Unlock()
		c.abort()
	}()

	if !c.guest && hello.Cols > 0 && hello.Rows > 0 {
		_ = h.term.Resize(hello.Cols, hello.Rows)
	}
	for {
		f, err := readFrame(conn)
		if err != nil {
			return
		}
		switch f.typ {
		case fData:
			if c.readOnly {
				continue
			}
			if c.guest {
				h.attribute(c, f.data)
			}
			h.wmu.Lock()
			_, err := h.term.Write(f.data)
			h.wmu.Unlock()
			if err != nil {
				return
			}
		case fResize:
			// Only the owner's window decides the terminal size.
			if cols, rows, ok := decodeSize(f.data); ok && !c.guest && cols > 0 && rows > 0 {
				_ = h.term.Resize(cols, rows)
			}
		}
	}
}

// attribute follows what a guest types and, when a line is submitted, shows
// "<guest> ran: <line>" to everyone in the session and tells that guest's
// connection so the daemon can write it to the activity log.
//
// It sees keystrokes, not what the shell ends up running. History recall, tab
// completion and cursor editing change the line without being typed, so such a
// line is reported as edited and shows only the typed characters.
func (h *Host) attribute(c *client, p []byte) {
	for _, b := range p {
		switch c.esc {
		case 1:
			if b == '[' || b == 'O' {
				c.esc = 2
			} else {
				c.esc = 0
			}
			continue
		case 2:
			if b >= 0x40 && b <= 0x7e { // final byte ends the sequence
				c.esc = 0
			}
			continue
		}
		switch {
		case b == 0x1b:
			c.esc, c.edited = 1, true
		case b == '\r' || b == '\n':
			h.announce(c)
		case b == 0x7f || b == 0x08:
			if n := len(c.line); n > 0 {
				c.line = c.line[:n-1]
			}
		case b == 0x03 || b == 0x15: // Ctrl-C, Ctrl-U: line abandoned
			c.line, c.edited = nil, false
		case b == '\t':
			c.edited = true
		case b >= 0x20:
			c.line = append(c.line, b)
		}
	}
}

func (h *Host) announce(c *client) {
	// Drop control characters (including 8-bit ones) so a guest cannot send
	// terminal escape sequences to other people through the attribution line.
	cmd := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, string(c.line)))
	edited := c.edited
	c.line, c.edited = nil, false
	if cmd == "" && !edited {
		return
	}
	msg := fmt.Sprintf("%s ran: %s", c.name, cmd)
	if edited {
		msg = fmt.Sprintf("%s ran (line was edited, shown as typed): %s", c.name, cmd)
	}
	c.send(frame{fCommand, []byte(msg)}, time.Second)
	h.broadcast(frame{fData, []byte("\r\n\x1b[2m[" + msg + "]\x1b[0m\r\n")})
}

var errNoSession = errors.New("no such session")
