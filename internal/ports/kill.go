package ports

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// FindByPort returns all listeners on the given port.
func FindByPort(all []Listener, port int) []Listener {
	var out []Listener
	for _, l := range all {
		if l.Port == port {
			out = append(out, l)
		}
	}
	return out
}

// Stop terminates the owner of a listener.
// Containers are stopped with `docker stop`. Processes get SIGTERM, and if still
// alive after the grace period, SIGKILL when force is true.
func Stop(l Listener, force bool, grace time.Duration) error {
	if l.Container != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "docker", "stop", l.Container.Name).CombinedOutput()
		if err != nil {
			return fmt.Errorf("docker stop %s: %v: %s", l.Container.Name, err, out)
		}
		return nil
	}
	return StopPID(l.PID, force, grace)
}

// ErrStillAlive is returned when SIGTERM did not stop the process and force was not set.
var ErrStillAlive = errors.New("process still running after SIGTERM (use --force to SIGKILL)")

func StopPID(pid int, force bool, grace time.Duration) error {
	if pid <= 1 {
		return fmt.Errorf("refusing to signal pid %d", pid)
	}
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		return fmt.Errorf("SIGTERM %d: %w", pid, err)
	}
	if waitExit(pid, grace) {
		return nil
	}
	if !force {
		return ErrStillAlive
	}
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("SIGKILL %d: %w", pid, err)
	}
	if !waitExit(pid, 2*time.Second) {
		return fmt.Errorf("pid %d did not exit after SIGKILL", pid)
	}
	return nil
}

func waitExit(pid int, d time.Duration) bool {
	deadline := time.Now().Add(d)
	for {
		if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) || IsZombie(pid) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// IsZombie: the process has exited but its parent has not reaped it yet.
// kill(pid, 0) still succeeds for zombies, so check ps state explicitly.
func IsZombie(pid int) bool {
	out, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	return err == nil && strings.HasPrefix(strings.TrimSpace(string(out)), "Z")
}
