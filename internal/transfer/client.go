package transfer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
)

// Client talks to `aspd xfer` over one stream.
type Client struct {
	c        *conn
	closer   io.Closer
	Features []string // what the server advertised in hello
}

// NewClient wraps a stream (typically ssh's stdin/stdout). Call Hello first.
func NewClient(rw io.ReadWriteCloser) *Client {
	return &Client{c: newConn(rw, rw), closer: rw}
}

// Close closes the stream.
func (cl *Client) Close() error { return cl.closer.Close() }

// Target names a remote path. With Root set, Path is relative to Root and the
// server refuses anything that would escape it.
type Target struct {
	Root string
	Path string
}

// Child returns the target for rel (slash-separated) below t.
func (t Target) Child(rel string) Target {
	if t.Root == "" {
		return Target{Root: t.Path, Path: rel}
	}
	return Target{Root: t.Root, Path: t.Path + "/" + rel}
}

func (t Target) String() string {
	if t.Root == "" {
		return t.Path
	}
	return t.Root + "/" + t.Path
}

func connErr(err error) error {
	if err == nil {
		return nil
	}
	if err == io.EOF {
		err = io.ErrUnexpectedEOF
	}
	return &ConnError{err}
}

// readResp reads the next frame, which must be a response.
func (cl *Client) readResp() (*Response, error) {
	t, p, err := cl.c.readFrame()
	if err != nil {
		return nil, connErr(err)
	}
	if t != frameResp {
		return nil, connErr(fmt.Errorf("unexpected frame %q", t))
	}
	var r Response
	if err := json.Unmarshal(p, &r); err != nil {
		return nil, connErr(fmt.Errorf("bad response: %w", err))
	}
	if r.Error != "" {
		return nil, &RemoteError{r.Error}
	}
	return &r, nil
}

func (cl *Client) send(req *Request) error {
	if err := cl.c.writeJSON(frameReq, req); err != nil {
		return connErr(err)
	}
	return connErr(cl.c.flush())
}

func (cl *Client) call(req *Request) (*Response, error) {
	if err := cl.send(req); err != nil {
		return nil, err
	}
	return cl.readResp()
}

// Hello checks that the other side speaks this protocol.
func (cl *Client) Hello() error {
	r, err := cl.call(&Request{Op: opHello, Version: Version, Features: []string{FeatureResume, FeatureSHA256}})
	if err != nil {
		return err
	}
	if r.Version != Version {
		return fmt.Errorf("aspd speaks transfer protocol v%d, asp speaks v%d", r.Version, Version)
	}
	cl.Features = r.Features
	return nil
}

// Has reports whether the server advertised feature.
func (cl *Client) Has(feature string) bool { return slices.Contains(cl.Features, feature) }

// Stat describes a remote path.
func (cl *Client) Stat(t Target) (*Stat, error) {
	r, err := cl.call(&Request{Op: opStat, Root: t.Root, Path: t.Path})
	if err != nil {
		return nil, err
	}
	if r.Stat == nil {
		return &Stat{}, nil
	}
	return r.Stat, nil
}

// List returns everything below a remote directory, parents before children.
func (cl *Client) List(t Target) ([]Entry, error) {
	r, err := cl.call(&Request{Op: opList, Root: t.Root, Path: t.Path})
	if err != nil {
		return nil, err
	}
	return r.Entries, nil
}

// Mkdir creates a remote directory (0700 until Chmod); an existing one is fine.
func (cl *Client) Mkdir(t Target) error {
	_, err := cl.call(&Request{Op: opMkdir, Root: t.Root, Path: t.Path})
	return err
}

// Chmod sets permission bits (0 means the server's default).
func (cl *Client) Chmod(t Target, mode uint32) error {
	_, err := cl.call(&Request{Op: opChmod, Root: t.Root, Path: t.Path, Mode: mode})
	return err
}

func (cl *Client) hash(t Target, n int64) (int64, string, error) {
	r, err := cl.call(&Request{Op: opHash, Root: t.Root, Path: t.Path, N: n})
	if err != nil {
		return 0, "", err
	}
	return r.Size, r.SHA256, nil
}

// Progress is called as bytes move. Done includes any resumed prefix.
type Progress func(done, total int64)

// Upload sends a local regular file to t, resuming a matching partial.
// mode 0 lets the server pick its default. It returns the resumed byte count.
func (cl *Client) Upload(local string, t Target, mode uint32, progress Progress) (int64, error) {
	f, err := os.Open(local)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if !fi.Mode().IsRegular() {
		return 0, fmt.Errorf("%s is not a regular file", local)
	}
	size := fi.Size()

	// Resume: does the remote partial match our prefix?
	h := sha256.New()
	var offset int64
	partial := Target{Root: t.Root, Path: t.Path + PartialSuffix}
	if psize, psum, err := cl.hash(partial, -1); err != nil {
		return 0, err
	} else if psize > 0 && psize <= size {
		if _, err := io.CopyN(h, f, psize); err != nil {
			return 0, err
		}
		if hex.EncodeToString(h.Sum(nil)) == psum {
			offset = psize
		} else {
			h.Reset()
		}
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return 0, err
	}

	if _, err := cl.call(&Request{Op: opWrite, Root: t.Root, Path: t.Path, Offset: offset, Mode: mode}); err != nil {
		return 0, err
	}
	done := offset
	if progress != nil {
		progress(done, size)
	}
	err = sendWith(cl.c, io.LimitReader(f, size-offset), h, offset, func(n int) {
		done += int64(n)
		if progress != nil {
			progress(done, size)
		}
	})
	if err != nil {
		return offset, connErr(err)
	}
	_, err = cl.readResp()
	return offset, err
}

// Download fetches remote file t into local, resuming local+PartialSuffix
// when its content matches the remote prefix. mode 0 keeps the remote mode.
func (cl *Client) Download(t Target, local string, progress Progress) (int64, error) {
	part := local + PartialSuffix
	if fi, err := os.Lstat(part); err == nil && !fi.Mode().IsRegular() {
		if err := os.Remove(part); err != nil {
			return 0, err
		}
	}
	h := sha256.New()
	var offset int64
	if fi, err := os.Stat(part); err == nil && fi.Size() > 0 {
		psize, psum, err := hashLocal(part, h)
		if err != nil {
			return 0, err
		}
		rsize, rsum, err := cl.hash(t, psize)
		if err != nil {
			return 0, err
		}
		if rsize == psize && rsum == psum {
			offset = psize
		} else {
			h.Reset()
		}
	}

	r, err := cl.call(&Request{Op: opRead, Root: t.Root, Path: t.Path, Offset: offset})
	if err != nil {
		return 0, err
	}
	size := r.Size
	f, err := os.OpenFile(part, os.O_RDWR|os.O_CREATE, 0o600)
	if err == nil {
		err = f.Truncate(offset)
		if err == nil {
			_, err = f.Seek(offset, io.SeekStart)
		}
		if err != nil {
			f.Close()
		}
	}
	if err != nil {
		// Drain the stream so the connection stays usable, then report.
		_, _, serr := receive(cl.c, io.Discard, h, nil)
		if serr != nil {
			return 0, connErr(serr)
		}
		return 0, err
	}
	done := offset
	if progress != nil {
		progress(done, size)
	}
	end, werr, serr := receive(cl.c, f, h, func(n int) {
		done += int64(n)
		if progress != nil {
			progress(done, size)
		}
	})
	if serr != nil {
		f.Close() // keep the partial for a resume
		return offset, connErr(serr)
	}
	if werr != nil {
		f.Close()
		return offset, werr
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return offset, err
	}
	if got := hex.EncodeToString(h.Sum(nil)); fi.Size() != end.Size || got != end.SHA256 {
		f.Close()
		os.Remove(part)
		return offset, fmt.Errorf("checksum mismatch for %s; partial removed, retry to start over", local)
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return offset, err
	}
	if err := f.Close(); err != nil {
		return offset, err
	}
	if r.Mode != 0 {
		if err := os.Chmod(part, fs.FileMode(r.Mode)&fs.ModePerm); err != nil {
			return offset, err
		}
	}
	if fi, err := os.Lstat(local); err == nil && fi.IsDir() {
		return offset, fmt.Errorf("%s is a directory", local)
	}
	return offset, os.Rename(part, local)
}

func hashLocal(p string, h io.Writer) (int64, string, error) {
	f, err := os.Open(p)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(h, sum), f)
	if err != nil {
		return 0, "", err
	}
	return n, hex.EncodeToString(sum.Sum(nil)), nil
}

// isNotExist is errors.Is(err, fs.ErrNotExist).
func isNotExist(err error) bool { return errors.Is(err, fs.ErrNotExist) }
