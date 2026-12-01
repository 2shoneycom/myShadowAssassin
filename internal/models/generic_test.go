package models

import (
	"testing"

	"github.com/2shoneycom/myShadowAssassin/internal/proc"
)

func TestFramework(t *testing.T) {
	cases := []struct {
		modules []string
		want    string
	}{
		// Seen live: a TTS server loading PyTorch (CUDA) and ONNX Runtime.
		{[]string{"python.exe", "c10.dll", "c10_cuda.dll", "torch_cuda.dll", "cudnn64_9.dll", "onnxruntime_providers_shared.dll"}, "pytorch"},
		{[]string{"python.exe", "llama.dll", "ggml-cuda.dll"}, RtLlamaCpp},
		{[]string{"python.exe", "ctranslate2.dll"}, "ctranslate2"},
		{[]string{"node.exe", "onnxruntime.dll"}, "onnxruntime"},
		{[]string{"python.exe", "kernel32.dll"}, ""},
		{nil, ""}, // macOS: no module list
	}
	for _, c := range cases {
		if got := framework(c.modules); got != c.want {
			t.Errorf("framework(%v) = %q, want %q", c.modules, got, c.want)
		}
	}
}

func TestModelFlag(t *testing.T) {
	cases := map[string]string{
		"python server.py --port 8880 --model Qwen/Qwen3-TTS-12Hz-0.6B-Base": "Qwen/Qwen3-TTS-12Hz-0.6B-Base",
		"python train.py --model_name_or_path=gpt2":                          "gpt2",
		"python -m my_server --port 8000":                                    "", // -m is python's module flag
	}
	for args, want := range cases {
		if got := modelFlag(&proc.Info{Args: args, Exe: "python"}); got != want {
			t.Errorf("modelFlag(%q) = %q, want %q", args, got, want)
		}
	}
}
