package ports

import (
	"os"
	"os/exec"
	"path/filepath"
)

// dockerExe returns the docker CLI path, or "" when it is not installed.
// Docker Desktop adds itself to PATH only for terminals started after the
// install (a VS Code terminal keeps the old PATH until VS Code restarts), so
// its default location is tried too.
func dockerExe() string {
	if p, err := exec.LookPath("docker"); err == nil {
		return p
	}
	p := filepath.Join(envOr("ProgramFiles", `C:\Program Files`), "Docker", "Docker", "resources", "bin", "docker.exe")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return ""
}
