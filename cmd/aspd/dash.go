package main

import (
	"aspis/internal/daemon"
	"aspis/internal/dash" // web dashboard (Phase 4)
)

func init() { dash.Version = daemon.Version }
