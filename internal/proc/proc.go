// Package proc gathers process details: ps and lsof on macOS (proc_unix.go),
// Win32 APIs on Windows (proc_windows.go). Parsers here are OS-independent.
package proc

import (
	"bufio"
	"bytes"
	"fmt"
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
	// ParentGone: the parent process has exited (Windows, filled by ListUser).
	// macOS needs no flag: an orphan is re-parented to launchd (PPID 1).
	ParentGone bool `json:"parent_gone,omitempty"`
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

func joinInts(xs []int) string {
	s := make([]string, len(xs))
	for i, x := range xs {
		s[i] = strconv.Itoa(x)
	}
	return strings.Join(s, ",")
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

// dosPath turns an NT device path from GetMappedFileName
// ("\Device\HarddiskVolume3\Users\me\m.gguf") into a drive path ("C:\Users\me\m.gguf")
// using the device → drive map. Unknown devices are returned unchanged.
func dosPath(p string, devices map[string]string) string {
	for dev, drive := range devices {
		if strings.HasPrefix(p, dev+`\`) { // the separator keeps Volume1 from matching Volume10
			return drive + p[len(dev):]
		}
	}
	return p
}

// gpuInstancePID reads the PID from a "GPU Process Memory" counter instance
// name like "pid_18300_luid_0x00000000_0x0000DBF8_phys_0".
func gpuInstancePID(name string) (int, bool) {
	rest, ok := strings.CutPrefix(name, "pid_")
	if !ok {
		return 0, false
	}
	n, _, _ := strings.Cut(rest, "_")
	pid, err := strconv.Atoi(n)
	return pid, err == nil
}
