package pkgs

import (
	"errors"

	"fmt"
	"github.com/2shoneycom/myShadowAssassin/internal/ports"
	"io"
	"os"
	"os/exec"
	"strings"
)

// Match finds items of a manager (or group) whose name equals query
// (case-insensitive). "name@version" narrows by version.
func Match(items []Item, manager, query string) []Item {
	name, version, _ := strings.Cut(query, "@")
	if strings.HasPrefix(query, "@") { // scoped npm package "@scope/pkg[@ver]"
		rest := query[1:]
		n, v, _ := strings.Cut(rest, "@")
		name, version = "@"+n, v
	}
	var out []Item
	for _, it := range items {
		if !strings.EqualFold(it.Manager, manager) {
			continue
		}
		if !strings.EqualFold(it.Name, name) {
			continue
		}
		if version != "" && it.Version != version {
			continue
		}
		out = append(out, it)
	}
	return out
}

// MatchID finds items by id (from the ID column of a listing).
func MatchID(items []Item, id string) []Item {
	id = strings.ToLower(strings.TrimPrefix(id, "#"))
	var out []Item
	for _, it := range items {
		if it.ID == id {
			out = append(out, it)
		}
	}
	return out
}

// Suggest returns items of a manager whose name contains every word of query,
// to help when an exact match fails.
func Suggest(items []Item, manager, query string) []Item {
	words := strings.Fields(strings.ToLower(query))
	var out []Item
	for _, it := range items {
		if manager != "" && !strings.EqualFold(it.Manager, manager) {
			continue
		}
		hay := strings.ToLower(it.Name + " " + it.Version)
		ok := len(words) > 0
		for _, w := range words {
			if !strings.Contains(hay, w) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, it)
		}
	}
	return out
}

// Remove runs an item's removal action, streaming command output to w.
func Remove(it Item, w io.Writer) error {
	a := it.Remove
	if a == nil {
		return errors.New("삭제 방법이 정의되지 않은 항목입니다")
	}
	if a.Manual {
		return fmt.Errorf("자동 삭제 불가: %s", a.Desc)
	}
	for _, st := range a.Pre {
		cmd := exec.Command(toolPath(st.Argv[0]), st.Argv[1:]...)
		cmd.Stdout, cmd.Stderr = w, w
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s: %w", st.Desc, err)
		}
	}
	if len(a.Argv) > 0 {
		cmd := exec.Command(toolPath(a.Argv[0]), a.Argv[1:]...)
		cmd.Env = append(os.Environ(), a.Env...)
		cmd.Stdout, cmd.Stderr = w, w
		return cmd.Run()
	}
	for _, p := range a.Trash {
		if err := MoveToTrash(p); err != nil {
			return err
		}
	}
	return nil
}

// toolPath resolves a command name when PATH may not have it: docker is found
// where Docker Desktop installs it even in a terminal opened before the install.
func toolPath(name string) string {
	if name == "docker" {
		if p := ports.DockerExe(); p != "" {
			return p
		}
	}
	return name
}
