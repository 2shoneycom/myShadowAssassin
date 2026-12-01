package pkgs

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// collectNode: node versions (nvm/fnm/volta/brew), global packages per version,
// and npm/pnpm/yarn/bun/corepack/playwright caches.
func collectNode(e *Env) []Item {
	var items []Item
	active := activeNodePrefix()

	// Node installations: each has its own global packages under lib/node_modules.
	type install struct{ manager, version, prefix string }
	var installs []install
	for _, v := range subdirs(e.H(".nvm", "versions", "node")) {
		installs = append(installs, install{"nvm", v, e.H(".nvm", "versions", "node", v)})
	}
	fnmDir := e.H("Library", "Application Support", "fnm", "node-versions")
	for _, v := range subdirs(fnmDir) {
		installs = append(installs, install{"fnm", v, filepath.Join(fnmDir, v, "installation")})
	}
	for _, v := range subdirs(e.H(".volta", "tools", "image", "node")) {
		installs = append(installs, install{"volta", v, e.H(".volta", "tools", "image", "node", v)})
	}
	for _, prefix := range []string{"/opt/homebrew", "/usr/local"} {
		if isDir(filepath.Join(prefix, "lib", "node_modules")) {
			installs = append(installs, install{"system", "", prefix})
		}
	}

	for _, in := range installs {
		isActive := active != "" && in.prefix == active
		for _, pkg := range globalNodePackages(filepath.Join(in.prefix, "lib", "node_modules")) {
			it := Item{Manager: "npm", Kind: KindPackage, Name: pkg.name, Version: pkg.version,
				Path: pkg.path, Note: "전역 (" + nodeLabel(in.manager, in.version) + ")"}
			if pkg.name == "npm" || pkg.name == "corepack" {
				it.Note += " · node 기본 포함"
			} else {
				bin := filepath.Join(in.prefix, "bin")
				it.Remove = &Action{
					Desc: filepath.Join(bin, "npm") + " uninstall -g " + pkg.name,
					Argv: []string{filepath.Join(bin, "npm"), "uninstall", "-g", pkg.name},
					Env:  []string{"PATH=" + bin + ":" + os.Getenv("PATH")},
				}
			}
			items = append(items, it)
		}
		if in.manager == "system" {
			continue // brew's node itself is listed by the brew collector
		}
		rt := Item{Manager: "node", Kind: KindRuntime, Name: "node", Version: in.version,
			Path: in.prefix, Note: in.manager, priority: 1}
		if isActive {
			rt.Note += " · 현재 사용 중"
			rt.Remove = &Action{Desc: "현재 사용 중인 버전은 삭제하지 않음", Manual: true}
		} else if in.manager == "nvm" {
			rt.Remove = &Action{Desc: "휴지통으로 이동 (= nvm uninstall " + in.version + ")", Trash: []string{in.prefix}}
		} else {
			rt.Remove = &Action{Desc: in.manager + "로 삭제하세요", Manual: true}
		}
		items = append(items, rt)
	}

	// Caches.
	items = append(items,
		cacheItem("npm", "npm 캐시", e.H(".npm", "_cacache"), "npm", "cache", "clean", "--force"),
		cacheItem("npm", "npx 캐시", e.H(".npm", "_npx")),
		cacheItem("yarn", "yarn 캐시", e.H("Library", "Caches", "Yarn"), "yarn", "cache", "clean"),
		cacheItem("yarn", "yarn berry 캐시", e.H(".yarn", "berry", "cache")),
		cacheItem("bun", "bun 캐시", e.H(".bun", "install", "cache"), "bun", "pm", "cache", "rm"),
		cacheItem("deno", "deno 캐시", e.H("Library", "Caches", "deno"), "deno", "clean"),
		cacheItem("node", "corepack 캐시", e.H(".cache", "node", "corepack")),
		cacheItem("node", "node-gyp 헤더", e.H("Library", "Caches", "node-gyp")),
		cacheItem("prisma", "prisma 엔진", e.H(".cache", "prisma")),
	)
	pnpmStore := e.H("Library", "pnpm", "store")
	items = append(items, cacheItem("pnpm", "pnpm store", pnpmStore, "pnpm", "store", "prune"))
	items[len(items)-1].Note = "prune은 어떤 프로젝트도 쓰지 않는 패키지만 지움"
	for _, p := range globalNodePackages(e.H("Library", "pnpm", "global", "5", "node_modules")) {
		items = append(items, Item{Manager: "pnpm", Kind: KindPackage, Name: p.name, Version: p.version,
			Path: p.path, Note: "전역", Remove: &Action{Desc: "pnpm remove -g " + p.name,
				Argv: []string{"pnpm", "remove", "-g", p.name}}})
	}
	for _, b := range subdirs(e.H("Library", "Caches", "ms-playwright")) {
		p := e.H("Library", "Caches", "ms-playwright", b)
		items = append(items, Item{Manager: "playwright", Kind: KindRuntime, Name: b, Path: p,
			Note: "브라우저", Remove: trashAction(p)})
	}
	return items
}

func nodeLabel(manager, version string) string {
	if version == "" {
		return manager
	}
	return "node " + version
}

// activeNodePrefix: the prefix of the node that `node` resolves to right now.
func activeNodePrefix() string {
	p, err := exec.LookPath("node")
	if err != nil {
		return ""
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return filepath.Dir(filepath.Dir(p)) // <prefix>/bin/node
}

type nodePkg struct{ name, version, path string }

// globalNodePackages lists packages (including @scope/name) in a node_modules dir.
func globalNodePackages(dir string) []nodePkg {
	var out []nodePkg
	for _, name := range entries(dir) {
		p := filepath.Join(dir, name)
		if strings.HasPrefix(name, "@") {
			for _, sub := range entries(p) {
				out = append(out, readNodePkg(name+"/"+sub, filepath.Join(p, sub)))
			}
			continue
		}
		if isDir(p) {
			out = append(out, readNodePkg(name, p))
		}
	}
	return out
}

func readNodePkg(name, path string) nodePkg {
	pkg := nodePkg{name: name, path: path}
	if raw, err := os.ReadFile(filepath.Join(path, "package.json")); err == nil {
		var pj struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(raw, &pj) == nil {
			pkg.version = pj.Version
		}
	}
	return pkg
}
