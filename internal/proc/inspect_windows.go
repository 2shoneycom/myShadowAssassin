package proc

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Deeper per-process inspection used by the models mode: memory-mapped files,
// loaded modules and dedicated GPU memory.

const memMapped = 0x40000 // MEM_MAPPED

var procGetMappedFileName = windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetMappedFileNameW")

// OpenFiles returns, per PID, the memory-mapped files whose path satisfies
// keep — the Windows counterpart of the files lsof lists. Model runtimes map
// their weights (llama.cpp's .gguf, safetensors), and a mapping stays visible
// even after the file handle is closed. Only pids are inspected (walking a
// process's address space takes a few ms); uid is unused on Windows.
func OpenFiles(uid int, pids []int, keep func(path string) bool) map[int][]string {
	res := map[int][]string{}
	devices := dosDevices()
	for _, pid := range pids {
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_VM_READ, false, uint32(pid))
		if err != nil {
			continue
		}
		seen := map[string]bool{}
		for _, p := range mappedFiles(h) {
			p = dosPath(p, devices)
			if !seen[p] && keep(p) {
				seen[p] = true
				res[pid] = append(res[pid], p)
			}
		}
		windows.CloseHandle(h)
	}
	return res
}

// mappedFiles lists the files behind the mapped views of a process, as NT
// device paths (\Device\HarddiskVolume3\…), one entry per view.
func mappedFiles(h windows.Handle) []string {
	var out []string
	buf := make([]uint16, windows.MAX_LONG_PATH)
	var addr, lastBase uintptr
	for {
		var mbi windows.MemoryBasicInformation
		if windows.VirtualQueryEx(h, addr, &mbi, unsafe.Sizeof(mbi)) != nil {
			break
		}
		if mbi.Type == memMapped && mbi.State == windows.MEM_COMMIT && mbi.AllocationBase != lastBase {
			lastBase = mbi.AllocationBase // a view spans several regions: ask once
			r, _, _ := procGetMappedFileName.Call(uintptr(h), mbi.BaseAddress, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
			if r > 0 {
				out = append(out, windows.UTF16ToString(buf[:r]))
			}
		}
		next := mbi.BaseAddress + mbi.RegionSize
		if next <= addr {
			break
		}
		addr = next
	}
	return out
}

// dosDevices maps NT device names to drive letters ("\Device\HarddiskVolume3" → "C:").
func dosDevices() map[string]string {
	m := map[string]string{}
	buf := make([]uint16, 1024)
	for c := 'A'; c <= 'Z'; c++ {
		drive := string(c) + ":"
		name, _ := windows.UTF16PtrFromString(drive)
		if n, err := windows.QueryDosDevice(name, &buf[0], uint32(len(buf))); err == nil && n > 0 {
			m[windows.UTF16ToString(buf[:n])] = drive
		}
	}
	return m
}

// Modules returns the lower-case file names of the DLLs loaded in a process.
func Modules(pid int) []string {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPMODULE|windows.TH32CS_SNAPMODULE32, uint32(pid))
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	var out []string
	var e windows.ModuleEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Module32First(snap, &e); err == nil; err = windows.Module32Next(snap, &e) {
		out = append(out, strings.ToLower(windows.UTF16ToString(e.Module[:])))
	}
	return out
}

var (
	pdh                         = windows.NewLazySystemDLL("pdh.dll")
	pdhOpenQuery                = pdh.NewProc("PdhOpenQueryW")
	pdhAddEnglishCounter        = pdh.NewProc("PdhAddEnglishCounterW")
	pdhCollectQueryData         = pdh.NewProc("PdhCollectQueryData")
	pdhGetFormattedCounterArray = pdh.NewProc("PdhGetFormattedCounterArrayW")
	pdhCloseQuery               = pdh.NewProc("PdhCloseQuery")
)

const (
	pdhFmtLarge = 0x00000400 // PDH_FMT_LARGE
	pdhMoreData = 0x800007D2 // PDH_MORE_DATA
)

// pdhCounterItem is PDH_FMT_COUNTERVALUE_ITEM_W with a LONGLONG value. name
// points into the same buffer PDH filled, which we keep alive while reading.
type pdhCounterItem struct {
	name   *uint16
	status uint32
	_      uint32
	value  int64
}

// GPUMemory returns the dedicated GPU memory each process uses, from the
// "GPU Process Memory" performance counters (what Task Manager shows; works
// for any GPU vendor, unlike nvidia-smi, which reports N/A per process on
// WDDM). Nil when the counters are unavailable.
func GPUMemory() map[int]int64 {
	var q uintptr
	if r, _, _ := pdhOpenQuery.Call(0, 0, uintptr(unsafe.Pointer(&q))); r != 0 {
		return nil
	}
	defer pdhCloseQuery.Call(q)
	path, _ := windows.UTF16PtrFromString(`\GPU Process Memory(*)\Dedicated Usage`)
	var counter uintptr
	if r, _, _ := pdhAddEnglishCounter.Call(q, uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&counter))); r != 0 {
		return nil
	}
	if r, _, _ := pdhCollectQueryData.Call(q); r != 0 {
		return nil
	}
	var size, count uint32
	r, _, _ := pdhGetFormattedCounterArray.Call(counter, pdhFmtLarge, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), 0)
	if r != pdhMoreData || size == 0 {
		return nil
	}
	buf := make([]byte, size)
	r, _, _ = pdhGetFormattedCounterArray.Call(counter, pdhFmtLarge, uintptr(unsafe.Pointer(&size)),
		uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&buf[0])))
	if r != 0 {
		return nil
	}
	items := unsafe.Slice((*pdhCounterItem)(unsafe.Pointer(&buf[0])), count)
	res := map[int]int64{}
	for _, it := range items {
		if it.status > 1 || it.name == nil { // PDH_CSTATUS_VALID_DATA / NEW_DATA
			continue
		}
		if pid, ok := gpuInstancePID(windows.UTF16PtrToString(it.name)); ok {
			res[pid] += it.value // one instance per adapter/segment: sum them
		}
	}
	return res
}
