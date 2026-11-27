package cli

import (
	"fmt"
	"os"
	"runtime"
	"time"

	"aspis/internal/update"
)

func init() {
	Register(&Command{Name: "update", Summary: "check for a newer asp and show how to upgrade",
		Group: "1 Servers", Run: runUpdate})
}

// startUpdateCheck begins a quiet background check and returns the function
// that prints the notice. It never waits long: the check either finished
// while the command ran, or it is skipped this time.
func startUpdateCheck(env *Env) func() {
	if env.Update == nil || !env.UpdateNotice || Version == "dev" {
		return func() {}
	}
	done := make(chan string, 1)
	go func() {
		latest, err := env.Update.Latest(env.Context())
		if err != nil || !update.Newer(Version, latest) {
			done <- ""
			return
		}
		done <- update.Notice("asp", Version, latest)
	}()
	return func() {
		select {
		case msg := <-done:
			if msg != "" {
				fmt.Fprintln(env.Stderr, msg)
			}
		case <-time.After(300 * time.Millisecond):
		}
	}
}

func runUpdate(env *Env, args []string) error {
	if len(args) != 0 {
		return ErrUsage
	}
	fmt.Fprintln(env.Stdout, "asp", Version)
	if env.Update != nil {
		fresh := *env.Update
		fresh.CacheFile = "" // asked on purpose: always look
		latest, err := fresh.Latest(env.Context())
		switch {
		case err != nil:
			fmt.Fprintln(env.Stdout, "Could not check for a newer version right now.")
		case update.Newer(Version, latest):
			fmt.Fprintf(env.Stdout, "Newer version: %s\n", latest)
		default:
			fmt.Fprintln(env.Stdout, "You have the newest version.")
		}
	}
	exe, _ := os.Executable()
	m := update.DetectMethod(exe)
	fmt.Fprintf(env.Stdout, "To upgrade, run:\n  %s\n", update.UpgradeCommand(m, "asp", runtime.GOOS))
	fmt.Fprintf(env.Stdout, "Downloads: %s\n", update.ReleasesURL)
	return nil
}
