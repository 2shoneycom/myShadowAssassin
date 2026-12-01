// Package proc gathers process details on macOS using ps and lsof.
package proc

import (
	"bufio"
	"bytes"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Info describes one process.
type Info struct {
	PID     int           `json:"pid"`
	PPID    int           `json:"ppid"`
	Exe     string        `json:"exe"`  // executable path (or bare name if ps reports only that)
	Args    string        `json:"args"` // full command line
	Cwd     string        `json:"cwd"`
	RSS     int64         `json:"rss_bytes"`
	Elapsed time.Duration `json:"elapsed_ns"`
	// Filled by ListUser only.
	CPU  float64 `json:"cpu_percent,omitempty"` // ps %cpu (decaying average)
	Stat string  `json:"stat,omitempty"`        // ps state flags: R S T Z, + = foreground
	TTY  string  `json:"tty,omitempty"`         // "??" when there is no controlling terminal
}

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

func parseLsofCwd(raw []byte) map[int]string {
	res := map[int]string{}
	pid := 0
	for _, line := range lines(raw) {
		if line == "" {
			continue
		}
		switch line[0] {
		case 'p':
			pid, _ = strconv.Atoi(line[1:])
		case 'n':
			if pid != 0 {
				res[pid] = line[1:]
			}
		}
	}
	return res
}

// parsePSLine parses "pid ppid rss etime comm..." (comm may contain spaces).
func parsePSLine(line string) (*Info, bool) {
	f, rest := splitFields(line, 4)
	if len(f) < 4 {
		return nil, false
	}
	pid, err1 := strconv.Atoi(f[0])
	ppid, err2 := strconv.Atoi(f[1])
	rssKB, err3 := strconv.ParseInt(f[2], 10, 64)
	el, err4 := ParseEtime(f[3])
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
		return nil, false
	}
	return &Info{PID: pid, PPID: ppid, RSS: rssKB * 1024, Elapsed: el, Exe: rest}, true
}

// ParseEtime parses ps etime format: [[dd-]hh:]mm:ss.
func ParseEtime(s string) (time.Duration, error) {
	days := 0
	if i := strings.IndexByte(s, '-'); i >= 0 {
		d, err := strconv.Atoi(s[:i])
		if err != nil {
			return 0, err
		}
		days, s = d, s[i+1:]
	}
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, fmt.Errorf("bad etime %q", s)
	}
	nums := make([]int, len(parts))
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return 0, err
		}
		nums[i] = n
	}
	h, m, sec := 0, 0, 0
	if len(nums) == 3 {
		h, m, sec = nums[0], nums[1], nums[2]
	} else {
		m, sec = nums[0], nums[1]
	}
	return time.Duration(days)*24*time.Hour + time.Duration(h)*time.Hour +
		time.Duration(m)*time.Minute + time.Duration(sec)*time.Second, nil
}

// splitFields takes n whitespace-separated fields and returns the trimmed remainder.
func splitFields(line string, n int) ([]string, string) {
	var fields []string
	s := strings.TrimLeft(line, " \t")
	for len(fields) < n && s != "" {
		i := strings.IndexAny(s, " \t")
		if i < 0 {
			fields = append(fields, s)
			s = ""
			break
		}
		fields = append(fields, s[:i])
		s = strings.TrimLeft(s[i:], " \t")
	}
	return fields, strings.TrimSpace(s)
}

func lines(b []byte) []string {
	var out []string
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		out = append(out, sc.Text())
	}
	return out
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

func joinInts(xs []int) string {
	s := make([]string, len(xs))
	for i, x := range xs {
		s[i] = strconv.Itoa(x)
	}
	return strings.Join(s, ",")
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
// user's processes whose path satisfies keep.
func OpenFiles(uid int, keep func(path string) bool) map[int][]string {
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

// parseUserPSLine: "pid ppid %cpu rss etime stat tty comm…" (comm may contain spaces).
func parseUserPSLine(line string) (*Info, bool) {
	f, rest := splitFields(line, 7)
	if len(f) < 7 {
		return nil, false
	}
	pid, err1 := strconv.Atoi(f[0])
	ppid, err2 := strconv.Atoi(f[1])
	cpu, err3 := strconv.ParseFloat(f[2], 64)
	rssKB, err4 := strconv.ParseInt(f[3], 10, 64)
	el, err5 := ParseEtime(f[4])
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil || err5 != nil {
		return nil, false
	}
	return &Info{PID: pid, PPID: ppid, CPU: cpu, RSS: rssKB * 1024, Elapsed: el,
		Stat: f[5], TTY: f[6], Exe: rest}, true
}
