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
//
// CLIs that package managers put in AppData (winget, pip, npm) are not apps:
// like Homebrew's on macOS, they fall through to the home rule — dev when run
// from a project folder (uv run …), otherwise other (a syncthing daemon).
func isApp(exe, home string) bool {
	if isUserToolDir(exe, home) {
		return false
	}
	for _, r := range appRoots {
		if within(exe, r) {
			return true
		}
	}
	return home != "" && within(exe, filepath.Join(home, homePrivateDir))
}

// userToolDirs: where package managers put CLIs inside the user's AppData.
var userToolDirs = []string{
	`AppData\Local\Microsoft\WinGet`, // winget portable packages (uv, ripgrep…) and their links
	`AppData\Local\Programs\Python`,  // python.org installer (per user), incl. Scripts
	`AppData\Roaming\Python`,         // pip install --user Scripts
	`AppData\Roaming\npm`,            // npm install -g
	`AppData\Local\pnpm`,             // pnpm global
	`AppData\Roaming\nvm`,            // nvm-windows node versions
}

func isUserToolDir(exe, home string) bool {
	if home == "" {
		return false
	}
	for _, d := range userToolDirs {
		if within(exe, filepath.Join(home, d)) {
			return true
		}
	}
	return false
}

// runtimeInstalls: language runtimes installed machine-wide; a runtime found
// anywhere else under Program Files / AppData came with some app.
var runtimeInstalls = []string{
	"/Program Files/nodejs/", "/Program Files/dotnet/", "/Program Files/Go/", "/Program Files/Java/",
	"/Program Files/Eclipse Adoptium/", "/Program Files/Microsoft/jdk", "/Program Files/Python",
	"/Program Files (x86)/Python", "/ProgramData/chocolatey/",
}

// BundledRuntime: a runtime shipped inside an installed app (an Electron
// app's node, an app's private python) belongs to that app.
func BundledRuntime(exe, home string) bool {
	if !isApp(exe, home) {
		return false
	}
	for _, m := range runtimeInstalls {
		if hasMarker(exe, m) {
			return false
		}
	}
	return true
}

// isSystem: the Windows folder, and protected processes (System, lsass…) whose
// path cannot be read, so only a bare image name is known.
func isSystem(exe string) bool {
	return within(exe, systemRoot) || (exe != "" && !filepath.IsAbs(exe))
}
