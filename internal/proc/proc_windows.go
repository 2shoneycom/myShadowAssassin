package proc

import (
	"errors"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Lookup returns process details for the given PIDs. Missing PIDs are omitted.
//
// One process snapshot gives PID, parent and image name for every process.
// Each wanted process is then opened for the rest: full executable path,
// memory, start time, and — read from its PEB — command line and working
// directory. Protected processes (System, lsass…) cannot be opened: they keep
// the bare image name, with no directory (see ports.Classify).
func Lookup(pids []int) (map[int]*Info, error) {
	out := make(map[int]*Info, len(pids))
	want := map[uint32]bool{}
	for _, p := range pids {
		if p > 0 {
			want[uint32(p)] = true
		}
	}
	if len(want) == 0 {
		return out, nil
	}
	err := eachProcess(func(e *windows.ProcessEntry32) {
		if !want[e.ProcessID] {
			return
		}
		info := &Info{PID: int(e.ProcessID), PPID: int(e.ParentProcessID), Exe: windows.UTF16ToString(e.ExeFile[:])}
		fill(info)
		out[info.PID] = info
	})
	return out, err
}

// Cwds returns the current working directory of each PID that can be read.
func Cwds(pids []int) map[int]string {
	res := map[int]string{}
	for _, pid := range pids {
		if pid <= 0 {
			continue
		}
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_VM_READ, false, uint32(pid))
		if err != nil {
			continue
		}
		if _, cwd, ok := readParams(h); ok && cwd != "" {
			res[pid] = cwd
		}
		windows.CloseHandle(h)
	}
	return res
}

// ListAll returns every process that can be seen, with path, command line
// and memory where the process can be opened.
func ListAll() ([]*Info, error) {
	var out []*Info
	err := eachProcess(func(e *windows.ProcessEntry32) {
		info := &Info{PID: int(e.ProcessID), PPID: int(e.ParentProcessID), Exe: windows.UTF16ToString(e.ExeFile[:])}
		fill(info)
		out = append(out, info)
	})
	return out, err
}

// cpuSample is how long ListUser watches CPU time to compute usage.
const cpuSample = 500 * time.Millisecond

// ListUser returns every process of the current user (uid is ignored on
// Windows: a process is ours when its token user is ours). CPU is the usage
// over a short sample, in percent of one core like ps %cpu. Stat and TTY stay
// empty: Windows has neither job-control states nor terminals.
func ListUser(uid int) ([]*Info, error) {
	me, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	type cand struct {
		info *Info
		h    windows.Handle
		cpu0 time.Duration
	}
	var cands []cand
	exists := map[int]bool{} // every PID in the snapshot, any user
	err = eachProcess(func(e *windows.ProcessEntry32) {
		exists[int(e.ProcessID)] = true
		h, ok := openProcess(e.ProcessID)
		if !ok {
			return // another user's, or protected
		}
		if !ownedBy(h, me.User.Sid) {
			windows.CloseHandle(h)
			return
		}
		info := &Info{PID: int(e.ProcessID), PPID: int(e.ParentProcessID), Exe: windows.UTF16ToString(e.ExeFile[:])}
		cands = append(cands, cand{info, h, cpuTime(h)})
	})
	t0 := time.Now()
	time.Sleep(cpuSample)
	wall := time.Since(t0)
	out := make([]*Info, 0, len(cands))
	for _, c := range cands {
		fillFrom(c.h, c.info)
		c.info.CPU = float64(cpuTime(c.h)-c.cpu0) / float64(wall) * 100
		c.info.ParentGone = parentGone(c.info, startTime(c.h), exists)
		windows.CloseHandle(c.h)
		out = append(out, c.info)
	}
	return out, err
}

// parentGone: Windows never re-parents, so an orphan keeps the PID of its
// exited parent — which may since have been reused by a newer process.
// A parent we cannot open (another user's, protected) is assumed alive.
func parentGone(p *Info, started time.Time, exists map[int]bool) bool {
	if p.PPID == 0 {
		return false // System Idle / System
	}
	if !exists[p.PPID] {
		return true
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(p.PPID))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	ps := startTime(h)
	return !ps.IsZero() && !started.IsZero() && ps.After(started) // PID reused by a younger process
}

// startTime is when the process was created (zero if unknown).
func startTime(h windows.Handle) time.Time {
	var created, exited, kernel, user windows.Filetime
	if windows.GetProcessTimes(h, &created, &exited, &kernel, &user) != nil {
		return time.Time{}
	}
	return time.Unix(0, created.Nanoseconds())
}

// openProcess opens pid for reading its details, falling back to the limited
// right alone (enough for path, memory and times) when memory reads are denied.
func openProcess(pid uint32) (windows.Handle, bool) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_VM_READ, false, pid)
	if err == nil {
		return h, true
	}
	h, err = windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	return h, err == nil
}

func ownedBy(h windows.Handle, sid *windows.SID) bool {
	var tok windows.Token
	if windows.OpenProcessToken(h, windows.TOKEN_QUERY, &tok) != nil {
		return false
	}
	defer tok.Close()
	u, err := tok.GetTokenUser()
	return err == nil && windows.EqualSid(u.User.Sid, sid)
}

// cpuTime is the kernel + user time the process has used.
func cpuTime(h windows.Handle) time.Duration {
	var created, exited, kernel, user windows.Filetime
	if windows.GetProcessTimes(h, &created, &exited, &kernel, &user) != nil {
		return 0
	}
	ticks := func(f windows.Filetime) int64 { return int64(f.HighDateTime)<<32 | int64(f.LowDateTime) }
	return time.Duration(ticks(kernel)+ticks(user)) * 100 // 100 ns units
}

// eachProcess calls fn for every process in a Toolhelp32 snapshot.
func eachProcess(fn func(*windows.ProcessEntry32)) error {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(snap)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		fn(&e)
	}
	if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil
	}
	return err
}

// fill adds what needs a process handle. Without PROCESS_VM_READ (another
// user's process) the path, memory and start time still work.
func fill(info *Info) {
	h, ok := openProcess(uint32(info.PID))
	if !ok {
		return
	}
	defer windows.CloseHandle(h)
	fillFrom(h, info)
}

func fillFrom(h windows.Handle, info *Info) {
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) == nil {
		info.Exe = windows.UTF16ToString(buf[:n])
	}
	var created, exited, kernel, user windows.Filetime
	if windows.GetProcessTimes(h, &created, &exited, &kernel, &user) == nil {
		info.Elapsed = time.Since(time.Unix(0, created.Nanoseconds())).Truncate(time.Second)
	}
	info.RSS = workingSet(h)
	if args, cwd, ok := readParams(h); ok {
		info.Args, info.Cwd = args, cwd
	}
}

var procGetProcessMemoryInfo = windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")

// processMemoryCounters is PROCESS_MEMORY_COUNTERS.
type processMemoryCounters struct {
	cb                         uint32
	pageFaultCount             uint32
	peakWorkingSetSize         uintptr
	workingSetSize             uintptr
	quotaPeakPagedPoolUsage    uintptr
	quotaPagedPoolUsage        uintptr
	quotaPeakNonPagedPoolUsage uintptr
	quotaNonPagedPoolUsage     uintptr
	pagefileUsage              uintptr
	peakPagefileUsage          uintptr
}

// workingSet is the process's resident memory, the counterpart of RSS.
func workingSet(h windows.Handle) int64 {
	var c processMemoryCounters
	c.cb = uint32(unsafe.Sizeof(c))
	if r, _, _ := procGetProcessMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&c)), uintptr(c.cb)); r == 0 {
		return 0
	}
	return int64(c.workingSetSize)
}

// Layouts of the remote structures, with every pointer as uintptr: they hold
// addresses in the *other* process, which must never sit in a Go pointer
// field (x/sys/windows declares PEB and friends with real pointers).

type processBasicInfo struct { // PROCESS_BASIC_INFORMATION
	exitStatus   uintptr // NTSTATUS, padded to pointer size
	pebBase      uintptr
	affinityMask uintptr
	basePriority uintptr // KPRIORITY, padded
	pid          uintptr
	parentPID    uintptr
}

type pebHead struct { // start of PEB, up to ProcessParameters
	flags             [4]byte
	mutant            uintptr
	imageBase         uintptr
	ldr               uintptr
	processParameters uintptr
}

type unicodeString struct { // UNICODE_STRING; length in bytes
	length, maxLength uint16
	buffer            uintptr
}

type processParams struct { // start of RTL_USER_PROCESS_PARAMETERS, up to CommandLine
	maxLength, length, flags, debugFlags uint32
	consoleHandle                        uintptr
	consoleFlags                         uint32
	stdin, stdout, stderr                uintptr
	currentDirectory                     unicodeString
	currentDirectoryHandle               uintptr
	dllPath, imagePathName, commandLine  unicodeString
}

// readParams reads the command line and working directory from the process's
// PEB (the same source Task Manager and Process Explorer use).
func readParams(h windows.Handle) (args, cwd string, ok bool) {
	var pbi processBasicInfo
	if windows.NtQueryInformationProcess(h, windows.ProcessBasicInformation,
		unsafe.Pointer(&pbi), uint32(unsafe.Sizeof(pbi)), nil) != nil || pbi.pebBase == 0 {
		return "", "", false
	}
	var peb pebHead
	if !readRemote(h, pbi.pebBase, unsafe.Pointer(&peb), unsafe.Sizeof(peb)) || peb.processParameters == 0 {
		return "", "", false
	}
	var pp processParams
	if !readRemote(h, peb.processParameters, unsafe.Pointer(&pp), unsafe.Sizeof(pp)) {
		return "", "", false
	}
	args, _ = readUnicode(h, pp.commandLine)
	cwd, _ = readUnicode(h, pp.currentDirectory)
	if len(cwd) > 3 { // "C:\dir\" → "C:\dir", but keep a drive root "C:\"
		cwd = trimTrailingSep(cwd)
	}
	return args, cwd, true
}

func readRemote(h windows.Handle, addr uintptr, dst unsafe.Pointer, size uintptr) bool {
	var n uintptr
	return windows.ReadProcessMemory(h, addr, (*byte)(dst), size, &n) == nil && n == size
}

func readUnicode(h windows.Handle, s unicodeString) (string, bool) {
	if s.length == 0 || s.buffer == 0 {
		return "", true
	}
	buf := make([]uint16, s.length/2)
	if !readRemote(h, s.buffer, unsafe.Pointer(&buf[0]), uintptr(s.length)) {
		return "", false
	}
	return windows.UTF16ToString(buf), true
}

func trimTrailingSep(p string) string {
	for len(p) > 0 && (p[len(p)-1] == '\\' || p[len(p)-1] == '/') {
		p = p[:len(p)-1]
	}
	return p
}
