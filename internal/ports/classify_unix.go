//go:build !windows

package ports

import "strings"

var systemPrefixes = []string{"/System/", "/usr/libexec/", "/usr/sbin/", "/sbin/", "/Library/Apple/"}

// isBundledRunner: inference runners inside Ollama.app.
func isBundledRunner(exe string) bool { return strings.Contains(exe, "Ollama.app/Contents/") }

// isApp: executables inside an app bundle.
func isApp(exe, home string) bool { return strings.Contains(exe, ".app/Contents/") }

// isSystem: macOS system locations.
func isSystem(exe string) bool {
	for _, p := range systemPrefixes {
		if strings.HasPrefix(exe, p) {
			return true
		}
	}
	return false
}
