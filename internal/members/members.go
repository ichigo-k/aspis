// Package members is Phase 3: people with their own login on the server.
//
// A member is a unix account that aspd creates and controls through one narrow
// interface (Accounts). Members come from a GitHub key invite or from a
// one-time code redeemed at the enrollment endpoint (`asp accept`). Roles are
// user and admin. Any grant can expire, and revoking takes effect at once.
//
// Default deny: a unix user that is not a current member has no role.
package members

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
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"aspis/internal/auditlog"
	"aspis/internal/model"
	"aspis/internal/rpc"
	"aspis/internal/store"
	"aspis/internal/svc"
)

// CodeTTL is how long an emailed/shared invite code works.
const CodeTTL = 48 * time.Hour

// Accounts is everything members needs from the operating system.
type Accounts interface {
	// Exists reports whether a unix account with that name exists.
	Exists(name string) bool
	// Ensure creates the account if needed and makes keys its only login keys.
	// admin adds or removes sudo rights. It must refuse any account it did not create.
	Ensure(name string, keys []string, admin bool) error
	// Disable removes the login keys, locks the account and ends its processes.
	Disable(name string) error
}

// FetchKeys returns the public keys GitHub lists for a user (authorized_keys lines).
type FetchKeys func(ctx context.Context, user string) ([]string, error)

type invite struct {
	ID      string     `json:"id"`
	Hash    string     `json:"hash"`
	Who     string     `json:"who"` // email the owner typed
	Name    string     `json:"name"`
	Role    model.Role `json:"role"`
	For     int64      `json:"for_seconds,omitempty"` // access length after accepting; 0 = no expiry
	By      string     `json:"by"`
	Expires time.Time  `json:"expires"`
}

type state struct {
	Members []model.Member `json:"members"`
	Invites []invite       `json:"invites"`
	// Denied lists identities that were revoked or ran out of time. Sign-in
	// refuses them even when an org or domain rule still matches, until an
	// admin lifts the ban (members.undeny) or invites them again.
	Denied []string `json:"denied,omitempty"`
}

// maxMembers stops a wide rule (a big org, a whole domain, plus-addresses)
// from creating unix accounts without limit.
const maxMembers = 500

// Service holds the members logic.
type Service struct {
	D        *svc.Deps
	Path     string
	Accounts Accounts
	Fetch    FetchKeys
	// FetchID returns the stable numeric GitHub id of a login. GitHub key
	// invites are recorded under that id, never under the login name.
	FetchID func(ctx context.Context, login string) (string, error)
}

var (
	nameRe   = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
	githubRe = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,37}[A-Za-z0-9])?$`)
	emailRe  = regexp.MustCompile(`^[^\s@<>"',;]{1,64}@[A-Za-z0-9.-]{1,190}\.[A-Za-z]{2,}$`)
	junkRe   = regexp.MustCompile(`[^a-z0-9_-]+`)
)

// reserved names can never become members even if no such account exists yet.
var reserved = map[string]bool{
	"root": true, "admin": true, "administrator": true, "daemon": true, "bin": true, "sys": true,
	"nobody": true, "sshd": true, "aspd": true, "guest": true, "sudo": true, "wheel": true,
	"postgres": true, "mysql": true, "www-data": true, "git": true, "ubuntu": true, "debian": true, "ec2-user": true,
	"ftp": true, "mail": true, "man": true, "news": true, "uucp": true, "proxy": true, "backup": true, "operator": true,
	"adm": true, "docker": true, "deploy": true, "ansible": true, "jenkins": true, "redis": true, "mongodb": true,
	"nginx": true, "apache": true, "systemd-network": true, "messagebus": true, "polkitd": true,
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

func hashCode(code string) string {
	sum := sha256.Sum256([]byte(normalize(code)))
	return hex.EncodeToString(sum[:])
}

func normalize(c string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(c), "-", ""))
}

func newCode() (string, error) {
	b := make([]byte, 15) // 120 bits: these codes live for days
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	s := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b) // 24 chars
	var parts []string
	for len(s) > 0 {
		parts = append(parts, s[:4])
		s = s[4:]
	}
	return strings.Join(parts, "-"), nil
}

func newID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// pickName turns a hint into a free, valid unix name.
func (s *Service) pickName(st *state, hint string) (string, error) {
	base := junkRe.ReplaceAllString(strings.ToLower(hint), "-")
	base = strings.Trim(base, "-_")
	if base == "" || base[0] < 'a' || base[0] > 'z' {
		base = "u" + base
	}
	if len(base) > 28 {
		base = base[:28]
	}
	for i := 0; i < 100; i++ {
		n := base
		if i > 0 {
			n = fmt.Sprintf("%s%d", base, i+1)
		}
		if !nameRe.MatchString(n) || reserved[n] || containsStr(s.D.Owners, n) {
			continue
		}
		taken := s.Accounts.Exists(n)
		if nt, ok := s.Accounts.(interface{ NameTaken(string) bool }); ok && nt.NameTaken(n) {
			taken = true
		}
		for _, m := range st.Members {
			if m.Name == n {
				taken = true
			}
		}
		for _, v := range st.Invites {
			if v.Name == n {
				taken = true
			}
		}
		if !taken {
			return n, nil
		}
	}
	return "", rpc.Errorf(rpc.CodeInvalid, "could not find a free account name for %q", hint)
}

// ParseFor reads "7d", "12h", "90m" (days, hours or minutes). "" means no expiry.
func ParseFor(s string) (time.Duration, error) {
	if s == "" {
		return 0, nil
	}
	m := regexp.MustCompile(`^([0-9]{1,4})([dhm])$`).FindStringSubmatch(s)
	if m == nil {
		return 0, fmt.Errorf("bad time %q (examples: 7d, 12h, 90m)", s)
	}
	var n int
	fmt.Sscan(m[1], &n)
	unit := map[string]time.Duration{"d": 24 * time.Hour, "h": time.Hour, "m": time.Minute}[m[2]]
	d := time.Duration(n) * unit
	if d <= 0 || d > 3650*24*time.Hour {
		return 0, fmt.Errorf("bad time %q", s)
	}
	return d, nil
}

// InviteResult is what an invite gives back.
type InviteResult struct {
	Code   string        `json:"code,omitempty"`   // email invites: the one-time code
	Member *model.Member `json:"member,omitempty"` // github invites: the member, already active
}

func parseKeys(lines []string) ([]string, error) {
	var out []string
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(l))
		if err != nil {
			continue // GitHub may list key types we do not support; skip them
		}
		out = append(out, strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub)))) // drops any options
	}
	if len(out) == 0 {
		return nil, rpc.Errorf(rpc.CodeInvalid, "no usable public keys")
	}
	return out, nil
}

// Invite adds a person. who is "github:<user>" or an email address.
func (s *Service) Invite(ctx context.Context, c rpc.Caller, who string, role model.Role, grant time.Duration) (*InviteResult, error) {
	if role == "" {
		role = model.RoleUser
	}
	if role == model.RoleAdmin && !c.Owner {
		return nil, rpc.Errorf(rpc.CodeForbidden, "only the server owner can make an admin")
	}
	var res *InviteResult
	switch {
	case strings.HasPrefix(who, "github:"):
		user := strings.TrimPrefix(who, "github:")
		if !githubRe.MatchString(user) {
			return nil, rpc.Errorf(rpc.CodeInvalid, "bad GitHub name")
		}
		if s.Fetch == nil {
			return nil, rpc.Errorf(rpc.CodeInternal, "GitHub lookup is not available")
		}
		if s.FetchID == nil {
			return nil, rpc.Errorf(rpc.CodeInternal, "GitHub lookup is not available")
		}
		ghID, err := s.FetchID(ctx, user)
		if err != nil {
			return nil, rpc.Errorf(rpc.CodeNotFound, "could not look up github:%s: %v", user, err)
		}
		lines, err := s.Fetch(ctx, user)
		if err != nil {
			return nil, rpc.Errorf(rpc.CodeNotFound, "could not read keys for github:%s: %v", user, err)
		}
		keys, err := parseKeys(lines)
		if err != nil {
			return nil, err
		}
		var m model.Member
		err = store.Update(s.Path, func(st *state) error {
			if len(st.Members) >= maxMembers {
				return rpc.Errorf(rpc.CodeInvalid, "too many members")
			}
			// An explicit invite lifts an earlier ban on this person.
			st.Denied = withoutStr(st.Denied, "github:"+ghID)
			name, err := s.pickName(st, user)
			if err != nil {
				return err
			}
			m = model.Member{Name: name, Role: role, Method: "github-keys", Identity: "github:" + ghID, Keys: keys, CreatedAt: s.now().UTC()}
			if grant > 0 {
				t := s.now().Add(grant).UTC()
				m.ExpiresAt = &t
			}
			if err := s.Accounts.Ensure(m.Name, m.Keys, role == model.RoleAdmin); err != nil {
				return err
			}
			st.Members = append(st.Members, m)
			return nil
		})
		if err != nil {
			return nil, err
		}
		s.afterAdd(ctx, m, c.Username, "invite")
		pm := publicMember(m)
		res = &InviteResult{Member: &pm}
	case strings.Contains(who, "@"):
		who = strings.ToLower(strings.TrimSpace(who))
		// A colon would let an email pose as "google:..." or "github:..." in the identity field.
		if !emailRe.MatchString(who) || strings.Contains(strings.SplitN(who, "@", 2)[0], ":") {
			return nil, rpc.Errorf(rpc.CodeInvalid, "that does not look like an email address")
		}
		code, err := newCode()
		if err != nil {
			return nil, err
		}
		inv := invite{ID: newID(), Hash: hashCode(code), Who: who, Role: role, For: int64(grant / time.Second), By: c.Username, Expires: s.now().Add(CodeTTL)}
		err = store.Update(s.Path, func(st *state) error {
			st.Invites = pruneInvites(st.Invites, s.now())
			name, err := s.pickName(st, strings.SplitN(who, "@", 2)[0])
			if err != nil {
				return err
			}
			inv.Name = name
			st.Invites = append(st.Invites, inv)
			return nil
		})
		if err != nil {
			return nil, err
		}
		s.log(auditlog.Event{Type: auditlog.TypeInvite, Actor: c.Username, Detail: map[string]string{
			"id": inv.ID, "who": who, "role": string(role), "expires": inv.Expires.UTC().Format(time.RFC3339)}})
		res = &InviteResult{Code: code}
	default:
		return nil, rpc.Errorf(rpc.CodeInvalid, "invite github:<name> or an email address")
	}
	return res, nil
}

func pruneInvites(in []invite, now time.Time) []invite {
	out := in[:0]
	for _, i := range in {
		if now.Before(i.Expires) {
			out = append(out, i)
		}
	}
	return out
}

func publicMember(m model.Member) model.Member {
	m.Keys = nil
	return m
}

func (s *Service) afterAdd(ctx context.Context, m model.Member, actor, how string) {
	s.log(auditlog.Event{Type: auditlog.TypeEnroll, Actor: actor, Detail: map[string]string{
		"member": m.Name, "role": string(m.Role), "method": m.Method, "how": how}})
	s.log(auditlog.Event{Type: auditlog.TypeKeyAdded, Actor: actor, Detail: map[string]string{"member": m.Name, "keys": fmt.Sprint(len(m.Keys))}})
	s.D.Alert(ctx, model.Alert{Kind: model.AlertMemberEnrolled, Summary: fmt.Sprintf("%s joined as %s (%s)", m.Name, m.Role, m.Method)})
	if m.Role == model.RoleAdmin {
		s.D.Alert(ctx, model.Alert{Kind: model.AlertRoleAdmin, Summary: m.Name + " is now an admin"})
	}
}

// ErrBadCode is the one answer for a wrong, used or expired code.
var ErrBadCode = rpc.Errorf(rpc.CodeForbidden, "invalid or expired invite code")

// Accepted is what a new member gets back.
type Accepted struct {
	User      string     `json:"user"`
	Role      model.Role `json:"role"`
	Server    string     `json:"server"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	HostKey   string     `json:"host_key,omitempty"`
}

// Accept redeems a code with the invitee's public key (and only that).
func (s *Service) Accept(ctx context.Context, code string, pubKey []byte, ip string) (*Accepted, error) {
	pub, _, _, _, err := ssh.ParseAuthorizedKey(pubKey)
	if err != nil {
		return nil, rpc.Errorf(rpc.CodeInvalid, "bad public key")
	}
	if _, isCert := pub.(*ssh.Certificate); isCert {
		return nil, rpc.Errorf(rpc.CodeInvalid, "send a plain public key, not a certificate")
	}
	want := hashCode(code)
	var m model.Member
	found := false
	err = store.Update(s.Path, func(st *state) error {
		st.Invites = pruneInvites(st.Invites, s.now())
		for i, inv := range st.Invites {
			if subtle.ConstantTimeCompare([]byte(inv.Hash), []byte(want)) != 1 {
				continue
			}
			m = model.Member{
				Name: inv.Name, Role: inv.Role, Method: "email", Identity: "email:" + inv.Who,
				Keys: []string{strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub)))}, CreatedAt: s.now().UTC(),
			}
			if inv.For > 0 {
				t := s.now().Add(time.Duration(inv.For) * time.Second).UTC()
				m.ExpiresAt = &t
			}
			if len(st.Members) >= maxMembers {
				return rpc.Errorf(rpc.CodeInvalid, "too many members")
			}
			// Create the account first: if that fails nothing is saved and the code stays valid.
			if err := s.Accounts.Ensure(m.Name, m.Keys, m.Role == model.RoleAdmin); err != nil {
				return err
			}
			st.Invites = append(st.Invites[:i], st.Invites[i+1:]...) // single use
			st.Members = append(st.Members, m)
			found = true
			return nil
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !found {
		s.D.RecordFailure(ip, "bad invite code")
		s.log(auditlog.Event{Type: auditlog.TypeEnrollFail, IP: ip, Detail: map[string]string{"reason": "bad invite code"}})
		return nil, ErrBadCode
	}
	s.afterAdd(ctx, m, m.Name, "accept")
	hk := ""
	if s.D.HostKey != nil {
		hk = s.D.HostKey()
	}
	return &Accepted{User: m.Name, Role: m.Role, Server: s.D.ServerName, ExpiresAt: m.ExpiresAt, HostKey: hk}, nil
}

// List returns current members without their keys.
func (s *Service) List() ([]model.Member, error) {
	var st state
	if err := store.Load(s.Path, &st); err != nil {
		return nil, err
	}
	out := make([]model.Member, 0, len(st.Members))
	for _, m := range st.Members {
		out = append(out, publicMember(m))
	}
	return out, nil
}

// SetRole changes a member's role. Only an owner may grant or remove admin.
func (s *Service) SetRole(ctx context.Context, c rpc.Caller, name string, role model.Role) error {
	if (role == model.RoleAdmin) && !c.Owner {
		return rpc.Errorf(rpc.CodeForbidden, "only the server owner can make an admin")
	}
	var m model.Member
	err := store.Update(s.Path, func(st *state) error {
		for i := range st.Members {
			if st.Members[i].Name != name {
				continue
			}
			if st.Members[i].Role == model.RoleAdmin && !c.Owner {
				return rpc.Errorf(rpc.CodeForbidden, "only the server owner can change an admin")
			}
			if err := s.Accounts.Ensure(name, st.Members[i].Keys, role == model.RoleAdmin); err != nil {
				return err
			}
			st.Members[i].Role = role
			m = st.Members[i]
			return nil
		}
		return rpc.Errorf(rpc.CodeNotFound, "no member %q", name)
	})
	if err != nil {
		return err
	}
	s.log(auditlog.Event{Type: auditlog.TypeRoleChange, Actor: c.Username, Detail: map[string]string{"member": name, "role": string(role)}})
	if role == model.RoleAdmin {
		s.D.Alert(ctx, model.Alert{Kind: model.AlertRoleAdmin, Summary: m.Name + " is now an admin"})
	}
	return nil
}

// Revoke removes a member's access at once.
func (s *Service) Revoke(c rpc.Caller, name string) error {
	return s.remove(c.Username, name, auditlog.TypeRevoke, c.Owner)
}

func (s *Service) remove(actor, name, evt string, byOwner bool) error {
	err := store.Update(s.Path, func(st *state) error {
		for i, m := range st.Members {
			if m.Name != name {
				continue
			}
			if m.Role == model.RoleAdmin && !byOwner {
				return rpc.Errorf(rpc.CodeForbidden, "only the server owner can remove an admin")
			}
			if err := s.Accounts.Disable(name); err != nil {
				return err
			}
			if m.Identity != "" && !containsStr(st.Denied, m.Identity) {
				st.Denied = append(st.Denied, m.Identity)
			}
			st.Members = append(st.Members[:i], st.Members[i+1:]...)
			return nil
		}
		return rpc.Errorf(rpc.CodeNotFound, "no member %q", name)
	})
	if err != nil {
		return err
	}
	s.log(auditlog.Event{Type: evt, Actor: actor, Detail: map[string]string{"member": name}})
	return nil
}

// Sweep removes members whose grant has ended. It returns the names removed.
func (s *Service) Sweep() []string {
	var st state
	if err := store.Load(s.Path, &st); err != nil {
		return nil
	}
	var gone []string
	for _, m := range st.Members {
		if m.Expired(s.now()) {
			if s.remove("aspd", m.Name, auditlog.TypeExpire, true) == nil {
				gone = append(gone, m.Name)
			}
		}
	}
	return gone
}

// Lookup implements svc.Directory. Expired members get no role.
func (s *Service) Lookup(username string) (*model.Member, bool) {
	var st state
	if err := store.Load(s.Path, &st); err != nil {
		return nil, false
	}
	for _, m := range st.Members {
		if m.Name == username {
			if m.Expired(s.now()) {
				return nil, false
			}
			c := m
			return &c, true
		}
	}
	return nil, false
}

// CanLogin says whether sshd may accept a certificate for the unix user name.
// `aspd principals` (sshd AuthorizedPrincipalsCommand) asks it at every login,
// so a revoked or expired member is refused even with a certificate that has
// not run out yet. Accounts aspd did not create (the owner, for shared-session
// certificates) are not its to judge and pass. For an account aspd made, any
// doubt means no: a missing or unreadable file, a member that is gone or expired.
func CanLogin(stateDir, name string, now time.Time) bool {
	// The state dir must exist, or sshd was pointed at the wrong place.
	if fi, err := os.Stat(stateDir); err != nil || !fi.IsDir() {
		return false
	}
	createdPath := filepath.Join(stateDir, "members", "created.json")
	var made createdState
	if store.Load(createdPath, &made) != nil {
		return false
	}
	// store.Load treats a missing file as empty. If created.json is gone while
	// members.json is there, the list of aspd accounts was lost: refuse everyone
	// rather than let every account through.
	if _, err := os.Stat(createdPath); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return false
		}
		if _, err := os.Stat(filepath.Join(stateDir, "members", "members.json")); !errors.Is(err, fs.ErrNotExist) {
			return false
		}
	}
	ours := false
	for _, n := range made.Names {
		if n == name {
			ours = true
		}
	}
	if !ours {
		return true
	}
	var st state
	if store.Load(filepath.Join(stateDir, "members", "members.json"), &st) != nil {
		return false
	}
	for _, m := range st.Members {
		if m.Name == name {
			return !m.Expired(now)
		}
	}
	return false
}

// AdminIPs is empty until login tracking exists (Shield).
func (s *Service) AdminIPs() []string { return nil }

var _ svc.Directory = (*Service)(nil)

// ---- RPC and component ----

type inviteReq struct {
	Who  string `json:"who"`
	Role string `json:"role,omitempty"`
	For  string `json:"for,omitempty"`
}
type nameReq struct {
	Name string `json:"name"`
	Role string `json:"role,omitempty"`
}
type acceptReq struct {
	Code   string `json:"code"`
	PubKey string `json:"pubkey"`
}

// NewService builds a Service (tests and the component both use it).
func NewService(d *svc.Deps, path string, a Accounts, f FetchKeys) *Service {
	return &Service{D: d, Path: path, Accounts: a, Fetch: f, FetchID: GitHubUserID}
}

// Register installs the RPC methods, the enrollment handler and the directory.
func (s *Service) Register() {
	d := s.D
	d.Directory = s
	s.registerInvites()
	d.RegisterEnroll("accept", func(ctx context.Context, r svc.EnrollRequest) (any, error) {
		var q acceptReq
		if err := json.Unmarshal(r.Params, &q); err != nil {
			return nil, rpc.Errorf(rpc.CodeInvalid, "bad request")
		}
		return s.Accept(ctx, q.Code, []byte(q.PubKey), r.IP)
	})
	d.RPC.Register(rpc.Method{Name: "members.list", Perm: model.PermMembers,
		Handler: func(context.Context, rpc.Caller, json.RawMessage) (any, error) {
			l, err := s.List()
			den, _ := s.Denied()
			return map[string]any{"members": l, "denied": den}, err
		}})
	d.RPC.Register(rpc.Method{Name: "members.invite", Perm: model.PermMembers,
		Handler: func(ctx context.Context, c rpc.Caller, p json.RawMessage) (any, error) {
			var r inviteReq
			if err := rpc.Decode(p, &r); err != nil {
				return nil, err
			}
			role, err := model.ParseRole(r.Role)
			if err != nil {
				return nil, rpc.Errorf(rpc.CodeInvalid, "%v", err)
			}
			g, err := ParseFor(r.For)
			if err != nil {
				return nil, rpc.Errorf(rpc.CodeInvalid, "%v", err)
			}
			res, err := s.Invite(ctx, c, r.Who, role, g)
			if err != nil {
				return nil, err
			}
			out := map[string]any{"member": res.Member}
			if res.Code != "" {
				out["code"] = res.Code
				if d.EnrollPin != nil {
					if pin, port := d.EnrollPin(); pin != "" {
						out["code"] = res.Code + "." + pin
						out["port"] = port
					}
				}
			}
			return out, nil
		}})
	d.RPC.Register(rpc.Method{Name: "members.role", Perm: model.PermMembers,
		Handler: func(ctx context.Context, c rpc.Caller, p json.RawMessage) (any, error) {
			var r nameReq
			if err := rpc.Decode(p, &r); err != nil {
				return nil, err
			}
			role, err := model.ParseRole(r.Role)
			if err != nil || r.Role == "" {
				return nil, rpc.Errorf(rpc.CodeInvalid, "role must be user or admin")
			}
			return map[string]any{}, s.SetRole(ctx, c, r.Name, role)
		}})
	d.RPC.Register(rpc.Method{Name: "members.revoke", Perm: model.PermMembers,
		Handler: func(_ context.Context, c rpc.Caller, p json.RawMessage) (any, error) {
			var r nameReq
			if err := rpc.Decode(p, &r); err != nil {
				return nil, err
			}
			return map[string]any{}, s.Revoke(c, r.Name)
		}})
	d.RPC.Register(rpc.Method{Name: "members.undeny", Perm: model.PermMembers,
		Handler: func(_ context.Context, c rpc.Caller, p json.RawMessage) (any, error) {
			var r nameReq
			if err := rpc.Decode(p, &r); err != nil {
				return nil, err
			}
			return map[string]any{}, s.Undeny(c, r.Name)
		}})
}

// Denied lists the identities that sign-in refuses after a revoke or expiry.
func (s *Service) Denied() ([]string, error) {
	var st state
	if err := store.Load(s.Path, &st); err != nil {
		return nil, err
	}
	return append([]string{}, st.Denied...), nil
}

// Undeny lets a revoked or expired identity sign in again (the allow list still decides).
func (s *Service) Undeny(c rpc.Caller, identity string) error {
	err := store.Update(s.Path, func(st *state) error {
		if !containsStr(st.Denied, identity) {
			return rpc.Errorf(rpc.CodeNotFound, "that identity is not on the ban list")
		}
		st.Denied = withoutStr(st.Denied, identity)
		return nil
	})
	if err != nil {
		return err
	}
	s.log(auditlog.Event{Type: auditlog.TypeSettings, Actor: c.Username, Detail: map[string]string{"setting": "undeny", "identity": identity}})
	return nil
}

func init() {
	var svcInst *Service
	svc.Register(svc.Component{
		Name:  "members",
		Order: 10,
		Init: func(d *svc.Deps) error {
			svcInst = NewService(d, d.Path("members", "members.json"), unixAccounts{Path: d.Path("members", "created.json"), KeysDir: KeysDir}, githubKeys)
			svcInst.Register()
			return nil
		},
		Run: func(ctx context.Context, d *svc.Deps) error {
			t := time.NewTicker(time.Minute)
			defer t.Stop()
			for {
				svcInst.Sweep()
				select {
				case <-ctx.Done():
					return nil
				case <-t.C:
				}
			}
		},
	})
}

func containsStr(l []string, v string) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

func withoutStr(l []string, v string) []string {
	out := l[:0:0]
	for _, x := range l {
		if x != v {
			out = append(out, x)
		}
	}
	return out
}
