package ports

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"github.com/2shoneycom/myShadowAssassin/internal/proc"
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
		docker := dockerExe()
		if docker == "" {
			return fmt.Errorf("docker stop %s: docker CLI를 찾을 수 없습니다", l.Container.Name)
		}
		out, err := exec.CommandContext(ctx, docker, "stop", l.Container.Name).CombinedOutput()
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
	if err := proc.Terminate(pid); err != nil {
		return fmt.Errorf("SIGTERM %d: %w", pid, err)
	}
	if waitExit(pid, grace) {
		return nil
	}
	if !force {
		return ErrStillAlive
	}
	if err := proc.Kill(pid); err != nil {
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
		if !proc.Alive(pid) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
}
