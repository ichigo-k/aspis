package cli

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"golang.org/x/term"

	"aspis/internal/enroll"
	"aspis/internal/rpc"
	"aspis/internal/sshconfig"
)

// Phase 3, sign-in with GitHub or Google.
//
//	asp configure <server> [github|google] [--client-id X] [--secret-stdin]
//	asp allow <server> <rule> [--role user|admin] | --list | --remove <rule>
//	asp login <host> [--provider github|google] [--pin PIN] [--enroll-port N] [-p N]
//
// configure and allow call aspd over ssh (sso.*, allow.*). login talks to the
// pinned enrollment endpoint (login.start, login.poll), then runs ssh with the
// short-lived certificate it gets back.
func init() {
	const g = "3 Server access"
	Register(&Command{Name: "configure", Usage: "<server> [github|google] [--client-id X] [--secret-stdin]",
		Summary: "set up sign-in on a server", Group: g, Run: runConfigure})
	Register(&Command{Name: "allow", Usage: "<server> <rule> [--role user|admin] | --list | --remove <rule>",
		Summary: "say who may sign in", Group: g, Run: runAllow})
	Register(&Command{Name: "login", Usage: "<host> [--provider github|google] [--pin <PIN>] [--enroll-port N] [-p <ssh port>]",
		Summary: "sign in with GitHub or Google", Group: g, Run: runLogin})
}

func validProvider(p string) bool { return p == "github" || p == "google" }

// ---- configure -------------------------------------------------------------

type ssoConfigureParams struct {
	Provider     string `json:"provider"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
}

type ssoStatus struct {
	Providers []struct {
		Provider   string `json:"provider"`
		Configured bool   `json:"configured"`
	} `json:"providers"`
}

const maxSecretLen = 4096

var clientIDRe = regexp.MustCompile(`^[A-Za-z0-9._~+/=:-]{1,256}$`)

func runConfigure(env *Env, args []string) error {
	var pos []string
	var clientID string
	secretStdin := false
	for i := 0; i < len(args); i++ {
		switch a := args[i]; a {
		case "--client-id":
			i++
			if i >= len(args) {
				return ErrUsage
			}
			clientID = args[i]
		case "--secret-stdin":
			secretStdin = true
		default:
			if strings.HasPrefix(a, "-") {
				// --secret=..., --client-secret and the like are refused on purpose:
				// a secret in the arguments would show up in process lists and history.
				return ErrUsage
			}
			pos = append(pos, a)
		}
	}
	if len(pos) < 1 || len(pos) > 2 {
		return ErrUsage
	}
	server := pos[0]
	if _, err := store(env).Get(server); err != nil {
		return fmt.Errorf("%w (see `asp ls`)", err)
	}
	if len(pos) == 1 {
		if clientID != "" || secretStdin {
			return ErrUsage
		}
		var st ssoStatus
		if err := rpc.Call(env.Context(), env.Runner(), server, "sso.status", struct{}{}, &st); err != nil {
			return err
		}
		if len(st.Providers) == 0 {
			fmt.Fprintln(env.Stdout, "no sign-in providers on this server")
		}
		for _, p := range st.Providers {
			state := "not configured"
			if p.Configured {
				state = "configured"
			}
			fmt.Fprintf(env.Stdout, "%s: %s\n", p.Provider, state)
		}
		return nil
	}
	provider := pos[1]
	if !validProvider(provider) {
		return fmt.Errorf("unknown provider %q (use github or google)", provider)
	}
	if clientID != "" && !clientIDRe.MatchString(clientID) {
		return fmt.Errorf("that client id looks wrong")
	}

	in := bufio.NewReader(stdinOf(env))
	if clientID == "" {
		fmt.Fprint(env.Stderr, "Client ID: ")
		line, err := readLine(in)
		if err != nil {
			return fmt.Errorf("no client id given")
		}
		clientID = line
		if !clientIDRe.MatchString(clientID) {
			return fmt.Errorf("that client id looks wrong")
		}
	}
	secret, err := readSecret(env, in, secretStdin)
	if err != nil {
		return err
	}
	err = rpc.Call(env.Context(), env.Runner(), server, "sso.configure",
		ssoConfigureParams{Provider: provider, ClientID: clientID, ClientSecret: secret}, nil)
	secret = ""
	if err != nil {
		return err
	}
	fmt.Fprintf(env.Stdout, "%s sign-in is set up on %s.\n", provider, server)
	fmt.Fprintf(env.Stdout, "Setup hint: create a %s OAuth app with device flow enabled, then use its client id and secret.\n", providerName(provider))
	return nil
}

func providerName(p string) string {
	if p == "github" {
		return "GitHub"
	}
	return "Google"
}

func stdinOf(env *Env) io.Reader {
	if env.Stdin != nil {
		return env.Stdin
	}
	return strings.NewReader("")
}

func readLine(in *bufio.Reader) (string, error) {
	line, err := in.ReadString('\n')
	if err != nil && (err != io.EOF || line == "") {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

// readSecret reads the client secret without echo on a terminal, or as one
// line from stdin otherwise (or when --secret-stdin is given).
func readSecret(env *Env, in *bufio.Reader, forceLine bool) (string, error) {
	var s string
	if f, ok := env.Stdin.(*os.File); ok && !forceLine && term.IsTerminal(int(f.Fd())) {
		fmt.Fprint(env.Stderr, "Client secret (hidden): ")
		b, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(env.Stderr)
		if err != nil {
			return "", fmt.Errorf("could not read the secret: %w", err)
		}
		s = strings.TrimSpace(string(b))
	} else {
		line, err := readLine(in)
		if err != nil {
			return "", fmt.Errorf("no client secret given on stdin")
		}
		s = line
	}
	if s == "" {
		return "", fmt.Errorf("the client secret is empty")
	}
	if len(s) > maxSecretLen {
		return "", fmt.Errorf("the client secret is too long")
	}
	return s, nil
}

// ---- allow -----------------------------------------------------------------

var (
	ghNameRe   = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$`)
	ghTeamRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,99}$`)
	googleDomR = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,62})(?:\.[A-Za-z0-9](?:[A-Za-z0-9-]{0,62}))+$`)
)

// checkRule checks the shape of a rule. The server is the authority; this only
// gives a clear error early.
func checkRule(rule string) error {
	kind, val, ok := strings.Cut(rule, ":")
	if !ok || val == "" {
		return fmt.Errorf("bad rule %q: use github:<user>, github-org:<org>[/<team>] or google:@<domain>", rule)
	}
	switch kind {
	case "github":
		if !ghNameRe.MatchString(val) {
			return fmt.Errorf("bad rule %q: %q is not a GitHub user name", rule, val)
		}
	case "github-org":
		org, team, hasTeam := strings.Cut(val, "/")
		if !ghNameRe.MatchString(org) {
			return fmt.Errorf("bad rule %q: %q is not a GitHub organization", rule, org)
		}
		if hasTeam && !ghTeamRe.MatchString(team) {
			return fmt.Errorf("bad rule %q: %q is not a team name", rule, team)
		}
	case "google":
		dom, ok := strings.CutPrefix(val, "@")
		if !ok || !googleDomR.MatchString(dom) {
			return fmt.Errorf("bad rule %q: use google:@<domain>, like google:@example.com", rule)
		}
	default:
		return fmt.Errorf("bad rule %q: unknown kind %q (github, github-org, google)", rule, kind)
	}
	return nil
}

func runAllow(env *Env, args []string) error {
	var pos []string
	role, remove := "user", ""
	list := false
	for i := 0; i < len(args); i++ {
		switch a := args[i]; a {
		case "--list":
			list = true
		case "--remove":
			i++
			if i >= len(args) {
				return ErrUsage
			}
			remove = args[i]
		case "--role":
			i++
			if i >= len(args) {
				return ErrUsage
			}
			role = args[i]
		default:
			if strings.HasPrefix(a, "-") {
				return ErrUsage
			}
			pos = append(pos, a)
		}
	}
	if role != "user" && role != "admin" {
		return fmt.Errorf("bad role %q (use user or admin)", role)
	}
	roleGiven := false
	for _, a := range args {
		if a == "--role" {
			roleGiven = true
		}
	}
	mode := 0
	for _, b := range []bool{list, remove != "", len(pos) == 2} {
		if b {
			mode++
		}
	}
	if len(pos) < 1 || mode != 1 || len(pos) > 2 || (roleGiven && (list || remove != "")) {
		return ErrUsage
	}
	server := pos[0]
	if _, err := store(env).Get(server); err != nil {
		return fmt.Errorf("%w (see `asp ls`)", err)
	}
	ctx, r := env.Context(), env.Runner()
	switch {
	case list:
		var out struct {
			Entries []struct {
				Kind  string `json:"kind"`
				Value string `json:"value"`
				Role  string `json:"role"`
			} `json:"entries"`
		}
		if err := rpc.Call(ctx, r, server, "allow.list", struct{}{}, &out); err != nil {
			return err
		}
		if len(out.Entries) == 0 {
			fmt.Fprintln(env.Stdout, "no allow rules yet. Add one with: asp allow <server> <rule>")
			return nil
		}
		tw := tabwriter.NewWriter(env.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "KIND\tVALUE\tROLE")
		for _, e := range out.Entries {
			fmt.Fprintf(tw, "%s\t%s\t%s\n", e.Kind, e.Value, e.Role)
		}
		return tw.Flush()
	case remove != "":
		if err := checkRule(remove); err != nil {
			return err
		}
		if err := rpc.Call(ctx, r, server, "allow.remove", map[string]string{"rule": remove}, nil); err != nil {
			return err
		}
		fmt.Fprintf(env.Stdout, "removed rule %s\n", remove)
	default:
		if err := checkRule(pos[1]); err != nil {
			return err
		}
		if err := rpc.Call(ctx, r, server, "allow.add", map[string]string{"rule": pos[1], "role": role}, nil); err != nil {
			return err
		}
		fmt.Fprintf(env.Stdout, "allowed %s as %s\n", pos[1], role)
		if !strings.HasPrefix(pos[1], "github:") {
			fmt.Fprintln(env.Stdout, "note: everyone this rule matches, now or later, can sign in and get their own account.")
		}
	}
	return nil
}

// ---- login -----------------------------------------------------------------

const (
	minPoll        = 2 * time.Second
	rateLimitWait  = 20 * time.Second
	defaultExpires = 600
	maxExpires     = 1800
	maxPollErrors  = 3
)

type loginStart struct {
	Handle          string `json:"handle"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	Interval        int    `json:"interval"`
	ExpiresIn       int    `json:"expires_in"`
}

type loginPoll struct {
	Status  string `json:"status"`
	Cert    string `json:"cert"`
	User    string `json:"user"`
	Role    string `json:"role"`
	HostKey string `json:"host_key"`
	Server  string `json:"server"`
}

func runLogin(env *Env, args []string) error {
	var pos []string
	provider, pinArg := "github", ""
	enrollPort, sshPort := enroll.DefaultPort, 22
	for i := 0; i < len(args); i++ {
		a := args[i]
		next := func() (string, bool) {
			if i+1 >= len(args) {
				return "", false
			}
			i++
			return args[i], true
		}
		switch a {
		case "--provider", "--pin", "--enroll-port", "-p":
			v, ok := next()
			if !ok {
				return ErrUsage
			}
			switch a {
			case "--provider":
				provider = v
			case "--pin":
				pinArg = v
			default:
				n, err := strconv.Atoi(v)
				if err != nil || n < 1 || n > 65535 {
					return fmt.Errorf("bad port %q", v)
				}
				if a == "-p" {
					sshPort = n
				} else {
					enrollPort = n
				}
			}
		default:
			if strings.HasPrefix(a, "-") {
				return ErrUsage
			}
			pos = append(pos, a)
		}
	}
	if len(pos) != 1 {
		return ErrUsage
	}
	host := pos[0]
	if _, h, err := sshconfig.ParseTarget(host); err != nil || h != host {
		return fmt.Errorf("bad host %q", host)
	}
	if !validProvider(provider) {
		return fmt.Errorf("unknown provider %q (use github or google)", provider)
	}
	addr := fmt.Sprintf("%s:%d", host, enrollPort)

	pin, remembered, err := choosePin(env, addr, pinArg)
	if err != nil {
		return err
	}

	var st loginStart
	if err := enroll.Post(env.Context(), addr, pin, "login.start", map[string]string{"provider": provider}, &st); err != nil {
		return enrollFailure(addr, remembered, "could not start sign-in", err)
	}
	if st.Handle == "" || st.UserCode == "" || st.VerificationURI == "" {
		return fmt.Errorf("the server sent an incomplete answer")
	}
	// The pinned connection worked, so this pin is the right one for this server.
	if !remembered {
		if err := rememberPin(env, addr, pin); err != nil {
			fmt.Fprintf(env.Stderr, "note: could not remember the pin: %v\n", err)
		}
	}
	fmt.Fprintf(env.Stdout, "Open %s and enter code %s\n", printable(st.VerificationURI), printable(st.UserCode))
	fmt.Fprintln(env.Stdout, "Waiting for you to approve...")

	dir, err := os.MkdirTemp("", "asp-login-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := os.Chmod(dir, 0o700); err != nil && runtime.GOOS != "windows" {
		return err
	}
	keyPath := filepath.Join(dir, "id")
	pubLine, err := writeGuestKey(keyPath)
	if err != nil {
		return err
	}

	res, err := pollLogin(env, addr, pin, st, pubLine)
	if err != nil {
		return enrollFailure(addr, remembered, "sign-in failed", err)
	}
	if res.Cert == "" || res.User == "" {
		return fmt.Errorf("the server sent an incomplete answer")
	}
	// The user name goes in front of the host on the ssh command line.
	if u, _, err := sshconfig.ParseTarget(res.User + "@" + host); err != nil || u != res.User {
		return fmt.Errorf("the server sent a user name asp will not use")
	}
	certPath := keyPath + "-cert.pub"
	if err := os.WriteFile(certPath, []byte(res.Cert+"\n"), 0o600); err != nil {
		return err
	}

	sshArgs := []string{
		"-p", strconv.Itoa(sshPort),
		"-i", keyPath, "-o", "CertificateFile=" + certPath,
		"-o", "IdentitiesOnly=yes", "-o", "IdentityAgent=none",
		"-o", "PasswordAuthentication=no", "-o", "KbdInteractiveAuthentication=no",
	}
	if res.HostKey != "" {
		kh := filepath.Join(dir, "known_hosts")
		name := host
		if sshPort != 22 {
			name = fmt.Sprintf("[%s]:%d", host, sshPort)
		}
		if err := os.WriteFile(kh, []byte(name+" "+res.HostKey+"\n"), 0o600); err != nil {
			return err
		}
		sshArgs = append(sshArgs, "-o", "UserKnownHostsFile="+kh, "-o", "StrictHostKeyChecking=yes")
	} else {
		fmt.Fprintln(env.Stderr, "note: the server did not send its SSH host key, so ssh will ask you to confirm it.")
	}
	sshArgs = append(sshArgs, sshKeepAlive...)
	sshArgs = append(sshArgs, res.User+"@"+host)

	if name, err := saveLoginServer(env, res, host, sshPort); err != nil {
		fmt.Fprintf(env.Stderr, "note: could not save the server: %v\n", err)
	} else if name != "" {
		fmt.Fprintf(env.Stderr, "saved as %s (asp %s to connect with your own key later).\n", name, name)
	}
	fmt.Fprintf(env.Stderr, "signed in as %s (%s).\n", res.User, res.Role)
	return env.Exec("ssh", sshArgs)
}

// pollLogin asks login.poll until the server says ok, an error comes back, the
// code expires, or the context ends. Time is counted from the waits themselves
// so a test with a fake Sleep needs no real clock.
func pollLogin(env *Env, addr, pin string, st loginStart, pubLine string) (loginPoll, error) {
	interval := time.Duration(st.Interval) * time.Second
	if interval < minPoll {
		interval = minPoll
	}
	limit := time.Duration(st.ExpiresIn) * time.Second
	if st.ExpiresIn <= 0 {
		limit = defaultExpires * time.Second
	}
	if limit > maxExpires*time.Second {
		limit = maxExpires * time.Second
	}
	var waited time.Duration
	errs := 0
	for {
		if err := env.Context().Err(); err != nil {
			return loginPoll{}, fmt.Errorf("cancelled")
		}
		var res loginPoll
		err := enroll.Post(env.Context(), addr, pin, "login.poll",
			map[string]string{"handle": st.Handle, "pubkey": pubLine}, &res)
		wait := interval
		switch {
		case err == nil && res.Status == "ok":
			return res, nil
		case err == nil && res.Status == "pending":
			errs = 0
		case err == nil:
			return loginPoll{}, fmt.Errorf("the server answered with status %q", res.Status)
		default:
			var re *rpc.Error
			switch {
			case env.Context().Err() != nil:
				return loginPoll{}, fmt.Errorf("cancelled")
			case errors.As(err, &re) && strings.Contains(re.Message, "too many requests"):
				wait = rateLimitWait // the server's own limit; slow down, do not give up
			case errors.As(err, &re):
				return loginPoll{}, err // denied, expired, unknown handle: the server decided
			default:
				if errs++; errs >= maxPollErrors {
					return loginPoll{}, err
				}
			}
		}
		if waited+wait > limit {
			return loginPoll{}, fmt.Errorf("timed out: the code expired before you approved it. Run asp login again")
		}
		if err := sleepCtx(env, wait); err != nil {
			return loginPoll{}, err
		}
		waited += wait
	}
}

func sleepCtx(env *Env, d time.Duration) error {
	if env.Sleep != nil {
		env.Sleep(d)
		if env.Context().Err() != nil {
			return fmt.Errorf("cancelled")
		}
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-env.Context().Done():
		return fmt.Errorf("cancelled")
	case <-t.C:
		return nil
	}
}

// printable drops control characters so a server cannot move the cursor or
// paint over the terminal with what it asks us to show.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			return -1
		}
		return r
	}, s)
}

func enrollFailure(addr string, remembered bool, what string, err error) error {
	if remembered && strings.Contains(err.Error(), "fingerprint does not match") {
		return fmt.Errorf("WARNING: the fingerprint of %s changed since your last login.\n"+
			"Either the server was reinstalled or someone is in the way. asp did not sign in.\n"+
			"If you are sure it is the same server, get its new pin from the owner, remove the %s line from %s, and run asp login --pin <PIN> again",
			addr, addr, knownEnrollName)
	}
	return fmt.Errorf("%s: %w", what, err)
}

// saveLoginServer saves the host for `asp ls` unless host+user (and port) is
// already saved. It returns the name used, or "" when nothing was added.
func saveLoginServer(env *Env, res loginPoll, host string, port int) (string, error) {
	all, err := store(env).List()
	if err != nil {
		return "", err
	}
	want := port
	if want == 22 {
		want = 0
	}
	for _, s := range all {
		sp := s.Port
		if sp == 22 {
			sp = 0
		}
		if s.Host == host && s.User == res.User && sp == want {
			return "", nil
		}
	}
	hint := res.Server
	if hint == "" {
		hint = host
	}
	name, err := freeServerName(env, hint)
	if err != nil {
		return "", err
	}
	if err := store(env).Add(sshconfig.Server{Name: name, User: res.User, Host: host, Port: want}); err != nil {
		return "", err
	}
	return name, nil
}

// ---- remembered pins -------------------------------------------------------

const knownEnrollName = "known_enroll.json"

func knownEnrollPath(env *Env) string { return filepath.Join(env.ConfigDir, knownEnrollName) }

func loadKnownEnroll(env *Env) (map[string]string, error) {
	m := map[string]string{}
	if env.ConfigDir == "" {
		return m, nil
	}
	b, err := os.ReadFile(knownEnrollPath(env))
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("%s is damaged: %w", knownEnrollPath(env), err)
	}
	return m, nil
}

// choosePin returns the pin to trust for addr. A pin given with --pin must
// match the remembered one; a mismatch stops here and is never overwritten.
func choosePin(env *Env, addr, arg string) (pin string, remembered bool, err error) {
	known, err := loadKnownEnroll(env)
	if err != nil {
		return "", false, err
	}
	old := known[addr]
	if arg != "" {
		pin = enroll.CleanPin(arg)
		if len(pin) != 16 {
			return "", false, fmt.Errorf("bad pin: it is 16 letters and digits, like ABCD-EFGH-IJKL-MNOP")
		}
	}
	switch {
	case old != "" && pin != "" && old != pin:
		return "", false, fmt.Errorf("WARNING: you gave a pin for %s that differs from the one asp remembers.\n"+
			"asp did not sign in. If the server really has a new pin, remove the %s line from %s and try again", addr, addr, knownEnrollPath(env))
	case old != "":
		return old, true, nil
	case pin != "":
		return pin, false, nil
	}
	return "", false, fmt.Errorf("asp does not know this server yet: add --pin <PIN> (the server owner can read it from aspd)")
}

func rememberPin(env *Env, addr, pin string) error {
	if env.ConfigDir == "" {
		return nil
	}
	known, err := loadKnownEnroll(env)
	if err != nil {
		return err
	}
	known[addr] = pin
	b, err := json.MarshalIndent(known, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(env.ConfigDir, 0o700); err != nil {
		return err
	}
	tmp := knownEnrollPath(env) + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, knownEnrollPath(env))
}
