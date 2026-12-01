// Package ports implements mode 3: listening TCP ports I started while developing.
package ports

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/2shoneycom/myShadowAssassin/internal/proc"
)

// Listener is one listening TCP port, joined with its owning process.
type Listener struct {
	Port       int           `json:"port"`
	Addrs      []string      `json:"addrs"`
	PID        int           `json:"pid,omitempty"`
	Command    string        `json:"command"` // short label, e.g. "node vite"
	Kind       Kind          `json:"kind"`
	Project    string        `json:"project,omitempty"`
	ProjectDir string        `json:"project_dir,omitempty"`
	RSS        int64         `json:"rss_bytes,omitempty"`
	Uptime     time.Duration `json:"uptime_ns,omitempty"`
	Proc       *proc.Info    `json:"process,omitempty"`
	Container  *Container    `json:"container,omitempty"`
}

// socket is a raw lsof result before joining with process info.
type socket struct {
	pid  int
	comm string
	addr string // host part, e.g. "127.0.0.1", "*", "[::1]"
	port int
}

// Collect returns all listening TCP ports, classified and sorted.
func Collect() ([]Listener, error) {
	// lsof exits 1 when nothing matches; treat output as authoritative.
	raw, err := exec.Command("lsof", "-nP", "-iTCP", "-sTCP:LISTEN", "-F", "pcn").Output()
	if err != nil && len(raw) == 0 {
		if _, ok := err.(*exec.ExitError); !ok {
			return nil, err
		}
	}
	socks := parseLsofListen(raw)

	pidSet := map[int]bool{}
	for _, s := range socks {
		pidSet[s.pid] = true
	}
	pids := make([]int, 0, len(pidSet))
	for p := range pidSet {
		pids = append(pids, p)
	}
	infos, _ := proc.Lookup(pids)
	containers := DockerPorts()
	home, _ := os.UserHomeDir()

	// Merge IPv4/IPv6 duplicates: key = pid+port.
	type key struct{ pid, port int }
	byKey := map[key]*Listener{}
	var order []key
	for _, s := range socks {
		k := key{s.pid, s.port}
		if l, ok := byKey[k]; ok {
			if !contains(l.Addrs, s.addr) {
				l.Addrs = append(l.Addrs, s.addr)
			}
			continue
		}
		l := &Listener{Port: s.port, Addrs: []string{s.addr}, PID: s.pid, Command: s.comm}
		info := infos[s.pid]
		if info != nil {
			l.Proc, l.RSS, l.Uptime = info, info.RSS, info.Elapsed
			l.Kind = Classify(info.Exe, info.Cwd, home)
			l.Command = Summarize(info.Exe, info.Args, info.Cwd)
			l.Project, l.ProjectDir = ResolveProject(info.Cwd, home)
		} else {
			l.Kind = KindOther
		}
		if l.Kind == KindDocker {
			if c := containers[s.port]; c != nil {
				attachContainer(l, c, home)
				delete(containers, s.port)
			} else {
				l.Kind = KindApp // docker's own internal port
			}
		}
		byKey[k] = l
		order = append(order, k)
	}

	out := make([]Listener, 0, len(order)+len(containers))
	for _, k := range order {
		out = append(out, *byKey[k])
	}
	// Container ports whose host listener we couldn't see (e.g. other VM backends).
	for port, c := range containers {
		l := Listener{Port: port, Kind: KindDocker}
		attachContainer(&l, c, home)
		out = append(out, l)
	}

	sort.SliceStable(out, func(i, j int) bool {
		vi, vj := out[i].Kind.Visible(), out[j].Kind.Visible()
		if vi != vj {
			return vi
		}
		return out[i].Port < out[j].Port
	})
	return out, nil
}

func attachContainer(l *Listener, c *Container, home string) {
	// The host-side process is the docker backend VM, not the container:
	// its PID/memory/uptime would be misleading here.
	l.Container = c
	l.PID, l.RSS, l.Uptime, l.Proc = 0, 0, 0, nil
	l.Command = "docker " + c.Image
	if c.WorkingDir != "" {
		l.Project, l.ProjectDir = ResolveProject(c.WorkingDir, home)
	} else {
		l.Project = c.Name
	}
}

func parseLsofListen(raw []byte) []socket {
	var out []socket
	var pid int
	var comm string
	for _, line := range strings.Split(string(raw), "\n") {
		if line == "" {
			continue
		}
		switch line[0] {
		case 'p':
			pid, _ = strconv.Atoi(line[1:])
			comm = ""
		case 'c':
			comm = line[1:]
		case 'n':
			name := line[1:]
			i := strings.LastIndexByte(name, ':')
			if i < 0 {
				continue
			}
			port, err := strconv.Atoi(name[i+1:])
			if err != nil {
				continue
			}
			out = append(out, socket{pid: pid, comm: comm, addr: name[:i], port: port})
		}
	}
	return out
}

// ResolveProject finds the git root above dir (stopping at home) and returns
// a label ("repo" or "repo/sub/dir") and the root path. Falls back to dir itself.
// Empty for anything outside home, home itself, and ~/Library.
func ResolveProject(dir, home string) (name, path string) {
	if dir == "" || dir == "/" || dir == home {
		return "", ""
	}
	// Only directories under home are "my projects" ($TMPDIR, /usr/local… are not).
	if home != "" && (!strings.HasPrefix(dir, home+"/") || strings.HasPrefix(dir, home+"/Library/")) {
		return "", ""
	}
	for d := dir; d != "/" && d != home && d != "."; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			name = filepath.Base(d)
			if rel, err := filepath.Rel(d, dir); err == nil && rel != "." {
				name += "/" + rel
			}
			return name, d
		}
		if filepath.Dir(d) == d { // filesystem root ("\" or "C:\" on Windows): stop
			break
		}
	}
	return filepath.Base(dir), dir
}

// Summarize turns a full command line into a short label.
//
//	/…/.venv/bin/python /…/.venv/bin/uvicorn app.main:app --port 8000  →  python uvicorn app.main:app --port 8000
//	node /…/frontend/node_modules/.bin/vite                            →  node vite
func Summarize(exe, args, cwd string) string {
	if args == "" {
		return filepath.Base(exe)
	}
	toks := strings.Fields(args)
	// Executable paths can contain spaces (".app/Contents/MacOS/Code Helper"):
	// if args starts with exe, consume it as one token.
	first := filepath.Base(toks[0])
	rest := toks[1:]
	if exe != "" && strings.HasPrefix(args, exe) {
		first = filepath.Base(exe)
		rest = strings.Fields(strings.TrimPrefix(args, exe))
	}
	parts := []string{first}
	for _, t := range rest {
		parts = append(parts, shortenArg(t, cwd))
	}
	return strings.Join(parts, " ")
}

func shortenArg(t, cwd string) string {
	if !strings.HasPrefix(t, "/") {
		return t
	}
	if strings.Contains(t, "/node_modules/") || strings.Contains(t, "/bin/") {
		return filepath.Base(t)
	}
	if cwd != "" && cwd != "/" && strings.HasPrefix(t, cwd+"/") {
		return strings.TrimPrefix(t, cwd+"/")
	}
	return filepath.Base(t)
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

// ListeningByPID returns the listening TCP ports of each process (one lsof call).
func ListeningByPID() map[int][]int {
	raw, _ := exec.Command("lsof", "-nP", "-iTCP", "-sTCP:LISTEN", "-F", "pcn").Output()
	res := map[int][]int{}
	for _, s := range parseLsofListen(raw) {
		dup := false
		for _, p := range res[s.pid] {
			dup = dup || p == s.port
		}
		if !dup {
			res[s.pid] = append(res[s.pid], s.port)
		}
	}
	return res
}
