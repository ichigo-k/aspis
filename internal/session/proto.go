// Package session is the native session keeper: a shell on a PTY that outlives
// the SSH connection, so a user can detach, lose the network, and come back.
//
// One host process per session, running as the session's owner (never as
// root). It owns the PTY and listens on a unix socket that only the owner
// (and the root aspd daemon, for guests) can reach. Clients speak the framed
// protocol below. Guests (Phase 2) attach through the same socket; the host
// keeps their input read-only on request and attributes the commands they type.
package session

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"time"
)

// Frame types.
const (
	fHello   byte = 'H' // client -> host: JSON Hello, always the first frame
	fData    byte = 'D' // both ways: terminal bytes
	fResize  byte = 'R' // client -> host: cols, rows as two big-endian uint16
	fExit    byte = 'X' // host -> client: session ended, int32 exit code
	fKicked  byte = 'K' // host -> client: removed by the owner
	fCommand byte = 'C' // host -> guest client: "<guest> ran: <cmd>" for the audit log
	fInfo    byte = 'I' // host -> client: JSON Info (reply to info, kick, kill)
	fError   byte = 'E' // host -> client: text, the request was refused
	fDetach  byte = 'Q' // host -> owner client: `aspd detach` was run inside the session
)

// EnvSession names the session a shell runs in. The host sets it for its
// shell, so `aspd detach` typed inside knows which session to leave.
const EnvSession = "ASPD_SESSION"

const maxFrame = 1 << 20

type frame struct {
	typ  byte
	data []byte
}

func writeFrame(w io.Writer, f frame) error {
	if len(f.data) > maxFrame {
		return errors.New("session: frame too large")
	}
	buf := make([]byte, 5+len(f.data))
	buf[0] = f.typ
	binary.BigEndian.PutUint32(buf[1:5], uint32(len(f.data)))
	copy(buf[5:], f.data)
	_, err := w.Write(buf) // one Write so frames from different goroutines never interleave
	return err
}

func readFrame(r io.Reader) (frame, error) {
	var hdr [5]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return frame{}, err
	}
	n := binary.BigEndian.Uint32(hdr[1:5])
	if n > maxFrame {
		return frame{}, fmt.Errorf("session: frame of %d bytes is too large", n)
	}
	f := frame{typ: hdr[0], data: make([]byte, n)}
	if _, err := io.ReadFull(r, f.data); err != nil {
		return frame{}, err
	}
	return f, nil
}

// Request modes for Hello.Mode.
const (
	ModeAttach = "attach" // default
	ModeInfo   = "info"
	ModeKick   = "kick"   // remove every attachment of guest Hello.Target
	ModeKill   = "kill"   // end the session
	ModeClose  = "close"  // refuse every guest, connected or not (unshare)
	ModeOpen   = "open"   // accept guests again (a new share)
	ModeDetach = "detach" // drop every owner attachment; the session keeps running
)

// Hello opens every connection.
type Hello struct {
	Mode     string `json:"mode,omitempty"`
	Guest    bool   `json:"guest,omitempty"`
	Name     string `json:"name,omitempty"` // guest display name
	ReadOnly bool   `json:"read_only,omitempty"`
	Cols     uint16 `json:"cols,omitempty"`
	Rows     uint16 `json:"rows,omitempty"`
	Target   string `json:"target,omitempty"` // ModeKick: the guest to remove
}

// Info describes a live session.
type Info struct {
	Name     string    `json:"name"`
	Owner    string    `json:"owner"`
	Created  time.Time `json:"created"`
	Attached int       `json:"attached"`
	Guests   []string  `json:"guests,omitempty"`
}

var (
	nameRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	guestRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{0,63}$`)
)

// ValidName reports whether s can name a session. Names become file names and
// are placed in remote shell commands, so the rule is strict.
func ValidName(s string) error {
	if !nameRe.MatchString(s) {
		return fmt.Errorf("bad session name %q (use letters, digits, . _ -; max 64)", s)
	}
	return nil
}

func encodeSize(cols, rows uint16) []byte {
	b := make([]byte, 4)
	binary.BigEndian.PutUint16(b[0:2], cols)
	binary.BigEndian.PutUint16(b[2:4], rows)
	return b
}

func decodeSize(b []byte) (cols, rows uint16, ok bool) {
	if len(b) != 4 {
		return 0, 0, false
	}
	return binary.BigEndian.Uint16(b[0:2]), binary.BigEndian.Uint16(b[2:4]), true
}

func jsonFrame(typ byte, v any) frame {
	b, _ := json.Marshal(v)
	return frame{typ: typ, data: b}
}

// ring keeps the most recent output so a new owner attach sees what was on screen.
type ring struct {
	buf []byte
	max int
}

func (r *ring) write(p []byte) {
	r.buf = append(r.buf, p...)
	if len(r.buf) > 2*r.max { // trim in batches so each write stays cheap
		r.buf = append([]byte(nil), r.buf[len(r.buf)-r.max:]...)
	}
}

func (r *ring) snapshot() []byte {
	b := r.buf
	if len(b) > r.max {
		b = b[len(b)-r.max:]
	}
	for len(b) > 0 && b[0]&0xC0 == 0x80 { // do not start inside a UTF-8 character
		b = b[1:]
	}
	return append([]byte(nil), b...)
}
