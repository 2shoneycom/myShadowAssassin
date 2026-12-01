package pkgs

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/2shoneycom/myShadowAssassin/internal/ports"
)

// depDir describes a per-project dependency/build directory to look for.
type depDir struct {
	name    string   // directory name
	sibling []string // one of these must exist next to it (empty: check marker inside)
	marker  string   // file that must exist inside (for venvs)
	label   string
}

var depDirs = []depDir{
	{name: "node_modules", sibling: []string{"package.json"}, label: "node_modules"},
	{name: ".venv", marker: "pyvenv.cfg", label: "python venv"},
	{name: "venv", marker: "pyvenv.cfg", label: "python venv"},
	{name: "env", marker: "pyvenv.cfg", label: "python venv"},
	{name: "target", sibling: []string{"Cargo.toml"}, label: "rust target"},
	{name: "Pods", sibling: []string{"Podfile"}, label: "CocoaPods"},
	{name: ".next", sibling: []string{"package.json"}, label: "next 빌드"},
	{name: ".turbo", sibling: []string{"package.json", "turbo.json"}, label: "turbo 캐시"},
	{name: ".gradle", sibling: []string{"build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts"}, label: "gradle 캐시"},
	{name: ".dart_tool", sibling: []string{"pubspec.yaml"}, label: "dart_tool"},
}

// Directories under home that never contain projects (or are covered by other collectors).
var skipHomeDirs = map[string]bool{
	"Library": true, "Applications": true, "Movies": true, "Music": true, "Pictures": true,
	"Public": true, "go": true, "miniconda3": true, "anaconda3": true, "miniforge3": true,
	"AppData": true, "scoop": true, // Windows: per-user app data, scoop's apps
}

// collectProjects walks the project roots (directories only, in parallel) and
// reports dependency dirs. Hidden directories are skipped except the targets.
func collectProjects(e *Env) []Item {
	var mu sync.Mutex
	var found []Item
	sem := make(chan struct{}, 4*runtime.NumCPU())
	var wg sync.WaitGroup

	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		ents, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		names := map[string]bool{}
		for _, en := range ents {
			names[en.Name()] = true
		}
		for _, en := range ents {
			if en.Type() != fs.ModeDir { // symlinks and Windows junctions are not followed
				continue
			}
			name := en.Name()
			p := filepath.Join(dir, name)
			if depth == 0 && dir == e.Home && skipHomeDirs[name] {
				continue
			}
			if d, ok := matchDep(name, p, names); ok {
				label := projectLabel(dir, e.Home)
				mu.Lock()
				found = append(found, Item{Manager: "project", Kind: KindDeps, Name: label, Version: d.label,
					Path: p, Modified: modTime(p), Remove: trashAction(p), priority: 2, cacheable: true})
				mu.Unlock()
				continue
			}
			if strings.HasPrefix(name, ".") || name == "node_modules" {
				continue
			}
			select {
			case sem <- struct{}{}:
				wg.Add(1)
				go func(p string) {
					defer func() { <-sem; wg.Done() }()
					walk(p, depth+1)
				}(p)
			default:
				walk(p, depth+1)
			}
		}
	}
	for _, root := range e.ProjectRoots {
		walk(root, 0)
	}
	wg.Wait()
	return found
}

func matchDep(name, path string, siblings map[string]bool) (depDir, bool) {
	for _, d := range depDirs {
		if d.name != name {
			continue
		}
		if d.marker != "" {
			if exists(filepath.Join(path, d.marker)) {
				return d, true
			}
			continue
		}
		for _, s := range d.sibling {
			if siblings[s] {
				return d, true
			}
		}
	}
	return depDir{}, false
}

// projectLabel names the project owning dir: the git repo (+ subdir) when there
// is one, otherwise "parent/dir" since a bare "backend" says little.
func projectLabel(dir, home string) string {
	label, root := ports.ResolveProject(dir, home)
	if label == "" {
		return filepath.Base(dir)
	}
	if root == dir && !exists(filepath.Join(dir, ".git")) {
		if parent := filepath.Base(filepath.Dir(dir)); parent != "/" && filepath.Dir(dir) != home {
			return parent + "/" + label
		}
	}
	return label
}
