//go:build !windows

package pkgs

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// MoveToTrash moves p into ~/.Trash (renaming on conflict). It only renames —
// if p is on another volume the move fails rather than deleting anything.
func MoveToTrash(p string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	trash := filepath.Join(home, ".Trash")
	dst := filepath.Join(trash, filepath.Base(p))
	if exists(dst) {
		dst = filepath.Join(trash, fmt.Sprintf("%s %s", filepath.Base(p), time.Now().Format("150405.000")))
	}
	if err := os.Rename(p, dst); err != nil {
		return fmt.Errorf("휴지통으로 이동 실패 (%s): %w", p, err)
	}
	return nil
}
