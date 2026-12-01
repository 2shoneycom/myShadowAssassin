package du

import (
	"path/filepath"
	"testing"
)

// Windows sizes are rounded up to the 4 KiB cluster, like "size on disk".
func TestClusterRounding(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "tiny"), 1)
	write(t, filepath.Join(root, "sub", "mid"), 5000)
	write(t, filepath.Join(root, "empty"), 0)
	u := New().Size(root)
	if u.Files != 3 || u.Bytes != 4096+8192 {
		t.Errorf("got %+v, want 3 files / %d bytes", u, 4096+8192)
	}
}
