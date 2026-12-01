package du

import (
	"io/fs"
	"os"
)

// lstat reads metadata from the directory entry, without opening the file.
//
// Simplified for now (refined when the packages mode is ported, DEV_PLAN 7-5):
//   - size is the logical size, not the allocated size;
//   - hardlinks are not detected (nlink is always 1), so pnpm's hardlinked
//     store is counted once per link;
//   - dev is always 0: Windows mount points are reparse points, which are
//     already never walked into.
//
// Junctions and symlinks have a mode type other than ModeDir, so they are
// never walked into (no loops through AppData's legacy junctions).
func lstat(path string) (stat, bool) {
	fi, err := os.Lstat(path)
	if err != nil {
		return stat{}, false
	}
	st := stat{dir: fi.Mode().Type() == fs.ModeDir, nlink: 1}
	if !st.dir {
		st.alloc = fi.Size()
	}
	return st, true
}
