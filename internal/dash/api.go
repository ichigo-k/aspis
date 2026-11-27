package dash

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"aspis/internal/auditlog"
	"aspis/internal/model"
	"aspis/internal/rpc"
	"aspis/internal/shield"
	"aspis/internal/store"
)

// Version is shown on the overview. aspd sets it from its own version.
var Version = "dev"

// tailBytes is how much of the end of the activity log the dashboard reads.
// shortcut: a fixed tail; add an index or rotation when logs grow past this.
const tailBytes = 4 << 20

// events reads the newest events (up to the tail size), newest first.
func (s *Server) events(keep func(auditlog.Event) bool) ([]auditlog.Event, error) {
	f, err := os.Open(s.D.Path("activity.log"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var r io.Reader = f
	if fi, err := f.Stat(); err == nil && fi.Size() > tailBytes {
		if _, err := f.Seek(fi.Size()-tailBytes, io.SeekStart); err != nil {
			return nil, err
		}
		b, err := io.ReadAll(f)
		if err != nil {
			return nil, err
		}
		if i := bytes.IndexByte(b, '\n'); i >= 0 { // skip the cut first line
			b = b[i+1:]
		}
		r = bytes.NewReader(b)
	}
	ev, err := auditlog.Read(r, keep)
	if err != nil {
		return nil, err
	}
	for i, j := 0, len(ev)-1; i < j; i, j = i+1, j-1 {
		ev[i], ev[j] = ev[j], ev[i]
	}
	return ev, nil
}

func isFailure(e auditlog.Event) bool {
	return e.Type == auditlog.TypeLoginFailed || e.Type == auditlog.TypeEnrollFail
}

// ownerAccount reports whether name is root or a configured owner. Only an
// owner may act on an owner's sessions.
func (s *Server) ownerAccount(name string) bool {
	if name == "root" {
		return true
	}
	for _, o := range s.D.Owners {
		if o == name {
			return true
		}
	}
	return false
}

func (s *Server) shield() (*shield.Memory, error) {
	m, ok := s.D.Shield.(*shield.Memory)
	if !ok {
		return nil, rpc.Errorf(rpc.CodeInternal, "Shield is not running on this server")
	}
	return m, nil
}

type hourBucket struct {
	Hour   time.Time `json:"hour"`
	SignIn int       `json:"sign_in"`
	Codes  int       `json:"codes"`
}

type source struct {
	IP      string `json:"ip"`
	Count   int    `json:"count"`
	Blocked bool   `json:"blocked"`
}

func (s *Server) overview() (map[string]any, error) {
	now := s.now()
	since := now.Add(-48 * time.Hour)
	ev, err := s.events(func(e auditlog.Event) bool { return e.Time.After(since) })
	if err != nil {
		return nil, err
	}
	start := now.Truncate(time.Hour).Add(-47 * time.Hour)
	hours := make([]hourBucket, 48)
	for i := range hours {
		hours[i].Hour = start.Add(time.Duration(i) * time.Hour)
	}
	byIP := map[string]int{}
	fails24, alerts, cmds := 0, []auditlog.Event{}, []auditlog.Event{}
	for _, e := range ev {
		switch {
		case isFailure(e):
			if i := int(e.Time.Sub(start) / time.Hour); i >= 0 && i < 48 {
				if e.Type == auditlog.TypeEnrollFail || strings.Contains(e.Detail["reason"], "code") {
					hours[i].Codes++
				} else {
					hours[i].SignIn++
				}
			}
			if now.Sub(e.Time) <= 24*time.Hour {
				fails24++
				if e.IP != "" {
					byIP[e.IP]++
				}
			}
		case e.Type == auditlog.TypeAlert && len(alerts) < 6:
			alerts = append(alerts, e)
		case e.Type == auditlog.TypeCommand && len(cmds) < 3:
			cmds = append(cmds, e)
		}
	}
	var blocks []shield.Block
	if m, err := s.shield(); err == nil {
		blocks = m.List()
	}
	isBlocked := func(ip string) bool { return s.D.Shield != nil && s.D.Shield.Blocked(ip) }
	sources := []source{}
	for ip, n := range byIP {
		sources = append(sources, source{IP: ip, Count: n, Blocked: isBlocked(ip)})
	}
	sort.Slice(sources, func(i, j int) bool { return sources[i].Count > sources[j].Count })
	if len(sources) > 5 {
		sources = sources[:5]
	}

	sessions, people := 0, map[string]bool{}
	if s.D.Sessions != nil {
		if l, err := s.D.Sessions.List(""); err == nil {
			sessions = len(l)
			for _, x := range l {
				if x.Attached > 0 {
					people[x.Owner] = true
				}
				for _, g := range s.D.Sessions.Guests(x.Owner, x.Name) {
					people["guest:"+g] = true
				}
			}
		}
	}
	members, invites := s.counts()
	host, _ := os.Hostname()
	return map[string]any{
		"server": s.D.ServerName, "host": host, "os": osName(), "arch": runtime.GOARCH, "version": Version,
		"system": readStats(), "sessions": sessions, "people_now": len(people),
		"members": members, "invites": invites, "blocked": len(blocks),
		"failed_24h": fails24, "hours": hours, "sources": sources, "alerts": alerts, "commands": cmds,
		"now": now.UTC(),
	}, nil
}

// counts reads member and invite totals through the members RPC, so the
// numbers match what the Members page shows.
func (s *Server) counts() (int, int) {
	var m struct {
		Members []json.RawMessage `json:"members"`
	}
	var i struct {
		Invites []json.RawMessage `json:"invites"`
	}
	sys := rpc.Caller{Username: "aspd", Owner: true, Role: model.RoleAdmin}
	if r := s.D.RPC.Handle(context.Background(), sys, rpc.Request{Method: "members.list"}); r.Error == nil {
		_ = json.Unmarshal(r.Result, &m)
	}
	if r := s.D.RPC.Handle(context.Background(), sys, rpc.Request{Method: "members.invites"}); r.Error == nil {
		_ = json.Unmarshal(r.Result, &i)
	}
	return len(m.Members), len(i.Invites)
}

type sessionRow struct {
	model.SessionInfo
	Guests []string `json:"guests"`
	Mine   bool     `json:"mine"`
	Locked bool     `json:"locked"` // an owner's session the caller may not touch
}

func (s *Server) sessionList(c rpc.Caller) ([]sessionRow, error) {
	if s.D.Sessions == nil {
		return []sessionRow{}, nil
	}
	l, err := s.D.Sessions.List("")
	if err != nil {
		return nil, err
	}
	out := []sessionRow{}
	for _, x := range l {
		g := s.D.Sessions.Guests(x.Owner, x.Name)
		if g == nil {
			g = []string{}
		}
		x.Shared = len(g) > 0
		out = append(out, sessionRow{SessionInfo: x, Guests: g, Mine: x.Owner == c.Username,
			Locked: s.ownerAccount(x.Owner) && !c.Owner && x.Owner != c.Username})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created.After(out[j].Created) })
	return out, nil
}

type target struct {
	Owner   string `json:"owner"`
	Session string `json:"session"`
	Guest   string `json:"guest,omitempty"`
}

func (s *Server) mayTouch(c rpc.Caller, owner string) error {
	if owner == "" {
		return rpc.Errorf(rpc.CodeInvalid, "owner is required")
	}
	if s.ownerAccount(owner) && !c.Owner && owner != c.Username {
		return rpc.Errorf(rpc.CodeForbidden, "only a server owner can change an owner's sessions")
	}
	if s.D.Sessions == nil {
		return rpc.Errorf(rpc.CodeNotFound, "sessions are not available")
	}
	return nil
}

func (s *Server) settings() map[string]any {
	out := map[string]any{"dashboard_port": s.Port}
	var ec struct {
		Disabled bool `json:"disabled"`
		Port     int  `json:"port"`
	}
	_ = store.Load(s.D.Path("enroll.json"), &ec)
	out["enroll"] = map[string]any{"enabled": !ec.Disabled, "port": ec.Port}
	if m, err := s.shield(); err == nil {
		out["shield"] = m.Get()
	}
	_, mailErr := s.D.GetMailer()
	out["mail_configured"] = mailErr == nil
	return out
}

func osName() string {
	if b, err := os.ReadFile("/etc/os-release"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if v, ok := strings.CutPrefix(l, "PRETTY_NAME="); ok {
				return strings.Trim(v, `"`)
			}
		}
	}
	return runtime.GOOS
}

func decode[T any](p json.RawMessage) (T, error) {
	var v T
	err := rpc.Decode(p, &v)
	return v, err
}

func (s *Server) audit(c rpc.Caller, typ string, detail map[string]string) {
	s.log(auditlog.Event{Time: s.now().UTC(), Type: typ, Actor: c.Username, Detail: detail})
}

// register installs the dashboard's own RPC methods. They are ordinary RPC
// methods with permissions, so the command line could use them too.
func (s *Server) register() {
	reg := func(name string, perm model.Permission, h rpc.HandlerFunc) {
		s.D.RPC.Register(rpc.Method{Name: name, Perm: perm, Handler: h})
	}
	reg("dash.open", model.PermDashboard, func(_ context.Context, c rpc.Caller, _ json.RawMessage) (any, error) {
		t, err := s.Open(c)
		if err != nil {
			return nil, err
		}
		return map[string]any{"token": t, "port": s.Port, "expires_in": int(tokenLife / time.Second)}, nil
	})
	reg("dash.overview", model.PermDashboard, func(context.Context, rpc.Caller, json.RawMessage) (any, error) {
		return s.overview()
	})
	reg("dash.sessions", model.PermDashboard, func(_ context.Context, c rpc.Caller, _ json.RawMessage) (any, error) {
		l, err := s.sessionList(c)
		return map[string]any{"sessions": l}, err
	})
	reg("dash.kick", model.PermDashboard, func(_ context.Context, c rpc.Caller, p json.RawMessage) (any, error) {
		t, err := decode[target](p)
		if err != nil {
			return nil, err
		}
		if err := s.mayTouch(c, t.Owner); err != nil {
			return nil, err
		}
		if err := s.D.Sessions.KickGuest(t.Owner, t.Session, t.Guest); err != nil {
			return nil, rpc.Errorf(rpc.CodeNotFound, "%v", err)
		}
		s.audit(c, auditlog.TypeKick, map[string]string{"owner": t.Owner, "session": t.Session, "guest": t.Guest, "via": "dashboard"})
		return map[string]any{}, nil
	})
	reg("dash.unshare", model.PermDashboard, func(_ context.Context, c rpc.Caller, p json.RawMessage) (any, error) {
		t, err := decode[target](p)
		if err != nil {
			return nil, err
		}
		if err := s.mayTouch(c, t.Owner); err != nil {
			return nil, err
		}
		n := 0
		for _, g := range s.D.Sessions.Guests(t.Owner, t.Session) {
			if s.D.Sessions.KickGuest(t.Owner, t.Session, g) == nil {
				n++
			}
		}
		if o, ok := s.D.Sessions.(interface {
			SetGuestsOpen(string, string, bool) error
		}); ok {
			_ = o.SetGuestsOpen(t.Owner, t.Session, false)
		}
		s.audit(c, auditlog.TypeUnshare, map[string]string{"owner": t.Owner, "session": t.Session, "kicked": fmt.Sprint(n), "via": "dashboard"})
		return map[string]any{"kicked": n}, nil
	})
	reg("dash.end_session", model.PermDashboard, func(_ context.Context, c rpc.Caller, p json.RawMessage) (any, error) {
		t, err := decode[target](p)
		if err != nil {
			return nil, err
		}
		if err := s.mayTouch(c, t.Owner); err != nil {
			return nil, err
		}
		k, ok := s.D.Sessions.(interface{ Kill(string, string) error })
		if !ok {
			return nil, rpc.Errorf(rpc.CodeInternal, "ending sessions is not available")
		}
		if err := k.Kill(t.Owner, t.Session); err != nil {
			return nil, rpc.Errorf(rpc.CodeNotFound, "%v", err)
		}
		s.audit(c, auditlog.TypeKick, map[string]string{"owner": t.Owner, "session": t.Session, "action": "end", "via": "dashboard"})
		return map[string]any{}, nil
	})
	reg("dash.activity", model.PermDashboard, func(_ context.Context, _ rpc.Caller, p json.RawMessage) (any, error) {
		q, err := decode[struct {
			Kind  string `json:"kind"`
			Limit int    `json:"limit"`
		}](p)
		if err != nil {
			return nil, err
		}
		if q.Limit <= 0 || q.Limit > 500 {
			q.Limit = 200
		}
		match := map[string]func(auditlog.Event) bool{
			"":         func(auditlog.Event) bool { return true },
			"logins":   func(e auditlog.Event) bool { return e.Type == auditlog.TypeLogin || isFailure(e) },
			"commands": func(e auditlog.Event) bool { return e.Type == auditlog.TypeCommand },
			"shares": func(e auditlog.Event) bool {
				return e.Type == auditlog.TypeShare || e.Type == auditlog.TypeJoin || e.Type == auditlog.TypeKick || e.Type == auditlog.TypeUnshare
			},
			"members": func(e auditlog.Event) bool {
				return e.Type == auditlog.TypeEnroll || e.Type == auditlog.TypeInvite || e.Type == auditlog.TypeRoleChange || e.Type == auditlog.TypeRevoke || e.Type == auditlog.TypeExpire
			},
			"shield": func(e auditlog.Event) bool {
				return e.Type == auditlog.TypeBlock || e.Type == auditlog.TypeUnblock || isFailure(e)
			},
		}[q.Kind]
		if match == nil {
			return nil, rpc.Errorf(rpc.CodeInvalid, "unknown kind %q", q.Kind)
		}
		ev, err := s.events(match)
		if len(ev) > q.Limit {
			ev = ev[:q.Limit]
		}
		if ev == nil {
			ev = []auditlog.Event{}
		}
		return map[string]any{"events": ev}, err
	})
	reg("dash.alerts", model.PermDashboard, func(context.Context, rpc.Caller, json.RawMessage) (any, error) {
		ev, err := s.events(func(e auditlog.Event) bool { return e.Type == auditlog.TypeAlert })
		if len(ev) > 200 {
			ev = ev[:200]
		}
		if ev == nil {
			ev = []auditlog.Event{}
		}
		return map[string]any{"alerts": ev}, err
	})
	reg("dash.blocked", model.PermShield, func(context.Context, rpc.Caller, json.RawMessage) (any, error) {
		m, err := s.shield()
		if err != nil {
			return nil, err
		}
		return map[string]any{"blocked": m.List(), "limits": m.Get()}, nil
	})
	reg("dash.block", model.PermShield, func(ctx context.Context, c rpc.Caller, p json.RawMessage) (any, error) {
		q, err := decode[struct {
			IP      string `json:"ip"`
			Minutes int    `json:"minutes"`
			Reason  string `json:"reason"`
		}](p)
		if err != nil {
			return nil, err
		}
		m, err := s.shield()
		if err != nil {
			return nil, err
		}
		reason := strings.TrimSpace(q.Reason)
		if len(reason) > 120 {
			reason = reason[:120]
		}
		if reason == "" {
			reason = "blocked by " + c.Username
		}
		b, err := m.BlockNow(strings.TrimSpace(q.IP), time.Duration(q.Minutes)*time.Minute, reason)
		if err != nil {
			return nil, rpc.Errorf(rpc.CodeInvalid, "%v", err)
		}
		s.audit(c, auditlog.TypeBlock, map[string]string{"addr": b.Addr, "until": b.Until.UTC().Format(time.RFC3339), "reason": reason})
		return b, nil
	})
	reg("dash.unblock", model.PermShield, func(_ context.Context, c rpc.Caller, p json.RawMessage) (any, error) {
		q, err := decode[struct {
			Addr string `json:"addr"`
		}](p)
		if err != nil {
			return nil, err
		}
		m, err := s.shield()
		if err != nil {
			return nil, err
		}
		if !m.Unblock(strings.TrimSpace(q.Addr)) {
			return nil, rpc.Errorf(rpc.CodeNotFound, "%s is not blocked", q.Addr)
		}
		s.audit(c, auditlog.TypeUnblock, map[string]string{"addr": q.Addr})
		return map[string]any{}, nil
	})
	reg("dash.keys", model.PermMembers, func(context.Context, rpc.Caller, json.RawMessage) (any, error) {
		since := s.now().Add(-24 * time.Hour)
		ev, err := s.events(func(e auditlog.Event) bool {
			return e.Time.After(since) && ((e.Type == auditlog.TypeLogin && e.Detail["method"] == "sso") ||
				(e.Type == auditlog.TypeShare && e.Detail["action"] == "join"))
		})
		if ev == nil {
			ev = []auditlog.Event{}
		}
		return map[string]any{"certificates": ev, "keys": s.memberKeys()}, err
	})
	reg("dash.settings", model.PermSettings, func(context.Context, rpc.Caller, json.RawMessage) (any, error) {
		return s.settings(), nil
	})
	reg("dash.shield_limits", model.PermSettings, func(_ context.Context, c rpc.Caller, p json.RawMessage) (any, error) {
		q, err := decode[shield.Settings](p)
		if err != nil {
			return nil, err
		}
		m, err := s.shield()
		if err != nil {
			return nil, err
		}
		if err := m.Set(q); err != nil {
			return nil, rpc.Errorf(rpc.CodeInvalid, "%v", err)
		}
		if err := store.Save(s.D.Path("shield.json"), q); err != nil {
			return nil, rpc.Errorf(rpc.CodeInternal, "saved for now, but could not write shield.json")
		}
		s.audit(c, auditlog.TypeSettings, map[string]string{"setting": "shield_limits", "max": fmt.Sprint(q.Max),
			"window_minutes": fmt.Sprint(q.WindowMinutes), "block_minutes": fmt.Sprint(q.BlockMinutes)})
		return m.Get(), nil
	})
	reg("dash.enroll", model.PermSettings, func(_ context.Context, c rpc.Caller, p json.RawMessage) (any, error) {
		q, err := decode[struct {
			Enabled bool `json:"enabled"`
		}](p)
		if err != nil {
			return nil, err
		}
		err = store.Update(s.D.Path("enroll.json"), func(m *map[string]any) error {
			if *m == nil {
				*m = map[string]any{}
			}
			if q.Enabled {
				delete(*m, "disabled")
			} else {
				(*m)["disabled"] = true
			}
			return nil
		})
		if err != nil {
			return nil, rpc.Errorf(rpc.CodeInternal, "could not save enroll.json")
		}
		s.audit(c, auditlog.TypeSettings, map[string]string{"setting": "enroll", "enabled": fmt.Sprint(q.Enabled)})
		return map[string]any{"restart_needed": true}, nil
	})
}

type keyRow struct {
	Member      string     `json:"member"`
	Role        model.Role `json:"role"`
	Method      string     `json:"method"`
	Type        string     `json:"type"`
	Fingerprint string     `json:"fingerprint"`
	Comment     string     `json:"comment,omitempty"`
}

// memberKeys lists each member's login keys by fingerprint. Public keys are
// not secret, but the page shows only the fingerprint, which is what people compare.
func (s *Server) memberKeys() []keyRow {
	out := []keyRow{}
	if s.D.Directory == nil {
		return out
	}
	var l struct {
		Members []model.Member `json:"members"`
	}
	sys := rpc.Caller{Username: "aspd", Owner: true, Role: model.RoleAdmin}
	if r := s.D.RPC.Handle(context.Background(), sys, rpc.Request{Method: "members.list"}); r.Error != nil || json.Unmarshal(r.Result, &l) != nil {
		return out
	}
	for _, pm := range l.Members {
		m, ok := s.D.Directory.Lookup(pm.Name)
		if !ok {
			continue
		}
		for _, k := range m.Keys {
			pub, comment, _, _, err := ssh.ParseAuthorizedKey([]byte(k))
			if err != nil {
				continue
			}
			out = append(out, keyRow{Member: m.Name, Role: m.Role, Method: m.Method, Type: pub.Type(), Fingerprint: ssh.FingerprintSHA256(pub), Comment: comment})
		}
	}
	return out
}
