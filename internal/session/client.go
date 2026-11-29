package session

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
)

// Outcome is how an attach ended.
type Outcome int

const (
	Exited   Outcome = iota // the shell ended
	Detached                // the user pressed the detach keys; the session lives on
	Kicked                  // the owner removed this client
	Lost                    // input closed (for example ssh dropped); the session lives on
)

// DetachKey is the second key of the detach sequence (Ctrl-b, then d).
const (
	detachPrefix = 0x02
	detachKey    = 'd'
)

// AttachOptions configures Attach.
type AttachOptions struct {
	Hello  Hello
	Detach bool             // honour Ctrl-b d
	Resize <-chan [2]uint16 // window size changes (cols, rows); may be nil
}

// Attach connects the terminal in/out to the session behind conn until the
// session ends, the user detaches, or ctx is done. It closes conn.
func Attach(ctx context.Context, conn net.Conn, in io.Reader, out io.Writer, opt AttachOptions) (Outcome, int, error) {
	defer conn.Close()
	h := opt.Hello
	if h.Mode == "" {
		h.Mode = ModeAttach
	}
	if err := writeFrame(conn, jsonFrame(fHello, h)); err != nil {
		return Lost, 0, err
	}

	type result struct {
		out  Outcome
		code int
		err  error
	}
	done := make(chan result, 3)

	// host -> terminal
	go func() {
		for {
			f, err := readFrame(conn)
			if err != nil {
				done <- result{Lost, 0, nil}
				return
			}
			switch f.typ {
			case fData:
				if _, err := out.Write(f.data); err != nil {
					done <- result{Lost, 0, err}
					return
				}
			case fExit:
				code := 0
				if len(f.data) == 4 {
					code = int(int32(binary.BigEndian.Uint32(f.data)))
				}
				done <- result{Exited, code, nil}
				return
			case fKicked:
				done <- result{Kicked, 0, nil}
				return
			case fDetach:
				done <- result{Detached, 0, nil}
				return
			case fError:
				done <- result{Lost, 0, errors.New(string(f.data))}
				return
			}
		}
	}()

	// terminal -> host. A blocked read of stdin cannot be cancelled, so this
	// goroutine may outlive Attach; the process exits right after.
	go func() {
		var df detachFilter
		buf := make([]byte, 4096)
		for {
			n, err := in.Read(buf)
			if n > 0 {
				p := buf[:n]
				if opt.Detach {
					var detach bool
					p, detach = df.feed(p)
					if len(p) > 0 {
						if werr := writeFrame(conn, frame{fData, append([]byte(nil), p...)}); werr != nil {
							done <- result{Lost, 0, nil}
							return
						}
					}
					if detach {
						done <- result{Detached, 0, nil}
						return
					}
				} else if werr := writeFrame(conn, frame{fData, append([]byte(nil), p...)}); werr != nil {
					done <- result{Lost, 0, nil}
					return
				}
			}
			if err != nil {
				done <- result{Lost, 0, nil}
				return
			}
		}
	}()

	if opt.Resize != nil {
		go func() {
			for {
				select {
				case sz, ok := <-opt.Resize:
					if !ok {
						return
					}
					if writeFrame(conn, frame{fResize, encodeSize(sz[0], sz[1])}) != nil {
						return
					}
				case <-ctx.Done():
					return
				}
			}
		}()
	}

	select {
	case r := <-done:
		return r.out, r.code, r.err
	case <-ctx.Done():
		return Lost, 0, ctx.Err()
	}
}

// detachFilter removes the detach sequence from the input stream.
// Ctrl-b d detaches; Ctrl-b Ctrl-b sends one Ctrl-b; Ctrl-b and any other key
// pass both through unchanged. It remembers a lone Ctrl-b between reads.
type detachFilter struct{ pending bool }

func (d *detachFilter) feed(p []byte) (out []byte, detach bool) {
	for _, b := range p {
		if d.pending {
			d.pending = false
			switch b {
			case detachKey:
				return out, true
			case detachPrefix:
				out = append(out, detachPrefix)
			default:
				out = append(out, detachPrefix, b)
			}
			continue
		}
		if b == detachPrefix {
			d.pending = true
			continue
		}
		out = append(out, b)
	}
	return out, false
}

// Request sends a one-shot control request (info, kick, kill) and returns the reply.
func Request(conn net.Conn, h Hello) (Info, error) {
	defer conn.Close()
	if err := writeFrame(conn, jsonFrame(fHello, h)); err != nil {
		return Info{}, err
	}
	f, err := readFrame(conn)
	if err != nil {
		return Info{}, err
	}
	switch f.typ {
	case fInfo:
		var in Info
		if err := json.Unmarshal(f.data, &in); err != nil {
			return Info{}, err
		}
		return in, nil
	case fError:
		return Info{}, errors.New(string(f.data))
	}
	return Info{}, fmt.Errorf("session: unexpected reply %q", f.typ)
}
