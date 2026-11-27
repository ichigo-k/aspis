// Package share is Phase 2: letting someone else into ONE live session.
//
// The owner makes a one-time invite code. A guest redeems it with a public key
// and gets back a short-lived SSH certificate whose forced command attaches to
// that one session only (no shell, no forwarding). The code is stored hashed
// and works once. Kicking and unsharing take effect at once through the
// session keeper.
package share

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"aspis/internal/auditlog"
	"aspis/internal/ca"
	"aspis/internal/model"
	"aspis/internal/rpc"
	"aspis/internal/session"
	"aspis/internal/store"
	"aspis/internal/svc"
)

// DefaultTTL is how long an invite and the cert it buys stay valid.
const DefaultTTL = 30 * time.Minute

// MaxTTL caps what an owner may ask for.
const MaxTTL = 24 * time.Hour

var guestRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,31}$`)

// invite is one stored, unredeemed code. Only the hash of the code is kept.
type invite struct {
	ID       string    `json:"id"`
	Hash     string    `json:"hash"`
	Owner    string    `json:"owner"`
	Session  string    `json:"session"`
	ReadOnly bool      `json:"read_only"`
	Expires  time.Time `json:"expires"`
}

type state struct {
	Invites []invite `json:"invites"`
}

// Service holds the share logic. It is separate from RPC so it can be tested.
type Service struct {
	D    *svc.Deps
	Path string // invite file
}

func hashCode(code string) string {
	sum := sha256.Sum256([]byte(normalize(code)))
	return hex.EncodeToString(sum[:])
}

func normalize(code string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))
}

func newCode() (string, error) {
	b := make([]byte, 10) // 80 bits
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	s := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b) // 16 chars
	return s[0:4] + "-" + s[4:8] + "-" + s[8:12] + "-" + s[12:16], nil
}

func newID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *Service) now() time.Time { return s.D.Time() }

func (s *Service) log(e auditlog.Event) {
	if s.D.Log != nil {
		if e.Time.IsZero() {
			e.Time = s.now().UTC()
		}
		_ = s.D.Log.Log(e)
	}
}

// Create makes an invite for owner's session and returns the plain code once.
func (s *Service) Create(owner, sess string, readOnly bool, ttl time.Duration) (code string, expires time.Time, err error) {
	if err := session.ValidName(sess); err != nil {
		return "", time.Time{}, rpc.Errorf(rpc.CodeInvalid, "%v", err)
	}
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	if ttl > MaxTTL {
		return "", time.Time{}, rpc.Errorf(rpc.CodeInvalid, "invite time is capped at %s", MaxTTL)
	}
	if s.D.Sessions == nil || !s.D.Sessions.Exists(owner, sess) {
		return "", time.Time{}, rpc.Errorf(rpc.CodeNotFound, "no live session %q", sess)
	}
	code, err = newCode()
	if err != nil {
		return "", time.Time{}, err
	}
	// A new share reopens a session that an earlier unshare closed to guests.
	if err := s.D.Sessions.SetGuestsOpen(owner, sess, true); err != nil {
		return "", time.Time{}, err
	}
	expires = s.now().Add(ttl)
	inv := invite{ID: newID(), Hash: hashCode(code), Owner: owner, Session: sess, ReadOnly: readOnly, Expires: expires}
	err = store.Update(s.Path, func(st *state) error {
		st.Invites = prune(st.Invites, s.now())
		st.Invites = append(st.Invites, inv)
		return nil
	})
	if err != nil {
		return "", time.Time{}, err
	}
	s.log(auditlog.Event{Type: auditlog.TypeShare, Actor: owner, Session: sess, Detail: map[string]string{
		"action": "invite", "id": inv.ID, "read_only": fmt.Sprint(readOnly), "expires": expires.UTC().Format(time.RFC3339)}})
	return code, expires, nil
}

func prune(in []invite, now time.Time) []invite {
	out := in[:0]
	for _, i := range in {
		if now.Before(i.Expires) {
			out = append(out, i)
		}
	}
	return out
}

// Grant is what a guest gets back from Redeem.
type Grant struct {
	Cert     string    `json:"cert"` // authorized_keys format
	User     string    `json:"user"` // unix account to log in as
	Session  string    `json:"session"`
	Guest    string    `json:"guest"`
	ReadOnly bool      `json:"read_only"`
	Expires  time.Time `json:"expires"`
	HostKey  string    `json:"host_key,omitempty"` // server SSH host key, so the guest can verify it
}

// ErrBadCode is the single answer for a wrong, used or expired code, so a
// guesser learns nothing about which it was.
var ErrBadCode = rpc.Errorf(rpc.CodeForbidden, "invalid or expired invite code")

var errNameTaken = rpc.Errorf(rpc.CodeInvalid, "that guest name is in use in this session; pick another with --as")

// Redeem swaps a valid code and the guest's public key for a scoped cert.
// The code dies on first use. ip is the guest's address, for the audit log and
// for Shield's failure count.
func (s *Service) Redeem(code, guest string, pubKey []byte, ip string) (*Grant, error) {
	if !guestRe.MatchString(guest) {
		return nil, rpc.Errorf(rpc.CodeInvalid, "bad guest name (letters, digits, . _ -; max 32)")
	}
	pub, _, _, _, err := ssh.ParseAuthorizedKey(pubKey)
	if err != nil {
		return nil, rpc.Errorf(rpc.CodeInvalid, "bad public key")
	}
	if _, isCert := pub.(*ssh.Certificate); isCert {
		return nil, rpc.Errorf(rpc.CodeInvalid, "send a plain public key, not a certificate")
	}
	if s.D.CA == nil {
		return nil, errors.New("no CA configured")
	}

	want := hashCode(code)
	var found *invite
	err = store.Update(s.Path, func(st *state) error {
		st.Invites = prune(st.Invites, s.now())
		for i := range st.Invites {
			if subtle.ConstantTimeCompare([]byte(st.Invites[i].Hash), []byte(want)) == 1 {
				c := st.Invites[i]
				// "<name> ran:" lines must not be forgeable: refuse the owner's
				// name and a name already in the session. The code stays valid.
				if strings.EqualFold(guest, c.Owner) {
					return errNameTaken
				}
				if s.D.Sessions != nil {
					for _, g := range s.D.Sessions.Guests(c.Owner, c.Session) {
						if strings.EqualFold(g, guest) {
							return errNameTaken
						}
					}
				}
				found = &c
				st.Invites = append(st.Invites[:i], st.Invites[i+1:]...) // single use
				return nil
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if found == nil {
		s.D.RecordFailure(ip, "bad share code")
		s.log(auditlog.Event{Type: auditlog.TypeLoginFailed, IP: ip, Detail: map[string]string{"reason": "bad share code"}})
		return nil, ErrBadCode
	}
	if s.D.Sessions == nil || !s.D.Sessions.Exists(found.Owner, found.Session) {
		return nil, rpc.Errorf(rpc.CodeNotFound, "the session has ended")
	}

	cmd := "aspd guest " + found.Owner + " " + found.Session + " " + guest
	if found.ReadOnly {
		cmd += " ro"
	}
	ttl := found.Expires.Sub(s.now())
	if ttl > DefaultTTL {
		ttl = DefaultTTL
	}
	if ttl < time.Minute {
		ttl = time.Minute
	}
	cert, err := s.D.CA.Sign(pub, ca.Spec{
		KeyID:        "share:" + found.ID + ":" + guest,
		Principals:   []string{found.Owner},
		TTL:          ttl,
		ForceCommand: cmd,
		PTY:          true, // a terminal, but no forwarding, agent, rc or X11
	})
	if err != nil {
		return nil, err
	}
	s.log(auditlog.Event{Type: auditlog.TypeShare, Actor: guest, IP: ip, Session: found.Session, Detail: map[string]string{
		"action": "join", "id": found.ID, "owner": found.Owner, "read_only": fmt.Sprint(found.ReadOnly)}})
	hostKey := ""
	if s.D.HostKey != nil {
		hostKey = s.D.HostKey()
	}
	return &Grant{
		HostKey:  hostKey,
		Cert:     strings.TrimSpace(string(ssh.MarshalAuthorizedKey(cert))),
		User:     found.Owner,
		Session:  found.Session,
		Guest:    guest,
		ReadOnly: found.ReadOnly,
		Expires:  time.Unix(int64(cert.ValidBefore), 0).UTC(),
	}, nil
}

// Who lists guests now in owner's session.
func (s *Service) Who(owner, sess string) []string {
	if s.D.Sessions == nil {
		return nil
	}
	return s.D.Sessions.Guests(owner, sess)
}

// Kick removes one guest at once.
func (s *Service) Kick(owner, sess, guest string) error {
	if s.D.Sessions == nil || !s.D.Sessions.Exists(owner, sess) {
		return rpc.Errorf(rpc.CodeNotFound, "no live session %q", sess)
	}
	if err := s.D.Sessions.KickGuest(owner, sess, guest); err != nil {
		return err
	}
	s.log(auditlog.Event{Type: auditlog.TypeShare, Actor: owner, Session: sess, Detail: map[string]string{"action": "kick", "guest": guest}})
	return nil
}

// Unshare cancels open invites for the session and kicks every guest.
func (s *Service) Unshare(owner, sess string) (kicked int, err error) {
	err = store.Update(s.Path, func(st *state) error {
		keep := st.Invites[:0]
		for _, i := range st.Invites {
			if !(i.Owner == owner && i.Session == sess) {
				keep = append(keep, i)
			}
		}
		st.Invites = keep
		return nil
	})
	if err != nil {
		return 0, err
	}
	if s.D.Sessions != nil {
		// Close first: guests who are not connected right now (a dropped
		// connection, a certificate not used yet) are refused too.
		if s.D.Sessions.Exists(owner, sess) {
			if err := s.D.Sessions.SetGuestsOpen(owner, sess, false); err != nil {
				return 0, err
			}
		}
		for _, g := range s.D.Sessions.Guests(owner, sess) {
			if s.D.Sessions.KickGuest(owner, sess, g) == nil {
				kicked++
			}
		}
	}
	s.log(auditlog.Event{Type: auditlog.TypeShare, Actor: owner, Session: sess, Detail: map[string]string{"action": "unshare", "kicked": fmt.Sprint(kicked)}})
	return kicked, nil
}

// NewService builds a Service that keeps its invites in path.
func NewService(d *svc.Deps, path string) *Service { return &Service{D: d, Path: path} }

// EnrollHandler serves guests redeeming a code at the enrollment endpoint.
func (s *Service) EnrollHandler() svc.EnrollHandler {
	return func(_ context.Context, r svc.EnrollRequest) (any, error) {
		var q redeemReq
		if err := json.Unmarshal(r.Params, &q); err != nil {
			return nil, rpc.Errorf(rpc.CodeInvalid, "bad request")
		}
		return s.Redeem(q.Code, q.Guest, []byte(q.PubKey), r.IP)
	}
}

// sshHostKey reads this server's sshd host public key, strongest first.
func sshHostKey() string {
	for _, n := range []string{"ed25519", "ecdsa", "rsa"} {
		b, err := os.ReadFile("/etc/ssh/ssh_host_" + n + "_key.pub")
		if err != nil {
			continue
		}
		if k, _, _, _, err := ssh.ParseAuthorizedKey(b); err == nil {
			return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k)))
		}
	}
	return ""
}

// ---- RPC ----

type createReq struct {
	Session  string `json:"session"`
	ReadOnly bool   `json:"read_only"`
	Minutes  int    `json:"minutes,omitempty"`
}
type createResp struct {
	Code    string    `json:"code"` // CODE, or CODE.PIN when the enrollment endpoint is on
	Port    int       `json:"port,omitempty"`
	Expires time.Time `json:"expires"`
}

// redeemReq is the guest's side of the enrollment call.
type redeemReq struct {
	Code   string `json:"code"`
	Guest  string `json:"guest"`
	PubKey string `json:"pubkey"`
}
type sessReq struct {
	Session string `json:"session"`
	Guest   string `json:"guest,omitempty"`
}

func init() {
	svc.Register(svc.Component{
		Name:  "share",
		Order: 50,
		Init: func(d *svc.Deps) error {
			if d.HostKey == nil {
				d.HostKey = sshHostKey
			}
			s := &Service{D: d, Path: d.Path("share", "invites.json")}
			reg(d, s)
			return nil
		},
	})
}

func reg(d *svc.Deps, s *Service) {
	d.RegisterEnroll("share", s.EnrollHandler())
	d.RPC.Register(rpc.Method{Name: "share.create", Perm: model.PermSessions,
		Handler: func(_ context.Context, c rpc.Caller, p json.RawMessage) (any, error) {
			var r createReq
			if err := rpc.Decode(p, &r); err != nil {
				return nil, err
			}
			code, exp, err := s.Create(c.Username, r.Session, r.ReadOnly, time.Duration(r.Minutes)*time.Minute)
			if err != nil {
				return nil, err
			}
			out := createResp{Code: code, Expires: exp}
			if d.EnrollPin != nil {
				if pin, port := d.EnrollPin(); pin != "" {
					out.Code = code + "." + pin
					out.Port = port
				}
			}
			return out, nil
		}})
	d.RPC.Register(rpc.Method{Name: "share.who", Perm: model.PermSessions,
		Handler: func(_ context.Context, c rpc.Caller, p json.RawMessage) (any, error) {
			var r sessReq
			if err := rpc.Decode(p, &r); err != nil {
				return nil, err
			}
			return map[string]any{"guests": s.Who(c.Username, r.Session)}, nil
		}})
	d.RPC.Register(rpc.Method{Name: "share.kick", Perm: model.PermSessions,
		Handler: func(_ context.Context, c rpc.Caller, p json.RawMessage) (any, error) {
			var r sessReq
			if err := rpc.Decode(p, &r); err != nil {
				return nil, err
			}
			return map[string]any{}, s.Kick(c.Username, r.Session, r.Guest)
		}})
	d.RPC.Register(rpc.Method{Name: "share.unshare", Perm: model.PermSessions,
		Handler: func(_ context.Context, c rpc.Caller, p json.RawMessage) (any, error) {
			var r sessReq
			if err := rpc.Decode(p, &r); err != nil {
				return nil, err
			}
			n, err := s.Unshare(c.Username, r.Session)
			return map[string]any{"kicked": n}, err
		}})
}
