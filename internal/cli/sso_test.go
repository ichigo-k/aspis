package cli

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"aspis/internal/ca"
	"aspis/internal/enroll"
	"aspis/internal/rpc"
	"aspis/internal/svc"
)

const testSecret = "s3cr3t-VALUE-do-not-leak"

func runWithStdin(t *testing.T, env *Env, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb strings.Builder
	env.Stdin, env.Stdout, env.Stderr = strings.NewReader(stdin), &out, &errb
	code := New().Run(env, args)
	return code, out.String(), errb.String()
}

func runtimeUnix() bool { return os.PathSeparator == '/' }

// ---- configure and allow, with a fake aspd -------------------------------

func TestConfigureSecretFromStdinNeverShown(t *testing.T) {
	r := &rpcRunner{results: map[string]any{"sso.configure": map[string]any{}}}
	env := membersEnv(t, r)
	code, out, errs := runWithStdin(t, env, testSecret+"\n", "configure", "web", "github", "--client-id", "Iv1.abc", "--secret-stdin")
	if code != 0 {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	if len(r.reqs) != 1 || r.reqs[0].Method != "sso.configure" {
		t.Fatalf("reqs: %+v", r.reqs)
	}
	var p ssoConfigureParams
	if err := json.Unmarshal(r.reqs[0].Params, &p); err != nil || p.Provider != "github" || p.ClientID != "Iv1.abc" || p.ClientSecret != testSecret {
		t.Fatalf("params: %+v %v", p, err)
	}
	if strings.Contains(out+errs, testSecret) {
		t.Fatalf("secret printed: %q %q", out, errs)
	}
	if !strings.Contains(out, "device flow") {
		t.Fatalf("no setup hint: %q", out)
	}
}

func TestConfigurePromptsForIDThenReadsSecretLine(t *testing.T) {
	r := &rpcRunner{results: map[string]any{"sso.configure": map[string]any{}}}
	env := membersEnv(t, r)
	code, out, errs := runWithStdin(t, env, "my-client-id\n"+testSecret+"\n", "configure", "web", "google")
	if code != 0 {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	var p ssoConfigureParams
	_ = json.Unmarshal(r.reqs[0].Params, &p)
	if p.ClientID != "my-client-id" || p.ClientSecret != testSecret || p.Provider != "google" {
		t.Fatalf("params: %+v", p)
	}
	if strings.Contains(out+errs, testSecret) {
		t.Fatal("secret printed")
	}
}

func TestConfigureRefusesSecretInArguments(t *testing.T) {
	r := &rpcRunner{}
	env := membersEnv(t, r)
	for _, a := range [][]string{
		{"configure", "web", "github", "--secret", testSecret},
		{"configure", "web", "github", "--secret=" + testSecret},
		{"configure", "web", "github", "--client-secret", testSecret},
		{"configure", "web", "gitlab", "--client-id", "x"},
		{"configure"},
	} {
		if code, _, errs := runWithStdin(t, env, testSecret+"\n", a...); code == 0 || strings.Contains(errs, testSecret) {
			t.Fatalf("%v: %d %q", a, code, errs)
		}
	}
	if len(r.reqs) != 0 {
		t.Fatalf("rpc was called: %+v", r.reqs)
	}
}

func TestConfigureEmptySecretRefused(t *testing.T) {
	r := &rpcRunner{}
	env := membersEnv(t, r)
	if code, _, _ := runWithStdin(t, env, "\n", "configure", "web", "github", "--client-id", "abc"); code == 0 || len(r.reqs) != 0 {
		t.Fatalf("code %d reqs %v", code, r.reqs)
	}
}

func TestConfigureStatus(t *testing.T) {
	r := &rpcRunner{results: map[string]any{"sso.status": map[string]any{"providers": []map[string]any{
		{"provider": "github", "configured": true}, {"provider": "google", "configured": false}}}}}
	env := membersEnv(t, r)
	code, out, errs := runEnv(t, env, "configure", "web")
	if code != 0 || !strings.Contains(out, "github: configured") || !strings.Contains(out, "google: not configured") {
		t.Fatalf("%d %q %q", code, out, errs)
	}
}

func TestAllowAddListRemove(t *testing.T) {
	r := &rpcRunner{results: map[string]any{
		"allow.add": map[string]any{}, "allow.remove": map[string]any{},
		"allow.list": map[string]any{"entries": []map[string]any{
			{"kind": "github", "value": "ann", "role": "admin"}, {"kind": "google", "value": "@example.com", "role": "user"}}},
	}}
	env := membersEnv(t, r)
	if code, out, errs := runEnv(t, env, "allow", "web", "github:ann", "--role", "admin"); code != 0 || !strings.Contains(out, "github:ann as admin") {
		t.Fatalf("add: %d %q %q", code, out, errs)
	}
	if code, _, errs := runEnv(t, env, "allow", "web", "github-org:acme/devs"); code != 0 {
		t.Fatal(errs)
	}
	if code, out, errs := runEnv(t, env, "allow", "web", "--list"); code != 0 || !strings.Contains(out, "@example.com") || !strings.Contains(out, "admin") {
		t.Fatalf("list: %d %q %q", code, out, errs)
	}
	if code, _, errs := runEnv(t, env, "allow", "web", "--remove", "google:@example.com"); code != 0 {
		t.Fatal(errs)
	}
	var p map[string]string
	_ = json.Unmarshal(r.reqs[0].Params, &p)
	if r.reqs[0].Method != "allow.add" || p["rule"] != "github:ann" || p["role"] != "admin" {
		t.Fatalf("first: %s %v", r.reqs[0].Method, p)
	}
	_ = json.Unmarshal(r.reqs[1].Params, &p)
	if p["role"] != "user" {
		t.Fatalf("default role: %v", p)
	}
	if r.reqs[3].Method != "allow.remove" {
		t.Fatalf("last: %s", r.reqs[3].Method)
	}
}

func TestAllowValidatesRulesAndUsage(t *testing.T) {
	r := &rpcRunner{}
	env := membersEnv(t, r)
	for _, a := range [][]string{
		{"allow", "web", "github:"}, {"allow", "web", "github:-bad"}, {"allow", "web", "github:a b"},
		{"allow", "web", "github-org:"}, {"allow", "web", "github-org:acme/"}, {"allow", "web", "google:example.com"},
		{"allow", "web", "google:@nodot"}, {"allow", "web", "gitlab:x"}, {"allow", "web", "plain"},
		{"allow", "web", "github:ann", "--role", "root"}, {"allow", "web", "--remove", "bogus"},
		{"allow"}, {"allow", "web"}, {"allow", "web", "github:ann", "--list"}, {"allow", "web", "--list", "--role", "admin"},
		{"allow", "nosuch", "github:ann"},
	} {
		if code, _, _ := runEnv(t, env, a...); code == 0 {
			t.Fatalf("accepted %v", a)
		}
	}
	if len(r.reqs) != 0 {
		t.Fatalf("rpc called for bad input: %+v", r.reqs)
	}
}

func TestAllowServerErrorShown(t *testing.T) {
	r := &rpcRunner{fail: map[string]string{"allow.add": "needs admin"}}
	env := membersEnv(t, r)
	if code, _, errs := runEnv(t, env, "allow", "web", "github:ann"); code == 0 || !strings.Contains(errs, "needs admin") {
		t.Fatalf("%d %q", code, errs)
	}
}

// ---- login, with a fake enrollment endpoint ------------------------------

type fakeLogin struct {
	mu        sync.Mutex
	pending   int    // polls answered "pending" before ok
	denyAfter int    // if >0, the poll number that answers forbidden
	expires   int    // expires_in
	polls     int    // polls seen
	pubkey    string // pubkey from the last poll
	provider  string
}

func (f *fakeLogin) start(_ context.Context, r svc.EnrollRequest) (any, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var p struct {
		Provider string `json:"provider"`
	}
	_ = json.Unmarshal(r.Params, &p)
	f.provider = p.Provider
	exp := f.expires
	if exp == 0 {
		exp = 600
	}
	return map[string]any{"handle": "h1", "user_code": "ABCD-1234", "verification_uri": "https://example.test/device",
		"interval": 1, "expires_in": exp}, nil
}

func (f *fakeLogin) poll(_ context.Context, r svc.EnrollRequest) (any, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var p struct {
		Handle string `json:"handle"`
		Pubkey string `json:"pubkey"`
	}
	_ = json.Unmarshal(r.Params, &p)
	f.polls++
	f.pubkey = p.Pubkey
	if p.Handle != "h1" {
		return nil, rpc.Errorf(rpc.CodeNotFound, "unknown handle")
	}
	if f.denyAfter > 0 && f.polls >= f.denyAfter {
		return nil, rpc.Errorf(rpc.CodeForbidden, "sign-in was denied")
	}
	if f.polls <= f.pending {
		return map[string]any{"status": "pending"}, nil
	}
	return map[string]any{"status": "ok", "cert": "ssh-ed25519-cert-v01@openssh.com AAAAFAKECERT", "user": "ann", "role": "user",
		"expires": time.Now().Add(time.Hour), "host_key": "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIHostKeyForTestsOnlyHostKeyForTestsOnly0000",
		"server": "My Box"}, nil
}

func startLogin(t *testing.T, f *fakeLogin) (port int, pin string) {
	t.Helper()
	a, err := ca.LoadOrCreate(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := &svc.Deps{StateDir: t.TempDir(), CA: a, Now: time.Now, RPC: rpc.NewServer()}
	d.RegisterEnroll("login.start", f.start)
	d.RegisterEnroll("login.poll", f.poll)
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
	return ln.Addr().(*net.TCPAddr).Port, enroll.FormatPin(es.Pin())
}

type sshRun struct {
	args                []string
	cert, knownHosts    string
	keyDir              string
	pubkeyExistedAtExec bool
}

func loginEnv(t *testing.T) (*Env, *sshRun, *[]time.Duration) {
	t.Helper()
	env, _, sleeps := fakeEnv(t)
	env.ConfigDir = t.TempDir()
	run := &sshRun{}
	env.Exec = func(prog string, args []string) error {
		run.args = append([]string{prog}, args...)
		for i, a := range args {
			if a == "-i" {
				run.keyDir = filepath.Dir(args[i+1])
			}
			if v, ok := strings.CutPrefix(a, "CertificateFile="); ok {
				b, _ := os.ReadFile(v)
				run.cert = string(b)
			}
			if v, ok := strings.CutPrefix(a, "UserKnownHostsFile="); ok {
				b, _ := os.ReadFile(v)
				run.knownHosts = string(b)
			}
		}
		return nil
	}
	return env, run, sleeps
}

func TestLoginHappyPath(t *testing.T) {
	f := &fakeLogin{pending: 2}
	port, pin := startLogin(t, f)
	env, run, sleeps := loginEnv(t)
	code, out, errs := runEnv(t, env, "login", "127.0.0.1", "--pin", pin, "--enroll-port", strconv.Itoa(port), "--provider", "google")
	if code != 0 {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	if !strings.Contains(out, "Open https://example.test/device and enter code ABCD-1234") {
		t.Fatalf("out: %q", out)
	}
	if f.provider != "google" || f.polls != 3 || !strings.HasPrefix(f.pubkey, "ssh-ed25519 ") {
		t.Fatalf("server saw provider=%q polls=%d key=%q", f.provider, f.polls, f.pubkey)
	}
	if len(*sleeps) != 2 || (*sleeps)[0] < 2*time.Second {
		t.Fatalf("sleeps: %v", *sleeps)
	}
	joined := strings.Join(run.args, " ")
	if run.args[0] != "ssh" || run.args[len(run.args)-1] != "ann@127.0.0.1" {
		t.Fatalf("args: %v", run.args)
	}
	for _, bad := range []string{"ForceCommand", "force-command", "-t ", "aspd", "ABCD-1234", "h1"} {
		if strings.Contains(joined, bad) {
			t.Fatalf("args contain %q: %v", bad, run.args)
		}
	}
	for _, want := range []string{"IdentitiesOnly=yes", "StrictHostKeyChecking=yes", "CertificateFile="} {
		if !strings.Contains(joined, want) {
			t.Fatalf("args lack %q: %v", want, run.args)
		}
	}
	if !strings.Contains(run.cert, "AAAAFAKECERT") || !strings.HasPrefix(run.knownHosts, "127.0.0.1 ssh-ed25519 ") {
		t.Fatalf("cert=%q known_hosts=%q", run.cert, run.knownHosts)
	}
	if _, err := os.Stat(run.keyDir); !os.IsNotExist(err) {
		t.Fatalf("temp dir left behind: %v", err)
	}
	// saved under a free name, once
	if s, err := store(env).Get("My-Box"); err != nil || s.User != "ann" || s.Host != "127.0.0.1" {
		t.Fatalf("saved: %+v %v", s, err)
	}
	if code, _, errs := runEnv(t, env, "login", "127.0.0.1", "--enroll-port", strconv.Itoa(port)); code != 0 {
		t.Fatal(errs)
	}
	all, _ := store(env).List()
	if len(all) != 2 { // "web" from fakeEnv plus one login entry
		t.Fatalf("saved twice: %+v", all)
	}
}

func TestLoginRemembersPinAndRefusesChange(t *testing.T) {
	f := &fakeLogin{}
	port, pin := startLogin(t, f)
	env, run, _ := loginEnv(t)
	p := strconv.Itoa(port)
	if code, _, errs := runEnv(t, env, "login", "127.0.0.1", "--enroll-port", p); code == 0 || !strings.Contains(errs, "--pin") {
		t.Fatalf("no pin: %d %q", code, errs)
	}
	if code, _, errs := runEnv(t, env, "login", "127.0.0.1", "--pin", pin, "--enroll-port", p); code != 0 {
		t.Fatal(errs)
	}
	path := filepath.Join(env.ConfigDir, "known_enroll.json")
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), "127.0.0.1:"+p) {
		t.Fatalf("not remembered: %q %v", b, err)
	}
	if fi, _ := os.Stat(path); runtimeUnix() && fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode())
	}
	// no flag needed any more
	run.args = nil
	if code, _, errs := runEnv(t, env, "login", "127.0.0.1", "--enroll-port", p); code != 0 || run.args == nil {
		t.Fatalf("remembered pin not used: %d %q", code, errs)
	}
	// a different pin on the command line is refused and the file is untouched
	run.args = nil
	code, _, errs := runEnv(t, env, "login", "127.0.0.1", "--pin", "AAAA-AAAA-AAAA-AAAA", "--enroll-port", p)
	if code == 0 || !strings.Contains(errs, "WARNING") || run.args != nil {
		t.Fatalf("changed pin accepted: %d %q", code, errs)
	}
	if after, _ := os.ReadFile(path); string(after) != string(b) {
		t.Fatal("pin file was changed")
	}
}

func TestLoginRememberedPinMismatchWarns(t *testing.T) {
	f := &fakeLogin{}
	port, _ := startLogin(t, f)
	env, run, _ := loginEnv(t)
	p := strconv.Itoa(port)
	old := `{"127.0.0.1:` + p + `": "AAAAAAAAAAAAAAAA"}`
	if err := os.WriteFile(filepath.Join(env.ConfigDir, "known_enroll.json"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, errs := runEnv(t, env, "login", "127.0.0.1", "--enroll-port", p)
	if code == 0 || !strings.Contains(errs, "WARNING") || !strings.Contains(errs, "changed") || run.args != nil {
		t.Fatalf("%d %q", code, errs)
	}
	if after, _ := os.ReadFile(filepath.Join(env.ConfigDir, "known_enroll.json")); string(after) != old {
		t.Fatal("pin file was changed")
	}
}

func TestLoginDeniedStopsCleanly(t *testing.T) {
	f := &fakeLogin{pending: 5, denyAfter: 2}
	port, pin := startLogin(t, f)
	env, run, sleeps := loginEnv(t)
	code, _, errs := runEnv(t, env, "login", "127.0.0.1", "--pin", pin, "--enroll-port", strconv.Itoa(port))
	if code == 0 || !strings.Contains(errs, "denied") {
		t.Fatalf("%d %q", code, errs)
	}
	if run.args != nil || f.polls != 2 || len(*sleeps) != 1 {
		t.Fatalf("ssh=%v polls=%d sleeps=%v", run.args, f.polls, *sleeps)
	}
	if all, _ := store(env).List(); len(all) != 1 {
		t.Fatalf("server saved after a denied login: %+v", all)
	}
}

func TestLoginTimesOut(t *testing.T) {
	f := &fakeLogin{pending: 1 << 20, expires: 6}
	port, pin := startLogin(t, f)
	env, run, sleeps := loginEnv(t)
	code, _, errs := runEnv(t, env, "login", "127.0.0.1", "--pin", pin, "--enroll-port", strconv.Itoa(port))
	if code == 0 || !strings.Contains(errs, "timed out") || run.args != nil {
		t.Fatalf("%d %q", code, errs)
	}
	var total time.Duration
	for _, d := range *sleeps {
		total += d
	}
	if total > 6*time.Second || len(*sleeps) != 3 {
		t.Fatalf("sleeps %v", *sleeps)
	}
}

func TestLoginCancelled(t *testing.T) {
	f := &fakeLogin{pending: 1 << 20}
	port, pin := startLogin(t, f)
	env, run, _ := loginEnv(t)
	ctx, cancel := context.WithCancel(context.Background())
	env.Ctx = ctx
	env.Sleep = func(time.Duration) { cancel() } // Ctrl-C during the first wait
	code, _, errs := runEnv(t, env, "login", "127.0.0.1", "--pin", pin, "--enroll-port", strconv.Itoa(port))
	if code == 0 || !strings.Contains(errs, "cancelled") || run.args != nil {
		t.Fatalf("%d %q", code, errs)
	}
}

func TestLoginUsage(t *testing.T) {
	env, run, _ := loginEnv(t)
	for _, a := range [][]string{
		{"login"}, {"login", "a", "b"}, {"login", "h;rm"}, {"login", "-oProxyCommand=x"},
		{"login", "h", "--provider", "gitlab"}, {"login", "h", "--pin", "SHORT"}, {"login", "h", "--bogus"},
		{"login", "h", "--enroll-port", "0"}, {"login", "h", "--pin"},
	} {
		if code, _, _ := runEnv(t, env, a...); code == 0 {
			t.Fatalf("accepted %v", a)
		}
	}
	if run.args != nil {
		t.Fatal("ssh ran")
	}
}
