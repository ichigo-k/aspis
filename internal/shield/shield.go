// Package shield is the start of Phase 5. For now it only counts failed
// attempts at aspd's own doors (bad invite codes, bad sign-in handles,
// refused sign-ins) and blocks an address at the enrollment endpoint for a
// while when it fails too often. It does not touch the firewall yet and does
// not read sshd logs; that is the rest of Phase 5.
package shield

import (
	"fmt"
	"net/netip"
	"sort"
	"sync"
	"time"
)

// Defaults: 10 failures in 10 minutes block the address for 15 minutes.
const (
	DefaultMax    = 10
	DefaultWindow = 10 * time.Minute
	DefaultBlock  = 15 * time.Minute
	maxTracked    = 8192
)

// Memory is an in-memory failure counter. Safe for concurrent use.
type Memory struct {
	Max    int
	Window time.Duration
	Block  time.Duration
	Now    func() time.Time
	// Exempt reports addresses that must never be blocked (admins' own IPs).
	Exempt func(ip string) bool
	// OnBlock is called (without the lock) when an address gets blocked.
	OnBlock func(ip string, until time.Time)

	mu      sync.Mutex
	fails   map[string][]time.Time
	blocked map[string]Block
}

// Block is one blocked address (an IPv4 address or an IPv6 /64).
type Block struct {
	Addr   string    `json:"addr"`
	Until  time.Time `json:"until"`
	Reason string    `json:"reason"`
	Manual bool      `json:"manual"` // set by an admin, not by the counter
}

// New returns a Memory with the defaults.
func New(now func() time.Time) *Memory {
	return &Memory{Max: DefaultMax, Window: DefaultWindow, Block: DefaultBlock, Now: now}
}

// key groups an IPv6 address by its /64, like the enrollment rate limit.
func key(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil || a.Is4() || a.Is4In6() {
		return ip
	}
	if p, err := a.Prefix(64); err == nil {
		return p.String()
	}
	return ip
}

func isLoopback(ip string) bool {
	a, err := netip.ParseAddr(ip)
	return err == nil && a.IsLoopback()
}

// RecordFailure implements svc.Shield.
func (m *Memory) RecordFailure(ip, _ string) {
	if ip == "" || isLoopback(ip) || (m.Exempt != nil && m.Exempt(ip)) {
		return
	}
	k := key(ip)
	now := m.Now()
	m.mu.Lock()
	if m.fails == nil {
		m.fails, m.blocked = map[string][]time.Time{}, map[string]Block{}
	}
	if len(m.fails) >= maxTracked { // bound memory: drop idle entries
		for a, l := range m.fails {
			if len(l) == 0 || now.Sub(l[len(l)-1]) > m.Window {
				delete(m.fails, a)
			}
		}
	}
	kept := m.fails[k][:0]
	for _, t := range m.fails[k] {
		if now.Sub(t) < m.Window {
			kept = append(kept, t)
		}
	}
	kept = append(kept, now)
	m.fails[k] = kept
	var until time.Time
	if len(kept) >= m.Max {
		until = now.Add(m.Block)
		m.blocked[k] = Block{Addr: k, Until: until, Reason: "too many failed attempts"}
		delete(m.fails, k)
	}
	m.mu.Unlock()
	if !until.IsZero() && m.OnBlock != nil {
		m.OnBlock(ip, until)
	}
}

// Blocked implements svc.Shield.
func (m *Memory) Blocked(ip string) bool {
	k := key(ip)
	now := m.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.blocked[k]
	if ok && !now.Before(b.Until) {
		delete(m.blocked, k)
		return false
	}
	return ok
}

// List returns the addresses blocked now, soonest to end first.
func (m *Memory) List() []Block {
	now := m.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Block{}
	for k, b := range m.blocked {
		if !now.Before(b.Until) {
			delete(m.blocked, k)
			continue
		}
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Until.Before(out[j].Until) })
	return out
}

// BlockNow blocks an address (or its IPv6 /64) by hand for d. Loopback and
// exempt addresses are refused, so an admin cannot lock themselves out.
func (m *Memory) BlockNow(ip string, d time.Duration, reason string) (Block, error) {
	if _, err := netip.ParseAddr(ip); err != nil {
		return Block{}, fmt.Errorf("%q is not an IP address", ip)
	}
	if isLoopback(ip) || (m.Exempt != nil && m.Exempt(ip)) {
		return Block{}, fmt.Errorf("%s may not be blocked (it is this machine or an admin in use)", ip)
	}
	if d <= 0 || d > 365*24*time.Hour {
		return Block{}, fmt.Errorf("block time must be between 1 minute and 365 days")
	}
	k := key(ip)
	b := Block{Addr: k, Until: m.Now().Add(d), Reason: reason, Manual: true}
	m.mu.Lock()
	if m.blocked == nil {
		m.fails, m.blocked = map[string][]time.Time{}, map[string]Block{}
	}
	m.blocked[k] = b
	m.mu.Unlock()
	return b, nil
}

// Unblock lifts a block. addr may be an address or the /64 shown by List.
// It reports whether something was blocked.
func (m *Memory) Unblock(addr string) bool {
	k := addr
	if _, err := netip.ParsePrefix(addr); err != nil {
		k = key(addr)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.blocked[k]
	delete(m.blocked, k)
	delete(m.fails, k)
	return ok
}

// Settings are the counter limits an admin can change.
type Settings struct {
	Max           int `json:"max"`
	WindowMinutes int `json:"window_minutes"`
	BlockMinutes  int `json:"block_minutes"`
}

// Get returns the current limits.
func (m *Memory) Get() Settings {
	m.mu.Lock()
	defer m.mu.Unlock()
	return Settings{Max: m.Max, WindowMinutes: int(m.Window / time.Minute), BlockMinutes: int(m.Block / time.Minute)}
}

// Set checks and applies new limits.
func (m *Memory) Set(s Settings) error {
	if s.Max < 3 || s.Max > 1000 || s.WindowMinutes < 1 || s.WindowMinutes > 1440 || s.BlockMinutes < 1 || s.BlockMinutes > 525600 {
		return fmt.Errorf("limits: failures 3-1000, window 1-1440 minutes, block 1-525600 minutes")
	}
	m.mu.Lock()
	m.Max, m.Window, m.Block = s.Max, time.Duration(s.WindowMinutes)*time.Minute, time.Duration(s.BlockMinutes)*time.Minute
	m.mu.Unlock()
	return nil
}
