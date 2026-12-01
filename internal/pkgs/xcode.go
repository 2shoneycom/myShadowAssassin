//go:build !windows

package pkgs

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

// collectXcode reads Xcode/CoreSimulator directories directly. It never calls
// `xcrun simctl` for listing: on a machine where CoreSimulator is out of date,
// simctl installs components as a side effect (observed 2026-12-01).
func collectXcode(e *Env) []Item {
	var items []Item
	xc := e.H("Library", "Developer", "Xcode")

	apps, _ := filepath.Glob("/Applications/Xcode*.app")
	for _, a := range apps {
		items = append(items, Item{Manager: "xcode", Kind: KindRuntime, Name: filepath.Base(a), Path: a,
			Remove: &Action{Desc: "앱 삭제는 직접 하세요", Manual: true}})
	}
	if isDir("/Library/Developer/CommandLineTools") {
		items = append(items, Item{Manager: "xcode", Kind: KindRuntime, Name: "Command Line Tools",
			Path: "/Library/Developer/CommandLineTools", Remove: &Action{Desc: "sudo 필요", Manual: true}})
	}

	for _, d := range subdirs(filepath.Join(xc, "DerivedData")) {
		p := filepath.Join(xc, "DerivedData", d)
		name := d
		if i := strings.LastIndexByte(d, '-'); i > 0 {
			name = d[:i] // "MyApp-abcdefghijk" → "MyApp"
		}
		items = append(items, Item{Manager: "xcode", Kind: KindBuild, Name: name, Note: "DerivedData",
			Path: p, Modified: modTime(p), Remove: trashAction(p)})
	}
	for _, d := range subdirs(filepath.Join(xc, "Archives")) {
		p := filepath.Join(xc, "Archives", d)
		items = append(items, Item{Manager: "xcode", Kind: KindBuild, Name: "Archives " + d, Path: p,
			Note: "배포한 빌드의 심볼 포함 — 크래시 분석에 필요할 수 있음", Remove: trashAction(p)})
	}
	for _, plat := range []string{"iOS", "macOS", "watchOS", "tvOS", "visionOS"} {
		dir := filepath.Join(xc, plat+" DeviceSupport")
		for _, d := range subdirs(dir) {
			p := filepath.Join(dir, d)
			items = append(items, Item{Manager: "xcode", Kind: KindDevice, Name: plat + " DeviceSupport", Version: d,
				Path: p, Note: "기기 연결 시 다시 생성됨", Remove: trashAction(p)})
		}
	}
	items = append(items,
		cacheItem("xcode", "Xcode 캐시", e.H("Library", "Caches", "com.apple.dt.Xcode")),
		cacheItem("xcode", "문서 캐시", filepath.Join(xc, "DocumentationCache")),
		cacheItem("xcode", "iOS 기기 로그", filepath.Join(xc, "iOS Device Logs")),
		cacheItem("xcode", "SwiftUI 프리뷰 시뮬레이터", filepath.Join(xc, "UserData", "Previews"),
			"xcrun", "simctl", "--set", "previews", "delete", "all"),
		cacheItem("xcode", "테스트용 기기 복제본", e.H("Library", "Developer", "XCTestDevices")),
		cacheItem("swiftpm", "SwiftPM 캐시", e.H("Library", "Caches", "org.swift.swiftpm")),
	)

	// Simulator runtimes: disk images registered in images.plist, and the
	// newer MobileAsset runtimes. The mounted Volumes are the same data.
	installed := map[string]bool{}
	runtimeIdx := map[string]int{} // runtime label → index in items
	for _, img := range simImages() {
		ver := runtimeLabel(img.bundleID)
		installed[ver] = true
		runtimeIdx[ver] = len(items)
		items = append(items, simRuntimeItem(ver, img.build, img.path))
	}
	assets, _ := filepath.Glob("/System/Library/AssetsV2/com_apple_MobileAsset_*SimulatorRuntime/*.asset")
	for _, a := range assets {
		plat := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(filepath.Dir(a)), "com_apple_MobileAsset_"), "SimulatorRuntime")
		ver := plistRaw(filepath.Join(a, "Info.plist"), "MobileAssetProperties.SimulatorVersion")
		build := plistRaw(filepath.Join(a, "Info.plist"), "MobileAssetProperties.Build")
		label := plat + " " + ver
		installed[label] = true
		runtimeIdx[label] = len(items)
		items = append(items, simRuntimeItem(label, build, a))
	}
	items = append(items, Item{Manager: "xcode", Kind: KindCache, Name: "시뮬레이터 dyld 캐시",
		Path: "/Library/Developer/CoreSimulator/Caches", Note: "런타임별로 다시 생성됨",
		Remove: &Action{Desc: "sudo 필요 — xcrun simctl runtime dyld_shared_cache 참고", Manual: true}})

	// Simulator devices (each has its own data dir).
	devDir := e.H("Library", "Developer", "CoreSimulator", "Devices")
	devs := subdirs(devDir)
	devItems := make([]Item, len(devs))
	var wg sync.WaitGroup
	for i, udid := range devs {
		wg.Add(1)
		go func(i int, udid string) {
			defer wg.Done()
			plist := filepath.Join(devDir, udid, "device.plist")
			name := plistRaw(plist, "name")
			rt := runtimeLabel(plistRaw(plist, "runtime"))
			it := Item{Manager: "xcode", Kind: KindDevice, Name: name, Version: rt, Path: filepath.Join(devDir, udid),
				Note: "시뮬레이터", Remove: &Action{Desc: "xcrun simctl delete " + udid, Argv: []string{"xcrun", "simctl", "delete", udid}}}
			if name == "" {
				it.Name = udid
			}
			if rt != "" && len(installed) > 0 && !installed[rt] {
				it.Note = "시뮬레이터 · 런타임 없음(실행 불가)"
			}
			devItems[i] = it
		}(i, udid)
	}
	wg.Wait()
	items = append(items, devItems...)

	// Deleting a runtime leaves its simulators unable to boot: say how many.
	perRuntime := map[string]int{}
	for _, d := range devItems {
		perRuntime[d.Version]++
	}
	for label, i := range runtimeIdx {
		if n := perRuntime[label]; n > 0 && items[i].Remove != nil && !items[i].Remove.Manual {
			items[i].Note = fmt.Sprintf("시뮬레이터 %d대가 사용", n)
			items[i].Remove.Desc += fmt.Sprintf(" (이 런타임을 쓰는 시뮬레이터 %d대는 실행 불가가 됨)", n)
		}
	}
	return items
}

// simRuntimeItem: removal goes through `simctl runtime delete <build>` — the
// build number is accepted as identifier (verified with --dry-run, 2026-12-01).
func simRuntimeItem(label, build, path string) Item {
	it := Item{Manager: "xcode", Kind: KindRuntime, Name: "시뮬레이터 " + label, Version: build, Path: path}
	if build == "" {
		it.Remove = &Action{Desc: "Xcode > Settings > Components에서 삭제하세요", Manual: true}
	} else {
		it.Remove = &Action{Desc: "xcrun simctl runtime delete " + build,
			Argv: []string{"xcrun", "simctl", "runtime", "delete", build}}
	}
	return it
}

type simImage struct{ path, bundleID, build string }

var (
	plistDmgRe    = regexp.MustCompile(`"relative" => "file://(/Library/Developer/CoreSimulator/Images/[^"]+\.dmg)"`)
	plistBundleRe = regexp.MustCompile(`"bundleIdentifier" => "([^"]+)"`)
	plistBuildRe  = regexp.MustCompile(`"build" => "([^"]+)"`)
)

// simImages parses `plutil -p images.plist` (a binary plist with types JSON
// conversion rejects). In each entry the image path precedes its runtimeInfo.
func simImages() []simImage {
	out, err := exec.Command("plutil", "-p", "/Library/Developer/CoreSimulator/Images/images.plist").Output()
	if err != nil {
		return nil
	}
	return parseSimImages(string(out))
}

func parseSimImages(text string) []simImage {
	var res []simImage
	for _, line := range strings.Split(text, "\n") {
		if m := plistDmgRe.FindStringSubmatch(line); m != nil {
			res = append(res, simImage{path: m[1]})
			continue
		}
		if len(res) == 0 {
			continue
		}
		cur := &res[len(res)-1]
		if m := plistBundleRe.FindStringSubmatch(line); m != nil && cur.bundleID == "" {
			cur.bundleID = m[1]
		}
		if m := plistBuildRe.FindStringSubmatch(line); m != nil && cur.build == "" {
			cur.build = m[1]
		}
	}
	return res
}

// runtimeLabel: "com.apple.CoreSimulator.SimRuntime.iOS-17-0" → "iOS 17.0".
func runtimeLabel(id string) string {
	s := strings.TrimPrefix(id, "com.apple.CoreSimulator.SimRuntime.")
	if s == id || s == "" {
		return id
	}
	plat, ver, ok := strings.Cut(s, "-")
	if !ok {
		return s
	}
	return plat + " " + strings.ReplaceAll(ver, "-", ".")
}

func plistRaw(file, keypath string) string {
	out, err := exec.Command("plutil", "-extract", keypath, "raw", "-o", "-", file).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func collectCocoaPods(e *Env) []Item {
	return []Item{
		cacheItem("cocoapods", "스펙 저장소", e.H(".cocoapods", "repos")),
		cacheItem("cocoapods", "pod 캐시", e.H("Library", "Caches", "CocoaPods"), "pod", "cache", "clean", "--all"),
	}
}
