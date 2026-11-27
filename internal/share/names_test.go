package share

import "testing"

// L2: a guest cannot take the owner's name or a name already in the session,
// and the code is not spent by that refusal.
func TestGuestNameMustBeFree(t *testing.T) {
	s, fs, _, _ := setup(t)
	fs.guests = []string{"carol"}
	code, _, err := s.Create("alice", "work", false, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"alice", "Alice", "carol", "CAROL"} {
		if _, err := s.Redeem(code, n, guestKey(t), "1.2.3.4"); err == nil {
			t.Fatalf("name %q accepted", n)
		}
	}
	if _, err := s.Redeem(code, "dave", guestKey(t), "1.2.3.4"); err != nil {
		t.Fatalf("code was spent by a refused name: %v", err)
	}
}
