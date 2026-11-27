package sso

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"aspis/internal/model"
)

// M4: a handle nobody polls frees its slot after a short time.
func TestUnpolledHandleFreesSlotEarly(t *testing.T) {
	e := newEnv(t)
	e.configure(t, "github")
	for i := 0; i < maxPendingPerIP; i++ {
		e.start(t, "github", "9.9.9.9")
	}
	if _, err := e.s.Start(ctx, "9.9.9.9", "github"); err == nil {
		t.Fatal("cap not applied")
	}
	*e.now = e.now.Add(unpolledLife)
	e.start(t, "github", "9.9.9.9")
}

// M4: one IPv6 /64 counts as one address for the pending cap.
func TestPendingCapGroupsIPv6(t *testing.T) {
	e := newEnv(t)
	e.configure(t, "github")
	for i := 0; i < maxPendingPerIP; i++ {
		e.start(t, "github", "2001:db8::"+string(rune('1'+i)))
	}
	if _, err := e.s.Start(ctx, "2001:db8::99", "github"); err == nil {
		t.Fatal("a fresh address in the same /64 got past the cap")
	}
}

// M5: a sign-in of an existing member from a new address raises an alert.
func TestNewAddressSignInAlerts(t *testing.T) {
	e := newEnv(t)
	e.configure(t, "github")
	e.allow(t, "github:alice", "user")
	e.gh.id = ghID("alice")
	if _, err := e.login(t, "github"); err != nil {
		t.Fatal(err)
	}
	e.al.got = nil
	h := e.start(t, "github", "5.6.7.8")
	*e.now = e.now.Add(6 * time.Second)
	if _, err := e.s.Poll(ctx, "5.6.7.8", h.Handle, e.pub); err != nil {
		t.Fatal(err)
	}
	if len(e.al.got) != 1 || e.al.got[0].Kind != model.AlertNewIPLogin {
		t.Fatalf("alerts: %+v", e.al.got)
	}
}

// M1: a plus-address maps to the same identity as the plain address.
func TestGooglePlusAddressIsOneIdentity(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"email":"Bob+Two@corp.com","email_verified":true,"hd":"corp.com"}`))
	}))
	defer srv.Close()
	useServer(t, srv)
	id, err := google{}.Identity(ctx, "tok")
	if err != nil || id.ID != "google:bob@corp.com" || id.Login != "bob+two@corp.com" {
		t.Fatalf("%+v %v", id, err)
	}
}
