// Package update checks for a newer release and tells how shadow was installed,
// so `shadow update` can upgrade it the right way.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	Repo     = "2shoneycom/myShadowAssassin"
	CaskName = "myshadowassassin"
	TapCask  = "2shoneycom/tap/myshadowassassin"
	// Scoop (Windows): `scoop bucket add 2shoneycom https://github.com/2shoneycom/scoop-bucket`
	// then `scoop install myshadowassassin`.
	ScoopApp       = "myshadowassassin"
	ScoopBucket    = "2shoneycom"
	ScoopBucketURL = "https://github.com/2shoneycom/scoop-bucket"
)

// Release is the latest published GitHub release.
type Release struct {
	Tag string `json:"tag_name"`
	URL string `json:"html_url"`
}

// latestURL is a variable so tests can point it at a local server.
var latestURL = "https://api.github.com/repos/" + Repo + "/releases/latest"

// Latest asks GitHub for the newest release.
func Latest(ctx context.Context) (Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, latestURL, nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "shadow-cli")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Release{}, fmt.Errorf("최신 버전 확인 실패: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("최신 버전 확인 실패: GitHub 응답 %d", resp.StatusCode)
	}
	var r Release
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil || r.Tag == "" {
		return Release{}, fmt.Errorf("최신 버전 확인 실패: 응답 해석 불가")
	}
	return r, nil
}

// Compare compares semver strings ("v0.6.1", "0.6.0", "0.6.0-rc1"): -1, 0, 1.
// It returns ok=false when either side is not a version (e.g. "dev").
func Compare(a, b string) (int, bool) {
	pa, oka := parse(a)
	pb, okb := parse(b)
	if !oka || !okb {
		return 0, false
	}
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			if pa[i] < pb[i] {
				return -1, true
			}
			return 1, true
		}
	}
	return 0, true
}

func parse(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 { // drop pre-release/build metadata
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) == 0 || len(parts) > 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// Method is how the running binary was installed.
type Method string

const (
	MethodBrew      Method = "brew"       // Homebrew cask (Caskroom)
	MethodScoop     Method = "scoop"      // Scoop app (Windows)
	MethodGoInstall Method = "go-install" // $GOPATH/bin
	MethodSource    Method = "source"     // a local build (bin/shadow, …)
)

// Detect tells the install method from the executable's real path.
func Detect(exe string) Method {
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	// Compare with "/" so the check holds whatever the OS separator is (the
	// Windows CI runner can create the test's symlink; a local Windows without
	// Developer Mode cannot, which hid this until CI, 2026-12-02).
	if strings.Contains(filepath.ToSlash(exe), "/Caskroom/"+CaskName+"/") {
		return MethodBrew
	}
	if isScoopApp(exe) {
		return MethodScoop
	}
	gopath := os.Getenv("GOPATH")
	if gopath == "" {
		if home, err := os.UserHomeDir(); err == nil {
			gopath = filepath.Join(home, "go")
		}
	}
	if gopath != "" {
		bin := filepath.Join(gopath, "bin")
		if r, err := filepath.EvalSymlinks(bin); err == nil { // /var → /private/var on macOS
			bin = r
		}
		if filepath.Dir(exe) == bin {
			return MethodGoInstall
		}
	}
	return MethodSource
}

// BrewPath finds the brew that owns a Caskroom install (…/Caskroom/… → …/bin/brew).
func BrewPath(exe string) string {
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	if i := strings.Index(exe, "/Caskroom/"); i > 0 {
		p := filepath.Join(exe[:i], "bin", "brew")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "brew"
}

// isScoopApp: the exe lives in Scoop's app folder
// (~/scoop/apps/myshadowassassin/<version|current>/shadow.exe, or under $SCOOP).
func isScoopApp(exe string) bool {
	p := strings.ToLower(filepath.ToSlash(exe))
	marker := "/apps/" + ScoopApp + "/"
	if strings.Contains(p, "/scoop"+marker) {
		return true
	}
	if root := os.Getenv("SCOOP"); root != "" {
		return strings.HasPrefix(p, strings.ToLower(filepath.ToSlash(root))+marker)
	}
	return false
}
