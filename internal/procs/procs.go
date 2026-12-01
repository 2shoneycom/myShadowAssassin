// Package procs implements mode 2: processes I started while developing
// (python main.py, npm run dev, cargo build, a stopped `uv run`, …), grouped
// into jobs, with where they were launched from and their state.
package procs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/2shoneycom/myShadowAssassin/internal/ports"
	"github.com/2shoneycom/myShadowAssassin/internal/proc"
)

// State of a job (from its root process).
const (
	StateFG      = "fg"      // running in the foreground of a terminal
	StateBG      = "bg"      // started with & in a terminal
	StateStopped = "stopped" // suspended (Ctrl+Z) — easy to forget
	StateNoTTY   = "no-tty"  // no terminal: started by an IDE/script, or terminal closed
	StateOrphan  = "orphan"  // parent exited; now owned by launchd
)

// StateLabel is the Korean label shown in tables.
func StateLabel(s string) string {
	switch s {
	case StateFG:
		return "실행(터미널)"
	case StateBG:
		return "백그라운드"
	case StateStopped:
		return "정지됨"
	case StateNoTTY:
		return "터미널 없음"
	case StateOrphan:
		return "고아"
	}
	return s
}

// Job is a dev process together with its dev descendants (npm run dev → node vite).
type Job struct {
	PID        int           `json:"pid"` // root process
	State      string        `json:"state"`
	Kind       ports.Kind    `json:"kind"`
	From       string        `json:"from"` // launcher: VS Code, Terminal, iTerm2, tmux, Claude Code, launchd…
	Project    string        `json:"project,omitempty"`
	ProjectDir string        `json:"project_dir,omitempty"`
	Command    string        `json:"command"`
	CPU        float64       `json:"cpu_percent"` // sum over members
	RSS        int64         `json:"rss_bytes"`   // sum over members
	Uptime     time.Duration `json:"uptime_ns"`
	Ports      []int         `json:"ports,omitempty"`
	Members    []Member      `json:"members"` // root first, then descendants (depth-first)
}

// Member is one process of a job.
type Member struct {
	PID     int     `json:"pid"`
	PPID    int     `json:"ppid"`
	Depth   int     `json:"depth"`
	Command string  `json:"command"`
	Args    string  `json:"args"`
	Cwd     string  `json:"cwd"`
	CPU     float64 `json:"cpu_percent"`
	RSS     int64   `json:"rss_bytes"`
	Stat    string  `json:"stat"`
	Ports   []int   `json:"ports,omitempty"`
}

// Options for Collect.
type Options struct {
	All bool // also include editor tools and unclassified user processes
}

// Processes that are never "a dev process I ran": shells (also used as
// transparent wrappers), interactive tools, and AI agent CLIs.
var shells = map[string]bool{"sh": true, "bash": true, "zsh": true, "fish": true, "dash": true,
	"tcsh": true, "csh": true, "ksh": true, "nu": true, "login": true}

var ignoredNames = map[string]bool{
	"vim": true, "nvim": true, "vi": true, "emacs": true, "nano": true, "hx": true, "micro": true,
	"less": true, "more": true, "man": true, "top": true, "htop": true, "btop": true,
	"tmux": true, "screen": true, "zellij": true, "ssh": true, "mosh": true, "mosh-client": true,
	"git": true, "sudo": true, "caffeinate": true, "open": true, "script": true, "ssh-agent": true,
	"claude": true, "codex": true, "gemini": true, "cursor-agent": true, "copilot": true, "aider": true,
	"shadow": true,
}

// Apple's /usr/bin and /bin hold both everyday utilities (grep, head, sort…:
// pipeline noise) and the developer tools users do run. Only the latter count.
var systemDevTools = map[string]bool{
	"make": true, "gnumake": true, "cc": true, "c++": true, "gcc": true, "g++": true, "clang": true,
	"clang++": true, "ld": true, "swift": true, "swiftc": true, "swift-build": true, "swift-test": true,
	"xcodebuild": true, "xcrun": true, "lldb": true, "python3": true, "python": true, "ruby": true,
	"perl": true, "java": true, "javac": true, "php": true, "node": true, "pip3": true,
}

// wrappers are skipped when linking a process to its dev parent.
var wrappers = map[string]bool{"env": true, "time": true, "nohup": true, "caffeinate": true, "sudo": true}

// Collect lists dev jobs of the current user.
func Collect(opt Options) ([]Job, error) {
	all, err := proc.ListUser(os.Getuid())
	if err != nil {
		return nil, err
	}
	home, _ := os.UserHomeDir()
	jobs := build(all, home, os.Getpid(), ports.ListeningByPID(), opt)
	return jobs, nil
}

// build is Collect without I/O (testable).
func build(all []*proc.Info, home string, self int, listening map[int][]int, opt Options) []Job {
	byPID := map[int]*proc.Info{}
	children := map[int][]int{}
	for _, p := range all {
		byPID[p.PID] = p
		children[p.PPID] = append(children[p.PPID], p.PID)
	}

	// Never list shadow itself or anything it spawned (ps, lsof…).
	excluded := map[int]bool{}
	var excl func(int)
	excl = func(pid int) {
		excluded[pid] = true
		for _, c := range children[pid] {
			excl(c)
		}
	}
	excl(self)

	kinds := map[int]ports.Kind{}
	for _, p := range all {
		if excluded[p.PID] || strings.HasPrefix(p.Stat, "Z") {
			continue
		}
		if k, ok := classify(p, home, opt); ok {
			kinds[p.PID] = k
		}
	}

	// Link each dev process to its nearest dev ancestor, looking through
	// wrappers (`sh -c "vite"`, env, nohup).
	devParent := map[int]int{}
	for pid := range kinds {
		q := byPID[byPID[pid].PPID]
		for hops := 0; q != nil && hops < 6; hops++ {
			if _, ok := kinds[q.PID]; ok {
				devParent[pid] = q.PID
				break
			}
			if !isWrapper(q) {
				break
			}
			q = byPID[q.PPID]
		}
	}
	devChildren := map[int][]int{}
	for c, p := range devParent {
		devChildren[p] = append(devChildren[p], c)
	}

	var jobs []Job
	for pid, kind := range kinds {
		if _, hasParent := devParent[pid]; hasParent {
			continue
		}
		root := byPID[pid]
		j := Job{PID: pid, Kind: kind, State: state(root), From: launcher(root, byPID),
			Uptime: root.Elapsed, Command: ports.Summarize(root.Exe, root.Args, root.Cwd)}
		j.Project, j.ProjectDir = ports.ResolveProject(root.Cwd, home)

		var walk func(pid, depth int)
		walk = func(pid, depth int) {
			p := byPID[pid]
			m := Member{PID: p.PID, PPID: p.PPID, Depth: depth, Args: p.Args, Cwd: p.Cwd, CPU: p.CPU,
				RSS: p.RSS, Stat: p.Stat, Ports: listening[p.PID],
				Command: ports.Summarize(p.Exe, p.Args, root.Cwd)}
			j.Members = append(j.Members, m)
			j.CPU += p.CPU
			j.RSS += p.RSS
			j.Ports = append(j.Ports, m.Ports...)
			kids := devChildren[pid]
			sort.Ints(kids)
			for _, c := range kids {
				walk(c, depth+1)
			}
		}
		walk(pid, 0)
		sort.Ints(j.Ports)
		jobs = append(jobs, j)
	}
	// Oldest first: long-running leftovers are what this view is for.
	sort.Slice(jobs, func(a, b int) bool { return jobs[a].Uptime > jobs[b].Uptime })
	return jobs
}

func classify(p *proc.Info, home string, opt Options) (ports.Kind, bool) {
	exe := p.Exe
	if exe == "" {
		return "", false
	}
	base := strings.TrimPrefix(filepath.Base(exe), "-") // "-zsh" (login shell)
	if shells[base] || ignoredNames[base] {
		return "", false
	}
	// Runtimes bundled inside apps (an app's private python/node) are the app's.
	if strings.Contains(exe, ".app/Contents/") && !strings.HasPrefix(exe, "/Applications/Postgres.app/") {
		if opt.All {
			return ports.KindApp, false
		}
		return "", false
	}
	if isSystemUtility(exe, base) {
		return "", false
	}
	k := ports.Classify(exe, p.Cwd, home)
	switch k {
	case ports.KindDev, ports.KindService:
		return k, true
	case ports.KindTool, ports.KindOther:
		return k, opt.All
	}
	return "", false
}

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

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func isWrapper(p *proc.Info) bool {
	base := strings.TrimPrefix(filepath.Base(p.Exe), "-")
	if wrappers[base] {
		return true
	}
	// `sh -c "…"` runs a command for npm scripts, make, etc.; an interactive
	// shell (no -c) is where the user typed the command — not a wrapper.
	return shells[base] && strings.Contains(" "+p.Args+" ", " -c ")
}

func state(p *proc.Info) string {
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

// ---- stopping --------------------------------------------------------------------

// Find returns the job whose root is pid, or a single-member job for a member pid.
func Find(jobs []Job, pid int) (Job, bool) {
	for _, j := range jobs {
		if j.PID == pid {
			return j, true
		}
	}
	for _, j := range jobs {
		for _, m := range j.Members {
			if m.PID == pid {
				sub := j
				sub.PID, sub.Command, sub.Members, sub.Ports = m.PID, m.Command, []Member{m}, m.Ports
				sub.CPU, sub.RSS = m.CPU, m.RSS
				return sub, true
			}
		}
	}
	return Job{}, false
}

// Stop terminates every process of a job: SIGTERM (plus SIGCONT, since a
// stopped process does not act on SIGTERM until continued), wait, then SIGKILL
// the survivors when force is set.
func Stop(j Job, force bool, grace time.Duration) error {
	self := os.Getpid()
	var pids []int
	for _, m := range j.Members {
		if m.PID > 1 && m.PID != self {
			pids = append(pids, m.PID)
		}
	}
	if len(pids) == 0 {
		return errors.New("종료할 프로세스가 없습니다")
	}
	for _, pid := range pids {
		syscall.Kill(pid, syscall.SIGTERM)
		syscall.Kill(pid, syscall.SIGCONT)
	}
	alive := waitGone(pids, grace)
	if len(alive) > 0 && force {
		for _, pid := range alive {
			syscall.Kill(pid, syscall.SIGKILL)
		}
		alive = waitGone(alive, 2*time.Second)
	}
	if len(alive) > 0 {
		hint := ""
		if !force {
			hint = " (강제 종료: -f)"
		}
		return fmt.Errorf("아직 실행 중인 프로세스: %v%s", alive, hint)
	}
	return nil
}

func waitGone(pids []int, d time.Duration) []int {
	deadline := time.Now().Add(d)
	for {
		var alive []int
		for _, pid := range pids {
			if syscall.Kill(pid, 0) == nil && !ports.IsZombie(pid) {
				alive = append(alive, pid)
			}
		}
		if len(alive) == 0 || time.Now().After(deadline) {
			return alive
		}
		time.Sleep(100 * time.Millisecond)
	}
}
