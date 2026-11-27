package cli

func stub(env *Env, args []string) error { return ErrNotImplemented }

// commands lists every command from docs/requirements.md (client side).
// Replace `stub` with a real Run as each one is built.
func commands() []*Command {
	const (
		servers = "1 Servers"
		session = "1 Sessions"
		files   = "1 Files and ports"
		keys    = "1 Keys"
		share   = "2 Shared sessions"
		access  = "3 Server access"
		dash    = "4 Dashboard"
		shield  = "5 Shield"
	)
	return []*Command{
		{Name: "connect", Usage: "<name>", Summary: "connect to a saved server", Group: servers, Run: runConnect},
		{Name: "add", Usage: "<name> <user@host> [-p port]", Summary: "save a server", Group: servers, Run: runAdd},
		{Name: "ls", Summary: "list saved servers", Group: servers, Run: runLs},
		{Name: "rm", Usage: "<name>", Summary: "remove a saved server", Group: servers, Run: runRm},

		{Name: "new", Usage: "<server> <session>", Summary: "start a session", Group: session, Run: runNew},
		{Name: "attach", Usage: "<server> <session>", Summary: "attach to a session", Group: session, Run: runAttach},
		{Name: "sessions", Usage: "<server>", Summary: "list sessions", Group: session, Run: runSessions},
		{Name: "detach", Summary: "detach from the current session", Group: session, Run: runDetach},
		{Name: "kill", Usage: "<server> <session>", Summary: "end a session", Group: session, Run: runKill},

		{Name: "push", Usage: "<local> <server>:<path>", Summary: "upload a file", Group: files, Run: runPush},
		{Name: "pull", Usage: "<server>:<path> <local>", Summary: "download a file", Group: files, Run: runPull},
		{Name: "cp", Usage: "<src> <dst>", Summary: "copy files, scp syntax", Group: files, Run: runCp},
		{Name: "fwd", Usage: "<server> <port>", Summary: "forward a port", Group: files, Run: runFwd},

		{Name: "keys", Usage: "[new [--passkey]]", Summary: "list or create keys", Group: keys, Run: runKeys},

		{Name: "share", Usage: "<server> <session> [--read-only]", Summary: "make an invite code", Group: share, Run: stub},
		{Name: "join", Usage: "<ip> <session> --code <code>", Summary: "join a shared session", Group: share, Run: stub},
		{Name: "who", Summary: "show who is in a session", Group: share, Run: stub},
		{Name: "kick", Usage: "<session> <user>", Summary: "remove a person", Group: share, Run: stub},
		{Name: "unshare", Usage: "<session>", Summary: "stop sharing", Group: share, Run: stub},

		{Name: "members", Usage: "<server>", Summary: "list members", Group: access, Run: stub},
		{Name: "role", Usage: "<server> <member> user|admin", Summary: "change a role", Group: access, Run: stub},
		{Name: "revoke", Usage: "<server> <member>", Summary: "remove access", Group: access, Run: stub},
		{Name: "invite", Usage: "<server> <who> --role user [--for 7d]", Summary: "invite a person", Group: access, Run: stub},
		{Name: "accept", Usage: "<code>", Summary: "accept an invite", Group: access, Run: stub},
		{Name: "configure", Usage: "github|google", Summary: "set up sign-in", Group: access, Run: stub},
		{Name: "login", Usage: "<ip>", Summary: "sign in with GitHub or Google", Group: access, Run: stub},
		{Name: "allow", Usage: "<rule>", Summary: "add an allow rule", Group: access, Run: stub},

		{Name: "dash", Usage: "<server>", Summary: "open the dashboard", Group: dash, Run: stub},

		{Name: "block", Usage: "<server> <ip|cidr> [--for 24h]", Summary: "block an address", Group: shield, Run: stub},
		{Name: "unblock", Usage: "<server> <ip>", Summary: "unblock an address", Group: shield, Run: stub},
		{Name: "blocked", Usage: "<server>", Summary: "list blocked addresses", Group: shield, Run: stub},
		{Name: "allow-ip", Usage: "<server> <ip|cidr>", Summary: "allow an address", Group: shield, Run: stub},
		{Name: "audit", Usage: "<server> [--fix]", Summary: "check server security", Group: shield, Run: stub},
	}
}
