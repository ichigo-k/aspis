package cli

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"aspis/internal/sshconfig"
)

// Sessions use aspd's native keeper (`aspd session ...`) when the server has
// aspd, and tmux otherwise. tmux sessions are named "asp-<name>" so asp never
// touches the user's own tmux sessions.
const (
	sessionPrefix = "asp-"
	sshExitLost   = 255 // ssh's own exit code when the connection fails or drops
	maxReconnects = 30  // failed tries in a row before giving up
)

var sshKeepAlive = []string{"-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=3"}

// serverAndSession checks the two arguments shared by most session commands.
func serverAndSession(env *Env, args []string) (server, session string, err error) {
	if len(args) != 2 {
		return "", "", ErrUsage
	}
	if _, err := store(env).Get(args[0]); err != nil {
		return "", "", fmt.Errorf("%w (see `asp ls`)", err)
	}
	// The name goes into a remote shell command, so it must be strictly checked.
	if err := sshconfig.ValidName(args[1]); err != nil {
		return "", "", fmt.Errorf("bad session name %q (use letters, digits, . _ -)", args[1])
	}
	return args[0], args[1], nil
}

func tmuxTarget(session string) string { return sessionPrefix + session }

func runNew(env *Env, args []string) error {
	server, session, err := serverAndSession(env, args)
	if err != nil {
		return err
	}
	first := onServer("aspd session new "+session, "tmux new-session -s "+tmuxTarget(session))
	return roam(env, server, session, first)
}

// onServer builds the remote command: use aspd's native session keeper when
// the server has it, otherwise fall back to tmux. The session name is already
// validated, and the script sits in double quotes so it survives any login
// shell (bash, zsh, fish).
func onServer(aspdCmd, tmuxCmd string) string {
	return `sh -c "if command -v aspd >/dev/null 2>&1; then ` + aspdCmd + `; else ` + tmuxCmd + `; fi"`
}

func runAttach(env *Env, args []string) error {
	server, session, err := serverAndSession(env, args)
	if err != nil {
		return err
	}
	return roam(env, server, session, attachCmd(session))
}

func attachCmd(session string) string {
	return onServer("aspd session attach "+session, "tmux attach-session -t "+tmuxTarget(session))
}

// roam runs the remote command in a terminal and, if the connection drops,
// reconnects and reattaches until the user leaves on purpose.
func roam(env *Env, server, session, firstCmd string) error {
	run := execOf(env)
	sleep := env.Sleep
	if sleep == nil {
		sleep = time.Sleep
	}
	remote := firstCmd
	failures := 0
	wait := time.Second
	for {
		args := append(append([]string{"-t"}, sshKeepAlive...), server, remote)
		err := run("ssh", args)
		var xe *ExitError
		if !errors.As(err, &xe) || xe.Code != sshExitLost {
			return err // clean exit, detach, or an error that retrying cannot fix
		}
		// After the first try the session exists, so only attach from now on.
		remote = attachCmd(session)
		failures++
		if failures > maxReconnects {
			return fmt.Errorf("connection lost; gave up after %d tries", maxReconnects)
		}
		fmt.Fprintf(env.Stderr, "\r\nasp: connection lost, retrying in %s (try %d/%d)\r\n", wait, failures, maxReconnects)
		sleep(wait)
		if wait *= 2; wait > 15*time.Second {
			wait = 15 * time.Second
		}
	}
}

func runSessions(env *Env, args []string) error {
	if len(args) != 1 {
		return ErrUsage
	}
	if _, err := store(env).Get(args[0]); err != nil {
		return err
	}
	const tmuxList = `tmux list-sessions -F '#{session_name} created #{t:session_created} attached #{session_attached}' 2>/dev/null | sed -n 's/^` + sessionPrefix + `//p'`
	return execOf(env)("ssh", []string{args[0], onServer("aspd session ls", tmuxList)})
}

func runDetach(env *Env, args []string) error {
	fmt.Fprintln(env.Stdout, "To detach, press Ctrl-b then d. The session keeps running on the server.")
	return nil
}

func runKill(env *Env, args []string) error {
	server, session, err := serverAndSession(env, args)
	if err != nil {
		return err
	}
	return execOf(env)("ssh", []string{server, onServer("aspd session kill "+session, "tmux kill-session -t "+tmuxTarget(session))})
}

// ---- file transfer and ports (thin wrappers over scp and ssh) ----

func runPush(env *Env, args []string) error {
	if len(args) != 2 {
		return ErrUsage
	}
	return scp(env, args[0], args[1])
}

func runPull(env *Env, args []string) error {
	if len(args) != 2 {
		return ErrUsage
	}
	return scp(env, args[0], args[1])
}

func runCp(env *Env, args []string) error {
	if len(args) < 2 {
		return ErrUsage
	}
	return scp(env, args...)
}

func scp(env *Env, paths ...string) error {
	return execOf(env)("scp", append([]string{"-r", "--"}, paths...))
}

func runFwd(env *Env, args []string) error {
	if len(args) != 2 {
		return ErrUsage
	}
	if _, err := store(env).Get(args[0]); err != nil {
		return err
	}
	port, err := strconv.Atoi(args[1])
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("bad port %q", args[1])
	}
	fmt.Fprintf(env.Stdout, "forwarding localhost:%d -> %s:%d (Ctrl-C to stop)\n", port, args[0], port)
	spec := fmt.Sprintf("%d:localhost:%d", port, port)
	return execOf(env)("ssh", append(append([]string{"-N", "-L", spec}, sshKeepAlive...), args[0]))
}
