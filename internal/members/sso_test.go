package members

import (
	"testing"
	"time"

	"aspis/internal/model"
	"aspis/internal/store"
)

func (s *Service) setExpiryForTest(name string, at time.Time) error {
	return store.Update(s.Path, func(st *state) error {
		for i := range st.Members {
			if st.Members[i].Name == name {
				st.Members[i].ExpiresAt = &at
			}
		}
		return nil
	})
}

func TestEnsureSSO(t *testing.T) {
	s, acc, _, now := setup(t)
	l := SSOLogin{Method: "sso:github", Identity: "github:octo", NameHint: "octo", Role: model.RoleAdmin, IP: "1.2.3.4"}
	m, created, err := s.EnsureSSO(ctx, l)
	if err != nil || !created || m.Name != "octo" || m.Role != model.RoleAdmin || len(m.Keys) != 0 {
		t.Fatalf("%+v %v %v", m, created, err)
	}
	if len(acc.ensured) != 1 || len(acc.ensured[0].Keys) != 0 || !acc.ensured[0].Admin {
		t.Fatalf("ensure: %+v", acc.ensured)
	}
	// Second time: same member, role kept even if the rule now says user.
	l.Role = model.RoleUser
	m, created, err = s.EnsureSSO(ctx, l)
	if err != nil || created || m.Role != model.RoleAdmin || len(acc.ensured) != 1 {
		t.Fatalf("%+v %v %v", m, created, err)
	}
	// An ended grant is refused, not revived.
	got, _ := s.Lookup("octo")
	end := now.Add(-time.Minute)
	if err := s.setExpiryForTest("octo", end); err != nil || got == nil {
		t.Fatal(err)
	}
	if _, _, err := s.EnsureSSO(ctx, l); err == nil {
		t.Fatal("expired member was revived")
	}
}
