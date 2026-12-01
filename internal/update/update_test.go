package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
		ok   bool
	}{
		{"0.5.0", "v0.6.0", -1, true},
		{"v0.6.1", "0.6.0", 1, true},
		{"0.6.0", "v0.6.0", 0, true},
		{"0.10.0", "0.9.9", 1, true},
		{"0.6.0-rc1", "0.6.0", 0, true},
		{"0.0.0-SNAPSHOT-none", "0.6.0", -1, true},
		{"dev", "0.6.0", 0, false},
		{"678cabe-dirty", "0.6.0", 0, false},
	}
	for _, c := range cases {
		got, ok := Compare(c.a, c.b)
		if got != c.want || ok != c.ok {
			t.Errorf("Compare(%q, %q) = %d, %v; want %d, %v", c.a, c.b, got, ok, c.want, c.ok)
		}
	}
}

func TestDetect(t *testing.T) {
	root := t.TempDir()
	cask := filepath.Join(root, "Caskroom", CaskName, "0.6.0", "shadow")
	os.MkdirAll(filepath.Dir(cask), 0o755)
	os.WriteFile(cask, []byte("x"), 0o755)
	link := filepath.Join(root, "bin", "shadow")
	os.MkdirAll(filepath.Dir(link), 0o755)
	if err := os.Symlink(cask, link); err != nil {
		t.Log("skipping symlink case (Windows without Developer Mode):", err)
	} else if m := Detect(link); m != MethodBrew {
		t.Errorf("symlink into Caskroom: %s", m)
	}

	gopath := t.TempDir()
	t.Setenv("GOPATH", gopath)
	gobin := filepath.Join(gopath, "bin", "shadow")
	os.MkdirAll(filepath.Dir(gobin), 0o755)
	os.WriteFile(gobin, []byte("x"), 0o755)
	if m := Detect(gobin); m != MethodGoInstall {
		t.Errorf("GOPATH/bin: %s", m)
	}
	scoop := filepath.Join(t.TempDir(), "scoop", "apps", ScoopApp, "current", "shadow.exe")
	os.MkdirAll(filepath.Dir(scoop), 0o755)
	os.WriteFile(scoop, []byte("x"), 0o755)
	if m := Detect(scoop); m != MethodScoop {
		t.Errorf("scoop app: %s", m)
	}
	t.Setenv("SCOOP", filepath.Join(t.TempDir(), "custom"))
	if m := Detect(filepath.Join(os.Getenv("SCOOP"), "apps", ScoopApp, "0.8.0", "shadow.exe")); m != MethodScoop {
		t.Errorf("scoop app under $SCOOP: %s", m)
	}
	if m := Detect(filepath.Join(t.TempDir(), "shadow")); m != MethodSource {
		t.Errorf("other: %s", m)
	}
}

func TestLatest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("GitHub API requires a User-Agent")
		}
		w.Write([]byte(`{"tag_name":"v0.7.0","html_url":"https://example/r"}`))
	}))
	defer srv.Close()
	old := latestURL
	latestURL = srv.URL
	defer func() { latestURL = old }()

	r, err := Latest(context.Background())
	if err != nil || r.Tag != "v0.7.0" {
		t.Fatalf("got %+v, %v", r, err)
	}
}
