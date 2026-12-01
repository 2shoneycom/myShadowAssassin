//go:build !windows

package proc

import (
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// Terminate asks a process to exit (SIGTERM).
func Terminate(pid int) error { return syscall.Kill(pid, syscall.SIGTERM) }

// Continue resumes a stopped process (SIGCONT); a stopped process does not act
// on SIGTERM until it is continued.
func Continue(pid int) error { return syscall.Kill(pid, syscall.SIGCONT) }

// Kill forcibly ends a process (SIGKILL). A process that is already gone is not an error.
func Kill(pid int) error {
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		return err
	}
	return nil
}

// Alive reports whether the process still exists. Zombies (exited, not yet
// reaped by the parent) count as gone: kill(pid, 0) still succeeds for them.
func Alive(pid int) bool {
	if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
		return false
	}
	return !IsZombie(pid)
}

// IsZombie: the process has exited but its parent has not reaped it yet.
func IsZombie(pid int) bool {
	out, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	return err == nil && strings.HasPrefix(strings.TrimSpace(string(out)), "Z")
}

// StopDesc describes how a stop is done, for confirmation prompts.
func StopDesc(force bool) string {
	if force {
		return "SIGTERM, 안 되면 SIGKILL"
	}
	return "SIGTERM"
}
