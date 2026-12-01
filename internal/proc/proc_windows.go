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

// Not yet ported (DEV_PLAN 7-3 processes, 7-4 models); those modes are gated
// by internal/platform, so these are never reached from the CLI or TUI.
var errNotPorted = errors.New("Windows에서 아직 지원하지 않습니다")

func ListAll() ([]*Info, error)                                       { return nil, errNotPorted }
func ListUser(uid int) ([]*Info, error)                               { return nil, errNotPorted }
func OpenFiles(uid int, keep func(path string) bool) map[int][]string { return map[int][]string{} }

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
	pid := uint32(info.PID)
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_VM_READ, false, pid)
	if err != nil {
		if h, err = windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid); err != nil {
			return
		}
	}
	defer windows.CloseHandle(h)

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
