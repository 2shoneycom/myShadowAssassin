//go:build !windows

package ports

import "os/exec"

// dockerExe returns the docker CLI path, or "" when it is not installed.
func dockerExe() string {
	p, _ := exec.LookPath("docker")
	return p
}
