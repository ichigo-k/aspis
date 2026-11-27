package session

import "testing"

// N3: after unshare (ModeClose) a guest who was never connected, and one who
// was kicked-free, is refused; ModeOpen lets guests in again.
func TestCloseRefusesUnconnectedGuests(t *testing.T) {
	r := newRig(t)
	owner := r.attach(Hello{})
	_ = owner
	g := r.attach(Hello{Guest: true, Name: "bob"})
	eventually(t, "guest listed", func() bool {
		in, err := Request(r.ln.dial(), Hello{Mode: ModeInfo})
		return err == nil && len(in.Guests) == 1
	})
	if _, err := Request(r.ln.dial(), Hello{Mode: ModeClose}); err != nil {
		t.Fatal(err)
	}
	if res := g.result(t); res.out != Kicked {
		t.Fatalf("connected guest outcome = %v", res.out)
	}
	late := r.attach(Hello{Guest: true, Name: "never-seen"})
	if res := late.result(t); res.err == nil {
		t.Fatalf("a guest got into a closed session: %+v", res)
	}
	if _, err := Request(r.ln.dial(), Hello{Mode: ModeOpen}); err != nil {
		t.Fatal(err)
	}
	again := r.attach(Hello{Guest: true, Name: "dan"})
	eventually(t, "guest joins after reopen", func() bool {
		in, err := Request(r.ln.dial(), Hello{Mode: ModeInfo})
		return err == nil && len(in.Guests) == 1 && in.Guests[0] == "dan"
	})
	_ = again
}
