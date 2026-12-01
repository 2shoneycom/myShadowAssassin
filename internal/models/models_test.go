package models

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/2shoneycom/myShadowAssassin/internal/proc"
)

func TestOllamaName(t *testing.T) {
	cases := map[string]string{
		"registry.ollama.ai/library/qwen3/8b":          "qwen3:8b",
		"registry.ollama.ai/me/custom/latest":          "me/custom:latest",
		"hf.co/unsloth/gemma-4-E2B-it-GGUF/UD-Q4_K_XL": "hf.co/unsloth/gemma-4-E2B-it-GGUF:UD-Q4_K_XL",
		"ollama.com/library/llama3/latest":             "llama3:latest",
		"too/short":                                    "",
	}
	for in, want := range cases {
		if got := ollamaName(in); got != want {
			t.Errorf("ollamaName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestQuantsAndFormat(t *testing.T) {
	names := []string{"Unlimited-OCR-2-AD-Q4_K.gguf", "Unlimited-OCR-2-AD-Q6_K.gguf", "mmproj-Unlimited-OCR-2-F16.gguf"}
	if got := quantsFromNames(names); got != "Q4_K, Q6_K" {
		t.Errorf("quants = %q", got)
	}
	if got := quantsFromNames([]string{"gemma-4-E2B-it-UD-Q4_K_XL.gguf"}); got != "UD-Q4_K_XL" {
		t.Errorf("quants = %q", got)
	}
	if f := detectFormat("org/gemma-MLX-4bit", []string{"model.safetensors", "config.json"}); f != "mlx" {
		t.Errorf("format = %q", f)
	}
	if f := detectFormat("Qwen/Qwen3", []string{"config.json"}); f != "config-only" {
		t.Errorf("format = %q", f)
	}
}

func TestDetectProcess(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("macOS command lines and paths: ported to Windows in DEV_PLAN Phase 7-4")
	}
	s := Stores{Ollama: "/Users/me/.ollama/models", HF: "/Users/me/.cache/huggingface/hub"}
	names := map[string]string{"abc123": "qwen3:1.7b"}
	resolve := func(p string) string { return nameFromPath(p, s, names) }

	cases := []struct {
		args, rt, model string
		port, ctx       int
	}{
		{"/Applications/Ollama.app/Contents/Resources/llama-server --model /Users/me/.ollama/models/blobs/sha256-abc123 --port 57683 -c 4096",
			RtOllama, "qwen3:1.7b", 0, 4096},
		{"ollama runner --model /Users/me/.ollama/models/blobs/sha256-abc123 --port 1234",
			RtOllama, "qwen3:1.7b", 0, 0},
		{"llama-server -m /Users/me/.cache/huggingface/hub/models--ggml-org--bge-m3-Q8_0-GGUF/snapshots/9e/bge-m3-q8_0.gguf --port 48200",
			RtLlamaCpp, "ggml-org/bge-m3-Q8_0-GGUF (bge-m3-q8_0.gguf)", 48200, 0},
		{"llama-server -hf unsloth/Qwen3-GGUF:Q4_K_M --port=8080 --ctx-size 8192",
			RtLlamaCpp, "unsloth/Qwen3-GGUF:Q4_K_M", 8080, 8192},
		{"/Users/me/.venv/bin/python -m mlx_lm.server --model mlx-community/Qwen3-4B-4bit --port 8081",
			RtMLX, "mlx-community/Qwen3-4B-4bit", 8081, 0},
		{"/Users/me/.venv/bin/vllm serve Qwen/Qwen3-8B --port 8000",
			RtVLLM, "Qwen/Qwen3-8B", 8000, 0},
	}
	for _, c := range cases {
		p := &proc.Info{PID: 42, Args: c.args, Exe: strings.Fields(c.args)[0]}
		r, ok := detectProcess(p, s, resolve)
		if !ok {
			t.Errorf("not detected: %s", c.args)
			continue
		}
		if r.Runtime != c.rt || r.Model != c.model || r.Port != c.port || r.Context != c.ctx {
			t.Errorf("%s\n  got  %s %q port=%d ctx=%d", c.args, r.Runtime, r.Model, r.Port, r.Context)
		}
	}
	for _, args := range []string{"ollama serve", "node vite", "/usr/bin/python3 app.py"} {
		if _, ok := detectProcess(&proc.Info{Args: args, Exe: strings.Fields(args)[0]}, s, resolve); ok {
			t.Errorf("should not detect: %s", args)
		}
	}
}

func TestParseLMSPS(t *testing.T) {
	// Real `lms ps --json` output (LM Studio, 2026-12-01), trimmed.
	raw := `[{"type":"embedding","modelKey":"text-embedding-nomic-embed-text-v1.5","format":"gguf","displayName":"Nomic Embed Text v1.5","path":"nomic-ai/nomic-embed-text-v1.5-GGUF/nomic-embed-text-v1.5.Q4_K_M.gguf","sizeBytes":84106624,"quantization":{"name":"Q4_K_M","bits":4},"engine":"llama.cpp","identifier":"text-embedding-nomic-embed-text-v1.5","maxContextLength":2048,"contextLength":2048,"status":"idle"},
	        {"type":"llm","modelKey":"google/gemma-4-e4b","identifier":"google/gemma-4-e4b:2","sizeBytes":4000000000,"contextLength":4096}]`
	got := parseLMSPS([]byte(raw))
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	if e := got[0]; e.ID != "text-embedding-nomic-embed-text-v1.5" || e.VRAM != 84106624 || e.Context != 2048 || e.kind != "embedding" {
		t.Errorf("embedding: %+v", e)
	}
	if l := got[1]; l.ID != "google/gemma-4-e4b:2" || l.Model != "google/gemma-4-e4b" || l.kind != "llm" {
		t.Errorf("llm: %+v", l)
	}
	if parseLMSPS([]byte("not json")) != nil {
		t.Error("garbage should yield nil")
	}
}

func TestMatch(t *testing.T) {
	rs := []Running{{Model: "qwen3:8b", PID: 10}, {Model: "Qwen3:1.7b", PID: 11}, {Model: "bge-m3", PID: 12}}
	if got := Match(rs, "qwen"); len(got) != 2 {
		t.Errorf("qwen matched %d", len(got))
	}
	if got := Match(rs, "12"); len(got) != 1 || got[0].Model != "bge-m3" {
		t.Errorf("pid match: %+v", got)
	}
	if got := Match(rs, "99"); got != nil {
		t.Errorf("unknown pid: %+v", got)
	}
}

// writeFile creates a file of the given size filled with one byte value.
func writeFile(t *testing.T, p string, size int64, fill byte) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	buf := make([]byte, size)
	for i := range buf {
		buf[i] = fill
	}
	if err := os.WriteFile(p, buf, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScanDiskDuplicates(t *testing.T) {
	const big = minDupSize + 1024
	root := t.TempDir()
	s := Stores{
		Ollama:   filepath.Join(root, "ollama"),
		HF:       filepath.Join(root, "hf"),
		LMStudio: filepath.Join(root, "lms"),
		LlamaCpp: filepath.Join(root, "llamacpp"),
	}
	sha := strings.Repeat("ab", 32)

	// Ollama: one model whose weights blob has digest `sha`.
	writeFile(t, filepath.Join(s.Ollama, "blobs", "sha256-"+sha), big, 1)
	man := `{"layers":[{"mediaType":"application/vnd.ollama.image.model","digest":"sha256:` + sha + `","size":1}]}`
	os.MkdirAll(filepath.Join(s.Ollama, "manifests", "registry.ollama.ai", "library", "m"), 0o755)
	os.WriteFile(filepath.Join(s.Ollama, "manifests", "registry.ollama.ai", "library", "m", "q4"), []byte(man), 0o644)

	// HF: same content (same sha) stored as a separate file, linked from snapshots.
	repo := filepath.Join(s.HF, "models--org--m-GGUF")
	writeFile(t, filepath.Join(repo, "blobs", sha), big, 1)
	os.MkdirAll(filepath.Join(repo, "snapshots", "rev"), 0o755)
	if err := os.Symlink(filepath.Join("..", "..", "blobs", sha), filepath.Join(repo, "snapshots", "rev", "m-Q4_K_M.gguf")); err != nil {
		t.Skip("symlinks not permitted here (Windows without Developer Mode):", err)
	}

	// LM Studio: a symlink to the HF blob (same inode → not a duplicate) and an
	// unrelated model of a different size.
	os.MkdirAll(filepath.Join(s.LMStudio, "pub", "linked"), 0o755)
	os.Symlink(filepath.Join(repo, "blobs", sha), filepath.Join(s.LMStudio, "pub", "linked", "m-Q4_K_M.gguf"))
	writeFile(t, filepath.Join(s.LMStudio, "pub", "other", "o-Q8_0.gguf"), big+1, 2)

	rep := ScanDisk(s)
	if len(rep.Models) != 4 {
		t.Fatalf("got %d models: %+v", len(rep.Models), rep.Models)
	}
	byName := map[string]DiskModel{}
	for _, m := range rep.Models {
		byName[m.Source+":"+m.Name] = m
	}
	om := byName["ollama:m:q4"]
	if len(om.DupOf) == 0 || om.Likely {
		t.Errorf("ollama model should be a hash-confirmed duplicate: %+v", om)
	}
	if hf := byName["huggingface:org/m-GGUF"]; hf.Format != "gguf" || hf.Detail != "Q4_K_M" || len(hf.DupOf) == 0 {
		t.Errorf("hf: %+v", hf)
	}
	if o := byName["lmstudio:pub/other"]; len(o.DupOf) != 0 {
		t.Errorf("unrelated model flagged: %+v", o)
	}
	// Two physical copies of `big` (ollama + hf); the LM Studio symlink is not a copy.
	if rep.Wasted != big {
		t.Errorf("wasted = %d, want %d", rep.Wasted, int64(big))
	}
	// Physical files: ollama blob, hf blob, lmstudio "other" (symlink not counted twice).
	if want := int64(3*big + 1); rep.Total != want {
		t.Errorf("total = %d, want %d", rep.Total, want)
	}
}
