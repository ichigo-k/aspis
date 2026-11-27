package cli

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type call struct {
	prog string
	args []string
}

// fakeEnv returns an Env with one saved server "web". results are returned by
// successive Exec calls; after they run out, Exec succeeds.
func fakeEnv(t *testing.T, results ...error) (*Env, *[]call, *[]time.Duration) {
	t.Helper()
	var calls []call
	var sleeps []time.Duration
	env := &Env{
		SSHDir: filepath.Join(t.TempDir(), ".ssh"),
		Exec: func(prog string, args []string) error {
			calls = append(calls, call{prog, args})
			if len(results) == 0 {
				return nil
			}
			r := results[0]
			results = results[1:]
			return r
		},
		Sleep: func(d time.Duration) { sleeps = append(sleeps, d) },
	}
	if code, _, errs := runEnv(t, env, "add", "web", "u@h"); code != 0 {
		t.Fatal(errs)
	}
	calls = nil
	return env, &calls, &sleeps
}

var (
	wantNew    = onServer("aspd session new work", "tmux new-session -s asp-work")
	wantAttach = onServer("aspd session attach work", "tmux attach-session -t asp-work")
)

func last(a []string) string { return a[len(a)-1] }

func TestNewRunsTmuxNewSession(t *testing.T) {
	env, calls, _ := fakeEnv(t)
	if code, _, errs := runEnv(t, env, "new", "web", "work"); code != 0 {
		t.Fatalf("%d %q", code, errs)
	}
	c := (*calls)[0]
	if c.prog != "ssh" || c.args[0] != "-t" || last(c.args) != wantNew {
		t.Fatalf("call = %+v", c)
	}
}

func TestReconnectsThenAttaches(t *testing.T) {
	env, calls, sleeps := fakeEnv(t, &ExitError{255}, &ExitError{255}, nil)
	if code, _, errs := runEnv(t, env, "new", "web", "work"); code != 0 {
		t.Fatalf("%d %q", code, errs)
	}
	if len(*calls) != 3 {
		t.Fatalf("calls = %d", len(*calls))
	}
	if last((*calls)[0].args) != wantNew {
		t.Fatalf("first = %v", (*calls)[0].args)
	}
	for _, c := range (*calls)[1:] {
		if last(c.args) != wantAttach {
			t.Fatalf("retry = %v", c.args)
		}
	}
	if len(*sleeps) != 2 || (*sleeps)[0] != time.Second || (*sleeps)[1] != 2*time.Second {
		t.Fatalf("sleeps = %v", *sleeps)
	}
}

func TestNoReconnectOnOtherExitCodes(t *testing.T) {
	env, calls, _ := fakeEnv(t, &ExitError{1})
	if code, _, _ := runEnv(t, env, "attach", "web", "work"); code != 1 {
		t.Fatalf("code = %d", code)
	}
	if len(*calls) != 1 {
		t.Fatalf("calls = %d", len(*calls))
	}
}

func TestGivesUpAfterManyFailures(t *testing.T) {
	lost := make([]error, 100)
	for i := range lost {
		lost[i] = &ExitError{255}
	}
	env, calls, sleeps := fakeEnv(t, lost...)
	code, _, errs := runEnv(t, env, "attach", "web", "work")
	if code != 1 || !strings.Contains(errs, "gave up") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if len(*calls) != maxReconnects+1 {
		t.Fatalf("calls = %d", len(*calls))
	}
	for _, d := range *sleeps {
		if d > 15*time.Second {
			t.Fatalf("backoff too long: %v", d)
		}
	}
}

func TestSessionNameCannotInjectShell(t *testing.T) {
	env, calls, _ := fakeEnv(t)
	for _, bad := range []string{"x;reboot", "$(id)", "a b", "-t", "x`id`"} {
		if code, _, _ := runEnv(t, env, "attach", "web", bad); code == 0 {
			t.Errorf("accepted %q", bad)
		}
	}
	if len(*calls) != 0 {
		t.Fatalf("ssh was run: %v", *calls)
	}
}

func TestUnknownServerNotRun(t *testing.T) {
	env, calls, _ := fakeEnv(t)
	if code, _, _ := runEnv(t, env, "kill", "nope", "work"); code != 1 || len(*calls) != 0 {
		t.Fatalf("code=%d calls=%v", code, *calls)
	}
}

func TestKillAndSessions(t *testing.T) {
	env, calls, _ := fakeEnv(t)
	runEnv(t, env, "kill", "web", "work")
	runEnv(t, env, "sessions", "web")
	if !strings.Contains(last((*calls)[0].args), "aspd session kill work") || !strings.Contains(last((*calls)[0].args), "tmux kill-session -t asp-work") {
		t.Fatalf("kill = %v", (*calls)[0].args)
	}
	if !strings.Contains(last((*calls)[1].args), "aspd session ls") && strings.Contains(last((*calls)[1].args), "tmux list-sessions") {
		t.Fatalf("sessions = %v", (*calls)[1].args)
	}
}

func TestPushPullUseScp(t *testing.T) {
	env, calls, _ := fakeEnv(t)
	runEnv(t, env, "push", "a.txt", "web:/tmp/")
	runEnv(t, env, "pull", "web:/tmp/a.txt", ".")
	want := [][]string{{"-r", "--", "a.txt", "web:/tmp/"}, {"-r", "--", "web:/tmp/a.txt", "."}}
	for i, w := range want {
		c := (*calls)[i]
		if c.prog != "scp" || strings.Join(c.args, " ") != strings.Join(w, " ") {
			t.Fatalf("call %d = %+v", i, c)
		}
	}
}

func TestFwd(t *testing.T) {
	env, calls, _ := fakeEnv(t)
	if code, _, _ := runEnv(t, env, "fwd", "web", "8080"); code != 0 {
		t.Fatal(code)
	}
	a := strings.Join((*calls)[0].args, " ")
	if !strings.HasPrefix(a, "-N -L 8080:localhost:8080") || !strings.HasSuffix(a, " web") {
		t.Fatalf("args = %s", a)
	}
	for _, bad := range []string{"0", "70000", "x"} {
		if code, _, _ := runEnv(t, env, "fwd", "web", bad); code == 0 {
			t.Errorf("accepted port %q", bad)
		}
	}
}

func TestExitCodePassesThroughSilently(t *testing.T) {
	env, _, _ := fakeEnv(t, &ExitError{7})
	code, _, errs := runEnv(t, env, "web")
	if code != 7 || errs != "" {
		t.Fatalf("code=%d err=%q", code, errs)
	}
}
