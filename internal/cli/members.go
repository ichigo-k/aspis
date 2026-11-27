package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"golang.org/x/crypto/ssh"

	"aspis/internal/enroll"
	"aspis/internal/model"
	"aspis/internal/rpc"
	"aspis/internal/sshconfig"
)

// Phase 3: members and roles.
//
//	asp members <server>
//	asp role <server> <member> user|admin
//	asp revoke <server> <member>
//	asp invite <server> <github:user|email> [--role user|admin] [--for 7d]
//	asp accept <code>@<host>[:enrollport]
func init() {
	const g = "3 Server access"
	Register(&Command{Name: "members", Usage: "<server>", Summary: "list members", Group: g, Run: runMembers})
	Register(&Command{Name: "role", Usage: "<server> <member> user|admin", Summary: "change a role", Group: g, Run: runRole})
	Register(&Command{Name: "revoke", Usage: "<server> <member>", Summary: "remove access", Group: g, Run: runRevoke})
	Register(&Command{Name: "unban", Usage: "<server> <identity>", Summary: "let a revoked person sign in again", Group: g, Run: runUnban})
	Register(&Command{Name: "invite", Usage: "<server> <github:user|email> [--role user|admin] [--for 7d]", Summary: "invite a person", Group: g, Run: runInvite})
	Register(&Command{Name: "accept", Usage: "<code>@<host>[:enrollport] [--enroll-port N]", Summary: "accept an invite", Group: g, Run: runAccept})
}

func savedServer(env *Env, name string) (sshconfig.Server, error) {
	s, err := store(env).Get(name)
	if err != nil {
		return s, fmt.Errorf("%w (see `asp ls`)", err)
	}
	return s, nil
}

func runMembers(env *Env, args []string) error {
	if len(args) != 1 {
		return ErrUsage
	}
	srv, err := savedServer(env, args[0])
	if err != nil {
		return err
	}
	var out struct {
		Members []model.Member `json:"members"`
		Denied  []string       `json:"denied"`
	}
	if err := rpc.Call(env.Context(), env.Runner(), srv.Name, "members.list", nil, &out); err != nil {
		return err
	}
	if len(out.Members) == 0 {
		fmt.Fprintln(env.Stdout, "no members yet. Invite someone with: asp invite "+srv.Name+" <github:user|email>")
		printBanned(env, out.Denied)
		return nil
	}
	tw := tabwriter.NewWriter(env.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tROLE\tFROM\tEXPIRES")
	for _, m := range out.Members {
		exp := "never"
		if m.ExpiresAt != nil {
			exp = m.ExpiresAt.Local().Format(time.DateTime)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", m.Name, m.Role, m.Identity, exp)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	printBanned(env, out.Denied)
	return nil
}

var memberNameRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

func runRole(env *Env, args []string) error {
	if len(args) != 3 {
		return ErrUsage
	}
	if args[2] != "user" && args[2] != "admin" {
		return fmt.Errorf("role must be user or admin")
	}
	if !memberNameRe.MatchString(args[1]) {
		return fmt.Errorf("bad member name %q", args[1])
	}
	srv, err := savedServer(env, args[0])
	if err != nil {
		return err
	}
	if err := rpc.Call(env.Context(), env.Runner(), srv.Name, "members.role", map[string]string{"name": args[1], "role": args[2]}, nil); err != nil {
		return err
	}
	fmt.Fprintf(env.Stdout, "%s is now %s\n", args[1], args[2])
	return nil
}

func runRevoke(env *Env, args []string) error {
	if len(args) != 2 {
		return ErrUsage
	}
	if !memberNameRe.MatchString(args[1]) {
		return fmt.Errorf("bad member name %q", args[1])
	}
	srv, err := savedServer(env, args[0])
	if err != nil {
		return err
	}
	if err := rpc.Call(env.Context(), env.Runner(), srv.Name, "members.revoke", map[string]string{"name": args[1]}, nil); err != nil {
		return err
	}
	fmt.Fprintf(env.Stdout, "removed %s\n", args[1])
	return nil
}

var identityRe = regexp.MustCompile(`^(github|google|email):[A-Za-z0-9._@+-]{1,254}$`)

// runUnban lifts the sign-in ban that revoke and expiry leave on an identity.
func runUnban(env *Env, args []string) error {
	if len(args) != 2 {
		return ErrUsage
	}
	if !identityRe.MatchString(args[1]) {
		return fmt.Errorf("bad identity %q (like github:12345 or google:bob@corp.com; see asp members)", args[1])
	}
	srv, err := savedServer(env, args[0])
	if err != nil {
		return err
	}
	if err := rpc.Call(env.Context(), env.Runner(), srv.Name, "members.undeny", map[string]string{"name": args[1]}, nil); err != nil {
		return err
	}
	fmt.Fprintf(env.Stdout, "%s may sign in again (the allow list still decides)\n", args[1])
	return nil
}

func runInvite(env *Env, args []string) error {
	fs := newFlags("invite")
	role := fs.String("role", "user", "user or admin")
	forStr := fs.String("for", "", "access length, e.g. 7d")
	pos, err := parse(fs, args)
	if err != nil || len(pos) != 2 {
		return ErrUsage
	}
	if *role != "user" && *role != "admin" {
		return fmt.Errorf("role must be user or admin")
	}
	srv, err := savedServer(env, pos[0])
	if err != nil {
		return err
	}
	var out struct {
		Code   string        `json:"code"`
		Port   int           `json:"port"`
		Member *model.Member `json:"member"`
	}
	err = rpc.Call(env.Context(), env.Runner(), srv.Name, "members.invite",
		map[string]string{"who": pos[1], "role": *role, "for": *forStr}, &out)
	if err != nil {
		return err
	}
	if out.Member != nil {
		fmt.Fprintf(env.Stdout, "added %s as %s. They can log in with their GitHub keys: ssh %s@%s\n", out.Member.Name, out.Member.Role, out.Member.Name, srv.Host)
		return nil
	}
	if out.Code == "" {
		return fmt.Errorf("the server sent no invite code")
	}
	fmt.Fprintf(env.Stdout, "Invite code: %s\n", out.Code)
	fmt.Fprintf(env.Stdout, "Works once, for 48 hours. Send it to %s. They run:\n", pos[1])
	extra := ""
	if out.Port != 0 && out.Port != enroll.DefaultPort {
		extra = fmt.Sprintf(" --enroll-port %d", out.Port)
	}
	fmt.Fprintf(env.Stdout, "  asp accept %s@%s%s\n", out.Code, srv.Host, extra)
	if !strings.Contains(out.Code, ".") {
		fmt.Fprintln(env.Stderr, "warning: the enrollment endpoint is off on this server, so this code cannot be accepted.")
	}
	return nil
}

type acceptResult struct {
	User    string     `json:"user"`
	Role    model.Role `json:"role"`
	Server  string     `json:"server"`
	Expires *time.Time `json:"expires_at"`
}

func runAccept(env *Env, args []string) error {
	fs := newFlags("accept")
	port := fs.Int("enroll-port", 0, "enrollment port")
	pos, err := parse(fs, args)
	if err != nil || len(pos) != 1 {
		return ErrUsage
	}
	i := strings.LastIndex(pos[0], "@")
	if i < 1 {
		return fmt.Errorf("use the whole thing you were sent: CODE.FINGERPRINT@host")
	}
	code, host := pos[0][:i], pos[0][i+1:]
	secret, pin, ok := strings.Cut(code, ".")
	if !ok || secret == "" || pin == "" {
		return fmt.Errorf("that code is incomplete: use the whole thing the owner sent, CODE.FINGERPRINT")
	}
	enrollPort := enroll.DefaultPort
	if *port != 0 {
		enrollPort = *port
	}
	if h, p, found := strings.Cut(host, ":"); found && !strings.Contains(p, ":") {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return fmt.Errorf("bad port %q", p)
		}
		host, enrollPort = h, n
	}
	if enrollPort < 1 || enrollPort > 65535 {
		return fmt.Errorf("bad port %d", enrollPort)
	}
	if _, h, err := sshconfig.ParseTarget(host); err != nil || h != host {
		return fmt.Errorf("bad host %q", host)
	}
	pub, err := clientPublicKey(env)
	if err != nil {
		return err
	}
	var res acceptResult
	err = enroll.Post(env.Context(), fmt.Sprintf("%s:%d", host, enrollPort), pin, "accept",
		map[string]string{"code": secret, "pubkey": pub}, &res)
	if err != nil {
		return fmt.Errorf("could not accept: %w", err)
	}
	if res.User == "" {
		return fmt.Errorf("the server sent an incomplete answer")
	}
	name, err := freeServerName(env, res.Server)
	if err != nil {
		return err
	}
	if err := store(env).Add(sshconfig.Server{Name: name, User: res.User, Host: host}); err != nil {
		return err
	}
	fmt.Fprintf(env.Stdout, "You are %s (%s) on %s.", res.User, res.Role, host)
	if res.Expires != nil {
		fmt.Fprintf(env.Stdout, " Access ends %s.", res.Expires.Local().Format(time.DateTime))
	}
	fmt.Fprintf(env.Stdout, "\nSaved as %s. Connect with: asp %s\n", name, name)
	return nil
}

// clientPublicKey returns the public half of ~/.ssh/id_ed25519, making the
// key (private file mode 0600) when there is none.
func clientPublicKey(env *Env) (string, error) {
	priv := filepath.Join(env.SSHDir, "id_ed25519")
	if b, err := os.ReadFile(priv + ".pub"); err == nil {
		if pk, _, _, _, err := ssh.ParseAuthorizedKey(b); err == nil {
			return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pk))), nil
		}
	}
	if b, err := os.ReadFile(priv); err == nil {
		signer, err := ssh.ParsePrivateKey(b)
		if err != nil {
			return "", fmt.Errorf("cannot read %s (passphrase?): run ssh-keygen -y -f %s > %s.pub and try again", priv, priv, priv)
		}
		return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))), nil
	}
	if err := os.MkdirAll(env.SSHDir, 0o700); err != nil {
		return "", err
	}
	line, err := writeGuestKey(priv)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(priv+".pub", []byte(line+"\n"), 0o644); err != nil {
		return "", err
	}
	fmt.Fprintf(env.Stderr, "made a new key: %s\n", priv)
	return line, nil
}

var serverJunkRe = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// freeServerName turns the server's own name into a saved-server name that is
// valid, not an asp command word, and not already saved.
func freeServerName(env *Env, hint string) (string, error) {
	base := strings.Trim(serverJunkRe.ReplaceAllString(hint, "-"), "-._")
	if len(base) > 56 {
		base = base[:56]
	}
	if base == "" {
		base = "server"
	}
	all, err := store(env).List()
	if err != nil {
		return "", err
	}
	taken := map[string]bool{}
	for _, s := range all {
		taken[s.Name] = true
	}
	for n := 1; n < 1000; n++ {
		cand := base
		if n > 1 {
			cand = fmt.Sprintf("%s-%d", base, n)
		}
		if sshconfig.ValidName(cand) == nil && !reserved(cand) && !taken[cand] {
			return cand, nil
		}
	}
	return "", fmt.Errorf("could not find a free name for the server")
}

// printBanned lists identities that sign-in refuses after a revoke or expiry.
func printBanned(env *Env, ids []string) {
	if len(ids) == 0 {
		return
	}
	fmt.Fprintln(env.Stdout, "\nbanned from sign-in (lift with asp unban <server> <identity>):")
	for _, id := range ids {
		fmt.Fprintln(env.Stdout, "  "+printable(id))
	}
}
