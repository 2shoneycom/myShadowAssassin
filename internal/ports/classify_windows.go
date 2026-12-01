package ports

import (
	"os"
	"path/filepath"
)

// Windows locations, from the environment with the usual defaults.
var (
	systemRoot = envOr("SystemRoot", `C:\Windows`)
	appRoots   = []string{
		envOr("ProgramFiles", `C:\Program Files`),
		envOr("ProgramFiles(x86)", `C:\Program Files (x86)`),
		envOr("ProgramW6432", `C:\Program Files`),
		envOr("ProgramData", `C:\ProgramData`),
	}
)

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// isBundledRunner: Ollama's install folder (the server and the runners it
// spawns on random ports), like Ollama.app on macOS.
func isBundledRunner(exe string) bool { return hasMarker(exe, "/AppData/Local/Programs/Ollama/") }

// isApp: installed programs — Program Files, ProgramData, and per-user installs
// under %APPDATA% / %LOCALAPPDATA% (VS Code, Discord, …). Runtimes installed
// there (python in AppData\Local\Programs\Python) were already taken as dev.
func isApp(exe, home string) bool {
	for _, r := range appRoots {
		if within(exe, r) {
			return true
		}
	}
	return home != "" && within(exe, filepath.Join(home, homePrivateDir))
}

// isSystem: the Windows folder, and protected processes (System, lsass…) whose
// path cannot be read, so only a bare image name is known.
func isSystem(exe string) bool {
	return within(exe, systemRoot) || (exe != "" && !filepath.IsAbs(exe))
}
