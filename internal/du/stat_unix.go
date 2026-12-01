//go:build !windows

package du

import "syscall"

// lstat reads metadata without following symlinks. Size is allocated blocks
// (st_blocks*512), so sparse files count what they really use.
func lstat(path string) (stat, bool) {
	var st syscall.Stat_t
	if syscall.Lstat(path, &st) != nil {
		return stat{}, false
	}
	return stat{
		dir:   st.Mode&syscall.S_IFMT == syscall.S_IFDIR,
		dev:   uint64(st.Dev),
		ino:   uint64(st.Ino),
		nlink: uint64(st.Nlink),
		alloc: st.Blocks * 512,
	}, true
}
