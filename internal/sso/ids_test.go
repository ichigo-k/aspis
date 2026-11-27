package sso

import (
	"context"
	"errors"
	"testing"

	"aspis/internal/store"
)

// H2: a GitHub login that is renamed or freed and then taken by someone else
// must not inherit the old person's rule or account.
func TestGitHubReusedLoginGetsNothing(t *testing.T) {
	e := newEnv(t)
	e.configure(t, "github")
	e.allow(t, "github:alice", "admin")
	e.gh.id = ghID("alice")
	r, err := e.login(t, "github")
	if err != nil {
		t.Fatal(err)
	}
	alice := r.(Done).User

	// Mallory registers the freed name "alice": same login, a different numeric id.
	e.gh.id = &Identity{ID: "github:424242", Login: "alice", NameHint: "alice"}
	if _, err := e.login(t, "github"); err == nil || !isForbidden(err) {
		t.Fatalf("a reused login got in: %v", err)
	}
	if len(e.acc.ensured) != 1 {
		t.Fatalf("an account was made for the newcomer: %v", e.acc.ensured)
	}

	// The real Alice, now under a new login name, still gets her own account back.
	e.gh.id = &Identity{ID: ghID("alice").ID, Login: "alice-new", NameHint: "alice-new"}
	r, err = e.login(t, "github")
	if err != nil || r.(Done).User != alice {
		t.Fatalf("renamed owner: %v %v", r, err)
	}
}

func TestOrgRuleNewcomerWithOldLoginGetsOwnAccount(t *testing.T) {
	e := newEnv(t)
	e.configure(t, "github")
	e.allow(t, "github-org:acme", "user")
	e.gh.orgs = map[string]bool{"acme": true}
	e.gh.id = ghID("alice")
	r, _ := e.login(t, "github")
	first := r.(Done).User
	e.gh.id = &Identity{ID: "github:424242", Login: "alice", NameHint: "alice"}
	r, err := e.login(t, "github")
	if err != nil {
		t.Fatal(err)
	}
	if r.(Done).User == first {
		t.Fatal("the newcomer was handed the old member's account")
	}
}

func TestRuleWithoutIDNeverMatches(t *testing.T) {
	e := newEnv(t)
	e.configure(t, "github")
	e.allow(t, "github:alice", "user")
	err := store.Update(e.s.Path, func(c *config) error { c.Allow[0].ID = ""; return nil })
	if err != nil {
		t.Fatal(err)
	}
	e.gh.id = ghID("alice")
	if _, err := e.login(t, "github"); err == nil || !isForbidden(err) {
		t.Fatalf("a rule without an id matched by name: %v", err)
	}
}

func TestAddUserRulePinsID(t *testing.T) {
	e := newEnv(t)
	e.allow(t, "github:Alice", "user")
	rules, _ := e.s.Rules()
	if len(rules) != 1 || rules[0].ID != ghNum("alice") {
		t.Fatalf("rules: %+v", rules)
	}
	e.s.ResolveUser = func(context.Context, string) (string, error) { return "", errors.New("no such user") }
	if err := e.s.AddRule(ownerC, "github:ghost", "user"); err == nil {
		t.Fatal("rule for an unknown GitHub user was accepted")
	}
	e.s.ResolveUser = nil
	if err := e.s.AddRule(ownerC, "github:bob", "user"); err == nil {
		t.Fatal("rule accepted without an id lookup")
	}
}
