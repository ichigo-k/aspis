package cli

import (
	"context"
	"encoding/json"
	"io"
	"os/exec"
	"strings"
	"testing"

	"aspis/internal/rpc"
)

// rpcRunner answers `aspd rpc` calls with canned results and records requests.
type rpcRunner struct {
	reqs    []rpc.Request
	results map[string]any
	fail    map[string]string
}

func (r *rpcRunner) Run(_ context.Context, _ string, _ []string, stdin io.Reader, stdout, _ io.Writer) error {
	b, _ := io.ReadAll(stdin)
	var req rpc.Request
	if err := json.Unmarshal(b, &req); err != nil {
		return err
	}
	r.reqs = append(r.reqs, req)
	var resp rpc.Response
	if msg, bad := r.fail[req.Method]; bad {
		resp.Error = &rpc.Error{Code: rpc.CodeForbidden, Message: msg}
	} else {
		resp.Result, _ = json.Marshal(r.results[req.Method])
	}
	out, _ := json.Marshal(resp)
	_, err := stdout.Write(append(out, '\n'))
	return err
}
func (r *rpcRunner) Interactive(context.Context, string, []string, []string) error { return nil }
func (r *rpcRunner) Command(context.Context, string, []string, []string) *exec.Cmd {
	return nil
}

func membersEnv(t *testing.T, r *rpcRunner) *Env {
	env, _, _ := fakeEnv(t) // saves server "web" = u@h
	env.SSH = r
	return env
}

func TestMembersListRoleRevoke(t *testing.T) {
	r := &rpcRunner{results: map[string]any{"members.list": map[string]any{"members": []map[string]any{
		{"name": "bob", "role": "user", "identity": "bob@example.com"},
		{"name": "ann", "role": "admin", "identity": "github:ann", "expires_at": "2030-01-01T00:00:00Z"},
	}}}}
	env := membersEnv(t, r)
	code, out, errs := runEnv(t, env, "members", "web")
	if code != 0 || !strings.Contains(out, "bob") || !strings.Contains(out, "admin") || !strings.Contains(out, "never") {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	if code, out, _ := runEnv(t, env, "role", "web", "bob", "admin"); code != 0 || !strings.Contains(out, "bob is now admin") {
		t.Fatalf("role: %d %q", code, out)
	}
	if code, _, _ := runEnv(t, env, "revoke", "web", "bob"); code != 0 {
		t.Fatalf("revoke: %d", code)
	}
	got := []string{}
	for _, q := range r.reqs {
		got = append(got, q.Method)
	}
	if strings.Join(got, ",") != "members.list,members.role,members.revoke" {
		t.Fatalf("methods: %v", got)
	}
	var p map[string]string
	json.Unmarshal(r.reqs[1].Params, &p)
	if p["name"] != "bob" || p["role"] != "admin" {
		t.Fatalf("role params: %v", p)
	}
}

func TestMembersCommandsRejectBadInput(t *testing.T) {
	r := &rpcRunner{}
	env := membersEnv(t, r)
	for _, a := range [][]string{
		{"members"}, {"members", "nope"}, {"role", "web", "bob", "root"}, {"role", "web", "Bad Name", "user"},
		{"revoke", "web"}, {"revoke", "web", "-x"}, {"invite", "web"}, {"invite", "web", "a@b.co", "--role", "god"},
		{"accept"}, {"accept", "nocode"}, {"accept", "NODOT@host"},
	} {
		if code, _, _ := runEnv(t, env, a...); code == 0 {
			t.Errorf("accepted %v", a)
		}
	}
	if len(r.reqs) != 0 {
		t.Fatalf("bad input reached the server: %v", r.reqs)
	}
}

func TestInviteGithubAndEmailOutput(t *testing.T) {
	r := &rpcRunner{results: map[string]any{"members.invite": map[string]any{"member": map[string]any{"name": "octocat", "role": "user"}}}}
	env := membersEnv(t, r)
	code, out, errs := runEnv(t, env, "invite", "web", "github:octocat", "--for", "7d")
	if code != 0 || !strings.Contains(out, "added octocat") {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	var p map[string]string
	json.Unmarshal(r.reqs[0].Params, &p)
	if p["who"] != "github:octocat" || p["for"] != "7d" || p["role"] != "user" {
		t.Fatalf("params: %v", p)
	}

	r.results["members.invite"] = map[string]any{"code": "AAAA-BBBB.PIN1-PIN2", "port": 9000}
	code, out, _ = runEnv(t, env, "invite", "web", "bob@example.com", "--role", "admin")
	if code != 0 || !strings.Contains(out, "asp accept AAAA-BBBB.PIN1-PIN2@h --enroll-port 9000") {
		t.Fatalf("%d %q", code, out)
	}
	r.results["members.invite"] = map[string]any{"code": "AAAA-BBBB.PIN1-PIN2", "port": 7443}
	_, out, _ = runEnv(t, env, "invite", "web", "bob@example.com")
	if strings.Contains(out, "--enroll-port") {
		t.Fatalf("default port should not be hinted: %q", out)
	}
	r.fail = map[string]string{"members.invite": "only the server owner can make an admin"}
	if code, _, errs := runEnv(t, env, "invite", "web", "x@example.com", "--role", "admin"); code == 0 || !strings.Contains(errs, "only the server owner") {
		t.Fatalf("%d %q", code, errs)
	}
}

type okAccounts struct{ keys map[string][]string }

func (okAccounts) Exists(string) bool { return false }
func (a okAccounts) Ensure(n string, k []string, _ bool) error {
	a.keys[n] = k
	return nil
}
func (okAccounts) Disable(string) error { return nil }
