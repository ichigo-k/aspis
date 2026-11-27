// Package rpc is the asp <-> aspd control protocol.
//
// Transport: the client runs `aspd rpc` on the server over SSH (sshd does all
// authentication). That shim forwards newline-delimited JSON to the aspd
// daemon's unix socket; the daemon identifies the caller from the socket's
// peer credentials (uid), never from anything the client claims.
//
// Wire format: one Request JSON object per line, one Response per line.
package rpc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"sync"

	"aspis/internal/model"
)

// Request is one call.
type Request struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

// Response carries either Result or Error.
type Response struct {
	Result json.RawMessage `json:"result,omitempty"`
	Error  *Error          `json:"error,omitempty"`
}

// Error codes.
const (
	CodeForbidden = "forbidden"
	CodeNotFound  = "not_found"
	CodeInvalid   = "invalid"
	CodeInternal  = "internal"
)

// Error is a protocol error. Handlers may return *Error to pick the code;
// any other error becomes CodeInternal.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Errorf builds an *Error.
func Errorf(code, format string, a ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, a...)}
}

// Caller is the authenticated identity of a request, established by the daemon.
type Caller struct {
	UID      int           `json:"uid"`
	Username string        `json:"username"` // unix user
	Role     model.Role    `json:"role"`     // "" means no role: default deny
	Owner    bool          `json:"owner"`    // server owner (root or configured owner)
	Member   *model.Member `json:"member,omitempty"`
	RemoteIP string        `json:"remote_ip,omitempty"` // from SSH_CONNECTION when known
}

// Can reports whether the caller holds p. Owners hold everything.
func (c Caller) Can(p model.Permission) bool { return c.Owner || c.Role.Can(p) }

// HandlerFunc serves one method.
type HandlerFunc func(ctx context.Context, c Caller, params json.RawMessage) (any, error)

// Method is a registered RPC. Perm is required; there is no "public" method
// (default deny). Use model.PermShell for anything every member may call.
type Method struct {
	Name    string
	Perm    model.Permission
	Handler HandlerFunc
}

// Server dispatches requests to registered methods.
type Server struct {
	mu      sync.RWMutex
	methods map[string]Method
}

// NewServer returns an empty server.
func NewServer() *Server { return &Server{methods: map[string]Method{}} }

// Register adds m. It panics on duplicates or a missing Perm (programmer error).
func (s *Server) Register(m Method) {
	if m.Perm == "" || m.Handler == nil || m.Name == "" {
		panic("rpc: method " + m.Name + " needs Name, Perm and Handler")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, dup := s.methods[m.Name]; dup {
		panic("rpc: duplicate method " + m.Name)
	}
	s.methods[m.Name] = m
}

// Methods lists registered method names, sorted.
func (s *Server) Methods() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]string, 0, len(s.methods))
	for n := range s.methods {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Handle runs one request with permission checks.
func (s *Server) Handle(ctx context.Context, c Caller, req Request) Response {
	s.mu.RLock()
	m, ok := s.methods[req.Method]
	s.mu.RUnlock()
	if !ok {
		return errResp(Errorf(CodeNotFound, "unknown method %q", req.Method))
	}
	if !c.Can(m.Perm) {
		return errResp(Errorf(CodeForbidden, "%s requires %s permission", req.Method, m.Perm))
	}
	res, err := m.Handler(ctx, c, req.Params)
	if err != nil {
		var re *Error
		if errors.As(err, &re) {
			return errResp(re)
		}
		return errResp(&Error{Code: CodeInternal, Message: err.Error()})
	}
	b, err := json.Marshal(res)
	if err != nil {
		return errResp(&Error{Code: CodeInternal, Message: err.Error()})
	}
	return Response{Result: b}
}

func errResp(e *Error) Response { return Response{Error: e} }

// ServeConn reads requests line by line from r and writes responses to w
// until EOF or ctx is done.
func (s *Server) ServeConn(ctx context.Context, r io.Reader, w io.Writer, c Caller) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 8*1024*1024)
	enc := json.NewEncoder(w)
	for sc.Scan() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var req Request
		var resp Response
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			resp = errResp(Errorf(CodeInvalid, "bad request: %v", err))
		} else {
			resp = s.Handle(ctx, c, req)
		}
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return sc.Err()
}

// Decode unmarshals params into v, returning a CodeInvalid error on failure.
func Decode(params json.RawMessage, v any) error {
	if len(params) == 0 {
		return nil
	}
	if err := json.Unmarshal(params, v); err != nil {
		return Errorf(CodeInvalid, "bad params: %v", err)
	}
	return nil
}
