//go:build !windows

package proc

import (
	"os/exec"
	"strconv"
	"strings"
)

// Lookup returns process details for the given PIDs. Missing PIDs are omitted.
func Lookup(pids []int) (map[int]*Info, error) {
	out := make(map[int]*Info, len(pids))
	pids = validPIDs(pids)
	if len(pids) == 0 {
		return out, nil
	}
	list := joinInts(pids)

	// ps exits 1 when some PIDs no longer exist; keep whatever it printed.
	raw, _ := exec.Command("ps", "-ww", "-o", "pid=,ppid=,rss=,etime=,comm=", "-p", list).Output()
	for _, line := range lines(raw) {
		info, ok := parsePSLine(line)
		if ok {
			out[info.PID] = info
		}
	}
	if len(out) == 0 {
		return out, nil
	}

	raw, _ = exec.Command("ps", "-ww", "-o", "pid=,args=", "-p", list).Output()
	for _, line := range lines(raw) {
		f, rest := splitFields(line, 1)
		if len(f) < 1 {
			continue
		}
		if pid, err := strconv.Atoi(f[0]); err == nil {
			if info := out[pid]; info != nil {
				info.Args = rest
			}
		}
	}

	cwds := Cwds(pids)
	for pid, cwd := range cwds {
		if info := out[pid]; info != nil {
			info.Cwd = cwd
		}
	}
	return out, nil
}

// Cwds returns the current working directory of each PID via lsof.
func Cwds(pids []int) map[int]string {
	res := map[int]string{}
	if pids = validPIDs(pids); len(pids) == 0 {
		return res
	}
	raw, _ := exec.Command("lsof", "-a", "-d", "cwd", "-p", joinInts(pids), "-Fpn").Output()
	return parseLsofCwd(raw)
}

// macOS PIDs are < 100000; ps rejects the whole list if any value is out of range.
const maxPID = 99999

func validPIDs(pids []int) []int {
	out := pids[:0:0]
	for _, p := range pids {
		if p > 0 && p <= maxPID {
			out = append(out, p)
		}
	}
	return out
}

// ListAll returns every process visible to ps. Exe is set to argv[0]; Cwd is
// not filled (call Cwds for the few PIDs you need).
func ListAll() ([]*Info, error) {
	raw, err := exec.Command("ps", "-axww", "-o", "pid=,ppid=,rss=,etime=,args=").Output()
	if err != nil && len(raw) == 0 {
		return nil, err
	}
	var out []*Info
	for _, line := range lines(raw) {
		info, ok := parsePSLine(line)
		if !ok {
			continue
		}
		info.Args = info.Exe
		if f := strings.Fields(info.Args); len(f) > 0 {
			info.Exe = f[0]
		}
		out = append(out, info)
	}
	return out, nil
}

// OpenFiles returns, per PID, the paths of regular files opened by the current
// user's processes whose path satisfies keep. One lsof call covers every
// process of uid, so pids (the candidates the Windows version inspects) is unused.
func OpenFiles(uid int, pids []int, keep func(path string) bool) map[int][]string {
	res := map[int][]string{}
	raw, _ := exec.Command("lsof", "-nP", "-u", strconv.Itoa(uid), "-Fpn").Output()
	pid := 0
	for _, line := range lines(raw) {
		if line == "" {
			continue
		}
		switch line[0] {
		case 'p':
			pid, _ = strconv.Atoi(line[1:])
		case 'n':
			if p := line[1:]; keep(p) {
				res[pid] = append(res[pid], p)
			}
		}
	}
	return res
}

// ListUser returns every process of uid with state, terminal and CPU usage.
// Exe is the full executable path (ps comm), Args the command line, Cwd the
// working directory (one lsof call for all of them).
func ListUser(uid int) ([]*Info, error) {
	u := strconv.Itoa(uid)
	raw, err := exec.Command("ps", "-ww", "-U", u, "-o", "pid=,ppid=,pcpu=,rss=,etime=,stat=,tty=,comm=").Output()
	if err != nil && len(raw) == 0 {
		return nil, err
	}
	byPID := map[int]*Info{}
	var out []*Info
	for _, line := range lines(raw) {
		info, ok := parseUserPSLine(line)
		if ok {
			byPID[info.PID] = info
			out = append(out, info)
		}
	}
	raw, _ = exec.Command("ps", "-ww", "-U", u, "-o", "pid=,args=").Output()
	for _, line := range lines(raw) {
		f, rest := splitFields(line, 1)
		if len(f) == 1 {
			if pid, err := strconv.Atoi(f[0]); err == nil && byPID[pid] != nil {
				byPID[pid].Args = rest
			}
		}
	}
	raw, _ = exec.Command("lsof", "-a", "-d", "cwd", "-u", u, "-Fpn").Output()
	for pid, cwd := range parseLsofCwd(raw) {
		if info := byPID[pid]; info != nil {
			info.Cwd = cwd
		}
	}
	return out, nil
}

// GPUMemory: macOS has unified memory with no per-process GPU figure (D6), so
// there is nothing to report.
func GPUMemory() map[int]int64 { return nil }

// Modules: not needed on macOS (no GPU-based detection there).
func Modules(pid int) []string { return nil }
