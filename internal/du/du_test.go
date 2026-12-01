package du

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func write(t *testing.T, p string, n int) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, make([]byte, n), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSizeAndHardlinkDedupe(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("hardlink detection: ported to Windows in DEV_PLAN Phase 7-5")
	}
	root := t.TempDir()
	store := filepath.Join(root, "store")
	proj := filepath.Join(root, "proj")
	write(t, filepath.Join(store, "a"), 100_000)
	write(t, filepath.Join(store, "deep", "x", "y", "b"), 50_000)
	os.MkdirAll(proj, 0o755)
	if err := os.Link(filepath.Join(store, "a"), filepath.Join(proj, "a")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(proj, "own"), 20_000)
	os.Symlink(filepath.Join(store, "deep"), filepath.Join(proj, "link")) // not followed

	s := New()
	st := s.Size(store)
	if st.Files != 2 || st.Bytes < 150_000 {
		t.Fatalf("store = %+v", st)
	}
	pr := s.Size(proj)
	// proj/a is the same inode as store/a → already counted.
	if pr.Files != 2 || pr.Bytes >= 100_000 {
		t.Fatalf("proj should exclude the hardlinked file: %+v", pr)
	}

	// A fresh scanner counts the hardlink once, wherever it meets it first.
	fresh := New().Size(proj)
	if fresh.Files != 3 || fresh.Bytes < 120_000 {
		t.Fatalf("fresh proj = %+v", fresh)
	}
}

func TestSizeMissingAndFile(t *testing.T) {
	s := New()
	if u := s.Size("/nonexistent/path/xyz"); u != (Usage{}) {
		t.Errorf("missing = %+v", u)
	}
	p := filepath.Join(t.TempDir(), "f")
	write(t, p, 10_000)
	if u := s.Size(p); u.Files != 1 || u.Bytes < 10_000 {
		t.Errorf("file = %+v", u)
	}
}

func TestSizeManyOrder(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "big", "f"), 200_000)
	write(t, filepath.Join(root, "small", "f"), 1_000)
	us := New().SizeMany([]string{filepath.Join(root, "big"), filepath.Join(root, "small")})
	if us[0].Bytes <= us[1].Bytes {
		t.Errorf("order not preserved: %+v", us)
	}
}

func TestChildBeforeParentIsExcluded(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "lib", "node_modules", "pkg", "f"), 100_000)
	write(t, filepath.Join(root, "bin", "node"), 50_000)
	s := New()
	child := s.Size(filepath.Join(root, "lib", "node_modules", "pkg"))
	parent := s.Size(root)
	if child.Bytes < 100_000 || child.Files != 1 {
		t.Fatalf("child = %+v", child)
	}
	if parent.Files != 1 || parent.Bytes >= 100_000 {
		t.Fatalf("parent must exclude the child: %+v", parent)
	}
	if again := s.Size(filepath.Join(root, "lib", "node_modules", "pkg") + "/"); again != (Usage{}) {
		t.Errorf("measuring the same path twice must not double count: %+v", again)
	}
}
