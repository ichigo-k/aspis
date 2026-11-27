// Package model holds the plain data types shared by every Aspis component.
// It must not import any other aspis package.
package model

import (
	"fmt"
	"strings"
	"time"
)

// Role is a whole-server access level (Phase 3).
type Role string

const (
	RoleUser  Role = "user"  // own shell, no sudo
	RoleAdmin Role = "admin" // sudo, dashboard, Shield, invite/revoke
)

// ParseRole accepts "user" or "admin" (case-insensitive). Empty means user.
func ParseRole(s string) (Role, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "user":
		return RoleUser, nil
	case "admin":
		return RoleAdmin, nil
	}
	return "", fmt.Errorf("unknown role %q (want user or admin)", s)
}

// Permission is a capability checked by aspd before acting on a request.
type Permission string

const (
	PermShell     Permission = "shell"     // own login + own sessions
	PermSessions  Permission = "sessions"  // manage own sessions, share them
	PermSudo      Permission = "sudo"      // member of the sudo group
	PermDashboard Permission = "dashboard" // open the dashboard
	PermShield    Permission = "shield"    // block/unblock, thresholds, audit
	PermMembers   Permission = "members"   // invite, revoke, change roles, allow list
	PermSettings  Permission = "settings"  // SSO, mail, alert, enrollment settings
)

var rolePerms = map[Role]map[Permission]bool{
	RoleUser: {PermShell: true, PermSessions: true},
	RoleAdmin: {PermShell: true, PermSessions: true, PermSudo: true, PermDashboard: true,
		PermShield: true, PermMembers: true, PermSettings: true},
}

// Can reports whether the role grants p. Unknown roles grant nothing (default deny).
func (r Role) Can(p Permission) bool { return rolePerms[r][p] }

// Member is a person with their own login on a server.
type Member struct {
	Name      string     `json:"name"` // unique handle, also the unix user name
	Role      Role       `json:"role"`
	Method    string     `json:"method"`   // "github-keys", "sso:github", "sso:google", "email", "owner"
	Identity  string     `json:"identity"` // "github:alice", "alice@example.com", ...
	Keys      []string   `json:"keys"`     // authorized_keys lines (public keys only)
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	LastLogin *time.Time `json:"last_login,omitempty"`
	LastIP    string     `json:"last_ip,omitempty"`
}

// Expired reports whether the grant has an expiry that has passed.
func (m Member) Expired(now time.Time) bool { return m.ExpiresAt != nil && !now.Before(*m.ExpiresAt) }

// AllowKind is the kind of an SSO allow-list entry.
type AllowKind string

const (
	AllowGitHubUser   AllowKind = "github"        // github:<user>
	AllowGitHubOrg    AllowKind = "github-org"    // github-org:<org>[/<team>]
	AllowGoogleDomain AllowKind = "google-domain" // google:@<domain>
)

// AllowEntry is one SSO allow-list rule. Default deny: no match, no access.
type AllowEntry struct {
	Kind  AllowKind `json:"kind"`
	Value string    `json:"value"` // "alice", "acme/ops", "example.com"
	// ID is the stable GitHub numeric user id for a github:<user> rule. Logins
	// can be renamed or reused, so the rule matches on this, never on Value.
	ID   string `json:"id,omitempty"`
	Role Role   `json:"role"`
}

// BlockEntry is a firewall block managed by Shield.
type BlockEntry struct {
	CIDR      string     `json:"cidr"` // single IPs are stored as /32 or /128
	Reason    string     `json:"reason"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	Auto      bool       `json:"auto"`    // set by brute-force protection
	Strikes   int        `json:"strikes"` // escalation counter for repeat offenders
}

// SessionInfo describes a persistent shell session kept by aspd.
type SessionInfo struct {
	Name     string    `json:"name"`
	Owner    string    `json:"owner"`
	Created  time.Time `json:"created"`
	Attached int       `json:"attached"` // number of attached clients
	Shared   bool      `json:"shared"`
}

// AlertKind enumerates the events that raise alerts (Phase 5).
type AlertKind string

const (
	AlertNewIPLogin     AlertKind = "login_new_ip"
	AlertRootLogin      AlertKind = "root_login"
	AlertFailedBurst    AlertKind = "failed_burst"
	AlertKeyAdded       AlertKind = "key_added"
	AlertMemberEnrolled AlertKind = "member_enrolled"
	AlertRoleAdmin      AlertKind = "role_admin"
	AlertTest           AlertKind = "test"
)

// Alert is a security notification. Fields must never contain secrets.
type Alert struct {
	Kind    AlertKind         `json:"kind"`
	Time    time.Time         `json:"time"`
	Server  string            `json:"server"`
	Summary string            `json:"summary"`
	Fields  map[string]string `json:"fields,omitempty"`
}
