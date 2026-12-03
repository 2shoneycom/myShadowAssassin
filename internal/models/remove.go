package models

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/2shoneycom/myShadowAssassin/internal/ports"
	"github.com/2shoneycom/myShadowAssassin/internal/proc"
)

// diskID is a short id that stays the same between runs as long as the model
// stays where it is (same scheme as pkgs item ids).
func diskID(m DiskModel) string {
	h := sha1.Sum([]byte(m.Source + "\x00" + m.Name + "\x00" + m.Path))
	return hex.EncodeToString(h[:])[:6]
}

// MatchDisk finds disk models by exact id, else by (case-insensitive) name substring.
func MatchDisk(all []DiskModel, query string) []DiskModel {
	q := strings.ToLower(query)
	for _, m := range all {
		if m.ID == q {
			return []DiskModel{m}
		}
	}
	var out []DiskModel
	for _, m := range all {
		if strings.Contains(strings.ToLower(m.Name), q) {
			out = append(out, m)
		}
	}
	return out
}

// RemoveDesc says how RemoveDisk deletes the model.
func RemoveDesc(m DiskModel) string {
	switch m.Source {
	case SrcOllama:
		return "Ollama에서 삭제 (ollama rm — 다른 모델과 공유하는 파일은 남음)"
	case SrcHF, SrcLMStudio, SrcLlamaCpp:
		return "영구 삭제 (휴지통 거치지 않음): " + m.Path
	}
	return "삭제 방법 없음"
}

// Freed is the space deleting m gives back: its files that no other entry
// shares (Ollama models of the same family share blobs).
func Freed(m DiskModel, all []DiskModel) int64 {
	other := map[inode]bool{}
	for _, o := range all {
		if o.Source == m.Source && o.Path == m.Path {
			continue
		}
		for _, b := range o.blobs {
			other[b.ino] = true
		}
	}
	var n int64
	seen := map[inode]bool{}
	for _, b := range m.blobs {
		if !other[b.ino] && !seen[b.ino] {
			seen[b.ino] = true
			n += b.size
		}
	}
	return n
}

// CheckRemovable tells why m must not be deleted ("" = ok), from what is
// already known: where it lives and which models are loaded. RemoveDisk
// repeats it and also asks the OS which files are open.
func CheckRemovable(m DiskModel, s Stores, running []Running) string {
	root := storeRoot(m.Source, s)
	if m.Source == SrcLMStudio && s.LMBundled != "" && ports.Within(m.Path, s.LMBundled) {
		return "LM Studio 앱에 기본 포함된 모델입니다"
	}
	if root == "" || !ports.Within(m.Path, root) {
		return "모델 저장소(" + root + ") 밖의 경로라 지우지 않습니다: " + m.Path
	}
	for _, r := range running {
		if m.Source == SrcOllama && r.Runtime == RtOllama && r.Model == m.Name {
			return "메모리에 올라가 있습니다 — 먼저 언로드하세요 (shadow models stop " + r.Model + ")"
		}
		if r.File != "" && m.holds(r.File) {
			who := r.Runtime
			if r.PID > 0 {
				who += fmt.Sprintf(" pid %d", r.PID)
			}
			return "실행 중인 모델입니다 (" + who + ") — 먼저 언로드하세요"
		}
	}
	return ""
}

// holds reports whether path is one of m's files.
func (m DiskModel) holds(path string) bool {
	if m.Source != SrcOllama && m.Source != SrcLlamaCpp && ports.Within(path, m.Path) {
		return true // a model folder (HF repo, LM Studio repo)
	}
	for _, b := range m.blobs {
		if samePath(b.path, path) {
			return true
		}
	}
	return false
}

func samePath(a, b string) bool {
	if a == b {
		return true
	}
	if filepath.Base(a) != filepath.Base(b) { // cheap reject: called per open file
		return false
	}
	ra, err1 := filepath.EvalSymlinks(a)
	rb, err2 := filepath.EvalSymlinks(b)
	return err1 == nil && err2 == nil && ra == rb
}

func storeRoot(src string, s Stores) string {
	switch src {
	case SrcOllama:
		return s.Ollama
	case SrcHF:
		return s.HF
	case SrcLMStudio:
		return s.LMStudio
	case SrcLlamaCpp:
		return s.LlamaCpp
	}
	return ""
}

// ErrOllamaDown: shadow never starts the Ollama server itself.
var ErrOllamaDown = errors.New("Ollama가 꺼져 있습니다 — Ollama를 켠 뒤 다시 시도하세요 (shadow는 서버를 켜지 않습니다)")

// RemoveDisk deletes a model that is not in use: Ollama models through its
// API (the same as `ollama rm`, which keeps blobs other models share), every
// other store by deleting the model's files permanently (user decision).
func RemoveDisk(m DiskModel, s Stores) error {
	running := FindRunning(s)
	if why := CheckRemovable(m, s, running); why != "" {
		return errors.New(why)
	}
	var pids []int // Windows inspects only these; lsof covers every process
	for _, r := range running {
		if r.PID > 0 {
			pids = append(pids, r.PID)
		}
	}
	for pid, files := range proc.OpenFiles(os.Getuid(), pids, m.holds) {
		return fmt.Errorf("pid %d 가 사용 중입니다 (%s) — 먼저 종료하거나 언로드하세요", pid, filepath.Base(files[0]))
	}

	switch m.Source {
	case SrcOllama:
		return ollamaDelete(m.Name)
	case SrcHF:
		if err := os.RemoveAll(m.Path); err != nil {
			return err
		}
		// The repo's lock folder (.locks/models--org--name) is left over otherwise.
		os.RemoveAll(filepath.Join(filepath.Dir(m.Path), ".locks", filepath.Base(m.Path)))
		return nil
	case SrcLMStudio:
		if err := os.RemoveAll(m.Path); err != nil {
			return err
		}
		os.Remove(filepath.Dir(m.Path)) // the publisher folder, only if now empty
		return nil
	case SrcLlamaCpp:
		if err := os.Remove(m.Path); err != nil {
			return err
		}
		for _, side := range []string{".json", ".etag"} { // download metadata
			os.Remove(m.Path + side)
		}
		return nil
	}
	return fmt.Errorf("%s 모델은 지울 방법이 없습니다", m.Source)
}

func ollamaDelete(name string) error {
	body, _ := json.Marshal(map[string]string{"model": name})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodDelete, OllamaBase()+"/api/delete", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return ErrOllamaDown
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		json.NewDecoder(resp.Body).Decode(&e)
		return fmt.Errorf("Ollama 삭제 실패 (%d): %s", resp.StatusCode, e.Error)
	}
	return nil
}

// Breaks lists the other models that link to m's files (LM Studio can point a
// symlink at a Hugging Face blob): deleting m leaves them with a broken link.
// A hard link or m being the link itself breaks nothing.
func Breaks(m DiskModel, all []DiskModel) []string {
	mine := map[inode]bool{}
	for _, b := range m.blobs {
		if !isSymlink(b.path) {
			mine[b.ino] = true
		}
	}
	var out []string
	for _, o := range all {
		if o.Source == m.Source && o.Path == m.Path {
			continue
		}
		for _, b := range o.blobs {
			if mine[b.ino] && isSymlink(b.path) {
				out = append(out, o.Source+":"+o.Name)
				break
			}
		}
	}
	return out
}

func isSymlink(p string) bool {
	fi, err := os.Lstat(p)
	return err == nil && fi.Mode()&os.ModeSymlink != 0
}
