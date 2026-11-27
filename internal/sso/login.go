package sso

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"aspis/internal/auditlog"
	"aspis/internal/ca"
	"aspis/internal/members"
	"aspis/internal/model"
	"aspis/internal/rpc"
)

// login is one sign-in in progress. DeviceCode stays here, in memory.
type login struct {
	provider   string
	deviceCode string
	ip         string
	expires    time.Time
	interval   time.Duration
	next       time.Time // earliest time we may ask the provider again
	busy       bool
	started    time.Time
	polled     bool // the client has come back at least once
}

// unpolledLife is how long a handle may sit without its first poll. A real
// client polls within seconds, so a stranger cannot hold a slot for 15 minutes.
const unpolledLife = 2 * time.Minute

// pollBudget bounds one whole login.poll (token, identity, org and team calls).
const pollBudget = 30 * time.Second

// ipKey is the address used for the per-address cap. An IPv6 address counts as
// its /64, because one customer usually owns a whole /64.
func ipKey(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil || a.Is4() || a.Is4In6() {
		return ip
	}
	p, err := a.Prefix(64)
	if err != nil {
		return ip
	}
	return p.String()
}

// StartResult is what login.start returns. It never holds the device code.
type StartResult struct {
	Handle          string `json:"handle"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	Interval        int    `json:"interval"`
	ExpiresIn       int    `json:"expires_in"`
}

// Done is what login.poll returns on success.
type Done struct {
	Status  string     `json:"status"`
	Cert    string     `json:"cert"`
	User    string     `json:"user"`
	Role    model.Role `json:"role"`
	Expires string     `json:"expires"`
	HostKey string     `json:"host_key,omitempty"`
	Server  string     `json:"server"`
}

var errNotSignedIn = rpc.Errorf(rpc.CodeForbidden, "this sign-in is not valid; start again with asp login")

func (s *Service) purgeLocked(now time.Time) {
	for h, p := range s.pending {
		if !now.Before(p.expires) || (!p.polled && !now.Before(p.started.Add(unpolledLife))) {
			delete(s.pending, h)
		}
	}
}

// Start begins a device flow for a stranger.
func (s *Service) Start(ctx context.Context, ip, provider string) (any, error) {
	p := s.Providers[provider]
	cfg, err := s.load()
	if err != nil {
		return nil, rpc.Errorf(rpc.CodeInternal, "internal error")
	}
	if p == nil || !s.configured(cfg, provider) {
		return nil, rpc.Errorf(rpc.CodeForbidden, "sign-in with %s is not set up on this server", provider)
	}
	now := s.D.Time()
	s.mu.Lock()
	s.purgeLocked(now)
	n := 0
	key := ipKey(ip)
	for _, l := range s.pending {
		if l.ip == key {
			n++
		}
	}
	if len(s.pending) >= maxPending || n >= maxPendingPerIP {
		s.mu.Unlock()
		return nil, rpc.Errorf(rpc.CodeForbidden, "too many sign-ins in progress; try again in a few minutes")
	}
	s.mu.Unlock()

	needOrg := false
	for _, e := range cfg.Allow {
		if e.Kind == model.AllowGitHubOrg {
			needOrg = true
		}
	}
	dev, err := p.Start(ctx, cfg.provider(provider).ClientID, needOrg)
	if err != nil {
		return nil, rpc.Errorf(rpc.CodeInternal, "%v", err)
	}
	life := time.Duration(dev.ExpiresIn) * time.Second
	if life <= 0 || life > maxHandleLife {
		life = maxHandleLife
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nil, rpc.Errorf(rpc.CodeInternal, "internal error")
	}
	handle := hex.EncodeToString(b[:])
	iv := time.Duration(dev.Interval) * time.Second
	s.mu.Lock()
	n = 0
	for _, l := range s.pending {
		if l.ip == key {
			n++
		}
	}
	if len(s.pending) >= maxPending || n >= maxPendingPerIP { // another start may have filled it while we waited on the provider
		s.mu.Unlock()
		return nil, rpc.Errorf(rpc.CodeForbidden, "too many sign-ins in progress; try again in a few minutes")
	}
	s.pending[handle] = &login{provider: provider, deviceCode: dev.DeviceCode, ip: key, started: now, expires: now.Add(life), interval: iv, next: now.Add(iv)}
	s.mu.Unlock()
	return StartResult{Handle: handle, UserCode: dev.UserCode, VerificationURI: dev.VerificationURI,
		Interval: dev.Interval, ExpiresIn: int(life / time.Second)}, nil
}

func (s *Service) drop(handle string) {
	s.mu.Lock()
	delete(s.pending, handle)
	s.mu.Unlock()
}

func (s *Service) deny(ip, provider, identity, reason string) error {
	detail := map[string]string{"provider": provider, "reason": reason}
	if identity != "" {
		detail["identity"] = identity
	}
	s.log(auditlog.Event{Type: auditlog.TypeLoginFailed, IP: ip, Detail: detail})
	s.D.RecordFailure(ip, "sign-in refused")
	return rpc.Errorf(rpc.CodeForbidden, "you are not allowed on this server")
}

// Poll asks the provider whether the person finished, and on success issues a certificate.
func (s *Service) Poll(ctx context.Context, ip, handle, pubkey string) (any, error) {
	pubkey = strings.TrimSpace(pubkey)
	pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(pubkey))
	if err != nil || strings.ContainsAny(pubkey, "\r\n") {
		return nil, rpc.Errorf(rpc.CodeInvalid, "bad public key")
	}
	if _, isCert := pub.(*ssh.Certificate); isCert {
		return nil, rpc.Errorf(rpc.CodeInvalid, "send a plain public key, not a certificate")
	}
	pending := map[string]string{"status": "pending"}
	ctx, cancel := context.WithTimeout(ctx, pollBudget)
	defer cancel()

	now := s.D.Time()
	s.mu.Lock()
	s.purgeLocked(now)
	l := s.pending[handle]
	if l == nil {
		s.mu.Unlock()
		s.D.RecordFailure(ip, "bad sign-in handle")
		return nil, errNotSignedIn
	}
	if l.busy || now.Before(l.next) { // too early: do not bother the provider
		s.mu.Unlock()
		return pending, nil
	}
	l.busy = true
	l.polled = true
	l.next = now.Add(l.interval)
	provider, deviceCode := l.provider, l.deviceCode
	s.mu.Unlock()

	release := func(slow bool) {
		s.mu.Lock()
		if cur := s.pending[handle]; cur == l {
			cur.busy = false
			if slow {
				cur.interval += 5 * time.Second
				cur.next = s.D.Time().Add(cur.interval)
			}
		}
		s.mu.Unlock()
	}

	cfg, err := s.load()
	p := s.Providers[provider]
	var secret string
	if err == nil && p != nil && s.D.Secrets != nil && s.configured(cfg, provider) {
		secret, err = s.D.Secrets.Get(secretName(provider))
	} else {
		err = errNotSignedIn
	}
	if err != nil {
		s.drop(handle)
		return nil, rpc.Errorf(rpc.CodeForbidden, "sign-in with %s is not set up on this server", provider)
	}
	token, err := p.Poll(ctx, cfg.provider(provider).ClientID, secret, deviceCode)
	switch err {
	case nil:
	case ErrPending:
		release(false)
		return pending, nil
	case ErrSlowDown:
		release(true)
		return pending, nil
	case ErrDenied, ErrExpired:
		s.drop(handle)
		return nil, s.deny(ip, provider, "", err.Error())
	default:
		release(false)
		return nil, rpc.Errorf(rpc.CodeInternal, "%v", err)
	}
	// The person finished. From here the handle is spent whatever happens.
	s.drop(handle)

	id, err := p.Identity(ctx, token)
	if err != nil {
		return nil, rpc.Errorf(rpc.CodeInternal, "%v", err)
	}
	role, ok, err := s.match(ctx, p, token, provider, id, cfg.Allow)
	if err != nil {
		return nil, rpc.Errorf(rpc.CodeInternal, "%v", err)
	}
	if !ok {
		return nil, s.deny(ip, provider, id.ID, "no allow rule matches")
	}
	return s.issue(ctx, ip, provider, id, role, pub)
}

// match applies the allow list. Default deny. The highest matching role wins.
func (s *Service) match(ctx context.Context, p Provider, token, provider string, id *Identity, allow []model.AllowEntry) (model.Role, bool, error) {
	var best model.Role
	found := false
	take := func(r model.Role) {
		if !found || (r == model.RoleAdmin && best != model.RoleAdmin) {
			best = r
		}
		found = true
	}
	for _, e := range allow {
		if found && best == model.RoleAdmin {
			break
		}
		if e.Role != model.RoleUser && e.Role != model.RoleAdmin {
			continue
		}
		switch {
		case provider == "github" && e.Kind == model.AllowGitHubUser:
			// Match the stable numeric id. A rule without one (older file) never matches.
			if e.ID != "" && id.ID == "github:"+e.ID {
				take(e.Role)
			}
		case provider == "github" && e.Kind == model.AllowGitHubOrg:
			org, team, _ := strings.Cut(e.Value, "/")
			in, err := p.InOrg(ctx, token, id.Login, org, team)
			if err != nil {
				return "", false, err
			}
			if in {
				take(e.Role)
			}
		case provider == "google" && e.Kind == model.AllowGoogleDomain:
			at := strings.LastIndex(id.Login, "@")
			if id.Verified && at >= 0 && id.Login[at+1:] == e.Value && id.Domain == e.Value {
				take(e.Role)
			}
		}
	}
	return best, found, nil
}

// issue finds or creates the member and signs the certificate.
func (s *Service) issue(ctx context.Context, ip, provider string, id *Identity, role model.Role, pub ssh.PublicKey) (any, error) {
	dir, ok := s.D.Directory.(interface {
		EnsureSSO(context.Context, members.SSOLogin) (model.Member, bool, error)
	})
	if !ok || s.D.CA == nil {
		return nil, rpc.Errorf(rpc.CodeInternal, "sign-in is not available on this server")
	}
	var prevIP string
	m, created, err := dir.EnsureSSO(ctx, members.SSOLogin{
		Method: "sso:" + provider, Identity: id.ID, NameHint: id.NameHint, Role: role, IP: ip, PrevIP: &prevIP})
	if err != nil {
		var re *rpc.Error
		if errors.As(err, &re) {
			s.log(auditlog.Event{Type: auditlog.TypeLoginFailed, IP: ip, Detail: map[string]string{
				"provider": provider, "identity": id.ID, "reason": re.Message}})
			s.D.RecordFailure(ip, "sign-in refused")
			return nil, re
		}
		return nil, rpc.Errorf(rpc.CodeInternal, "could not create your account")
	}
	ttl := CertTTL
	if m.ExpiresAt != nil {
		if left := m.ExpiresAt.Sub(s.D.Time()); left < ttl {
			ttl = left
		}
	}
	if ttl <= 0 {
		return nil, rpc.Errorf(rpc.CodeForbidden, "your access has ended; ask an admin")
	}
	cert, err := s.D.CA.Sign(pub, ca.Spec{
		KeyID: "sso:" + provider + ":" + id.ID[strings.Index(id.ID, ":")+1:], Principals: []string{m.Name}, TTL: ttl, PTY: true})
	if err != nil {
		return nil, rpc.Errorf(rpc.CodeInternal, "could not sign the certificate")
	}
	s.log(auditlog.Event{Type: auditlog.TypeLogin, Actor: m.Name, IP: ip, Detail: map[string]string{
		"provider": provider, "identity": id.ID, "role": string(m.Role), "method": "sso", "new": fmt.Sprint(created), "serial": fmt.Sprint(cert.Serial)}})
	if !created && prevIP != "" && prevIP != ip {
		// Someone else could have approved a stranger's device code for this
		// person; a sign-in from a new address is worth a look.
		s.D.Alert(ctx, model.Alert{Kind: model.AlertNewIPLogin, Summary: fmt.Sprintf("%s signed in from a new address %s (was %s)", m.Name, ip, prevIP)})
	}
	if created {
		s.D.Alert(ctx, model.Alert{Kind: model.AlertMemberEnrolled, Summary: fmt.Sprintf("%s joined as %s (%s)", m.Name, m.Role, m.Method)})
		if m.Role == model.RoleAdmin {
			s.D.Alert(ctx, model.Alert{Kind: model.AlertRoleAdmin, Summary: m.Name + " is now an admin"})
		}
	}
	hk := ""
	if s.D.HostKey != nil {
		hk = s.D.HostKey()
	}
	return Done{Status: "ok", Cert: strings.TrimSpace(string(ssh.MarshalAuthorizedKey(cert))), User: m.Name, Role: m.Role,
		Expires: time.Unix(int64(cert.ValidBefore), 0).UTC().Format(time.RFC3339), HostKey: hk, Server: s.D.ServerName}, nil
}
