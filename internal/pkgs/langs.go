package pkgs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func collectGo(e *Env) []Item {
	gopath := os.Getenv("GOPATH")
	if gopath == "" {
		gopath = e.H("go")
	}
	modcache, gocache := filepath.Join(gopath, "pkg", "mod"), e.H("Library", "Caches", "go-build")
	if _, err := exec.LookPath("go"); err == nil {
		if out, err := exec.Command("go", "env", "GOMODCACHE", "GOCACHE").Output(); err == nil {
			if lines := strings.Split(strings.TrimSpace(string(out)), "\n"); len(lines) == 2 {
				modcache, gocache = lines[0], lines[1]
			}
		}
	}
	items := []Item{
		cacheItem("go", "모듈 캐시", modcache, "go", "clean", "-modcache"),
		cacheItem("go", "빌드 캐시", gocache, "go", "clean", "-cache"),
	}
	bin := filepath.Join(gopath, "bin")
	for _, name := range entries(bin) {
		p := filepath.Join(bin, name)
		items = append(items, Item{Manager: "go", Kind: KindPackage, Name: name, Path: p,
			Note: "go install", Remove: trashAction(p)})
	}
	return items
}

func collectRuby(e *Env) []Item {
	var items []Item
	dirs, _ := filepath.Glob(e.H(".gem", "ruby", "*", "gems"))
	brewGems, _ := filepath.Glob("/opt/homebrew/lib/ruby/gems/*/gems")
	for _, gemsDir := range append(dirs, brewGems...) {
		rubyVer := filepath.Base(filepath.Dir(gemsDir))
		where := "brew ruby " + rubyVer
		if strings.HasPrefix(gemsDir, e.Home) {
			where = "~/.gem " + rubyVer
		}
		for _, g := range subdirs(gemsDir) {
			name, ver := splitNameVersion(g)
			it := Item{Manager: "gem", Kind: KindPackage, Name: name, Version: ver,
				Path: filepath.Join(gemsDir, g), Note: where}
			// The matching gemspec lives in ../specifications.
			if spec := filepath.Join(filepath.Dir(gemsDir), "specifications", g+".gemspec"); exists(spec) {
				it.paths = []string{it.Path, spec}
			}
			if strings.HasPrefix(gemsDir, "/opt/homebrew/") {
				it.Remove = &Action{Desc: "gem uninstall " + name + " -v " + ver,
					Argv: []string{"/opt/homebrew/opt/ruby/bin/gem", "uninstall", name, "-v", ver, "-x"}}
			} else {
				it.Remove = &Action{Desc: "gem uninstall --user-install " + name + " -v " + ver,
					Argv: []string{"gem", "uninstall", "--user-install", name, "-v", ver, "-x"}}
			}
			items = append(items, it)
		}
	}
	return items
}

func collectRust(e *Env) []Item {
	var items []Item
	for _, tc := range subdirs(e.H(".rustup", "toolchains")) {
		items = append(items, Item{Manager: "rustup", Kind: KindRuntime, Name: "rust", Version: tc,
			Path:   e.H(".rustup", "toolchains", tc),
			Remove: &Action{Desc: "rustup toolchain uninstall " + tc, Argv: []string{"rustup", "toolchain", "uninstall", tc}}})
	}
	for _, b := range entries(e.H(".cargo", "bin")) {
		if strings.HasPrefix(b, "rustup") || contains([]string{"cargo", "rustc", "rustdoc", "rust-gdb", "rust-lldb", "rust-analyzer", "rustfmt", "cargo-fmt", "cargo-clippy", "clippy-driver"}, b) {
			continue // rustup proxies
		}
		items = append(items, Item{Manager: "cargo", Kind: KindPackage, Name: b, Path: e.H(".cargo", "bin", b),
			Remove: &Action{Desc: "cargo uninstall " + b, Argv: []string{"cargo", "uninstall", b}}})
	}
	items = append(items,
		cacheItem("cargo", "crates 레지스트리", e.H(".cargo", "registry")),
		cacheItem("cargo", "git 의존성", e.H(".cargo", "git")),
	)
	return items
}

func collectJava(e *Env) []Item {
	items := []Item{
		cacheItem("maven", "로컬 저장소 (~/.m2)", e.H(".m2", "repository")),
		cacheItem("gradle", "의존성·빌드 캐시", e.H(".gradle", "caches")),
		cacheItem("gradle", "데몬 로그", e.H(".gradle", "daemon")),
	}
	for _, d := range subdirs(e.H(".gradle", "wrapper", "dists")) {
		p := e.H(".gradle", "wrapper", "dists", d)
		items = append(items, Item{Manager: "gradle", Kind: KindRuntime, Name: "gradle", Version: strings.TrimPrefix(d, "gradle-"),
			Path: p, Note: "wrapper", Remove: trashAction(p)})
	}
	for _, d := range subdirs(e.H(".gradle", "jdks")) {
		p := e.H(".gradle", "jdks", d)
		items = append(items, Item{Manager: "gradle", Kind: KindRuntime, Name: "jdk", Version: d, Path: p,
			Note: "toolchain", Remove: trashAction(p)})
	}
	// Android SDK & emulators.
	sdk := os.Getenv("ANDROID_HOME")
	if sdk == "" {
		sdk = e.H("Library", "Android", "sdk")
	}
	for _, part := range []string{"system-images", "platforms", "build-tools", "ndk", "emulator", "sources"} {
		for _, v := range subdirs(filepath.Join(sdk, part)) {
			p := filepath.Join(sdk, part, v)
			items = append(items, Item{Manager: "android", Kind: KindRuntime, Name: part, Version: v, Path: p,
				Remove: &Action{Desc: "Android Studio SDK Manager에서 삭제하세요", Manual: true}})
		}
	}
	for _, avd := range entries(e.H(".android", "avd")) {
		if strings.HasSuffix(avd, ".avd") {
			p := e.H(".android", "avd", avd)
			items = append(items, Item{Manager: "android", Kind: KindDevice, Name: strings.TrimSuffix(avd, ".avd"), Path: p,
				Note: "에뮬레이터", Remove: &Action{Desc: "Device Manager에서 삭제하세요", Manual: true}})
		}
	}
	return items
}

func collectCocoaPods(e *Env) []Item {
	return []Item{
		cacheItem("cocoapods", "스펙 저장소", e.H(".cocoapods", "repos")),
		cacheItem("cocoapods", "pod 캐시", e.H("Library", "Caches", "CocoaPods"), "pod", "cache", "clean", "--all"),
	}
}
