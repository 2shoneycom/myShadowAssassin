//go:build !windows

package models

import (
	"os"
	"syscall"
)

// fileID returns the file's identity (device + inode) and allocated bytes.
func fileID(_ string, fi os.FileInfo) (id inode, alloc int64, ok bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return inode{}, 0, false
	}
	return inode{uint64(st.Dev), uint64(st.Ino)}, st.Blocks * 512, true
}
