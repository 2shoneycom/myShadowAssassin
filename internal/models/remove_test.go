package models

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// removeStores builds a store tree with one model per source plus an LM Studio
// bundled model and an LM Studio symlink into the HF blob.
func removeStores(t *testing.T) (Stores, map[string]DiskModel, DiskReport) {
	t.Helper()
	root := t.TempDir()
	s := Stores{
		Ollama:    filepath.Join(root, "ollama"),
		HF:        filepath.Join(root, "hf"),
		LMStudio:  filepath.Join(root, "lms"),
		LMBundled: filepath.Join(root, "bundled"),
		LlamaCpp:  filepath.Join(root, "llamacpp"),
	}
	sha := strings.Repeat("cd", 32)
	writeFile(t, filepath.Join(s.Ollama, "blobs", "sha256-"+sha), 4096, 1)
	man := `{"layers":[{"mediaType":"application/vnd.ollama.image.model","digest":"sha256:` + sha + `","size":1}]}`
	os.MkdirAll(filepath.Join(s.Ollama, "manifests", "registry.ollama.ai", "library", "om"), 0o755)
	os.WriteFile(filepath.Join(s.Ollama, "manifests", "registry.ollama.ai", "library", "om", "q4"), []byte(man), 0o644)

	repo := filepath.Join(s.HF, "models--org--hfm")
	writeFile(t, filepath.Join(repo, "blobs", sha), 4096, 2)
	os.MkdirAll(filepath.Join(s.HF, ".locks", "models--org--hfm"), 0o755)

	writeFile(t, filepath.Join(s.LMStudio, "pub", "own", "own-Q4_K_M.gguf"), 4096, 3)
	writeFile(t, filepath.Join(s.LMBundled, "lmstudio", "embed", "e.gguf"), 4096, 4)
	writeFile(t, filepath.Join(s.LlamaCpp, "lc-Q8_0.gguf"), 4096, 5)
	os.WriteFile(filepath.Join(s.LlamaCpp, "lc-Q8_0.gguf.json"), []byte("{}"), 0o644)

	os.MkdirAll(filepath.Join(s.LMStudio, "pub", "linked"), 0o755)
	if err := os.Symlink(filepath.Join(repo, "blobs", sha), filepath.Join(s.LMStudio, "pub", "linked", "x.gguf")); err != nil {
		t.Skip("symlinks not permitted here (Windows without Developer Mode):", err)
	}

	rep := ScanDisk(s)
	by := map[string]DiskModel{}
	for _, m := range rep.Models {
		by[m.Source+":"+m.Name] = m
		if len(m.ID) != 6 {
			t.Errorf("id %q", m.ID)
		}
	}
	return s, by, rep
}

func TestCheckRemovable(t *testing.T) {
	s, by, _ := removeStores(t)
	if why := CheckRemovable(by["lmstudio:lmstudio/embed"], s, nil); !strings.Contains(why, "기본 포함") {
		t.Errorf("bundled: %q", why)
	}
	if why := CheckRemovable(by["ollama:om:q4"], s, []Running{{Runtime: RtOllama, Model: "om:q4"}}); !strings.Contains(why, "언로드") {
		t.Errorf("loaded ollama model: %q", why)
	}
	lc := by["llama.cpp:lc-Q8_0"]
	if why := CheckRemovable(lc, s, []Running{{Runtime: RtLlamaCpp, File: lc.Path, PID: 42}}); !strings.Contains(why, "pid 42") {
		t.Errorf("running llama.cpp file: %q", why)
	}
	hf := by["huggingface:org/hfm"]
	if why := CheckRemovable(hf, s, []Running{{File: filepath.Join(hf.Path, "snapshots", "r", "a.gguf")}}); why == "" {
		t.Error("a running file inside the HF repo must block deletion")
	}
	outside := hf
	outside.Path = filepath.Dir(s.HF) // never delete outside (or the root of) a store
	if why := CheckRemovable(outside, s, nil); !strings.Contains(why, "밖의 경로") {
		t.Errorf("outside store: %q", why)
	}
	root := hf
	root.Path = s.HF
	if why := CheckRemovable(root, s, nil); why == "" {
		t.Error("the store root itself must not be deletable")
	}
	if why := CheckRemovable(hf, s, nil); why != "" {
		t.Errorf("idle hf model: %q", why)
	}
}

func TestMatchDiskAndBreaks(t *testing.T) {
	_, by, rep := removeStores(t)
	hf := by["huggingface:org/hfm"]
	if got := MatchDisk(rep.Models, hf.ID); len(got) != 1 || got[0].Name != "org/hfm" {
		t.Errorf("by id: %+v", got)
	}
	if got := MatchDisk(rep.Models, "pub/"); len(got) != 2 {
		t.Errorf("substring should match both LM Studio models: %d", len(got))
	}
	if b := Breaks(hf, rep.Models); len(b) != 1 || b[0] != "lmstudio:pub/linked" {
		t.Errorf("deleting the HF blob breaks the LM Studio link: %v", b)
	}
	if b := Breaks(by["lmstudio:pub/linked"], rep.Models); len(b) != 0 {
		t.Errorf("deleting the link breaks nothing: %v", b)
	}
	if f := Freed(hf, rep.Models); f != 0 {
		t.Errorf("hf blob is shared with the LM Studio link, freed = %d", f)
	}
	if f := Freed(by["lmstudio:pub/own"], rep.Models); f != 4096 {
		t.Errorf("own model freed = %d", f)
	}
}

func TestRemoveDisk(t *testing.T) {
	var deleted string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodDelete && r.URL.Path == "/api/delete":
			var body struct{ Model string }
			json.NewDecoder(r.Body).Decode(&body)
			deleted = body.Model
		case r.URL.Path == "/api/ps":
			w.Write([]byte(`{"models":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("OLLAMA_HOST", srv.URL)

	s, by, _ := removeStores(t)

	if err := RemoveDisk(by["ollama:om:q4"], s); err != nil || deleted != "om:q4" {
		t.Errorf("ollama: err=%v deleted=%q", err, deleted)
	}

	hf := by["huggingface:org/hfm"]
	if err := RemoveDisk(hf, s); err != nil {
		t.Fatalf("hf: %v", err)
	}
	if _, err := os.Stat(hf.Path); !os.IsNotExist(err) {
		t.Error("hf repo still there")
	}
	if _, err := os.Stat(filepath.Join(s.HF, ".locks", "models--org--hfm")); !os.IsNotExist(err) {
		t.Error("hf lock folder left behind")
	}

	own := by["lmstudio:pub/own"]
	if err := RemoveDisk(own, s); err != nil {
		t.Fatalf("lmstudio: %v", err)
	}
	if _, err := os.Stat(own.Path); !os.IsNotExist(err) {
		t.Error("lm studio model still there")
	}
	if _, err := os.Stat(filepath.Join(s.LMStudio, "pub")); err != nil {
		t.Error("publisher folder still holds another model and must stay")
	}

	lc := by["llama.cpp:lc-Q8_0"]
	if err := RemoveDisk(lc, s); err != nil {
		t.Fatalf("llama.cpp: %v", err)
	}
	for _, p := range []string{lc.Path, lc.Path + ".json"} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s still there", p)
		}
	}

	if err := RemoveDisk(by["lmstudio:lmstudio/embed"], s); err == nil {
		t.Error("bundled model must not be deleted")
	}
}

func TestRemoveDiskOllamaDown(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close() // nothing listens there now
	t.Setenv("OLLAMA_HOST", url)
	s, by, _ := removeStores(t)
	if err := RemoveDisk(by["ollama:om:q4"], s); !errors.Is(err, ErrOllamaDown) {
		t.Errorf("got %v", err)
	}
	if _, err := os.Stat(by["ollama:om:q4"].Path); err != nil {
		t.Error("nothing may be deleted when Ollama is down")
	}
}
