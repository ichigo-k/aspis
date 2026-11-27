package members

import (
	"context"

	"aspis/internal/auditlog"
	"aspis/internal/model"
	"aspis/internal/rpc"
	"aspis/internal/store"
)

// SSOLogin describes a person who just proved who they are through sign-in.
type SSOLogin struct {
	Method   string     // "sso:github" or "sso:google"
	Identity string     // "github:<numeric id>" or "google:<email>", already lowercase
	NameHint string     // used to pick the unix name of a new member
	Role     model.Role // role for a NEW member; an existing member keeps theirs
	IP       string
	// PrevIP, when not nil, receives the address of the member's previous
	// sign-in ("" for a new member), so the caller can spot a new place.
	PrevIP *string
}

// EnsureSSO finds the member with that identity, or creates one without login
// keys (they sign in with short-lived certificates). created is true for a new
// member. An existing member whose grant has ended is refused, never revived.
// Revoked people are not members, so they get a fresh account only if the
// caller (the allow list) still lets them in.
func (s *Service) EnsureSSO(ctx context.Context, l SSOLogin) (m model.Member, created bool, err error) {
	if l.Role == "" {
		l.Role = model.RoleUser
	}
	err = store.Update(s.Path, func(st *state) error {
		now := s.now().UTC()
		if containsStr(st.Denied, l.Identity) {
			return rpc.Errorf(rpc.CodeForbidden, "your access was removed; ask an admin")
		}
		for i := range st.Members {
			if st.Members[i].Identity != l.Identity {
				continue
			}
			if st.Members[i].Expired(now) {
				return rpc.Errorf(rpc.CodeForbidden, "your access has ended; ask an admin")
			}
			if l.PrevIP != nil {
				*l.PrevIP = st.Members[i].LastIP
			}
			st.Members[i].LastLogin = &now
			st.Members[i].LastIP = l.IP
			m = st.Members[i]
			return nil
		}
		if len(st.Members) >= maxMembers {
			return rpc.Errorf(rpc.CodeInvalid, "this server has too many members")
		}
		name, err := s.pickName(st, l.NameHint)
		if err != nil {
			return err
		}
		m = model.Member{Name: name, Role: l.Role, Method: l.Method, Identity: l.Identity, CreatedAt: now, LastLogin: &now, LastIP: l.IP}
		if err := s.Accounts.Ensure(m.Name, nil, m.Role == model.RoleAdmin); err != nil {
			return err
		}
		st.Members = append(st.Members, m)
		created = true
		return nil
	})
	if err != nil {
		return model.Member{}, false, err
	}
	if created {
		s.log(auditlog.Event{Type: auditlog.TypeEnroll, Actor: m.Name, IP: l.IP, Detail: map[string]string{
			"member": m.Name, "role": string(m.Role), "method": m.Method, "how": "sign-in"}})
	}
	return m, created, nil
}
