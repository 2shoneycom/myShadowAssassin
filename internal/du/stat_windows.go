package du

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

// Windows sizes approximate "size on disk" (what deleting frees):
//   - a file's size is rounded up to the 4 KiB NTFS cluster;
//   - cloud placeholders (OneDrive "online-only" files) take no local space;
//   - compressed and sparse files report their real allocation.
//
// Not handled (ARCHITECTURE D17-4): hardlinks are not detected (nlink is
// always 1: knowing a file's link count means opening it, too slow for
// node_modules), so pnpm's hardlinked store is counted once per link. dev is
// always 0: mount points are reparse points, which are never walked into.
//
// Junctions and symlinks have a mode type other than ModeDir, so they are
// never walked into (no loops through AppData's legacy junctions).

const cluster = 4096

const (
	attrSparse           = 0x200
	attrCompressed       = 0x800
	attrOffline          = 0x1000
	attrRecallOnOpen     = 0x40000
	attrRecallOnDataRead = 0x400000
)

func lstat(path string) (stat, bool) {
	fi, err := os.Lstat(path)
	if err != nil {
		return stat{}, false
	}
	return fromInfo(path, fi), true
}

// readDir lists dir with each entry's metadata. On Windows the directory
// listing (FindNextFile) already carries size and attributes, so no per-file
// system call is needed — this is what makes scanning fast.
func readDir(dir string) []dirEntry {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]dirEntry, 0, len(ents))
	for _, e := range ents {
		fi, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, dirEntry{e.Name(), fromInfo(filepath.Join(dir, e.Name()), fi)})
	}
	return out
}

func fromInfo(path string, fi fs.FileInfo) stat {
	st := stat{dir: fi.Mode().Type() == fs.ModeDir, nlink: 1}
	if st.dir || !fi.Mode().IsRegular() {
		return st
	}
	var attrs uint32
	if d, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok {
		attrs = d.FileAttributes
	}
	switch {
	case attrs&(attrOffline|attrRecallOnOpen|attrRecallOnDataRead) != 0:
		st.alloc = 0
	case attrs&(attrSparse|attrCompressed) != 0:
		st.alloc = compressedSize(path, fi.Size())
	default:
		st.alloc = roundUp(fi.Size())
	}
	return st
}

func roundUp(n int64) int64 { return (n + cluster - 1) / cluster * cluster }

var procGetCompressedFileSize = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCompressedFileSizeW")

// compressedSize is the bytes actually allocated to a compressed or sparse file.
func compressedSize(path string, logical int64) int64 {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return roundUp(logical)
	}
	var high uint32
	low, _, e := procGetCompressedFileSize.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&high)))
	if uint32(low) == 0xFFFFFFFF && e != syscall.Errno(0) {
		return roundUp(logical)
	}
	return roundUp(int64(high)<<32 | int64(uint32(low)))
}
