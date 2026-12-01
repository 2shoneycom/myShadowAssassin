package proc

import (
	"errors"

	"golang.org/x/sys/windows"
)

// Windows has no SIGTERM: a process cannot be asked to exit in general. Every
// stop is TerminateProcess, like Task Manager's "End task" (user decision,
// ARCHITECTURE D17) — so Terminate and Kill do the same, and --force changes
// nothing on Windows.

// Terminate ends the process immediately.
func Terminate(pid int) error { return terminate(pid) }

// Kill ends the process immediately. A process that is already gone is not an error.
func Kill(pid int) error {
	if err := terminate(pid); err != nil && !errors.Is(err, errGone) {
		return err
	}
	return nil
}

// Continue is a no-op: there is no Ctrl+Z style stop to resume from.
func Continue(pid int) error { return nil }

// IsZombie is always false: an exited process disappears once its handles close.
func IsZombie(pid int) bool { return false }

var errGone = errors.New("프로세스가 없습니다")

func terminate(pid int) error {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			return errGone // no such PID
		}
		return err
	}
	defer windows.CloseHandle(h)
	return windows.TerminateProcess(h, 1)
}

// Alive reports whether the process is still running: its handle is not yet signaled.
func Alive(pid int) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		// Gone, or not ours to open (then it is certainly still there).
		return !errors.Is(err, windows.ERROR_INVALID_PARAMETER)
	}
	defer windows.CloseHandle(h)
	ev, err := windows.WaitForSingleObject(h, 0)
	return err == nil && ev == uint32(windows.WAIT_TIMEOUT)
}

// StopDesc describes how a stop is done, for confirmation prompts.
func StopDesc(force bool) string { return "즉시 종료" }
