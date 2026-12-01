package procs

import "github.com/2shoneycom/myShadowAssassin/internal/proc"

// Windows has no job control (no &, no Ctrl+Z) and no TTYs, so a job is one of
// three states (user decision, ARCHITECTURE D17-2):
//   - started from a terminal: a shell (cmd, PowerShell, bash…) is an ancestor
//   - no terminal: launched directly by an IDE, Explorer, a scheduled task…
//   - orphan: the process that started it has exited
func state(p *proc.Info, byPID map[int]*proc.Info) string {
	switch {
	case p.ParentGone:
		return StateOrphan
	case hasShellAncestor(p, byPID):
		return StateFG
	}
	return StateNoTTY
}

// isSystemUtility: Windows' everyday commands live in C:\Windows (and Git's in
// Program Files), which ports.Classify already marks system/app.
func isSystemUtility(exe, base string) bool { return false }

// launcher names the app the job was started from: the nearest recognizable
// ancestor. A shell window opened from Explorer / the Start menu is named
// after the shell ("PowerShell"), not "Explorer".
func launcher(p *proc.Info, byPID map[int]*proc.Info) string {
	if p.ParentGone {
		return "-"
	}
	shell := ""
	q := parentOf(p, byPID)
	for hops := 0; q != nil && hops < 12; hops++ {
		name := progName(q.Exe)
		if app := windowsLaunchers[name]; app != "" {
			if name == "explorer" && shell != "" {
				return shell
			}
			return app
		}
		if s := shellNames[name]; s != "" {
			shell = s
		}
		q = parentOf(q, byPID)
	}
	if shell != "" {
		return shell
	}
	return "-"
}

var windowsLaunchers = map[string]string{
	"code": "VS Code", "code - insiders": "VS Code", "cursor": "Cursor", "windsurf": "Windsurf", "zed": "Zed",
	"windowsterminal": "Windows Terminal", "wezterm-gui": "WezTerm", "alacritty": "Alacritty", "tabby": "Tabby",
	"claude": "Claude Code", "codex": "Codex",
	"idea64": "IntelliJ", "pycharm64": "PyCharm", "webstorm64": "WebStorm", "goland64": "GoLand",
	"rider64": "Rider", "clion64": "CLion", "studio64": "Android Studio", "devenv": "Visual Studio",
	"explorer": "탐색기",
}

var shellNames = map[string]string{
	"powershell": "PowerShell", "pwsh": "PowerShell", "cmd": "명령 프롬프트", "bash": "bash",
}
