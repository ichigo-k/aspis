package main

import (
	"context"
	"fmt"
	"os"
	"runtime"

	"aspis/internal/daemon"
	"aspis/internal/update"
)

// versionNotice prints a one-line hint to stderr when a newer aspd exists.
// It runs only for `aspd version`, in a terminal, and stays silent on any error.
func versionNotice(ctx context.Context) {
	if update.Disabled() || daemon.Version == "dev" || !update.IsTerminal(os.Stderr) {
		return
	}
	c := &update.Checker{CacheFile: update.CacheFile("update-aspd.json")}
	latest, err := c.Latest(ctx)
	if err != nil || !update.Newer(daemon.Version, latest) {
		return
	}
	exe, _ := os.Executable()
	fmt.Fprintf(os.Stderr, "aspd %s is out (you have %s). Run: %s\n",
		latest, daemon.Version, update.UpgradeCommand(update.DetectMethod(exe), "aspd", runtime.GOOS))
}
