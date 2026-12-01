package procs

import (
	"testing"
	"time"

	"github.com/2shoneycom/myShadowAssassin/internal/proc"
)

const winHome = `C:\Users\me`

// A Windows process table, shaped after a real machine (2026-12-02).
func winTable() []*proc.Info {
	h := time.Hour
	return []*proc.Info{
		{PID: 8424, PPID: 8000, Exe: `C:\Windows\explorer.exe`, Elapsed: 9 * h},
		{PID: 12652, PPID: 8424, Exe: `C:\Users\me\AppData\Local\Programs\Microsoft VS Code\Code.exe`, Elapsed: 8 * h},
		{PID: 13728, PPID: 12652, Exe: `C:\Users\me\AppData\Local\Programs\Microsoft VS Code\Code.exe`, Elapsed: 8 * h},
		// VS Code terminal: powershell → npm run dev → cmd /d /s /c "vite" → node vite
		{PID: 13660, PPID: 13728, Exe: `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`, Args: `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`, Elapsed: 8 * h},
		{PID: 500, PPID: 13660, Exe: `C:\Program Files\nodejs\node.exe`, Args: `"C:\Program Files\nodejs\node.exe" "C:\Program Files\nodejs\node_modules\npm\bin\npm-cli.js" run dev`,
			Cwd: `C:\Users\me\code\web`, CPU: 1.5, Elapsed: h},
		{PID: 503, PPID: 500, Exe: `C:\Windows\System32\conhost.exe`, Args: `\??\C:\Windows\system32\conhost.exe 0x4`, Elapsed: h},
		{PID: 501, PPID: 500, Exe: `C:\Windows\System32\cmd.exe`, Args: `C:\Windows\system32\cmd.exe /d /s /c "vite"`, Cwd: `C:\Users\me\code\web`, Elapsed: h},
		{PID: 502, PPID: 501, Exe: `C:\Program Files\nodejs\node.exe`, Args: `node "C:\Users\me\code\web\node_modules\vite\bin\vite.js"`, Cwd: `C:\Users\me\code\web`, CPU: 3, Elapsed: h},
		// Scheduled task (its parent belongs to another user): powershell → uv run → scheduler → venv python → base python
		{PID: 17600, PPID: 2636, Exe: `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`, Args: `powershell.exe -WindowStyle Hidden -File C:\Users\me\HezziApp\start.ps1`, Elapsed: 5 * h},
		{PID: 17412, PPID: 17600, Exe: `C:\Users\me\AppData\Local\Microsoft\WinGet\Packages\astral-sh.uv_x\uv.exe`, Args: `uv run --no-sync hezzi-scheduler`,
			Cwd: `C:\Users\me\HezziApp\releases\v1.59`, Elapsed: 5 * h},
		{PID: 16924, PPID: 17412, Exe: `C:\Users\me\HezziApp\releases\v1.59\.venv\Scripts\hezzi-scheduler.exe`, Cwd: `C:\Users\me\HezziApp\releases\v1.59`, Elapsed: 5 * h},
		{PID: 13704, PPID: 16924, Exe: `C:\Users\me\HezziApp\releases\v1.59\.venv\Scripts\python.exe`, Cwd: `C:\Users\me\HezziApp\releases\v1.59`, Elapsed: 5 * h},
		{PID: 7212, PPID: 13704, Exe: `C:\Users\me\AppData\Local\Programs\Python\Python312\python.exe`, Cwd: `C:\Users\me\HezziApp\releases\v1.59`, RSS: 15 << 20, Elapsed: 5 * h},
		// TTS server whose launcher exited: venv python → base python
		{PID: 18248, PPID: 17692, ParentGone: true, Exe: `C:\Users\me\code\AI\services\tts\.venv\Scripts\python.exe`, Args: `python server.py --port 8880`,
			Cwd: `C:\Users\me\code\AI\services\tts`, Elapsed: 6 * h},
		{PID: 18300, PPID: 18248, Exe: `C:\Users\me\AppData\Local\Programs\Python\Python312\python.exe`, Args: `python server.py --port 8880`, Cwd: `C:\Users\me\code\AI\services\tts`, Elapsed: 6 * h},
		// PowerShell window opened from the Start menu: python main.py
		{PID: 13888, PPID: 8424, Exe: `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`, Elapsed: 2 * h},
		{PID: 900, PPID: 13888, Exe: `C:\Program Files\Python312\python.exe`, Args: `python main.py`, Cwd: `C:\Users\me\code\bot`, Elapsed: 2 * h},
		// Claude Code running tests through bash
		{PID: 12872, PPID: 12652, Exe: `C:\Users\me\AppData\Local\Programs\Microsoft VS Code\Code.exe`, Elapsed: 8 * h},
		{PID: 1000, PPID: 12872, Exe: `C:\Users\me\.vscode\extensions\anthropic.claude-code\resources\native-binary\claude.exe`, Elapsed: 3 * h},
		{PID: 1001, PPID: 1000, Exe: `C:\Program Files\Git\usr\bin\bash.exe`, Args: `bash -c "python -m pytest"`, Elapsed: time.Minute},
		{PID: 1003, PPID: 1001, Exe: `C:\Users\me\code\api\.venv\Scripts\python.exe`, Args: `python -m pytest`, Cwd: `C:\Users\me\code\api`, Elapsed: time.Minute},
		// Parent PID reused by a younger, unrelated process
		{PID: 961, PPID: 8424, Exe: `C:\Users\me\code\tools\watcher.exe`, Cwd: `C:\Users\me\code\tools`, Elapsed: 10 * time.Minute},
		{PID: 960, PPID: 961, Exe: `C:\Program Files\nodejs\node.exe`, Args: `node server.js`, Cwd: `C:\Users\me\code\old`, Elapsed: 3 * h},
		// Noise: a winget-installed daemon, an app's bundled node, shadow itself
		{PID: 18356, PPID: 8424, Exe: `C:\Users\me\AppData\Local\Microsoft\WinGet\Packages\Syncthing\syncthing.exe`, Args: `syncthing serve --no-browser`, Cwd: winHome, Elapsed: 9 * h},
		{PID: 2200, PPID: 8424, Exe: `C:\Users\me\AppData\Local\Programs\SomeApp\resources\node.exe`, Args: `node helper.js`, Cwd: `C:\Users\me\code`, Elapsed: 9 * h},
		{PID: 4242, PPID: 13660, Exe: `C:\Users\me\bin\shadow.exe`, Args: `shadow procs`, Cwd: `C:\Users\me\code\web`, Elapsed: time.Second},
	}
}

func TestBuildJobsWindows(t *testing.T) {
	jobs := build(winTable(), winHome, 4242, map[int][]int{502: {5173}, 7212: {8890}, 18300: {8880}}, Options{})
	by := map[int]Job{}
	for _, j := range jobs {
		by[j.PID] = j
	}
	want := []int{500, 17412, 18248, 900, 1003, 961, 960}
	if len(jobs) != len(want) {
		var got []string
		for _, j := range jobs {
			got = append(got, j.Command)
		}
		t.Fatalf("got %d jobs: %q", len(jobs), got)
	}
	for _, pid := range want {
		if _, ok := by[pid]; !ok {
			t.Errorf("missing job %d", pid)
		}
	}

	npm := by[500]
	if len(npm.Members) != 2 || npm.Members[1].PID != 502 || npm.State != StateFG || npm.From != "VS Code" {
		t.Errorf("npm job should hold vite through cmd /c and skip conhost: %+v", npm)
	}
	if len(npm.Ports) != 1 || npm.Ports[0] != 5173 || npm.CPU != 4.5 || npm.Project != "web" {
		t.Errorf("npm aggregates: %+v", npm)
	}
	uv := by[17412]
	if len(uv.Members) != 4 || uv.State != StateFG || uv.From != "PowerShell" || uv.Project != "v1.59" ||
		len(uv.Ports) != 1 || uv.Ports[0] != 8890 || uv.Command != "uv run --no-sync hezzi-scheduler" {
		t.Errorf("scheduled uv job: %+v", uv)
	}
	if j := by[18248]; j.State != StateOrphan || j.From != "-" || len(j.Members) != 2 || j.Project != "AI/services/tts" && j.Project != "tts" {
		t.Errorf("orphan TTS job: %+v", j)
	}
	if j := by[900]; j.State != StateFG || j.From != "PowerShell" {
		t.Errorf("Start-menu PowerShell job: %+v", j)
	}
	if j := by[1003]; j.State != StateFG || j.From != "Claude Code" {
		t.Errorf("Claude Code job: %+v", j)
	}
	// 960's recorded parent is a younger process that reused the PID: not linked.
	if j := by[960]; len(by[961].Members) != 1 || j.State != StateNoTTY || j.From != "-" {
		t.Errorf("reused parent PID must not adopt the job: %+v / %+v", j, by[961])
	}
}

func TestAllWindows(t *testing.T) {
	jobs := build(winTable(), winHome, 4242, nil, Options{All: true})
	found := false
	for _, j := range jobs {
		for _, m := range j.Members {
			switch m.PID {
			case 2200, 503, 501, 4242, 13660, 8424, 12652:
				t.Errorf("must never list %d (%s)", m.PID, m.Command)
			case 18356:
				found = true
			}
		}
	}
	if !found {
		t.Error("--all should include the winget-installed daemon (other)")
	}
	if _, ok := Find(build(winTable(), winHome, 4242, nil, Options{}), 18356); ok {
		t.Error("the daemon is hidden without --all")
	}
}
