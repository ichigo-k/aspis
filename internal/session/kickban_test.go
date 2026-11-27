package session

import (
	"testing"
	"time"
)

// H1: a kick must stick. The same certificate (same guest name) cannot attach again.
func TestKickIsSticky(t *testing.T) {
	r := newRig(t)
	owner := r.attach(Hello{})
	g := r.attach(Hello{Guest: true, Name: "bob"})
	eventually(t, "guest listed", func() bool {
		in, err := Request(r.ln.dial(), Hello{Mode: ModeInfo})
		return err == nil && len(in.Guests) == 1
	})
	if _, err := Request(r.ln.dial(), Hello{Mode: ModeKick, Target: "bob"}); err != nil {
		t.Fatal(err)
	}
	if res := g.result(t); res.out != Kicked {
		t.Fatalf("guest outcome = %v", res.out)
	}

	again := r.attach(Hello{Guest: true, Name: "bob"})
	if res := again.result(t); res.err == nil {
		t.Fatalf("a kicked guest got back in: %+v", res)
	}
	in, err := Request(r.ln.dial(), Hello{Mode: ModeInfo})
	if err != nil || len(in.Guests) != 0 {
		t.Fatalf("info: %+v %v", in, err)
	}

	// Others are not affected: another guest joins, and the owner is still attached.
	carol := r.attach(Hello{Guest: true, Name: "carol"})
	eventually(t, "other guest joins", func() bool {
		in, err := Request(r.ln.dial(), Hello{Mode: ModeInfo})
		return err == nil && len(in.Guests) == 1 && in.Guests[0] == "carol"
	})
	select {
	case res := <-owner.res:
		t.Fatalf("owner was disconnected: %+v", res)
	case res := <-carol.res:
		t.Fatalf("carol was disconnected: %+v", res)
	case <-time.After(100 * time.Millisecond):
	}
}
