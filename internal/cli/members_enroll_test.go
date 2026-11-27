package cli

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"aspis/internal/ca"
	"aspis/internal/enroll"
	"aspis/internal/members"
	"aspis/internal/model"
	"aspis/internal/rpc"
	"aspis/internal/svc"
)

// startMembersEnroll runs a real enrollment endpoint with the members service
// behind it. It returns a fresh invite code (CODE.PIN), the port, a bad-pin
// variant of the code, and what the fake accounts received.
func startMembersEnroll(t *testing.T) (code string, port int, wrongPin string, keys map[string][]string) {
	t.Helper()
	a, err := ca.LoadOrCreate(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := &svc.Deps{StateDir: t.TempDir(), CA: a, Now: time.Now, ServerName: "My Box", RPC: rpc.NewServer()}
	keys = map[string][]string{}
	ms := members.NewService(d, filepath.Join(d.StateDir, "members.json"), okAccounts{keys: keys}, nil)
	ms.Register()

	es, err := enroll.New(d, enroll.Config{}, filepath.Join(d.StateDir, "enroll"))
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go es.Serve(ctx, ln)

	res, err := ms.Invite(ctx, rpc.Caller{Username: "root", Owner: true}, "bob@example.com", model.RoleUser, 0)
	if err != nil {
		t.Fatal(err)
	}
	port = ln.Addr().(*net.TCPAddr).Port
	return res.Code + "." + enroll.FormatPin(es.Pin()), port, res.Code + "." + enroll.FormatPin("AAAAAAAAAAAAAAAA"), keys
}

func TestAcceptEnrollsSavesServerAndMakesKey(t *testing.T) {
	code, port, _, keys := startMembersEnroll(t)
	env, _, _ := fakeEnv(t)
	arg := code + "@127.0.0.1:" + strconv.Itoa(port)
	c, out, errs := runEnv(t, env, "accept", arg)
	if c != 0 {
		t.Fatalf("%d %q %q", c, out, errs)
	}
	// the key was made with mode 0600 and the server got only the public half
	priv := filepath.Join(env.SSHDir, "id_ed25519")
	if _, err := os.Stat(priv); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(priv); fi.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		t.Fatalf("private key mode %v", fi.Mode())
	}
	pub, _ := os.ReadFile(priv + ".pub")
	if got := keys["bob"]; len(got) != 1 || !strings.HasPrefix(got[0], "ssh-ed25519 ") || !strings.Contains(string(pub), strings.Fields(got[0])[1]) {
		t.Fatalf("server keys: %v", got)
	}
	// the server was saved under a name derived from "My Box", user = bob
	s, err := store(env).Get("My-Box")
	if err != nil || s.User != "bob" || s.Host != "127.0.0.1" {
		t.Fatalf("saved: %+v %v", s, err)
	}
	if !strings.Contains(out, "asp My-Box") {
		t.Fatalf("out: %q", out)
	}
}

func TestAcceptUsesExistingKeyAndPicksFreeName(t *testing.T) {
	code, port, _, keys := startMembersEnroll(t)
	env, _, _ := fakeEnv(t)
	if c, _, errs := runEnv(t, env, "add", "My-Box", "x@y"); c != 0 {
		t.Fatal(errs)
	}
	// existing key: make one first, then accept must reuse it
	pub, err := clientPublicKey(env)
	if err != nil {
		t.Fatal(err)
	}
	c, _, errs := runEnv(t, env, "accept", code+"@127.0.0.1", "--enroll-port", strconv.Itoa(port))
	if c != 0 {
		t.Fatal(errs)
	}
	if got := keys["bob"]; len(got) != 1 || got[0] != pub {
		t.Fatalf("did not reuse the key: %v vs %s", got, pub)
	}
	if _, err := store(env).Get("My-Box-2"); err != nil {
		t.Fatalf("free name not used: %v", err)
	}
}

func TestAcceptWrongPinAndReuse(t *testing.T) {
	code, port, bad, _ := startMembersEnroll(t)
	env, _, _ := fakeEnv(t)
	host := "@127.0.0.1:" + strconv.Itoa(port)
	if c, _, errs := runEnv(t, env, "accept", bad+host); c == 0 || !strings.Contains(errs, "fingerprint") {
		t.Fatalf("wrong pin: %d %q", c, errs)
	}
	if c, _, errs := runEnv(t, env, "accept", code+host); c != 0 {
		t.Fatal(errs)
	}
	if c, _, _ := runEnv(t, env, "accept", code+host); c == 0 {
		t.Fatal("code worked twice")
	}
}
