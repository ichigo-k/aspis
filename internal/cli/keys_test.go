package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKeysNewDefaultAndPasskey(t *testing.T) {
	env, calls, _ := fakeEnv(t)
	if code, _, errs := runEnv(t, env, "keys", "new"); code != 0 {
		t.Fatalf("%d %q", code, errs)
	}
	if code, out, _ := runEnv(t, env, "keys", "new", "--passkey"); code != 0 || !strings.Contains(out, "security key") {
		t.Fatalf("%d %q", code, out)
	}
	a := strings.Join((*calls)[0].args, " ")
	if (*calls)[0].prog != "ssh-keygen" || !strings.HasPrefix(a, "-t ed25519 -f ") || !strings.HasSuffix(a, "id_ed25519") {
		t.Fatalf("plain = %s", a)
	}
	b := strings.Join((*calls)[1].args, " ")
	if !strings.HasPrefix(b, "-t ed25519-sk -f ") || !strings.HasSuffix(b, "id_ed25519_sk") {
		t.Fatalf("passkey = %s", b)
	}
}

func TestKeysNewNeverOverwrites(t *testing.T) {
	env, calls, _ := fakeEnv(t)
	if err := os.MkdirAll(env.SSHDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(env.SSHDir, "id_ed25519"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, errs := runEnv(t, env, "keys", "new")
	if code != 1 || !strings.Contains(errs, "already exists") || len(*calls) != 0 {
		t.Fatalf("code=%d err=%q calls=%v", code, errs, *calls)
	}
}

func TestKeysNewRejectsBadName(t *testing.T) {
	env, calls, _ := fakeEnv(t)
	for _, bad := range []string{"../evil", "-f", "a b"} {
		if code, _, _ := runEnv(t, env, "keys", "new", "--name", bad); code == 0 {
			t.Errorf("accepted %q", bad)
		}
	}
	if len(*calls) != 0 {
		t.Fatal("ssh-keygen ran")
	}
}

func TestKeysList(t *testing.T) {
	env, calls, _ := fakeEnv(t)
	if _, out, _ := runEnv(t, env, "keys"); !strings.Contains(out, "no keys") {
		t.Fatalf("empty: %q", out)
	}
	if err := os.WriteFile(filepath.Join(env.SSHDir, "k1.pub"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := runEnv(t, env, "keys"); code != 0 {
		t.Fatal(code)
	}
	c := (*calls)[0]
	if c.prog != "ssh-keygen" || c.args[0] != "-l" || !strings.HasSuffix(c.args[2], "k1.pub") {
		t.Fatalf("call = %+v", c)
	}
}
