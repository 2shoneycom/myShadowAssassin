// Package du measures disk usage like `du -sx`, but in parallel and with
// hardlink de-duplication shared across every path measured by one Scanner.
package du

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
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
	var st syscall.Stat_t
	if err := syscall.Lstat(path, &st); err != nil {
		return Usage{}
	}
	var u usage
	if st.Mode&syscall.S_IFMT != syscall.S_IFDIR {
		s.count(&u, &st)
		return u.result()
	}
	s.count(&u, &st)
	var wg sync.WaitGroup
	s.walk(path, uint64(st.Dev), &u, &wg)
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

func (s *Scanner) count(u *usage, st *syscall.Stat_t) {
	if st.Nlink > 1 && st.Mode&syscall.S_IFMT != syscall.S_IFDIR {
		k := inode{uint64(st.Dev), uint64(st.Ino)}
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
	u.bytes += st.Blocks * 512
	if st.Mode&syscall.S_IFMT != syscall.S_IFDIR {
		u.files++
	}
	u.mu.Unlock()
}

// walk reads dir and recurses into subdirectories; subdirectories are handed
// to new goroutines while the semaphore has room, otherwise walked inline.
func (s *Scanner) walk(dir string, dev uint64, u *usage, wg *sync.WaitGroup) {
	f, err := os.Open(dir)
	if err != nil {
		return
	}
	names, _ := f.Readdirnames(-1)
	f.Close()

	var local int64
	var localFiles int64
	for _, name := range names {
		p := filepath.Join(dir, name)
		if _, done := s.claimed.Load(p); done {
			continue // measured on its own already
		}
		var st syscall.Stat_t
		if syscall.Lstat(p, &st) != nil {
			continue
		}
		isDir := st.Mode&syscall.S_IFMT == syscall.S_IFDIR
		if isDir && uint64(st.Dev) != dev {
			continue // mount point: belongs to another filesystem
		}
		if !isDir && st.Nlink > 1 {
			s.count(u, &st) // needs the shared inode set
		} else {
			local += st.Blocks * 512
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
