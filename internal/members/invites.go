package members

import (
	"context"
	"encoding/json"
	"time"

	"aspis/internal/auditlog"
	"aspis/internal/model"
	"aspis/internal/rpc"
	"aspis/internal/store"
)

// PendingInvite is an email invite nobody has used yet. The code itself is
// never stored, so it cannot be shown again.
type PendingInvite struct {
	ID      string     `json:"id"`
	Who     string     `json:"who"`
	Name    string     `json:"name"` // account name it will create
	Role    model.Role `json:"role"`
	By      string     `json:"by"`
	Expires time.Time  `json:"expires"`
}

// Invites lists open email invites, soonest to expire first.
func (s *Service) Invites() ([]PendingInvite, error) {
	var st state
	if err := store.Load(s.Path, &st); err != nil {
		return nil, err
	}
	out := []PendingInvite{}
	for _, i := range pruneInvites(st.Invites, s.now()) {
		out = append(out, PendingInvite{ID: i.ID, Who: i.Who, Name: i.Name, Role: i.Role, By: i.By, Expires: i.Expires})
	}
	return out, nil
}

// CancelInvite removes an open invite so its code stops working. Only the
// owner may cancel an admin invite.
func (s *Service) CancelInvite(c rpc.Caller, id string) error {
	var who string
	err := store.Update(s.Path, func(st *state) error {
		for i, inv := range st.Invites {
			if inv.ID != id {
				continue
			}
			if inv.Role == model.RoleAdmin && !c.Owner {
				return rpc.Errorf(rpc.CodeForbidden, "only the server owner can cancel an admin invite")
			}
			who = inv.Who
			st.Invites = append(st.Invites[:i], st.Invites[i+1:]...)
			return nil
		}
		return rpc.Errorf(rpc.CodeNotFound, "no open invite %q", id)
	})
	if err != nil {
		return err
	}
	s.log(auditlog.Event{Type: auditlog.TypeInvite, Actor: c.Username, Detail: map[string]string{"action": "cancel", "id": id, "who": who}})
	return nil
}

func (s *Service) registerInvites() {
	s.D.RPC.Register(rpc.Method{Name: "members.invites", Perm: model.PermMembers,
		Handler: func(context.Context, rpc.Caller, json.RawMessage) (any, error) {
			l, err := s.Invites()
			return map[string]any{"invites": l}, err
		}})
	s.D.RPC.Register(rpc.Method{Name: "members.cancel_invite", Perm: model.PermMembers,
		Handler: func(_ context.Context, c rpc.Caller, p json.RawMessage) (any, error) {
			var r struct {
				ID string `json:"id"`
			}
			if err := rpc.Decode(p, &r); err != nil {
				return nil, err
			}
			return map[string]any{}, s.CancelInvite(c, r.ID)
		}})
}
