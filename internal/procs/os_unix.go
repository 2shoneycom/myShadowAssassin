//go:build !windows

package procs

import (
	"path/filepath"
	"strings"

	"github.com/2shoneycom/myShadowAssassin/internal/proc"
)

// isSystemUtility: an everyday macOS command (grep, head, sleep…). ps reports
// some executables by bare name ("head"), so also look them up in /usr/bin, /bin.
var systemUtilityExists = func(base string) bool {
	return exists("/usr/bin/"+base) || exists("/bin/"+base)
}

func isSystemUtility(exe, base string) bool {
	if systemDevTools[base] {
		return false
	}
	if strings.HasPrefix(exe, "/usr/bin/") || strings.HasPrefix(exe, "/bin/") {
		return true
	}
	return !strings.Contains(exe, "/") && systemUtilityExists(base)
}

func state(p *proc.Info, byPID map[int]*proc.Info) string {
	switch {
	case strings.HasPrefix(p.Stat, "T"):
		return StateStopped
	case p.TTY == "??" || p.TTY == "":
		if p.PPID == 1 {
			return StateOrphan
		}
		return StateNoTTY
	case strings.Contains(p.Stat, "+"):
		return StateFG
	}
	return StateBG
}

// launcher names the app or tool the job was started from by walking up the
// parent chain; the nearest recognizable ancestor wins.
func launcher(p *proc.Info, byPID map[int]*proc.Info) string {
	if p.PPID == 1 {
		return "launchd"
	}
	q := byPID[p.PPID]
	for hops := 0; q != nil && hops < 12; hops++ {
		if name := launcherName(q.Exe); name != "" {
			return name
		}
		if q.PPID <= 1 {
			break
		}
		q = byPID[q.PPID]
	}
	return "-"
}

var knownApps = []struct{ marker, name string }{
	{"Visual Studio Code.app", "VS Code"}, {"Cursor.app", "Cursor"}, {"Windsurf.app", "Windsurf"},
	{"Zed.app", "Zed"}, {"iTerm.app", "iTerm2"}, {"Terminal.app", "Terminal"}, {"Warp.app", "Warp"},
	{"Ghostty.app", "Ghostty"}, {"WezTerm.app", "WezTerm"}, {"kitty.app", "kitty"}, {"Alacritty.app", "Alacritty"},
	{"IntelliJ IDEA", "IntelliJ"}, {"PyCharm", "PyCharm"}, {"WebStorm", "WebStorm"}, {"GoLand", "GoLand"},
	{"Android Studio.app", "Android Studio"}, {"Xcode.app", "Xcode"},
}

func launcherName(exe string) string {
	base := filepath.Base(exe)
	switch base {
	case "claude":
		return "Claude Code"
	case "codex":
		return "Codex"
	case "tmux":
		return "tmux"
	case "screen":
		return "screen"
	}
	for _, a := range knownApps {
		if strings.Contains(exe, a.marker) {
			return a.name
		}
	}
	if i := strings.Index(exe, ".app/Contents/"); i > 0 {
		return strings.TrimSuffix(filepath.Base(exe[:i+4]), ".app")
	}
	return ""
}
