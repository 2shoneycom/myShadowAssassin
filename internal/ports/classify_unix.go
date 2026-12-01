//go:build !windows

package ports

import "strings"

var systemPrefixes = []string{"/System/", "/usr/libexec/", "/usr/sbin/", "/sbin/", "/Library/Apple/"}

// isBundledRunner: inference runners inside Ollama.app.
func isBundledRunner(exe string) bool { return strings.Contains(exe, "Ollama.app/Contents/") }

// isApp: executables inside an app bundle.
func isApp(exe, home string) bool { return strings.Contains(exe, ".app/Contents/") }

// isUserToolDir: none needed on macOS — user-installed CLIs live under home
// (~/.local/bin, ~/.cargo/bin…), which the home rule already covers.
func isUserToolDir(exe, home string) bool { return false }

// BundledRuntime: a runtime shipped inside an app (an app's private python or
// node) belongs to that app, not to my work. Postgres.app is the exception: it
// is how people run a dev database.
func BundledRuntime(exe, home string) bool {
	return strings.Contains(exe, ".app/Contents/") && !strings.HasPrefix(exe, "/Applications/Postgres.app/")
}

// isSystem: macOS system locations.
func isSystem(exe string) bool {
	for _, p := range systemPrefixes {
		if strings.HasPrefix(exe, p) {
			return true
		}
	}
	return false
}
