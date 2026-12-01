package pkgs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// collectNode: node versions (installer, nvm-windows, fnm, volta), global
// packages, and npm/pnpm/yarn/bun/deno/playwright caches.
//
// Windows layout: node.exe and npm.cmd sit at the install root and a
// version's own packages in <root>\node_modules; `npm i -g` with the default
// prefix goes to %APPDATA%\npm\node_modules, shared by every version.
func collectNode(e *Env) []Item {
	la, ad := localAppData(e), appData(e)
	var items []Item
	active := activeNodeDir()

	type install struct{ manager, version, dir string }
	var installs []install
	nvm := envDir("NVM_HOME", filepath.Join(ad, "nvm"))
	for _, v := range subdirs(nvm) {
		if exists(filepath.Join(nvm, v, "node.exe")) {
			installs = append(installs, install{"nvm", v, filepath.Join(nvm, v)})
		}
	}
	fnm := envDir("FNM_DIR", filepath.Join(ad, "fnm"))
	for _, v := range subdirs(filepath.Join(fnm, "node-versions")) {
		installs = append(installs, install{"fnm", v, filepath.Join(fnm, "node-versions", v, "installation")})
	}
	for _, v := range subdirs(filepath.Join(la, "Volta", "tools", "image", "node")) {
		installs = append(installs, install{"volta", v, filepath.Join(la, "Volta", "tools", "image", "node", v)})
	}
	if sys := `C:\Program Files\nodejs`; exists(filepath.Join(sys, "node.exe")) {
		installs = append(installs, install{"system", "", sys})
	}

	for _, in := range installs {
		label := nodeLabel(in.manager, in.version)
		items = append(items, npmGlobals(filepath.Join(in.dir, "node_modules"), in.dir, label)...)
		rt := Item{Manager: "node", Kind: KindRuntime, Name: "node", Version: in.version,
			Path: in.dir, Note: in.manager, priority: 1}
		switch {
		case active != "" && strings.EqualFold(in.dir, active):
			rt.Note += " · 현재 사용 중"
			rt.Remove = &Action{Desc: "현재 사용 중인 버전은 삭제하지 않음", Manual: true}
		case in.manager == "nvm":
			v := strings.TrimPrefix(in.version, "v")
			rt.Remove = &Action{Desc: "nvm uninstall " + v, Argv: []string{"nvm", "uninstall", v}}
		case in.manager == "system":
			rt.Remove = &Action{Desc: "설정 > 앱에서 Node.js 제거", Manual: true}
		default:
			rt.Remove = &Action{Desc: in.manager + "로 삭제하세요", Manual: true}
		}
		items = append(items, rt)
	}
	// npm's default global prefix, shared by all versions.
	items = append(items, npmGlobals(filepath.Join(ad, "npm", "node_modules"), "", "npm prefix")...)

	items = append(items,
		cacheItem("npm", "npm 캐시", filepath.Join(la, "npm-cache", "_cacache"), "npm", "cache", "clean", "--force"),
		cacheItem("npm", "npx 캐시", filepath.Join(la, "npm-cache", "_npx")),
		cacheItem("yarn", "yarn 캐시", filepath.Join(la, "Yarn", "Cache"), "yarn", "cache", "clean"),
		cacheItem("yarn", "yarn berry 캐시", e.H(".yarn", "berry", "cache")),
		cacheItem("bun", "bun 캐시", e.H(".bun", "install", "cache"), "bun", "pm", "cache", "rm"),
		cacheItem("deno", "deno 캐시", filepath.Join(la, "deno"), "deno", "clean"),
		cacheItem("node", "corepack 캐시", filepath.Join(la, "node", "corepack")),
		cacheItem("node", "node-gyp 헤더", filepath.Join(la, "node-gyp", "Cache")),
		cacheItem("prisma", "prisma 엔진", e.H(".cache", "prisma")),
	)
	pnpm := envDir("PNPM_HOME", filepath.Join(la, "pnpm"))
	items = append(items, cacheItem("pnpm", "pnpm store", filepath.Join(pnpm, "store"), "pnpm", "store", "prune"))
	items[len(items)-1].Note = "prune은 어떤 프로젝트도 쓰지 않는 패키지만 지움"
	for _, p := range globalNodePackages(filepath.Join(pnpm, "global", "5", "node_modules")) {
		items = append(items, Item{Manager: "pnpm", Kind: KindPackage, Name: p.name, Version: p.version,
			Path: p.path, Note: "전역", Remove: &Action{Desc: "pnpm remove -g " + p.name,
				Argv: []string{"pnpm", "remove", "-g", p.name}}})
	}
	pw := filepath.Join(la, "ms-playwright")
	for _, b := range subdirs(pw) {
		p := filepath.Join(pw, b)
		items = append(items, Item{Manager: "playwright", Kind: KindRuntime, Name: b, Path: p,
			Note: "브라우저", Remove: trashAction(p)})
	}
	return items
}

// npmGlobals lists global packages in a node_modules dir. nodeDir, when set,
// is the node install whose npm.cmd removes them; otherwise npm on PATH.
func npmGlobals(dir, nodeDir, label string) []Item {
	var items []Item
	for _, pkg := range globalNodePackages(dir) {
		it := Item{Manager: "npm", Kind: KindPackage, Name: pkg.name, Version: pkg.version,
			Path: pkg.path, Note: "전역 (" + label + ")"}
		if pkg.name == "npm" || pkg.name == "corepack" {
			it.Note += " · node 기본 포함"
		} else if nodeDir != "" {
			npm := filepath.Join(nodeDir, "npm.cmd")
			it.Remove = &Action{Desc: npm + " uninstall -g " + pkg.name,
				Argv: []string{npm, "uninstall", "-g", pkg.name},
				Env:  []string{"PATH=" + nodeDir + string(os.PathListSeparator) + os.Getenv("PATH")}}
		} else {
			it.Remove = &Action{Desc: "npm uninstall -g " + pkg.name, Argv: []string{"npm", "uninstall", "-g", pkg.name}}
		}
		items = append(items, it)
	}
	return items
}

// activeNodeDir: the install dir of the node that `node` resolves to now
// (through nvm-windows' symlink, e.g. C:\nvm4w\nodejs → %APPDATA%\nvm\v20.11.0).
func activeNodeDir() string {
	p, err := exec.LookPath("node")
	if err != nil {
		return ""
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return filepath.Dir(p)
}
