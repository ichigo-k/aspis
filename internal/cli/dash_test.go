package cli

import (
	"strings"
	"testing"
	"time"
)

func TestDashTunnelsAndOpensBrowser(t *testing.T) {
	tok := strings.Repeat("ab", 32)
	r := &rpcRunner{results: map[string]any{"dash.open": map[string]any{"token": tok, "port": 7480}}}
	env, calls, _ := fakeEnv(t)
	env.SSH = r
	oldFree, oldWait, oldOpen := fwdPortFree, waitPort, openURL
	t.Cleanup(func() { fwdPortFree, waitPort, openURL = oldFree, oldWait, oldOpen })
	fwdPortFree = func(int) error { return nil }
	opened := make(chan string, 1)
	waitPort = func(int, time.Duration) bool { return true }
	openURL = func(u string) error { opened <- u; return nil }

	if code, _, errs := runEnv(t, env, "dash", "web"); code != 0 {
		t.Fatalf("%d %q", code, errs)
	}
	if len(*calls) != 1 || (*calls)[0].prog != "ssh" {
		t.Fatalf("calls: %+v", *calls)
	}
	a := strings.Join((*calls)[0].args, " ")
	if !strings.Contains(a, "-N -L 7480:127.0.0.1:7480") || !strings.Contains(a, "ExitOnForwardFailure=yes") || last((*calls)[0].args) != "web" {
		t.Fatalf("ssh args: %s", a)
	}
	select {
	case u := <-opened:
		if u != "http://127.0.0.1:7480/login?t="+tok {
			t.Fatalf("url %q", u)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("browser not opened")
	}
}

func TestDashRefusesOddServerAnswer(t *testing.T) {
	r := &rpcRunner{results: map[string]any{"dash.open": map[string]any{"token": "x; rm -rf /", "port": 7480}}}
	env, calls, _ := fakeEnv(t)
	env.SSH = r
	if code, _, errs := runEnv(t, env, "dash", "web"); code == 0 || !strings.Contains(errs, "will not use") {
		t.Fatalf("%d %q", code, errs)
	}
	if len(*calls) != 0 {
		t.Fatal("ssh ran")
	}
	if code, _, _ := runEnv(t, env, "dash", "web", "--port", "80"); code == 0 {
		t.Fatal("low port accepted")
	}
}
