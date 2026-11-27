package cli

import (
	"fmt"
	"net"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"time"

	"aspis/internal/rpc"
)

// asp dash <server> [--port N] [--no-open]
//
// 1. Ask aspd (over ssh, like every other command) for a one-time login token.
// 2. Forward a local port to the dashboard on the server's 127.0.0.1.
// 3. Open the browser at http://127.0.0.1:<port>/login?t=<token>.
// The tunnel stays up (and reconnects) until Ctrl-C.
func init() {
	Register(&Command{Name: "dash", Usage: "<server> [--port N] [--no-open]", Summary: "open the dashboard", Run: runDash})
}

type dashOpen struct {
	Token string `json:"token"`
	Port  int    `json:"port"`
}

var dashTokenRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

// openURL opens a URL in the user's browser. Tests replace it.
var openURL = func(u string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	case "darwin":
		cmd = exec.Command("open", u)
	default:
		cmd = exec.Command("xdg-open", u)
	}
	return cmd.Start()
}

// waitPort waits until something listens on the local port (the tunnel is up).
var waitPort = func(port int, d time.Duration) bool {
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 300*time.Millisecond)
		if err == nil {
			c.Close()
			return true
		}
		time.Sleep(250 * time.Millisecond)
	}
	return false
}

// freeLocalPort asks the system for an unused loopback port.
var freeLocalPort = func() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

func runDash(env *Env, args []string) error {
	var pos []string
	local, open := 0, true
	for i := 0; i < len(args); i++ {
		switch a := args[i]; a {
		case "--no-open":
			open = false
		case "--port":
			i++
			if i >= len(args) {
				return ErrUsage
			}
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 1024 || n > 65535 {
				return fmt.Errorf("bad port %q (use 1024-65535)", args[i])
			}
			local = n
		default:
			if len(a) > 0 && a[0] == '-' {
				return ErrUsage
			}
			pos = append(pos, a)
		}
	}
	if len(pos) != 1 {
		return ErrUsage
	}
	srv, err := savedServer(env, pos[0])
	if err != nil {
		return err
	}
	var d dashOpen
	if err := rpc.Call(env.Context(), env.Runner(), srv.Name, "dash.open", struct{}{}, &d); err != nil {
		return err
	}
	if !dashTokenRe.MatchString(d.Token) || d.Port < 1 || d.Port > 65535 {
		return fmt.Errorf("the server sent an answer asp will not use")
	}
	if local == 0 {
		local = d.Port // same number as on the server when it is free here
		if fwdPortFree(local) != nil {
			if local, err = freeLocalPort(); err != nil {
				return err
			}
		}
	} else if err := fwdPortFree(local); err != nil {
		return fmt.Errorf("local port %d is not free: %w", local, err)
	}

	url := fmt.Sprintf("http://127.0.0.1:%d/login?t=%s", local, d.Token)
	go func() {
		if !waitPort(local, 20*time.Second) {
			fmt.Fprintln(env.Stderr, "asp: the tunnel did not come up; see the ssh message above")
			return
		}
		if open && openURL(url) == nil {
			fmt.Fprintf(env.Stdout, "Dashboard open in your browser (http://127.0.0.1:%d). Ctrl-C closes it.\n", local)
			return
		}
		// The link works once and only for two minutes.
		fmt.Fprintf(env.Stdout, "Open this link within two minutes (it works once):\n  %s\nCtrl-C closes the dashboard.\n", url)
	}()
	spec := fmt.Sprintf("%d:127.0.0.1:%d", local, d.Port)
	sshArgs := append(append([]string{"-N", "-L", spec}, xferKeepAlive...), "-o", "ExitOnForwardFailure=yes", srv.Name)
	return keepForwarding(env, sshArgs)
}
