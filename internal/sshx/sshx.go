// Package sshx is the client-side transport to a server.
//
// It drives the system OpenSSH client so that everything a user already has —
// ~/.ssh/config, ssh-agent, FIDO2 keys, ProxyJump, known_hosts — keeps working
// unchanged (backwards compatibility is a core requirement). Crypto-level work
// (certificates, key parsing) uses golang.org/x/crypto/ssh elsewhere.
package sshx

import (
	"context"
	"io"
	"os"
	"os/exec"
)

// Runner runs commands on a server. Tests substitute a fake.
type Runner interface {
	// Run executes remoteCmd on host without a TTY.
	Run(ctx context.Context, host string, remoteCmd []string, stdin io.Reader, stdout, stderr io.Writer) error
	// Interactive runs remoteCmd on host with a TTY attached to the local terminal.
	// sshArgs are extra ssh options (e.g. "-L", "8080:localhost:8080").
	Interactive(ctx context.Context, host string, sshArgs []string, remoteCmd []string) error
	// Command builds (but does not start) the underlying ssh command, for
	// callers that need direct process control (port forwards, reconnect loops).
	Command(ctx context.Context, host string, sshArgs []string, remoteCmd []string) *exec.Cmd
}

// OpenSSH implements Runner with the system `ssh` binary.
type OpenSSH struct {
	Binary    string   // default "ssh"
	ExtraArgs []string // prepended to every invocation
}

// Default is the runner used by the CLI.
var Default Runner = &OpenSSH{}

func (o *OpenSSH) bin() string {
	if o.Binary != "" {
		return o.Binary
	}
	return "ssh"
}

// Command implements Runner.
func (o *OpenSSH) Command(ctx context.Context, host string, sshArgs []string, remoteCmd []string) *exec.Cmd {
	args := append([]string{}, o.ExtraArgs...)
	args = append(args, sshArgs...)
	args = append(args, "--", host)
	args = append(args, remoteCmd...)
	return exec.CommandContext(ctx, o.bin(), args...)
}

// Run implements Runner.
func (o *OpenSSH) Run(ctx context.Context, host string, remoteCmd []string, stdin io.Reader, stdout, stderr io.Writer) error {
	cmd := o.Command(ctx, host, []string{"-T", "-o", "BatchMode=yes"}, remoteCmd)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	return cmd.Run()
}

// Interactive implements Runner.
func (o *OpenSSH) Interactive(ctx context.Context, host string, sshArgs []string, remoteCmd []string) error {
	args := append([]string{"-t"}, sshArgs...)
	cmd := o.Command(ctx, host, args, remoteCmd)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
