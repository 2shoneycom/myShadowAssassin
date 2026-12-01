//go:build !windows

package pkgs

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// collectBrew reads Homebrew's Cellar/Caskroom directly (no `brew` call, which
// is slow and may auto-update).
func collectBrew(e *Env) []Item {
	prefix := brewPrefix()
	if prefix == "" {
		return nil
	}
	var items []Item
	cellar := filepath.Join(prefix, "Cellar")
	for _, name := range subdirs(cellar) {
		for _, ver := range subdirs(filepath.Join(cellar, name)) {
			dir := filepath.Join(cellar, name, ver)
			it := Item{Manager: "brew", Kind: KindPackage, Name: name, Version: ver, Path: dir,
				Remove: &Action{Desc: "brew uninstall " + name, Argv: []string{"brew", "uninstall", name}}}
			var rec struct {
				OnRequest    bool `json:"installed_on_request"`
				AsDependency bool `json:"installed_as_dependency"`
			}
			if raw, err := os.ReadFile(filepath.Join(dir, "INSTALL_RECEIPT.json")); err == nil && json.Unmarshal(raw, &rec) == nil {
				if rec.OnRequest {
					it.Note = "직접 설치"
				} else if rec.AsDependency {
					it.Note = "의존성"
				}
			}
			items = append(items, it)
		}
	}

	caskroom := filepath.Join(prefix, "Caskroom")
	for _, name := range subdirs(caskroom) {
		dir := filepath.Join(caskroom, name)
		it := Item{Manager: "brew", Kind: KindPackage, Name: name, Note: "cask", Path: dir,
			paths:  []string{dir},
			Remove: &Action{Desc: "brew uninstall --cask " + name, Argv: []string{"brew", "uninstall", "--cask", name}}}
		if vs := subdirs(dir); len(vs) > 0 {
			it.Version = vs[len(vs)-1]
		}
		// The app itself lives in /Applications; include it so the size is real.
		for _, app := range caskApps(filepath.Join(dir, ".metadata", "INSTALL_RECEIPT.json")) {
			p := filepath.Join("/Applications", app)
			if exists(p) {
				it.paths = append(it.paths, p)
				it.Path = p
			}
		}
		items = append(items, it)
	}

	cache := e.H("Library", "Caches", "Homebrew")
	items = append(items, cacheItem("brew", "Homebrew 다운로드 캐시", cache, "brew", "cleanup", "--prune=all", "-s"))
	return items
}

func brewPrefix() string {
	for _, p := range []string{"/opt/homebrew", "/usr/local/Homebrew"} {
		if isDir(filepath.Join(p, "Cellar")) {
			return p
		}
	}
	if out, err := exec.Command("brew", "--prefix").Output(); err == nil {
		return strings.TrimSpace(string(out))
	}
	return ""
}

// caskApps extracts app bundle names from a cask INSTALL_RECEIPT.json
// ("uninstall_artifacts": [{"app": ["LibreOffice.app"]}, …]).
func caskApps(receipt string) []string {
	raw, err := os.ReadFile(receipt)
	if err != nil {
		return nil
	}
	var rec struct {
		Artifacts []map[string]json.RawMessage `json:"uninstall_artifacts"`
	}
	if json.Unmarshal(raw, &rec) != nil {
		return nil
	}
	var apps []string
	for _, a := range rec.Artifacts {
		v, ok := a["app"]
		if !ok {
			continue
		}
		var list []any
		if json.Unmarshal(v, &list) != nil {
			continue
		}
		for _, x := range list {
			if s, ok := x.(string); ok && strings.HasSuffix(s, ".app") {
				apps = append(apps, filepath.Base(s))
			}
		}
	}
	return apps
}
