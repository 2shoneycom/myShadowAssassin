package models

import (
	"testing"

	"github.com/2shoneycom/myShadowAssassin/internal/proc"
)

func TestDetectProcessWindows(t *testing.T) {
	s := Stores{Ollama: `C:\Users\me\.ollama\models`, HF: `C:\Users\me\.cache\huggingface\hub`, LMStudio: `C:\Users\me\.lmstudio\models`}
	names := map[string]string{"abc123": "qwen3:1.7b"}
	resolve := func(p string) string { return nameFromPath(p, s, names) }

	ollama := `C:\Users\me\AppData\Local\Programs\Ollama\ollama.exe`
	llama := `C:\tools\llama.cpp\llama-server.exe`
	cases := []struct {
		exe, args, rt, model string
		port, ctx            int
	}{
		{ollama, `"` + ollama + `" runner --model C:\Users\me\.ollama\models\blobs\sha256-abc123 --port 50123`, RtOllama, "qwen3:1.7b", 0, 0},
		// Path case differs from the store: still Ollama's blob.
		{llama, `"` + llama + `" --model c:\users\me\.ollama\models\blobs\sha256-abc123 -c 2048`, RtOllama, "qwen3:1.7b", 0, 2048},
		{llama, `"` + llama + `" -m "C:\Users\me\models\Qwen3 4B\qwen3-4b-q4_k_m.gguf" --port 8080 -c 4096`, RtLlamaCpp, "qwen3-4b-q4_k_m.gguf", 8080, 4096},
		{llama, llama + ` -m C:\Users\me\.cache\huggingface\hub\models--ggml-org--bge-m3-Q8_0-GGUF\snapshots\9e\bge-m3-q8_0.gguf --port 48200`,
			RtLlamaCpp, "ggml-org/bge-m3-Q8_0-GGUF (bge-m3-q8_0.gguf)", 48200, 0},
		{llama, `"` + llama + `" -m C:\Users\me\.lmstudio\models\lmstudio-community\Qwen3-8B-GGUF\Qwen3-8B-Q4_K_M.gguf`, RtLlamaCpp, "lmstudio-community/Qwen3-8B-GGUF", 0, 0},
	}
	for _, c := range cases {
		r, ok := detectProcess(&proc.Info{PID: 42, Exe: c.exe, Args: c.args}, s, resolve)
		if !ok {
			t.Errorf("not detected: %s", c.args)
			continue
		}
		if r.Runtime != c.rt || r.Model != c.model || r.Port != c.port || r.Context != c.ctx {
			t.Errorf("%s\n  got  %s %q port=%d ctx=%d", c.args, r.Runtime, r.Model, r.Port, r.Context)
		}
	}
	// `ollama serve` is the API server, not a loaded model (the API reports those).
	if _, ok := detectProcess(&proc.Info{Exe: ollama, Args: `"` + ollama + `" serve`}, s, resolve); ok {
		t.Error("ollama serve should not be detected")
	}

	if !isModelFile(`C:\Users\me\.ollama\models\blobs\sha256-abc123`, s) || isModelFile(`C:\Users\me\.ollama\models\manifests\x`, s) {
		t.Error("isModelFile on Windows paths")
	}
	for _, a := range []string{
		`"C:\Users\me\AppData\Local\Programs\LM Studio\LM Studio.exe" --type=renderer`,
		`C:\Users\me\.lmstudio\.internal\utils\node.exe C:\Users\me\.lmstudio\.internal\lib\llmworker.js`,
	} {
		if !isLMStudioProc(a) {
			t.Errorf("LM Studio process not recognized: %s", a)
		}
	}
}
