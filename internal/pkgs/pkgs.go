// Package pkgs implements mode 1: everything package managers and dev tools
// have installed or cached on this machine, with disk usage.
package pkgs

import (
	"crypto/sha1"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/2shoneycom/myShadowAssassin/internal/du"
)

// Kinds of items.
const (
	KindPackage   = "package"   // something installed on purpose (npm -g, brew formula, gem…)
	KindRuntime   = "runtime"   // a language/tool version (node v20, python 3.12, gradle 8…)
	KindCache     = "cache"     // download/build caches, safe to clear
	KindBuild     = "build"     // build outputs (DerivedData, Archives)
	KindDevice    = "device"    // simulators, device support files
	KindImage     = "image"     // docker images
	KindContainer = "container" // docker containers
	KindVolume    = "volume"    // docker volumes
	KindDeps      = "deps"      // per-project dependency dirs (node_modules, .venv…)
)

// Item is one thing taking disk space.
type Item struct {
	ID       string    `json:"id"` // short stable id for `pkg rm <id>` (see itemID)
	Manager  string    `json:"manager"`
	Kind     string    `json:"kind"`
	Name     string    `json:"name"`
	Version  string    `json:"version,omitempty"`
	Note     string    `json:"note,omitempty"`
	Path     string    `json:"path,omitempty"` // main location shown to the user
	Size     int64     `json:"size_bytes"`
	Files    int64     `json:"files,omitempty"`
	Modified time.Time `json:"modified,omitempty"` // for projects/builds: last change
	Remove   *Action   `json:"remove,omitempty"`

	paths     []string // everything measured for this item (defaults to Path)
	known     bool     // Size reported by the tool itself (docker); skip du
	priority  int      // lower is measured first; see Collect
	cacheable bool     // size may be served from the size cache (see cache.go)
}

// Action describes how to remove an item.
type Action struct {
	Desc  string   `json:"desc"`
	Argv  []string `json:"argv,omitempty"`  // official command to run
	Env   []string `json:"env,omitempty"`   // extra env (e.g. PATH for a given node version)
	Trash []string `json:"trash,omitempty"` // paths to move to ~/.Trash (regenerable data)
	// Manual: the item can't be removed by shadow (needs root, or no safe command).
	Manual bool `json:"manual,omitempty"`
	// Pre: steps that must run first (e.g. remove the stopped containers using an
	// image). They destroy other things, so they run only when the user opts in
	// (pkg rm --with-containers); otherwise the item is skipped with PreReason.
	Pre       []Step `json:"pre,omitempty"`
	PreReason string `json:"pre_reason,omitempty"`
}

// Step is one command of a multi-step removal.
type Step struct {
	Desc string   `json:"desc"`
	Argv []string `json:"argv"`
}

// Collector finds items for one ecosystem.
type Collector struct {
	Name    string // manager group name used on the command line (node, python, brew…)
	Collect func(env *Env) []Item
}

// Env carries shared context for collectors.
type Env struct {
	Home string
	// ProjectRoots: where to look for per-project dependency dirs.
	ProjectRoots []string
	// Refresh ignores the size cache (project dependency dirs).
	Refresh bool
	// CacheHits is set by Collect: how many sizes came from the cache.
	CacheHits int
}

func NewEnv() *Env {
	home, _ := os.UserHomeDir()
	return &Env{Home: home, ProjectRoots: []string{home}}
}

func (e *Env) H(parts ...string) string { return filepath.Join(append([]string{e.Home}, parts...)...) }

// Collectors in display order.
var Collectors = []Collector{
	{"node", collectNode},
	{"python", collectPython},
	{"brew", collectBrew},
	{"go", collectGo},
	{"ruby", collectRuby},
	{"rust", collectRust},
	{"java", collectJava},
	{"cocoapods", collectCocoaPods},
	{"xcode", collectXcode},
	{"docker", collectDocker},
	{"projects", collectProjects},
}

// CollectorNames lists valid group names.
func CollectorNames() []string {
	var out []string
	for _, c := range Collectors {
		out = append(out, c.Name)
	}
	return out
}

// Collect runs the selected collectors (all when names is empty) and measures
// every item. Items are measured in priority order with one shared scanner so
// nested paths are counted once: e.g. npm global packages (priority 0) inside
// a node version dir (priority 1) are excluded from the node runtime's size.
func Collect(env *Env, names []string) []Item {
	var items []Item
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, c := range Collectors {
		if len(names) > 0 && !contains(names, c.Name) {
			continue
		}
		wg.Add(1)
		go func(c Collector) {
			defer wg.Done()
			got := c.Collect(env)
			mu.Lock()
			items = append(items, got...)
			mu.Unlock()
		}(c)
	}
	wg.Wait()

	cache := loadCache(cacheFile())
	if env.Refresh {
		cache.entries = map[string]cacheEntry{}
	}
	measure(items, cache)
	cache.save()
	env.CacheHits = cache.hits

	// Drop empty entries (tools not installed leave nothing behind).
	out := items[:0]
	for _, it := range items {
		if it.Size > 0 {
			it.ID = itemID(it)
			out = append(out, it)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Size > out[j].Size })
	return out
}

func measure(items []Item, cache *sizeCache) {
	sc := du.New()
	maxPrio := 0
	for _, it := range items {
		if it.priority > maxPrio {
			maxPrio = it.priority
		}
	}
	for prio := 0; prio <= maxPrio; prio++ {
		var wg sync.WaitGroup
		for i := range items {
			it := &items[i]
			if it.priority != prio || it.known {
				continue
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				paths := it.paths
				if len(paths) == 0 && it.Path != "" {
					paths = []string{it.Path}
				}
				if it.cacheable && cache != nil && len(paths) == 1 {
					if e, ok := cache.get(paths[0]); ok {
						it.Size, it.Files = e.Bytes, e.Files
						return
					}
				}
				for _, p := range paths {
					u := sc.Size(p)
					it.Size += u.Bytes
					it.Files += u.Files
				}
				if it.cacheable && cache != nil && len(paths) == 1 {
					cache.put(paths[0], it.Size, it.Files)
				}
			}()
		}
		wg.Wait()
	}
}

// Group is a summary row: one manager + kind.
type Group struct {
	Manager string `json:"manager"`
	Kind    string `json:"kind"`
	Items   int    `json:"items"`
	Size    int64  `json:"size_bytes"`
}

// Summarize groups items by manager and kind, largest first.
func Summarize(items []Item) []Group {
	idx := map[[2]string]*Group{}
	var out []*Group
	for _, it := range items {
		k := [2]string{it.Manager, it.Kind}
		g := idx[k]
		if g == nil {
			g = &Group{Manager: it.Manager, Kind: it.Kind}
			idx[k] = g
			out = append(out, g)
		}
		g.Items++
		g.Size += it.Size
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Size > out[j].Size })
	res := make([]Group, len(out))
	for i, g := range out {
		res[i] = *g
	}
	return res
}

// ---- small helpers shared by collectors ---------------------------------------

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// subdirs lists the visible subdirectories of dir.
func subdirs(dir string) []string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if e.IsDir() || (e.Type()&os.ModeSymlink == 0 && isDir(filepath.Join(dir, e.Name()))) {
			out = append(out, e.Name())
		}
	}
	return out
}

// entries lists visible entries (files and dirs) of dir.
func entries(dir string) []string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		if !strings.HasPrefix(e.Name(), ".") {
			out = append(out, e.Name())
		}
	}
	return out
}

// cacheItem is a regenerable cache directory, removed by an official command
// when given, otherwise by moving it to the Trash.
func cacheItem(manager, name, path string, argv ...string) Item {
	it := Item{Manager: manager, Kind: KindCache, Name: name, Path: path}
	if len(argv) > 0 {
		it.Remove = &Action{Desc: strings.Join(argv, " "), Argv: argv}
	} else {
		it.Remove = &Action{Desc: "휴지통으로 이동", Trash: []string{path}}
	}
	return it
}

func trashAction(paths ...string) *Action {
	return &Action{Desc: "휴지통으로 이동", Trash: paths}
}

func modTime(p string) time.Time {
	fi, err := os.Stat(p)
	if err != nil {
		return time.Time{}
	}
	return fi.ModTime()
}

// splitNameVersion splits "activesupport-7.2.2.1" → ("activesupport", "7.2.2.1"):
// the version starts at the last '-' followed by a digit.
func splitNameVersion(s string) (string, string) {
	for i := len(s) - 1; i > 0; i-- {
		if s[i] == '-' && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9' {
			return s[:i], s[i+1:]
		}
	}
	return s, ""
}

// itemID is a short id that stays the same between runs as long as the item
// does (same manager, kind, name, version and location), so it can be copied
// from a listing into `shadow pkg rm`. Names with spaces ("시뮬레이터 iOS 18.5")
// are awkward to type; ids are not.
func itemID(it Item) string {
	h := sha1.Sum([]byte(it.Manager + "\x00" + it.Kind + "\x00" + it.Name + "\x00" + it.Version + "\x00" + it.Path))
	return hex.EncodeToString(h[:])[:6]
}
