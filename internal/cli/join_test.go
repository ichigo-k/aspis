package cli

import (
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"aspis/internal/ca"
	"aspis/internal/enroll"
	"aspis/internal/model"
	"aspis/internal/share"
	"aspis/internal/svc"
)

type liveSessions struct{}

func (liveSessions) List(string) ([]model.SessionInfo, error) { return nil, nil }
func (liveSessions) Exists(o, s string) bool                  { return o == "alice" && s == "work" }
func (liveSessions) AttachGuest(context.Context, svc.GuestAttach, io.ReadWriter) error {
	return nil
}
func (liveSessions) KickGuest(string, string, string) error   { return nil }
func (liveSessions) SetGuestsOpen(string, string, bool) error { return nil }
func (liveSessions) Guests(string, string) []string           { return nil }

// startEnroll runs a real enrollment endpoint on a loopback port and returns
// the invite code (CODE.PIN), the port, and the bad-pin variant of the code.
func startEnroll(t *testing.T) (code string, port int, wrongPin string) {
	t.Helper()
	a, err := ca.LoadOrCreate(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := &svc.Deps{StateDir: t.TempDir(), Sessions: liveSessions{}, CA: a, Now: time.Now,
		HostKey: func() string {
			return "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIHostKeyForTestsOnlyHostKeyForTestsOnly0000"
		}}
	svr := share.NewService(d, filepath.Join(d.StateDir, "invites.json"))
	d.RegisterEnroll("share", svr.EnrollHandler())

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

	c, _, err := svr.Create("alice", "work", true, 0)
	if err != nil {
		t.Fatal(err)
	}
	port = ln.Addr().(*net.TCPAddr).Port
	return c + "." + enroll.FormatPin(es.Pin()), port, c + "." + enroll.FormatPin("AAAAAAAAAAAAAAAA")
}

func TestJoinPinnedEnrollThenSSH(t *testing.T) {
	code, port, _ := startEnroll(t)
	var gotArgs []string
	var certText, knownHosts string
	var out, errb bytes.Buffer
	env := &Env{Stdout: &out, Stderr: &errb, Exec: func(prog string, args []string) error {
		gotArgs = append([]string{prog}, args...)
		for _, a := range args {
			if strings.HasPrefix(a, "CertificateFile=") {
				b, _ := os.ReadFile(strings.TrimPrefix(a, "CertificateFile="))
				certText = string(b)
			}
			if strings.HasPrefix(a, "UserKnownHostsFile=") {
				b, _ := os.ReadFile(strings.TrimPrefix(a, "UserKnownHostsFile="))
				knownHosts = string(b)
			}
		}
		return nil
	}}
	err := runJoin(env, []string{"127.0.0.1", "work", "--code", code, "--as", "bob", "--enroll-port", strconv.Itoa(port)})
	if err != nil {
		t.Fatal(err)
	}
	if gotArgs[0] != "ssh" || gotArgs[len(gotArgs)-1] != "alice@127.0.0.1" {
		t.Fatalf("args = %v", gotArgs)
	}
	pk, _, _, _, err := ssh.ParseAuthorizedKey([]byte(certText))
	if err != nil {
		t.Fatalf("cert not written: %v", err)
	}
	cert := pk.(*ssh.Certificate)
	if cert.CriticalOptions["force-command"] != "aspd guest alice work bob ro" {
		t.Fatalf("force-command = %q", cert.CriticalOptions["force-command"])
	}
	if !strings.HasPrefix(knownHosts, "127.0.0.1 ssh-ed25519 ") {
		t.Fatalf("known_hosts = %q", knownHosts)
	}
	if !strings.Contains(strings.Join(gotArgs, " "), "StrictHostKeyChecking=yes") {
		t.Fatal("host key must be checked strictly when the server sent it")
	}
}

func TestJoinRefusesWrongFingerprint(t *testing.T) {
	_, port, bad := startEnroll(t)
	ran := false
	env := &Env{Stdout: io.Discard, Stderr: io.Discard, Exec: func(string, []string) error { ran = true; return nil }}
	err := runJoin(env, []string{"127.0.0.1", "work", "--code", bad, "--enroll-port", strconv.Itoa(port)})
	if err == nil || !strings.Contains(err.Error(), "fingerprint") {
		t.Fatalf("err = %v", err)
	}
	if ran {
		t.Fatal("ssh must not run after a pin mismatch")
	}
}

func TestJoinCodeIsSingleUseAndCleansUp(t *testing.T) {
	code, port, _ := startEnroll(t)
	var keyDir string
	env := &Env{Stdout: io.Discard, Stderr: io.Discard, Exec: func(_ string, args []string) error {
		for i, a := range args {
			if a == "-i" {
				keyDir = filepath.Dir(args[i+1])
			}
		}
		return nil
	}}
	a := []string{"127.0.0.1", "work", "--code", code, "--enroll-port", strconv.Itoa(port)}
	if err := runJoin(env, a); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(keyDir); !os.IsNotExist(err) {
		t.Fatalf("key folder left behind: %v", err)
	}
	if err := runJoin(env, a); err == nil {
		t.Fatal("code worked twice")
	}
}

func TestJoinUsage(t *testing.T) {
	env := &Env{Stdout: io.Discard, Stderr: io.Discard}
	for _, args := range [][]string{
		{}, {"h", "s"}, {"h", "s", "--code", "NODOT"}, {"h;rm", "s", "--code", "A.B"}, {"h", "s", "--code", "A.B", "--bogus"},
	} {
		if err := runJoin(env, args); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}
