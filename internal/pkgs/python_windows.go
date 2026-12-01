package pkgs

import (
	"os"
	"path/filepath"
)

// collectPython: interpreters (python.org installer, uv, pyenv-win, conda),
// packages in each interpreter's site-packages, uv/pipx tools, and caches.
//
// Windows layout: an install keeps python.exe at its root and packages in
// Lib\site-packages; pip --user goes to %APPDATA%\Python\PythonXYZ\site-packages.
func collectPython(e *Env) []Item {
	la, ad := localAppData(e), appData(e)
	var interps []interp

	// python.org installer: per user, and for all users.
	for _, pat := range []string{filepath.Join(la, "Programs", "Python", "Python*"), `C:\Program Files\Python*`} {
		roots, _ := filepath.Glob(pat)
		for _, root := range roots {
			if isDir(root) {
				interps = append(interps, interp{"python.org", filepath.Base(root), root, winSites(root)})
			}
		}
	}
	uvPy := envDir("UV_PYTHON_INSTALL_DIR", filepath.Join(ad, "uv", "python"))
	for _, d := range subdirs(uvPy) {
		root := filepath.Join(uvPy, d)
		interps = append(interps, interp{"uv", d, root, winSites(root)})
	}
	for _, d := range subdirs(e.H(".pyenv", "pyenv-win", "versions")) {
		root := e.H(".pyenv", "pyenv-win", "versions", d)
		interps = append(interps, interp{"pyenv", d, root, winSites(root)})
	}
	var condaPkgs []string
	for _, base := range []string{"miniconda3", "anaconda3", "miniforge3", "mambaforge"} {
		root := e.H(base)
		if !isDir(root) {
			continue
		}
		condaPkgs = append(condaPkgs, filepath.Join(root, "pkgs"))
		interps = append(interps, interp{"conda", base + " (base)", root, winSites(root)})
		for _, env := range subdirs(filepath.Join(root, "envs")) {
			p := filepath.Join(root, "envs", env)
			interps = append(interps, interp{"conda", env, p, winSites(p)})
		}
	}
	// pip install --user: owned by the python.org interpreter of the same version.
	userSites, _ := filepath.Glob(filepath.Join(ad, "Python", "Python*", "site-packages"))
	for _, s := range userSites {
		interps = append(interps, interp{"python.org", filepath.Base(filepath.Dir(s)) + " (--user)", "", []string{s}})
	}

	items := interpItems(interps)
	items = append(items, pythonToolItems(envDir("UV_TOOL_DIR", filepath.Join(ad, "uv", "tools")),
		envDir("PIPX_HOME", e.H("pipx"))+string(filepath.Separator)+"venvs")...)
	items = append(items, pythonToolItems("", e.H(".local", "pipx", "venvs"))...) // older pipx default

	items = append(items,
		cacheItem("uv", "uv 캐시", uvCacheDir(e), "uv", "cache", "clean"),
		cacheItem("pip", "pip 캐시", filepath.Join(la, "pip", "Cache")),
		cacheItem("poetry", "poetry 캐시·가상환경", filepath.Join(la, "pypoetry", "Cache")),
		cacheItem("conda", "conda 패키지 캐시", e.H(".conda", "pkgs")),
	)
	for _, p := range condaPkgs {
		items = append(items, cacheItem("conda", "conda 패키지 캐시 ("+filepath.Base(filepath.Dir(p))+")", p, "conda", "clean", "--all", "-y"))
	}
	return items
}

func uvCacheDir(e *Env) string {
	return envDir("UV_CACHE_DIR", filepath.Join(localAppData(e), "uv", "cache"))
}

func winSites(root string) []string {
	if s := filepath.Join(root, "Lib", "site-packages"); isDir(s) {
		return []string{s}
	}
	return nil
}

// pythonBin finds the interpreter owning a site-packages dir: python.exe at
// the install root, or — for a --user site (%APPDATA%\Python\Python312\site-packages)
// — the python.org install of that version.
func pythonBin(root, site string) string {
	if root != "" {
		if p := filepath.Join(root, "python.exe"); exists(p) {
			return p
		}
		return ""
	}
	ver := filepath.Base(filepath.Dir(site)) // Python312
	home, _ := os.UserHomeDir()
	la := envDir("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
	for _, p := range []string{filepath.Join(la, "Programs", "Python", ver, "python.exe"), filepath.Join(`C:\Program Files`, ver, "python.exe")} {
		if exists(p) {
			return p
		}
	}
	return ""
}
