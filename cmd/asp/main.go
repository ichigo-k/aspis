// Command asp is the Aspis client.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"aspis/internal/cli"
)

func main() {
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "asp: cannot find home directory:", err)
		os.Exit(1)
	}
	env := &cli.Env{
		Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr,
		SSHDir: filepath.Join(home, ".ssh"),
		Exec:   execProgram,
		Sleep:  time.Sleep,
	}
	os.Exit(cli.New().Run(env, os.Args[1:]))
}

// execProgram hands the terminal to a system program such as ssh or scp.
func execProgram(prog string, args []string) error {
	cmd := exec.Command(prog, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	var ee *exec.ExitError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &ee):
		return &cli.ExitError{Code: ee.ExitCode()}
	default:
		return fmt.Errorf("cannot run %s (is OpenSSH installed?): %w", prog, err)
	}
}
