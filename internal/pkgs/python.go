package pkgs

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// interp is one Python installation: its install dir (measured as the
// runtime; empty when another collector owns it) and its site-packages dirs.
type interp struct {
	manager, name, root string
	sites               []string
}

// interpItems lists the packages in each interpreter's site-packages and the
// interpreter itself, with the official way to remove each.
func interpItems(interps []interp) []Item {
	var items []Item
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
		case "python.org":
			rt.Remove = &Action{Desc: "설정 > 앱에서 Python " + in.name + " 제거", Manual: true}
		}
		items = append(items, rt)
	}
	return items
}

// pythonToolItems: CLI tools installed into their own venvs by uv and pipx.
func pythonToolItems(uvTools, pipxVenvs string) []Item {
	var items []Item
	for _, t := range subdirs(uvTools) {
		items = append(items, Item{Manager: "uv", Kind: KindPackage, Name: t, Note: "uv tool",
			Path:   filepath.Join(uvTools, t),
			Remove: &Action{Desc: "uv tool uninstall " + t, Argv: []string{"uv", "tool", "uninstall", t}}})
	}
	for _, t := range subdirs(pipxVenvs) {
		items = append(items, Item{Manager: "pipx", Kind: KindPackage, Name: t,
			Path:   filepath.Join(pipxVenvs, t),
			Remove: &Action{Desc: "pipx uninstall " + t, Argv: []string{"pipx", "uninstall", t}}})
	}
	return items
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
