// Package enroll is aspd's enrollment endpoint: a small HTTPS server whose only
// job is to take an invite code and a public key and hand back what the invite
// allows. People who redeem a code have no login yet, so this is the one door
// that is open to strangers. It is kept narrow on purpose:
//
//   - TLS 1.3 only, with aspd's own self-signed certificate. The invite code
//     carries the certificate's fingerprint and the client pins it, so there
//     is no CA and no man in the middle.
//   - One route, POST /v1/enroll, with a small body and short timeouts.
//   - A per-address rate limit, and addresses Shield has blocked are refused.
//   - What a code is worth is decided by the handler that owns that kind of
//     invite (svc.Deps.RegisterEnroll), not here.
package enroll

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base32"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"aspis/internal/rpc"
	"aspis/internal/store"
	"aspis/internal/svc"
)

// DefaultPort is the endpoint's TCP port unless configured.
const DefaultPort = 7443

// Config is state/enroll.json. A missing file means the defaults.
type Config struct {
	Disabled bool   `json:"disabled,omitempty"`
	Port     int    `json:"port,omitempty"`
	Listen   string `json:"listen,omitempty"` // host part only; empty means all addresses
}

func (c Config) port() int {
	if c.Port > 0 {
		return c.Port
	}
	return DefaultPort
}

const (
	maxBody    = 16 << 10
	rateWindow = time.Minute
	rateMax    = 12 // requests per address per window
	// A signed-in-to-be person polls every few seconds. A poll that carries a
	// handle is limited per handle by the sso service, so it gets its own,
	// larger budget and cannot be starved by (or starve) the other kinds.
	rateMaxPoll = 60
)

// addrKey is the address used for rate limits: an IPv6 address counts as its
// /64, so rotating through a block of addresses does not dodge the limit.
func addrKey(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil || a.Is4() || a.Is4In6() {
		return ip
	}
	if p, err := a.Prefix(64); err == nil {
		return p.String()
	}
	return ip
}

// Pin is the short form of a certificate fingerprint carried inside invite
// codes: the first 80 bits of SHA-256 of the certificate, in base32.
func Pin(certDER []byte) string {
	sum := sha256.Sum256(certDER)
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(sum[:10])
}

// FormatPin groups a pin for people: ABCD-EFGH-IJKL-MNOP.
func FormatPin(p string) string {
	var parts []string
	for len(p) > 4 {
		parts = append(parts, p[:4])
		p = p[4:]
	}
	return strings.Join(append(parts, p), "-")
}

// CleanPin undoes FormatPin and case.
func CleanPin(s string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(s), "-", ""))
}

// Server is the endpoint.
type Server struct {
	D    *svc.Deps
	Cfg  Config
	Cert tls.Certificate
	pin  string

	mu    sync.Mutex
	seen  map[string][]time.Time
	swept time.Time
	now   func() time.Time
}

// New loads or creates the certificate under dir.
func New(d *svc.Deps, cfg Config, dir string) (*Server, error) {
	cert, err := loadOrCreateCert(dir)
	if err != nil {
		return nil, err
	}
	return &Server{D: d, Cfg: cfg, Cert: cert, pin: Pin(cert.Certificate[0]), seen: map[string][]time.Time{}, now: time.Now}, nil
}

// Pin returns this server's pin.
func (s *Server) Pin() string { return s.pin }

func loadOrCreateCert(dir string) (tls.Certificate, error) {
	certPath, keyPath := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	c, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err == nil {
		return c, nil
	}
	// Make a new certificate only when there is none. A damaged or unreadable
	// pair would change the pin and break every remembered pin, so stop instead.
	if !errors.Is(err, fs.ErrNotExist) {
		return tls.Certificate{}, fmt.Errorf("enrollment certificate is unreadable (%v); fix or remove %s and %s on purpose", err, certPath, keyPath)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return tls.Certificate{}, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
	host, _ := os.Hostname()
	tpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "aspd enrollment " + host},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(10, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, err
	}
	kb, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return tls.Certificate{}, err
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}), 0o600); err != nil {
		return tls.Certificate{}, err
	}
	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		return tls.Certificate{}, err
	}
	return tls.LoadX509KeyPair(certPath, keyPath)
}

type envelope struct {
	Result any        `json:"result,omitempty"`
	Error  *rpc.Error `json:"error,omitempty"`
}

func reply(w http.ResponseWriter, status int, e envelope) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(e)
}

func (s *Server) allow(ip string, max int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	cut := now.Add(-rateWindow)
	kept := s.seen[ip][:0]
	for _, t := range s.seen[ip] {
		if t.After(cut) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= max {
		s.seen[ip] = kept
		return false
	}
	s.seen[ip] = append(kept, now)
	// Drop idle addresses at most once a window, so a flood from many
	// addresses cannot make every request scan the whole table.
	if now.Sub(s.swept) >= rateWindow {
		s.swept = now
		for k, v := range s.seen {
			if len(v) == 0 || !v[len(v)-1].After(cut) {
				delete(s.seen, k)
			}
		}
	}
	return true
}

// Handler is the endpoint's only route.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/enroll", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			reply(w, http.StatusMethodNotAllowed, envelope{Error: rpc.Errorf(rpc.CodeInvalid, "POST only")})
			return
		}
		ip, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			ip = r.RemoteAddr
		}
		if s.D.Shield != nil && s.D.Shield.Blocked(ip) {
			reply(w, http.StatusForbidden, envelope{Error: rpc.Errorf(rpc.CodeForbidden, "blocked")})
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
		if err != nil {
			reply(w, http.StatusRequestEntityTooLarge, envelope{Error: rpc.Errorf(rpc.CodeInvalid, "request too large")})
			return
		}
		var req svc.EnrollRequest
		if err := json.Unmarshal(body, &req); err != nil || req.Kind == "" {
			reply(w, http.StatusBadRequest, envelope{Error: rpc.Errorf(rpc.CodeInvalid, "bad request")})
			return
		}
		bucket, limit := addrKey(ip), rateMax
		if req.Kind == "login.poll" {
			bucket, limit = bucket+"|poll", rateMaxPoll
		}
		if !s.allow(bucket, limit) {
			reply(w, http.StatusTooManyRequests, envelope{Error: rpc.Errorf(rpc.CodeForbidden, "too many requests; wait a minute")})
			return
		}
		req.IP = ip
		res, ok, err := s.D.Enroll(r.Context(), req)
		if !ok {
			reply(w, http.StatusNotFound, envelope{Error: rpc.Errorf(rpc.CodeNotFound, "unknown kind")})
			return
		}
		if err != nil {
			var re *rpc.Error
			if !errors.As(err, &re) {
				re = rpc.Errorf(rpc.CodeInternal, "internal error")
			}
			status := http.StatusBadRequest
			switch re.Code {
			case rpc.CodeForbidden:
				status = http.StatusForbidden
			case rpc.CodeNotFound:
				status = http.StatusNotFound
			case rpc.CodeInternal:
				status = http.StatusInternalServerError
			}
			reply(w, status, envelope{Error: re})
			return
		}
		reply(w, http.StatusOK, envelope{Result: res})
	})
	return mux
}

// Serve runs on ln until ctx ends.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      45 * time.Second, // a sign-in makes several provider calls (30 s budget)
		IdleTimeout:       10 * time.Second,
		MaxHeaderBytes:    8 << 10,
		TLSConfig:         &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{s.Cert}},
	}
	go func() { <-ctx.Done(); _ = srv.Close() }()
	err := srv.Serve(tls.NewListener(ln, srv.TLSConfig))
	if errors.Is(err, http.ErrServerClosed) || ctx.Err() != nil {
		return nil
	}
	return err
}

func init() {
	var srv *Server
	svc.Register(svc.Component{
		Name:  "enroll",
		Order: 40,
		Init: func(d *svc.Deps) error {
			var cfg Config
			if err := store.Load(d.Path("enroll.json"), &cfg); err != nil {
				return err
			}
			if cfg.Disabled {
				return nil
			}
			s, err := New(d, cfg, d.Path("enroll"))
			if err != nil {
				return fmt.Errorf("enroll: %w", err)
			}
			srv = s
			d.EnrollPin = func() (string, int) { return s.pin, cfg.port() }
			return nil
		},
		Run: func(ctx context.Context, d *svc.Deps) error {
			if srv == nil {
				return nil
			}
			ln, err := net.Listen("tcp", net.JoinHostPort(srv.Cfg.Listen, fmt.Sprint(srv.Cfg.port())))
			if err != nil {
				return err
			}
			return srv.Serve(ctx, ln)
		},
	})
}
