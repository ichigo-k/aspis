package transfer

import (
	"errors"
	"io"
)

// Loopback returns a stream connected to an in-process Serve on the local
// filesystem: the same thing `ssh host aspd xfer` gives, minus ssh. Tests use
// it as the fake server. Close ends the server and waits for it to finish.
func Loopback() io.ReadWriteCloser {
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	l := &loopback{r: s2cR, w: c2sW, done: make(chan struct{})}
	go func() {
		err := Serve(c2sR, s2cW)
		if err == nil {
			err = io.EOF
		}
		c2sR.CloseWithError(err)
		s2cW.CloseWithError(err)
		close(l.done)
	}()
	return l
}

type loopback struct {
	r    *io.PipeReader
	w    *io.PipeWriter
	done chan struct{}
}

func (l *loopback) Read(p []byte) (int, error)  { return l.r.Read(p) }
func (l *loopback) Write(p []byte) (int, error) { return l.w.Write(p) }

func (l *loopback) Close() error {
	l.w.Close()
	l.r.CloseWithError(errors.New("stream closed"))
	<-l.done
	return nil
}
