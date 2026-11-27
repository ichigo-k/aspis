//go:build windows

package session

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/term"
)

// Windows sessions use a ConPTY (the Windows pseudo console) for the shell and
// the same unix-socket protocol as every other system: Windows 10 and later
// support AF_UNIX sockets.

// sessionDir is inside the user's profile. ensureDir gives it a private ACL.
func sessionDir(u *user.User) string {
	return filepath.Join(u.HomeDir, "AppData", "Local", "aspd", "sessions")
}

// A refused or missing unix socket both come back as WSAECONNREFUSED here.
func isRefused(err error) bool {
	return errors.Is(err, windows.WSAECONNREFUSED) || errors.Is(err, syscall.ECONNREFUSED)
}

// allUsers finds every profile that has a session directory.
func allUsers() ([]*user.User, error) {
	me, err := Self()
	if err != nil {
		return nil, err
	}
	root := filepath.Dir(me.HomeDir) // usually C:\Users
	ents, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var out []*user.User
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, e.Name(), "AppData", "Local", "aspd", "sessions")); err != nil {
			continue
		}
		if u, err := user.Lookup(e.Name()); err == nil {
			out = append(out, u)
		}
	}
	return out, nil
}

// SIDs that may own a session directory in place of the user: Administrators
// and SYSTEM already control the whole machine.
const (
	sidAdministrators = "S-1-5-32-544"
	sidSystem         = "S-1-5-18"
)

func ownedBy(path string, u *user.User) error {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return err
	}
	switch s := owner.String(); s {
	case u.Uid, sidAdministrators, sidSystem:
		return nil
	default:
		return fmt.Errorf("%s is owned by %s, not %s", path, s, u.Username)
	}
}

// ensureDir makes u's socket directory and limits it to u, SYSTEM and
// Administrators. The ACL does not inherit from the parent.
func ensureDir(dir string, u *user.User) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	sddl := "D:PAI(A;OICI;FA;;;" + u.Uid + ")(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	if err := windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, dacl, nil); err != nil {
		return fmt.Errorf("restrict %s: %w", dir, err)
	}
	return checkDir(dir, u)
}

func checkDir(dir string, u *user.User) error {
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() || fi.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return fmt.Errorf("%s is not a plain directory", dir)
	}
	return ownedBy(dir, u)
}

func checkSocket(path string, u *user.User) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSocket == 0 {
		return fmt.Errorf("%s is not a socket", path)
	}
	return ownedBy(path, u)
}

// SpawnHost starts `<this program> session host` detached from the caller's
// console, then waits for its socket. It tries to leave the job object that
// sshd puts a login in, so the session outlives the login.
func SpawnHost(name string, cols, rows uint16) error {
	if err := ValidName(name); err != nil {
		return err
	}
	me, err := Self()
	if err != nil {
		return err
	}
	dir := sessionDir(me)
	if err := ensureDir(dir, me); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	logf, err := os.OpenFile(filepath.Join(dir, name+".log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer logf.Close()

	start := func(flags uint32) error {
		cmd := exec.Command(exe, "session", "host",
			"--cols", strconv.Itoa(int(cols)), "--rows", strconv.Itoa(int(rows)), name)
		cmd.Stdout, cmd.Stderr = logf, logf
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: flags}
		if err := cmd.Start(); err != nil {
			return err
		}
		return cmd.Process.Release()
	}
	const detached = windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP
	// Breakaway is refused when the parent's job does not allow it; then run without it.
	if err := start(detached | windows.CREATE_BREAKAWAY_FROM_JOB); err != nil {
		if err2 := start(detached); err2 != nil {
			return err2
		}
	}
	return waitForSocket(dir, name)
}

// ---- ConPTY ----

type conPTY struct {
	pc   windows.Handle
	in   *os.File // we write keystrokes here
	out  *os.File // we read terminal output here
	proc windows.Handle
	job  windows.Handle

	closePC sync.Once
	killed  sync.Once
}

func defaultShell() (string, error) {
	if s := os.Getenv("ASPD_SHELL"); s != "" {
		return exec.LookPath(s)
	}
	if p, err := exec.LookPath("powershell.exe"); err == nil {
		return p, nil
	}
	if c := os.Getenv("COMSPEC"); c != "" {
		return c, nil
	}
	return exec.LookPath("cmd.exe")
}

// StartPTY starts the user's shell on a new ConPTY of the given size.
// The shell is ASPD_SHELL, else PowerShell, else cmd.exe.
func StartPTY(cols, rows uint16) (Terminal, error) {
	shell, err := defaultShell()
	if err != nil {
		return nil, fmt.Errorf("find a shell: %w", err)
	}
	if cols == 0 || rows == 0 {
		cols, rows = 80, 24
	}

	var inR, inW, outR, outW windows.Handle
	if err := windows.CreatePipe(&inR, &inW, nil, 0); err != nil {
		return nil, err
	}
	if err := windows.CreatePipe(&outR, &outW, nil, 0); err != nil {
		windows.CloseHandle(inR)
		windows.CloseHandle(inW)
		return nil, err
	}
	var pc windows.Handle
	err = windows.CreatePseudoConsole(windows.Coord{X: int16(cols), Y: int16(rows)}, inR, outW, 0, &pc)
	windows.CloseHandle(inR) // the pseudo console holds its own copies
	windows.CloseHandle(outW)
	if err != nil {
		windows.CloseHandle(inW)
		windows.CloseHandle(outR)
		return nil, fmt.Errorf("create pseudo console (needs Windows 10 1809 or later): %w", err)
	}
	fail := func(err error) (Terminal, error) {
		windows.ClosePseudoConsole(pc)
		windows.CloseHandle(inW)
		windows.CloseHandle(outR)
		return nil, err
	}

	al, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return fail(err)
	}
	defer al.Delete()
	// For this attribute the value is the HPCON itself, not a pointer to it.
	hpc := uintptr(pc)
	if err := al.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, *(*unsafe.Pointer)(unsafe.Pointer(&hpc)), unsafe.Sizeof(hpc)); err != nil {
		return fail(err)
	}
	var si windows.StartupInfoEx
	si.Cb = uint32(unsafe.Sizeof(si))
	si.ProcThreadAttributeList = al.List()
	// Without this, a child of a process whose stdio is redirected (aspd under
	// sshd, a service, a test) writes to those handles instead of the console.
	si.Flags = windows.STARTF_USESTDHANDLES

	cmdline, err := windows.UTF16PtrFromString(`"` + shell + `"`)
	if err != nil {
		return fail(err)
	}
	var dir *uint16
	if home, err := os.UserHomeDir(); err == nil {
		dir, _ = windows.UTF16PtrFromString(home)
	}
	var pi windows.ProcessInformation
	if err := windows.CreateProcess(nil, cmdline, nil, nil, false,
		windows.EXTENDED_STARTUPINFO_PRESENT, nil, dir, &si.StartupInfo, &pi); err != nil {
		return fail(fmt.Errorf("start %s: %w", shell, err))
	}
	windows.CloseHandle(pi.Thread)

	t := &conPTY{pc: pc, proc: pi.Process}
	t.in = os.NewFile(uintptr(inW), "conpty-in")
	t.out = os.NewFile(uintptr(outR), "conpty-out")
	t.job = killOnCloseJob(pi.Process) // best effort: ends the shell's whole process tree
	return t, nil
}

// killOnCloseJob puts proc in a job whose members die when the job handle closes.
func killOnCloseJob(proc windows.Handle) windows.Handle {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(job)
		return 0
	}
	if err := windows.AssignProcessToJobObject(job, proc); err != nil {
		windows.CloseHandle(job)
		return 0
	}
	return job
}

func (c *conPTY) Read(p []byte) (int, error)  { return c.out.Read(p) }
func (c *conPTY) Write(p []byte) (int, error) { return c.in.Write(p) }

func (c *conPTY) Resize(cols, rows uint16) error {
	return windows.ResizePseudoConsole(c.pc, windows.Coord{X: int16(cols), Y: int16(rows)})
}

// Wait blocks until the shell exits, then closes the pseudo console. Closing it
// is what ends the output pipe, after the last output has been delivered to the
// reader; so the reader must keep reading while Wait runs.
func (c *conPTY) Wait() (int, error) {
	if _, err := windows.WaitForSingleObject(c.proc, windows.INFINITE); err != nil {
		return 0, err
	}
	var code uint32
	if err := windows.GetExitCodeProcess(c.proc, &code); err != nil {
		return 0, err
	}
	c.closeConsole()
	windows.CloseHandle(c.proc)
	if c.job != 0 {
		windows.CloseHandle(c.job) // ends anything the shell left running
	}
	return int(int32(code)), nil
}

func (c *conPTY) closeConsole() {
	c.closePC.Do(func() { windows.ClosePseudoConsole(c.pc) })
}

// Close hangs up the shell: close the console now, end the process tree after 3s.
func (c *conPTY) Close() error {
	go c.closeConsole() // can wait on the reader, so never inline
	c.killed.Do(func() {
		time.AfterFunc(3*time.Second, func() {
			if c.job != 0 {
				_ = windows.TerminateJobObject(c.job, 1)
			} else {
				_ = windows.TerminateProcess(c.proc, 1)
			}
		})
	})
	return c.in.Close()
}

// ---- the user's own terminal ----

// RawMode puts f (stdin) into raw mode with VT input, and turns on VT output
// for stdout, then returns the function that restores both.
// When f is not a console it does nothing.
func RawMode(f *os.File) (restore func(), err error) {
	fd := int(f.Fd())
	if !term.IsTerminal(fd) {
		return func() {}, nil
	}
	old, err := term.MakeRaw(fd)
	if err != nil {
		return nil, err
	}
	out := windows.Handle(os.Stdout.Fd())
	var outMode uint32
	hadOut := windows.GetConsoleMode(out, &outMode) == nil
	if hadOut {
		_ = windows.SetConsoleMode(out, outMode|windows.ENABLE_PROCESSED_OUTPUT|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING)
	}
	return func() {
		_ = term.Restore(fd, old)
		if hadOut {
			_ = windows.SetConsoleMode(out, outMode)
		}
	}, nil
}

// TerminalSize returns the console size of f (use stdout), or 80x24.
func TerminalSize(f *os.File) (cols, rows uint16) {
	w, h, err := term.GetSize(int(f.Fd()))
	if err != nil || w <= 0 || h <= 0 {
		return 80, 24
	}
	return uint16(w), uint16(h)
}

// WatchResize reports size changes of f. Windows has no resize signal, so it polls.
func WatchResize(ctx context.Context, f *os.File) <-chan [2]uint16 {
	out := make(chan [2]uint16, 1)
	lc, lr := TerminalSize(f)
	go func() {
		defer close(out)
		tick := time.NewTicker(300 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-tick.C:
				c, r := TerminalSize(f)
				if c != lc || r != lr {
					lc, lr = c, r
					select {
					case out <- [2]uint16{c, r}:
					default:
					}
				}
			case <-ctx.Done():
				return
			}
		}
	}()
	return out
}
