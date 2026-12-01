package procs

import (
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/2shoneycom/myShadowAssassin/internal/ports"
	"github.com/2shoneycom/myShadowAssassin/internal/proc"
)

const home = "/Users/me"

// A realistic process table (shapes taken from a real machine).
func table() []*proc.Info {
	h := time.Hour
	return []*proc.Info{
		{PID: 1, PPID: 0, Exe: "/sbin/launchd"},
		{PID: 604, PPID: 1, Exe: "/Applications/Visual Studio Code.app/Contents/MacOS/Code", TTY: "??", Stat: "S"},
		{PID: 2575, PPID: 604, Exe: "/Applications/Visual Studio Code.app/Contents/Frameworks/Code Helper.app/Contents/MacOS/Code Helper", TTY: "??", Stat: "S"},
		// VS Code terminal: zsh → uv run (stopped with Ctrl+Z) → python
		{PID: 68382, PPID: 2575, Exe: "/bin/zsh", Args: "/bin/zsh -il", TTY: "ttys012", Stat: "Ss+"},
		{PID: 69060, PPID: 68382, Exe: "/opt/homebrew/bin/uv", Args: "uv run hezzi-chat", Cwd: home + "/proj/ai", TTY: "ttys012", Stat: "T", Elapsed: 141 * h},
		{PID: 69068, PPID: 69060, Exe: home + "/proj/ai/.venv/bin/python", Args: home + "/proj/ai/.venv/bin/python " + home + "/proj/ai/.venv/bin/hezzi-chat", Cwd: home + "/proj/ai", TTY: "ttys012", Stat: "T", RSS: 100 << 20},
		// Terminal.app: npm run dev → sh -c vite → node vite (foreground)
		{PID: 41586, PPID: 1, Exe: "/System/Applications/Utilities/Terminal.app/Contents/MacOS/Terminal", TTY: "??", Stat: "S"},
		{PID: 41591, PPID: 41586, Exe: "-zsh", Args: "-zsh", TTY: "ttys000", Stat: "S"},
		{PID: 500, PPID: 41591, Exe: "node", Args: "npm run dev", Cwd: home + "/proj/web", TTY: "ttys000", Stat: "S+", CPU: 1.5, RSS: 50 << 20, Elapsed: h},
		{PID: 501, PPID: 500, Exe: "/bin/sh", Args: "sh -c vite", Cwd: home + "/proj/web", TTY: "ttys000", Stat: "S+"},
		{PID: 502, PPID: 501, Exe: "node", Args: "node " + home + "/proj/web/node_modules/.bin/vite", Cwd: home + "/proj/web", TTY: "ttys000", Stat: "S+", CPU: 3, RSS: 80 << 20},
		// python main.py & in the same terminal
		{PID: 600, PPID: 41591, Exe: "/usr/bin/python3", Args: "python3 main.py", Cwd: home + "/proj/bot", TTY: "ttys000", Stat: "S", Elapsed: 2 * h},
		// nohup'ed then terminal closed → orphan, no tty
		{PID: 700, PPID: 1, Exe: home + "/proj/srv/target/release/srv", Args: home + "/proj/srv/target/release/srv --port 9000", Cwd: home + "/proj/srv", TTY: "??", Stat: "S", Elapsed: 30 * h},
		// gcc compiling
		{PID: 800, PPID: 41591, Exe: "/usr/bin/gcc", Args: "gcc -O2 main.c", Cwd: home + "/proj/c", TTY: "ttys000", Stat: "R+"},
		// noise that must be ignored
		{PID: 900, PPID: 41591, Exe: "/usr/bin/head", Args: "head -60", Cwd: home + "/proj/c", TTY: "ttys000", Stat: "S+"},
		{PID: 906, PPID: 41591, Exe: "sort", Args: "sort", Cwd: home + "/proj/c", TTY: "ttys000", Stat: "S+"}, // bare name
		{PID: 901, PPID: 41591, Exe: "/opt/homebrew/bin/nvim", Args: "nvim main.c", Cwd: home + "/proj/c", TTY: "ttys000", Stat: "S+"},
		{PID: 902, PPID: 2575, Exe: home + "/.vscode/extensions/ms-python/bin/pet", Args: "pet server", TTY: "??", Stat: "S"},
		{PID: 903, PPID: 1, Exe: "/Applications/LibreOffice.app/Contents/Resources/python", Args: "python x", Cwd: home, TTY: "??", Stat: "S"},
		{PID: 904, PPID: 41591, Exe: "/opt/homebrew/bin/git", Args: "git fsmonitor--daemon run", Cwd: home + "/proj/web", TTY: "??", Stat: "S"},
		{PID: 905, PPID: 500, Exe: "node", Args: "node zombie", Stat: "Z"},
		// Claude Code running a test
		{PID: 1000, PPID: 2575, Exe: home + "/.vscode/extensions/anthropic.claude-code/native-binary/claude", TTY: "??", Stat: "S"},
		{PID: 1001, PPID: 1000, Exe: "/bin/zsh", Args: "/bin/zsh -c go test ./...", Cwd: home + "/proj/go", TTY: "??", Stat: "S"},
		{PID: 1002, PPID: 1001, Exe: "/opt/homebrew/bin/go", Args: "go test ./...", Cwd: home + "/proj/go", TTY: "??", Stat: "S"},
		// shadow itself and what it spawned
		{PID: 4242, PPID: 41591, Exe: "/opt/homebrew/bin/shadow", Args: "shadow procs", Cwd: home + "/proj/web", TTY: "ttys000", Stat: "S+"},
		{PID: 4243, PPID: 4242, Exe: "/usr/sbin/lsof", Args: "lsof", TTY: "ttys000", Stat: "S+"},
	}
}

func TestBuildJobs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("macOS process table: ported to Windows in DEV_PLAN Phase 7-3")
	}
	jobs := build(table(), home, 4242, map[int][]int{502: {5173}, 700: {9000}}, Options{})
	byPID := map[int]Job{}
	for _, j := range jobs {
		byPID[j.PID] = j
	}
	want := []int{69060, 500, 600, 700, 800, 1002}
	if len(jobs) != len(want) {
		var got []string
		for _, j := range jobs {
			got = append(got, j.Command)
		}
		t.Fatalf("got %d jobs: %v", len(jobs), got)
	}
	for _, pid := range want {
		if _, ok := byPID[pid]; !ok {
			t.Errorf("missing job %d", pid)
		}
	}

	uv := byPID[69060]
	if uv.State != StateStopped || uv.From != "VS Code" || uv.Project != "ai" || len(uv.Members) != 2 || uv.RSS != 100<<20 {
		t.Errorf("uv job: %+v", uv)
	}
	npm := byPID[500]
	if len(npm.Members) != 2 || npm.Members[1].PID != 502 || npm.State != StateFG || npm.From != "Terminal" {
		t.Errorf("npm job should contain vite through the sh -c wrapper: %+v", npm)
	}
	if len(npm.Ports) != 1 || npm.Ports[0] != 5173 || npm.CPU != 4.5 {
		t.Errorf("npm aggregates: ports=%v cpu=%v", npm.Ports, npm.CPU)
	}
	if byPID[600].State != StateBG {
		t.Errorf("python main.py & should be bg: %s", byPID[600].State)
	}
	if j := byPID[700]; j.State != StateOrphan || j.From != "launchd" {
		t.Errorf("orphan: %+v", j)
	}
	if j := byPID[1002]; j.From != "Claude Code" || j.State != StateNoTTY {
		t.Errorf("claude-run job: %+v", j)
	}
	// Oldest first.
	if jobs[0].PID != 69060 {
		t.Errorf("first job = %d", jobs[0].PID)
	}
}

func TestAllIncludesTools(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("macOS process table: ported to Windows in DEV_PLAN Phase 7-3")
	}
	jobs := build(table(), home, 4242, nil, Options{All: true})
	found := false
	for _, j := range jobs {
		if j.PID == 902 && j.Kind == ports.KindTool {
			found = true
		}
		if j.PID == 900 || j.PID == 4243 || j.PID == 901 || j.PID == 906 {
			t.Errorf("must never list %d (%s)", j.PID, j.Command)
		}
	}
	if !found {
		t.Error("--all should include editor tool processes")
	}
}

func TestFindMember(t *testing.T) {
	jobs := build(table(), home, 4242, nil, Options{})
	j, ok := Find(jobs, 502) // vite, a member of the npm job
	if !ok || len(j.Members) != 1 || j.PID != 502 || !strings.Contains(j.Command, "vite") {
		t.Errorf("member lookup: %+v", j)
	}
	if _, ok := Find(jobs, 12345); ok {
		t.Error("unknown pid")
	}
}
