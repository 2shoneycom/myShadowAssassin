package models

import (
	"os"
	"syscall"
)

// fileID returns the file's identity: volume serial number + file index, the
// NTFS equivalent of device + inode (shared by hardlinks, followed through
// symlinks like os.Stat). The allocated size is not read (0 = use logical size).
func fileID(p string, _ os.FileInfo) (id inode, alloc int64, ok bool) {
	name, err := syscall.UTF16PtrFromString(p)
	if err != nil {
		return inode{}, 0, false
	}
	// No access rights needed for metadata; FILE_FLAG_BACKUP_SEMANTICS also
	// allows directories. Share everything so a running model is not disturbed.
	h, err := syscall.CreateFile(name, 0,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return inode{}, 0, false
	}
	defer syscall.CloseHandle(h)
	var d syscall.ByHandleFileInformation
	if syscall.GetFileInformationByHandle(h, &d) != nil {
		return inode{}, 0, false
	}
	return inode{uint64(d.VolumeSerialNumber), uint64(d.FileIndexHigh)<<32 | uint64(d.FileIndexLow)}, 0, true
}
