package pkgs

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func mkfile(t *testing.T, p, content string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSplitNameVersion(t *testing.T) {
	cases := map[string][2]string{
		"activesupport-7.2.2.1": {"activesupport", "7.2.2.1"},
		"CFPropertyList-3.0.7":  {"CFPropertyList", "3.0.7"},
		"aws-sdk-core-3.1.0":    {"aws-sdk-core", "3.1.0"},
		"noversion":             {"noversion", ""},
	}
	for in, want := range cases {
		if n, v := splitNameVersion(in); n != want[0] || v != want[1] {
			t.Errorf("%s → %s %s", in, n, v)
		}
	}
}

func TestSitePackages(t *testing.T) {
	site := t.TempDir()
	mkfile(t, filepath.Join(site, "requests-2.32.0.dist-info", "METADATA"), "Metadata-Version: 2.1\nName: requests\nVersion: 2.32.0\n\nbody")
	mkfile(t, filepath.Join(site, "requests-2.32.0.dist-info", "RECORD"),
		"requests/__init__.py,sha256=x,10\nrequests/api.py,sha256=y,20\n../../../bin/req,,\nrequests-2.32.0.dist-info/METADATA,,\n__pycache__/x.pyc,,\n")
	mkfile(t, filepath.Join(site, "requests", "__init__.py"), "x")
	mkfile(t, filepath.Join(site, "six-1.16.0.dist-info", "RECORD"), "six.py,,\n")
	mkfile(t, filepath.Join(site, "six.py"), "x")

	got := sitePackages(site)
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	byName := map[string]pyPkg{}
	for _, p := range got {
		byName[p.name] = p
	}
	if r := byName["requests"]; r.version != "2.32.0" || len(r.paths) != 2 {
		t.Errorf("requests: %+v", r)
	}
	if s := byName["six"]; s.version != "1.16.0" || len(s.paths) != 2 { // name from dir when METADATA missing
		t.Errorf("six: %+v", s)
	}
}

func TestGlobalNodePackages(t *testing.T) {
	nm := t.TempDir()
	mkfile(t, filepath.Join(nm, "typescript", "package.json"), `{"version":"5.6.0"}`)
	mkfile(t, filepath.Join(nm, "@anthropic-ai", "claude-code", "package.json"), `{"version":"2.1.0"}`)
	got := globalNodePackages(nm)
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	names := map[string]string{}
	for _, p := range got {
		names[p.name] = p.version
	}
	if names["typescript"] != "5.6.0" || names["@anthropic-ai/claude-code"] != "2.1.0" {
		t.Errorf("got %v", names)
	}
}

func TestCaskApps(t *testing.T) {
	p := filepath.Join(t.TempDir(), "r.json")
	mkfile(t, p, `{"uninstall_artifacts":[{"app":["LibreOffice.app"]},{"binary":["/x/gengal"]},{"zap":[{"trash":"~/x"}]}]}`)
	if got := caskApps(p); len(got) != 1 || got[0] != "LibreOffice.app" {
		t.Errorf("got %v", got)
	}
}

func TestDockerParse(t *testing.T) {
	if parseDockerSize("268.4MB") != 268_400_000 || parseDockerSize("20.5kB") != 20_500 || parseDockerSize("0B") != 0 || parseDockerSize("1.439GB") != 1_439_000_000 {
		t.Error("parseDockerSize")
	}
	verbose := `{"Images":[{"ID":"sha256:eabe763d8249d21b","Repository":"erp","Tag":"local-test","UniqueSize":"148MB","SharedSize":"268.4MB","Containers":"0","CreatedSince":"11 days ago"}],
	"Containers":[{"Names":"db","Image":"postgres","Size":"20.5kB","State":"running","Status":"Up"},{"Names":"old","Image":"x","Size":"3.5GB","State":"exited","Status":"Exited"}],
	"Volumes":[{"Name":"data","Size":"4.7GB","Links":"1","Labels":"com.docker.compose.project=tm"},{"Name":"orphan","Size":"1GB","Links":"0"}],
	"BuildCache":[{"Size":"107MB"},{"Size":"1GB"}]}`
	totals := `{"Type":"Images","Size":"416MB"}
{"Type":"Containers","Size":"3.5GB"}`
	items := parseDockerDF([]byte(verbose), []byte(totals))
	got := map[string]Item{}
	for _, it := range items {
		got[it.Kind+":"+it.Name] = it
	}
	if it := got["image:erp:local-test"]; it.Size != 148e6 || it.Version != "eabe763d8249" {
		t.Errorf("image: %+v", it)
	}
	if it := got["image:(이미지 간 공유 레이어)"]; it.Size != 268e6 {
		t.Errorf("shared: %+v", it)
	}
	if it := got["container:db"]; it.Remove == nil || !it.Remove.Manual {
		t.Errorf("running container must not be removable: %+v", it)
	}
	if it := got["container:old"]; it.Remove == nil || it.Remove.Manual {
		t.Errorf("stopped container should be removable: %+v", it)
	}
	if it := got["volume:data"]; !it.Remove.Manual || it.Note != "compose: tm · 컨테이너가 사용 중" {
		t.Errorf("used volume: %+v", it)
	}
	if it := got["cache:빌드 캐시"]; it.Size != 1_107_000_000 {
		t.Errorf("build cache: %+v", it)
	}
}

func TestSimImagesAndRuntimeLabel(t *testing.T) {
	text := `{
  "images" => [
    0 => {
      "path" => {
        "relative" => "file:///Library/Developer/CoreSimulator/Images/060E.dmg"
      }
      "runtimeInfo" => {
        "build" => "21A342"
        "bundleIdentifier" => "com.apple.CoreSimulator.SimRuntime.iOS-17-0"
      }
      "sourceURL" => {
        "relative" => "file:///Library/Developer/CoreSimulator/Cryptex/Images/Inbox/4B05.dmg"
      }
    }
  ]
}`
	imgs := parseSimImages(text)
	if len(imgs) != 1 || imgs[0].path != "/Library/Developer/CoreSimulator/Images/060E.dmg" || imgs[0].build != "21A342" {
		t.Fatalf("got %+v", imgs)
	}
	if l := runtimeLabel(imgs[0].bundleID); l != "iOS 17.0" {
		t.Errorf("label = %q", l)
	}
	if l := runtimeLabel("com.apple.CoreSimulator.SimRuntime.watchOS-10-2"); l != "watchOS 10.2" {
		t.Errorf("label = %q", l)
	}
}

func TestMatch(t *testing.T) {
	items := []Item{
		{Manager: "npm", Name: "typescript", Version: "5.6.0"},
		{Manager: "npm", Name: "typescript", Version: "5.4.0"},
		{Manager: "npm", Name: "@scope/pkg", Version: "1.0.0"},
		{Manager: "brew", Name: "typescript", Version: "5.6.0"},
	}
	if got := Match(items, "npm", "TypeScript"); len(got) != 2 {
		t.Errorf("name: %d", len(got))
	}
	if got := Match(items, "npm", "typescript@5.4.0"); len(got) != 1 || got[0].Version != "5.4.0" {
		t.Errorf("version: %+v", got)
	}
	if got := Match(items, "npm", "@scope/pkg@1.0.0"); len(got) != 1 {
		t.Errorf("scoped: %+v", got)
	}
}

func TestProjectsWalkAndCache(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("macOS project layout: ported to Windows in DEV_PLAN Phase 7-5")
	}
	home := t.TempDir()
	mkfile(t, filepath.Join(home, "code", "web", "package.json"), "{}")
	mkfile(t, filepath.Join(home, "code", "web", "node_modules", "a", "index.js"), "x")
	mkfile(t, filepath.Join(home, "code", "web", "node_modules", "b", "node_modules", "c", "x.js"), "x") // nested: not reported separately
	mkfile(t, filepath.Join(home, "code", "api", ".venv", "pyvenv.cfg"), "home = /x")
	mkfile(t, filepath.Join(home, "code", "lonely", "node_modules", "a.js"), "x") // no package.json → ignored
	mkfile(t, filepath.Join(home, "Library", "x", "package.json"), "{}")
	mkfile(t, filepath.Join(home, "Library", "x", "node_modules", "a.js"), "x") // Library skipped
	mkfile(t, filepath.Join(home, ".hidden", "p", "package.json"), "{}")
	mkfile(t, filepath.Join(home, ".hidden", "p", "node_modules", "a.js"), "x") // hidden skipped

	e := &Env{Home: home, ProjectRoots: []string{home}}
	items := collectProjects(e)
	if len(items) != 2 {
		t.Fatalf("got %d: %+v", len(items), items)
	}
	labels := map[string]string{}
	for _, it := range items {
		labels[it.Version] = it.Name
	}
	if labels["node_modules"] != "code/web" || labels["python venv"] != "code/api" {
		t.Errorf("labels: %v", labels)
	}

	cache := loadCache(filepath.Join(t.TempDir(), "sizes.json"))
	measure(items, cache)
	cache.save()
	first := items[0].Size
	if first == 0 {
		t.Fatal("not measured")
	}
	again := collectProjects(e)
	cache2 := loadCache(cache.path)
	measure(again, cache2)
	if cache2.hits != 2 {
		t.Errorf("cache hits = %d", cache2.hits)
	}
	// Touching the dir (npm install adds/removes entries) invalidates its entry.
	nm := filepath.Join(home, "code", "web", "node_modules")
	future := time.Now().Add(time.Minute)
	os.Chtimes(nm, future, future)
	cache3 := loadCache(cache.path)
	measure(collectProjects(e), cache3)
	if cache3.hits != 1 {
		t.Errorf("after touch, cache hits = %d", cache3.hits)
	}
}

func TestMoveToTrashNeverDeletes(t *testing.T) {
	// MoveToTrash must fail (not delete) when the source does not exist.
	if err := MoveToTrash(filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Error("expected error")
	}
}

func TestDockerImageBlockedByContainers(t *testing.T) {
	verbose := `{"Images":[
	  {"ID":"sha256:c9803db54238aaaa","Repository":"gvenzl/oracle-free","Tag":"23-slim-faststart","UniqueSize":"6GB","Containers":"1"},
	  {"ID":"sha256:c2682a4216b0bbbb","Repository":"gvenzl/oracle-xe","Tag":"latest","UniqueSize":"4GB","Containers":"2"},
	  {"ID":"sha256:aaaaaaaaaaaacccc","Repository":"pgvector/pgvector","Tag":"pg16","UniqueSize":"500MB","Containers":"1"},
	  {"ID":"sha256:dddddddddddd0000","Repository":"unused","Tag":"1","UniqueSize":"1GB","Containers":"0"}],
	"Containers":[
	  {"Names":"ticketing-master-oracle","Image":"gvenzl/oracle-free:23-slim-faststart","State":"exited","Mounts":"tm-oracle-data"},
	  {"Names":"hungry_yalow","Image":"gvenzl/oracle-xe:latest","State":"exited"},
	  {"Names":"oracle-xe","Image":"gvenzl/oracle-xe","State":"exited"},
	  {"Names":"pdfbrief-db","Image":"pgvector/pgvector:pg16","State":"running"}]}`
	items := parseDockerDF([]byte(verbose), nil)
	byName := map[string]Item{}
	for _, it := range items {
		if it.Kind == KindImage {
			byName[it.Name] = it
		}
	}
	free := byName["gvenzl/oracle-free:23-slim-faststart"].Remove
	if len(free.Pre) != 1 || free.Pre[0].Argv[2] != "ticketing-master-oracle" || free.Manual {
		t.Errorf("oracle-free: %+v", free)
	}
	if !strings.Contains(free.Desc, "볼륨은 유지: tm-oracle-data") {
		t.Errorf("should mention kept volume: %s", free.Desc)
	}
	if xe := byName["gvenzl/oracle-xe:latest"].Remove; len(xe.Pre) != 2 { // "repo" and "repo:latest"
		t.Errorf("oracle-xe: %+v", xe)
	}
	if pg := byName["pgvector/pgvector:pg16"].Remove; !pg.Manual {
		t.Errorf("image used by a running container must not be removable: %+v", pg)
	}
	if u := byName["unused:1"].Remove; len(u.Pre) != 0 || u.Manual {
		t.Errorf("unused: %+v", u)
	}
	if !containerUsesImage("c9803db54238", "", "", "sha256:c9803db54238aaaa") {
		t.Error("ID match")
	}
}

func TestItemIDAndSuggest(t *testing.T) {
	a := Item{Manager: "xcode", Kind: KindRuntime, Name: "시뮬레이터 iOS 18.5", Version: "22F77", Path: "/x"}
	b := a
	b.Name, b.Version = "시뮬레이터 iOS 17.0", "21A342"
	if itemID(a) != itemID(a) || itemID(a) == itemID(b) || len(itemID(a)) != 6 {
		t.Errorf("ids: %s %s", itemID(a), itemID(b))
	}
	a.ID, b.ID = itemID(a), itemID(b)
	items := []Item{a, b}
	if got := MatchID(items, "#"+a.ID); len(got) != 1 || got[0].Version != "22F77" {
		t.Errorf("MatchID: %+v", got)
	}
	if got := Suggest(items, "xcode", "ios 18.5"); len(got) != 1 {
		t.Errorf("Suggest: %+v", got)
	}
	if got := Match(items, "xcode", "시뮬레이터 iOS 18.5"); len(got) != 1 {
		t.Errorf("Match with spaces: %+v", got)
	}
}
