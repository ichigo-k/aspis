package rpc

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os/exec"
	"strings"
	"testing"

	"aspis/internal/model"
)

func newTestServer() *Server {
	s := NewServer()
	s.Register(Method{Name: "echo", Perm: model.PermShell, Handler: func(_ context.Context, c Caller, p json.RawMessage) (any, error) {
		var in struct{ Msg string }
		if err := Decode(p, &in); err != nil {
			return nil, err
		}
		return map[string]string{"msg": in.Msg, "user": c.Username}, nil
	}})
	s.Register(Method{Name: "admin.only", Perm: model.PermMembers, Handler: func(context.Context, Caller, json.RawMessage) (any, error) {
		return "ok", nil
	}})
	return s
}

func TestPermissions(t *testing.T) {
	s := newTestServer()
	user := Caller{Username: "bob", Role: model.RoleUser}
	if r := s.Handle(context.Background(), user, Request{Method: "admin.only"}); r.Error == nil || r.Error.Code != CodeForbidden {
		t.Fatalf("user reached admin method: %+v", r)
	}
	if r := s.Handle(context.Background(), Caller{}, Request{Method: "echo"}); r.Error == nil {
		t.Fatal("caller with no role must be denied")
	}
	if r := s.Handle(context.Background(), Caller{Owner: true}, Request{Method: "admin.only"}); r.Error != nil {
		t.Fatalf("owner denied: %+v", r.Error)
	}
	if r := s.Handle(context.Background(), user, Request{Method: "nope"}); r.Error == nil || r.Error.Code != CodeNotFound {
		t.Fatal("unknown method")
	}
}

type fakeRunner struct{ s *Server }

func (f fakeRunner) Run(ctx context.Context, _ string, _ []string, stdin io.Reader, stdout, _ io.Writer) error {
	return f.s.ServeConn(ctx, stdin, stdout, Caller{Username: "alice", Role: model.RoleUser})
}
func (f fakeRunner) Interactive(context.Context, string, []string, []string) error { return nil }
func (f fakeRunner) Command(context.Context, string, []string, []string) *exec.Cmd { return nil }

func TestCallRoundTrip(t *testing.T) {
	var out map[string]string
	if err := Call(context.Background(), fakeRunner{newTestServer()}, "srv", "echo", map[string]string{"Msg": "hi"}, &out); err != nil {
		t.Fatal(err)
	}
	if out["msg"] != "hi" || out["user"] != "alice" {
		t.Fatalf("got %v", out)
	}
	err := Call(context.Background(), fakeRunner{newTestServer()}, "srv", "admin.only", nil, nil)
	if err == nil || !strings.Contains(err.Error(), CodeForbidden) {
		t.Fatalf("want forbidden, got %v", err)
	}
}

func TestServeConnBadJSON(t *testing.T) {
	var out bytes.Buffer
	_ = newTestServer().ServeConn(context.Background(), strings.NewReader("{nope\n"), &out, Caller{})
	if !strings.Contains(out.String(), CodeInvalid) {
		t.Fatalf("got %s", out.String())
	}
}
