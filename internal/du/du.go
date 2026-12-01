// Package du measures disk usage like `du -sx`, but in parallel and with
// hardlink de-duplication shared across every path measured by one Scanner.
package du

import (
	"path/filepath"
	"runtime"
	"sync"
)

// Usage is the measured size of a path.
type Usage struct {
	Bytes int64 `json:"bytes"` // allocated bytes (st_blocks*512): what deleting it would free
	Files int64 `json:"files"`
}

// Scanner measures paths. Nothing is counted twice by one Scanner:
//   - a path it already measured is skipped when walking a parent, so measuring
//     a child before its parent gives the parent its *exclusive* size
//     (npm packages inside a node version dir);
//   - a hardlinked file (same inode, e.g. pnpm store ↔ node_modules) is counted
//     wherever it is met first.
type Scanner struct {
	mu      sync.Mutex
	seen    map[inode]struct{}
	claimed sync.Map      // cleaned path → struct{}: roots already measured
	sem     chan struct{} // bounds concurrent directory reads
}

type inode struct{ dev, ino uint64 }

// dirEntry is one entry of a directory listing with its metadata (readDir in stat_*.go).
type dirEntry struct {
	name string
	stat stat
}

// stat is the part of a file's metadata the scanner needs (see stat_*.go).
type stat struct {
	dir      bool   // a real directory (never a symlink or junction)
	dev, ino uint64 // filesystem and file identity
	nlink    uint64
	alloc    int64 // bytes allocated on disk
}

func New() *Scanner {
	return &Scanner{
		seen: map[inode]struct{}{},
		sem:  make(chan struct{}, 4*runtime.NumCPU()),
	}
}

// Size measures path recursively. It does not follow symlinks and does not
// cross into other filesystems (mounted disk images, volumes). Unreadable
// entries are skipped. A missing path returns zero.
func (s *Scanner) Size(path string) Usage {
	path = filepath.Clean(path)
	if _, done := s.claimed.Load(path); done {
		return Usage{}
	}
	defer s.claimed.Store(path, struct{}{})
	st, ok := lstat(path)
	if !ok {
		return Usage{}
	}
	var u usage
	s.count(&u, st)
	if !st.dir {
		return u.result()
	}
	var wg sync.WaitGroup
	s.walk(path, st.dev, &u, &wg)
	wg.Wait()
	return u.result()
}

// SizeMany measures several paths concurrently, preserving order.
func (s *Scanner) SizeMany(paths []string) []Usage {
	out := make([]Usage, len(paths))
	var wg sync.WaitGroup
	for i, p := range paths {
		wg.Add(1)
		go func(i int, p string) {
			defer wg.Done()
			out[i] = s.Size(p)
		}(i, p)
	}
	wg.Wait()
	return out
}

type usage struct {
	mu           sync.Mutex
	bytes, files int64
}

func (u *usage) result() Usage {
	u.mu.Lock()
	defer u.mu.Unlock()
	return Usage{Bytes: u.bytes, Files: u.files}
}

func (s *Scanner) count(u *usage, st stat) {
	if st.nlink > 1 && !st.dir {
		k := inode{st.dev, st.ino}
		s.mu.Lock()
		_, dup := s.seen[k]
		if !dup {
			s.seen[k] = struct{}{}
		}
		s.mu.Unlock()
		if dup {
			return
		}
	}
	u.mu.Lock()
	u.bytes += st.alloc
	if !st.dir {
		u.files++
	}
	u.mu.Unlock()
}

// walk reads dir and recurses into subdirectories; subdirectories are handed
// to new goroutines while the semaphore has room, otherwise walked inline.
func (s *Scanner) walk(dir string, dev uint64, u *usage, wg *sync.WaitGroup) {
	var local int64
	var localFiles int64
	for _, e := range readDir(dir) {
		p := filepath.Join(dir, e.name)
		if _, done := s.claimed.Load(p); done {
			continue // measured on its own already
		}
		st := e.stat
		isDir := st.dir
		if isDir && st.dev != dev {
			continue // mount point: belongs to another filesystem
		}
		if !isDir && st.nlink > 1 {
			s.count(u, st) // needs the shared inode set
		} else {
			local += st.alloc
			if !isDir {
				localFiles++
			}
		}
		if !isDir {
			continue
		}
		select {
		case s.sem <- struct{}{}:
			wg.Add(1)
			go func(p string) {
				defer func() { <-s.sem; wg.Done() }()
				s.walk(p, dev, u, wg)
			}(p)
		default:
			s.walk(p, dev, u, wg)
		}
	}
	u.mu.Lock()
	u.bytes += local
	u.files += localFiles
	u.mu.Unlock()
}
