package pkgs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Size cache for per-project dependency dirs. Measuring every node_modules in
// the home folder is bound by filesystem metadata speed (~150k files/s; 1.1M
// files took 7.5s on the dev machine), and these dirs rarely change between runs.
//
// An entry is reused while the dir's own mtime is unchanged (npm/pip add or
// remove top-level entries on install) and it is younger than cacheTTL.

const cacheTTL = 7 * 24 * time.Hour

type cacheEntry struct {
	Mod   int64     `json:"mod"` // dir mtime, unix nanos
	Bytes int64     `json:"bytes"`
	Files int64     `json:"files"`
	At    time.Time `json:"at"`
}

type sizeCache struct {
	mu      sync.Mutex
	path    string
	entries map[string]cacheEntry
	hits    int
	dirty   bool
}

func cacheFile() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "shadow", "sizes.json")
}

func loadCache(path string) *sizeCache {
	c := &sizeCache{path: path, entries: map[string]cacheEntry{}}
	if path == "" {
		return c
	}
	if raw, err := os.ReadFile(path); err == nil {
		json.Unmarshal(raw, &c.entries)
	}
	return c
}

func (c *sizeCache) get(p string) (cacheEntry, bool) {
	fi, err := os.Stat(p)
	if err != nil {
		return cacheEntry{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[p]
	if !ok || e.Mod != fi.ModTime().UnixNano() || time.Since(e.At) > cacheTTL {
		return cacheEntry{}, false
	}
	c.hits++
	return e, true
}

func (c *sizeCache) put(p string, bytes, files int64) {
	fi, err := os.Stat(p)
	if err != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[p] = cacheEntry{Mod: fi.ModTime().UnixNano(), Bytes: bytes, Files: files, At: time.Now()}
	c.dirty = true
}

// save writes the cache, dropping entries for paths that no longer exist.
func (c *sizeCache) save() {
	if c.path == "" || !c.dirty {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for p := range c.entries {
		if !exists(p) {
			delete(c.entries, p)
		}
	}
	raw, err := json.Marshal(c.entries)
	if err != nil {
		return
	}
	os.MkdirAll(filepath.Dir(c.path), 0o755)
	tmp := c.path + ".tmp"
	if os.WriteFile(tmp, raw, 0o644) == nil {
		os.Rename(tmp, c.path)
	}
}
