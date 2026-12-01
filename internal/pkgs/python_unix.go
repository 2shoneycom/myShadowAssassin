//go:build !windows

package pkgs

import (
	"os"
	"path/filepath"
	"strings"
)

// collectPython: interpreters (uv, pyenv, conda, brew), packages in each
// interpreter's site-packages, uv/pipx tools, and pip/uv/poetry caches.
func collectPython(e *Env) []Item {
	var interps []interp

	uvPy := e.H(".local", "share", "uv", "python")
	for _, d := range subdirs(uvPy) {
		root := filepath.Join(uvPy, d)
		interps = append(interps, interp{"uv", d, root, globSites(root)})
	}
	for _, d := range subdirs(e.H(".pyenv", "versions")) {
		root := e.H(".pyenv", "versions", d)
		interps = append(interps, interp{"pyenv", d, root, globSites(root)})
	}
	for _, base := range []string{"miniconda3", "anaconda3", "miniforge3", "mambaforge", "opt/anaconda3", "opt/miniconda3"} {
		root := e.H(base)
		if !isDir(root) {
			continue
		}
		interps = append(interps, interp{"conda", base + " (base)", root, globSites(root)})
		for _, env := range subdirs(filepath.Join(root, "envs")) {
			p := filepath.Join(root, "envs", env)
			interps = append(interps, interp{"conda", env, p, globSites(p)})
		}
	}
	// Homebrew python: the interpreter is listed by the brew collector, but its
	// site-packages (pip install --break-system-packages …) live outside Cellar.
	brewSites, _ := filepath.Glob("/opt/homebrew/lib/python3*/site-packages")
	for _, s := range brewSites {
		interps = append(interps, interp{"brew", filepath.Base(filepath.Dir(s)), "", []string{s}})
	}
	// User site for macOS' system python (pip3 install --user).
	userSites, _ := filepath.Glob(e.H("Library", "Python", "*", "lib", "python", "site-packages"))
	for _, s := range userSites {
		interps = append(interps, interp{"system", "python " + filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(s)))) + " (--user)", "", []string{s}})
	}

	items := interpItems(interps)
	items = append(items, pythonToolItems(e.H(".local", "share", "uv", "tools"), e.H(".local", "pipx", "venvs"))...)
	items = append(items,
		cacheItem("uv", "uv 캐시", uvCacheDir(e), "uv", "cache", "clean"),
		cacheItem("pip", "pip 캐시", e.H("Library", "Caches", "pip")),
		cacheItem("poetry", "poetry 캐시·가상환경", e.H("Library", "Caches", "pypoetry")),
		cacheItem("conda", "conda 패키지 캐시", e.H(".conda", "pkgs")),
	)
	return items
}

func uvCacheDir(e *Env) string {
	if v := os.Getenv("UV_CACHE_DIR"); v != "" {
		return v
	}
	return e.H(".cache", "uv")
}

func globSites(root string) []string {
	s, _ := filepath.Glob(filepath.Join(root, "lib", "python3*", "site-packages"))
	return s
}

// pythonBin finds the interpreter owning a site-packages dir.
func pythonBin(root, site string) string {
	if root == "" {
		// /opt/homebrew/lib/python3.13/site-packages → /opt/homebrew/bin/python3.13
		ver := filepath.Base(filepath.Dir(site))
		if strings.HasPrefix(site, "/opt/homebrew/") {
			p := filepath.Join("/opt/homebrew/bin", ver)
			if exists(p) {
				return p
			}
		}
		return ""
	}
	for _, n := range []string{"python3", "python"} {
		if p := filepath.Join(root, "bin", n); exists(p) {
			return p
		}
	}
	return ""
}
