//go:build !linux

package dash

// readStats has no portable source on macOS and Windows without cgo or extra
// packages, so the page shows "unknown" there.
// shortcut: Linux-only numbers; add sysctl (macOS) and GetSystemTimes (Windows) readers when needed.
func readStats() Stats { return Stats{} }
