// Package transfer is Aspis's resumable file transfer.
//
// The client (`asp push/pull/cp`) runs `ssh <server> aspd xfer` and speaks a
// small framed protocol over the exec channel's stdin/stdout. There is no
// crypto here: sshd already authenticates and encrypts the stream, and
// `aspd xfer` runs as the logged-in user, so it can touch exactly what that
// user could touch with a shell.
//
// # Framing
//
// Every message is a frame: 1 type byte, a 4 byte big-endian length, then the
// payload.
//
//	'Q' request   client -> server, JSON Request
//	'R' response  server -> client, JSON Response (Error set on failure)
//	'D' data      raw file bytes (at most ChunkSize)
//	'E' end       JSON End: total size and SHA-256 of the whole file
//
// Frame types 'S' (block signatures) and 'X' (delta instructions) are reserved
// for delta transfer. A peer that supports it will advertise FeatureDelta in
// hello; until both sides do, only whole-byte-range transfer is used. Unknown
// frame types are a protocol error, so a new type is only ever sent after the
// feature was negotiated.
//
// # Resume
//
// Files are written to "<name>.asp-partial" next to the destination and
// atomically renamed into place only after the receiver's SHA-256 of the whole
// file equals the sender's. To resume, the client compares the SHA-256 of the
// existing partial with the same-length prefix of the source; if they match
// the transfer continues from that offset, otherwise it restarts at zero.
package transfer

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

const (
	// Version is the protocol version sent in hello.
	Version = 1
	// PartialSuffix marks an incomplete file.
	PartialSuffix = ".asp-partial"
	// ChunkSize is the largest data frame payload sent.
	ChunkSize = 256 << 10
	// maxFrame bounds any frame read (large directory listings included).
	maxFrame = 64 << 20

	// FeatureResume: partial files and offset reads/writes.
	FeatureResume = "resume"
	// FeatureSHA256: whole-file SHA-256 verification.
	FeatureSHA256 = "sha256"
	// FeatureDelta is reserved for delta transfer (not implemented yet).
	FeatureDelta = "delta"
)

type frameType byte

const (
	frameReq  frameType = 'Q'
	frameResp frameType = 'R'
	frameData frameType = 'D'
	frameEnd  frameType = 'E'
	// 'S' and 'X' are reserved for delta transfer; see the package doc.
)

// Operation names.
const (
	opHello = "hello"
	opStat  = "stat"
	opHash  = "hash"
	opList  = "list"
	opMkdir = "mkdir"
	opChmod = "chmod"
	opWrite = "write"
	opRead  = "read"
)

// Request is a client request. Root, when set, means "Path is a slash-separated
// relative path that must stay inside Root" (used for recursive copies).
type Request struct {
	Op       string   `json:"op"`
	Path     string   `json:"path,omitempty"`
	Root     string   `json:"root,omitempty"`
	Offset   int64    `json:"offset,omitempty"`
	N        int64    `json:"n,omitempty"` // hash: bytes to hash, -1 = whole file
	Mode     uint32   `json:"mode,omitempty"`
	Version  int      `json:"version,omitempty"`
	Features []string `json:"features,omitempty"`
}

// Response is the server's answer to a Request.
type Response struct {
	Error    string   `json:"error,omitempty"`
	Version  int      `json:"version,omitempty"`
	Features []string `json:"features,omitempty"`
	Stat     *Stat    `json:"stat,omitempty"`
	Size     int64    `json:"size,omitempty"`
	SHA256   string   `json:"sha256,omitempty"`
	Mode     uint32   `json:"mode,omitempty"`
	Entries  []Entry  `json:"entries,omitempty"`
}

// Stat describes a remote path (symlinks at the path itself are followed).
type Stat struct {
	Exists bool   `json:"exists"`
	Dir    bool   `json:"dir,omitempty"`
	Size   int64  `json:"size,omitempty"`
	Mode   uint32 `json:"mode,omitempty"` // permission bits
	Name   string `json:"name,omitempty"` // base name on the server
}

// Entry is one item below a listed directory.
type Entry struct {
	Path    string `json:"path"` // slash-separated, relative to the listed dir
	Dir     bool   `json:"dir,omitempty"`
	Symlink bool   `json:"symlink,omitempty"`
	Size    int64  `json:"size,omitempty"`
	Mode    uint32 `json:"mode,omitempty"`
}

// End closes a data stream.
type End struct {
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// RemoteError is an error reported by the other side; the stream is still fine.
type RemoteError struct{ Msg string }

func (e *RemoteError) Error() string { return e.Msg }

// ConnError means the stream itself failed (connection lost, protocol broken).
// The transfer can be retried on a new stream and will resume.
type ConnError struct{ Err error }

func (e *ConnError) Error() string { return "connection lost: " + e.Err.Error() }
func (e *ConnError) Unwrap() error { return e.Err }

// IsConnError reports whether err is (or wraps) a ConnError.
func IsConnError(err error) bool {
	var ce *ConnError
	return errors.As(err, &ce)
}

type conn struct {
	r   *bufio.Reader
	w   *bufio.Writer
	buf []byte
}

func newConn(r io.Reader, w io.Writer) *conn {
	return &conn{r: bufio.NewReaderSize(r, 64<<10), w: bufio.NewWriterSize(w, 64<<10)}
}

func (c *conn) writeFrame(t frameType, p []byte) error {
	var h [5]byte
	h[0] = byte(t)
	binary.BigEndian.PutUint32(h[1:], uint32(len(p)))
	if _, err := c.w.Write(h[:]); err != nil {
		return err
	}
	_, err := c.w.Write(p)
	return err
}

func (c *conn) writeJSON(t frameType, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return c.writeFrame(t, b)
}

func (c *conn) flush() error { return c.w.Flush() }

// readFrame returns the next frame. The payload is only valid until the next call.
func (c *conn) readFrame() (frameType, []byte, error) {
	var h [5]byte
	if _, err := io.ReadFull(c.r, h[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(h[1:])
	if n > maxFrame {
		return 0, nil, fmt.Errorf("frame too large (%d bytes)", n)
	}
	if cap(c.buf) < int(n) {
		c.buf = make([]byte, n)
	}
	p := c.buf[:n]
	if _, err := io.ReadFull(c.r, p); err != nil {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return 0, nil, err
	}
	return frameType(h[0]), p, nil
}
