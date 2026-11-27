package members

import (
	"testing"
)

// M1: a revoked person cannot come back through a rule; undeny lifts it.
func TestRevokeDeniesSignInUntilUndeny(t *testing.T) {
	s, _, _, _ := setup(t)
	l := SSOLogin{Method: "sso:google", Identity: "google:bob@corp.com", NameHint: "bob", IP: "1.2.3.4"}
	m, _, err := s.EnsureSSO(ctx, l)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Revoke(owner, m.Name); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.EnsureSSO(ctx, l); err == nil {
		t.Fatal("revoked identity signed in again")
	}
	if err := s.Undeny(owner, l.Identity); err != nil {
		t.Fatal(err)
	}
	if _, created, err := s.EnsureSSO(ctx, l); err != nil || !created {
		t.Fatalf("after undeny: %v %v", created, err)
	}
}

// M5: PrevIP tells the caller where the member signed in last time.
func TestEnsureSSOReportsPreviousIP(t *testing.T) {
	s, _, _, _ := setup(t)
	var prev string
	l := SSOLogin{Method: "sso:github", Identity: "github:7", NameHint: "x", IP: "1.1.1.1", PrevIP: &prev}
	if _, _, err := s.EnsureSSO(ctx, l); err != nil || prev != "" {
		t.Fatalf("%q %v", prev, err)
	}
	l.IP = "2.2.2.2"
	if _, _, err := s.EnsureSSO(ctx, l); err != nil || prev != "1.1.1.1" {
		t.Fatalf("%q %v", prev, err)
	}
}

// M7: an email invite cannot pose as a sign-in identity.
func TestEmailInviteCannotPoseAsSSOIdentity(t *testing.T) {
	s, _, _, _ := setup(t)
	if _, err := s.Invite(ctx, owner, "google:ceo@corp.com", "", 0); err == nil {
		t.Fatal("colon in the email local part was accepted")
	}
	res, err := s.Invite(ctx, owner, "Ceo@Corp.com", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	acc, err := s.Accept(ctx, res.Code, []byte(pubLine(t)), "1.2.3.4")
	if err != nil {
		t.Fatal(err)
	}
	m, _ := s.Lookup(acc.User)
	if m == nil || m.Identity != "email:ceo@corp.com" {
		t.Fatalf("identity: %+v", m)
	}
	// The real person signing in with Google gets a different account.
	g, created, err := s.EnsureSSO(ctx, SSOLogin{Method: "sso:google", Identity: "google:ceo@corp.com", NameHint: "ceo"})
	if err != nil || !created || g.Name == acc.User {
		t.Fatalf("%+v %v %v", g, created, err)
	}
}

// M8: names in the owners list and common service names are never given out.
func TestPickNameSkipsOwnersAndServiceNames(t *testing.T) {
	s, _, _, _ := setup(t)
	s.D.Owners = []string{"kephas"}
	var st state
	for hint, bad := range map[string]string{"kephas": "kephas", "postgres": "postgres", "www-data": "www-data"} {
		n, err := s.pickName(&st, hint)
		if err != nil || n == bad {
			t.Errorf("%s -> %q %v", hint, n, err)
		}
	}
}
