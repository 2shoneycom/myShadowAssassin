package pkgs

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// collectPython: interpreters (uv, pyenv, conda, brew), packages in each
// interpreter's site-packages, uv/pipx tools, and pip/uv/poetry caches.
func collectPython(e *Env) []Item {
	var items []Item

	type interp struct {
		manager, name, root string // root: install dir (measured as runtime)
		sites               []string
	}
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

	for _, in := range interps {
		for _, site := range in.sites {
			for _, p := range sitePackages(site) {
				it := Item{Manager: "pip", Kind: KindPackage, Name: p.name, Version: p.version,
					Path: site, Note: in.manager + " · " + in.name, paths: p.paths}
				if p.name == "pip" || p.name == "setuptools" || p.name == "wheel" {
					it.Note += " · 기본 포함"
				} else if py := pythonBin(in.root, site); py != "" {
					it.Remove = &Action{Desc: py + " -m pip uninstall -y " + p.name,
						Argv: []string{py, "-m", "pip", "uninstall", "-y", p.name}}
				}
				items = append(items, it)
			}
		}
		if in.root == "" {
			continue
		}
		rt := Item{Manager: in.manager, Kind: KindRuntime, Name: "python", Version: in.name,
			Path: in.root, priority: 1}
		switch in.manager {
		case "uv":
			rt.Remove = &Action{Desc: "uv python uninstall " + in.name, Argv: []string{"uv", "python", "uninstall", in.name}}
		case "pyenv":
			rt.Remove = &Action{Desc: "pyenv uninstall -f " + in.name, Argv: []string{"pyenv", "uninstall", "-f", in.name}}
		case "conda":
			rt.Remove = &Action{Desc: "conda env remove -n " + in.name, Argv: []string{"conda", "env", "remove", "-y", "-n", in.name}}
			if strings.HasSuffix(in.name, "(base)") {
				rt.Remove = &Action{Desc: "conda 본체는 직접 삭제하세요", Manual: true}
			}
		}
		items = append(items, rt)
	}

	// Tools with their own venvs.
	for _, t := range subdirs(e.H(".local", "share", "uv", "tools")) {
		items = append(items, Item{Manager: "uv", Kind: KindPackage, Name: t, Note: "uv tool",
			Path:   e.H(".local", "share", "uv", "tools", t),
			Remove: &Action{Desc: "uv tool uninstall " + t, Argv: []string{"uv", "tool", "uninstall", t}}})
	}
	for _, t := range subdirs(e.H(".local", "pipx", "venvs")) {
		items = append(items, Item{Manager: "pipx", Kind: KindPackage, Name: t,
			Path:   e.H(".local", "pipx", "venvs", t),
			Remove: &Action{Desc: "pipx uninstall " + t, Argv: []string{"pipx", "uninstall", t}}})
	}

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

type pyPkg struct {
	name, version string
	paths         []string
}

// sitePackages lists installed distributions via *.dist-info/RECORD: each
// package's top-level files/dirs plus its dist-info dir.
func sitePackages(site string) []pyPkg {
	var out []pyPkg
	claimed := map[string]bool{}
	for _, name := range entries(site) {
		if !strings.HasSuffix(name, ".dist-info") && !strings.HasSuffix(name, ".egg-info") {
			continue
		}
		info := filepath.Join(site, name)
		p := pyPkg{paths: []string{info}}
		p.name, p.version = readPyMetadata(info, name)
		for _, top := range recordTops(info) {
			full := filepath.Join(site, top)
			if top == name || claimed[full] || !exists(full) {
				continue
			}
			claimed[full] = true
			p.paths = append(p.paths, full)
		}
		out = append(out, p)
	}
	return out
}

func readPyMetadata(info, dirName string) (name, version string) {
	for _, f := range []string{"METADATA", "PKG-INFO"} {
		fh, err := os.Open(filepath.Join(info, f))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(fh)
		for sc.Scan() && (name == "" || version == "") {
			line := sc.Text()
			if line == "" {
				break // end of headers
			}
			if v, ok := strings.CutPrefix(line, "Name: "); ok && name == "" {
				name = v
			}
			if v, ok := strings.CutPrefix(line, "Version: "); ok && version == "" {
				version = v
			}
		}
		fh.Close()
		if name != "" {
			return name, version
		}
	}
	base := strings.TrimSuffix(strings.TrimSuffix(dirName, ".dist-info"), ".egg-info")
	n, v := splitNameVersion(base)
	return n, v
}

// recordTops returns the distinct top-level entries listed in RECORD
// (skipping paths that escape site-packages, like ../../../bin/x).
func recordTops(info string) []string {
	fh, err := os.Open(filepath.Join(info, "RECORD"))
	if err != nil {
		return nil
	}
	defer fh.Close()
	seen := map[string]bool{}
	var out []string
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		path, _, _ := strings.Cut(sc.Text(), ",")
		path = strings.Trim(path, `"`)
		if path == "" || strings.HasPrefix(path, "..") || strings.HasPrefix(path, "/") {
			continue
		}
		top, _, _ := strings.Cut(path, "/")
		if top == "__pycache__" {
			continue
		}
		if !seen[top] {
			seen[top] = true
			out = append(out, top)
		}
	}
	return out
}
