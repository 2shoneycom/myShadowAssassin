package models

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/2shoneycom/myShadowAssassin/internal/ports"
	"github.com/2shoneycom/myShadowAssassin/internal/proc"
)

// Runtime names for running models.
const (
	RtOllama   = "ollama"
	RtLlamaCpp = "llama.cpp"
	RtLMStudio = "lmstudio"
	RtMLX      = "mlx"
	RtVLLM     = "vllm"
)

// Running is a model currently loaded in memory.
type Running struct {
	Runtime    string        `json:"runtime"`
	Model      string        `json:"model"`
	File       string        `json:"file,omitempty"` // model file path when known
	PID        int           `json:"pid,omitempty"`
	Port       int           `json:"port,omitempty"`
	Context    int           `json:"context_length,omitempty"`
	RSS        int64         `json:"rss_bytes,omitempty"`  // resident memory of the process
	VRAM       int64         `json:"vram_bytes,omitempty"` // reported by the runtime (Ollama)
	Uptime     time.Duration `json:"uptime_ns,omitempty"`
	Expires    *time.Time    `json:"expires_at,omitempty"` // Ollama keep_alive deadline
	Project    string        `json:"project,omitempty"`
	ProjectDir string        `json:"project_dir,omitempty"`
	Command    string        `json:"command,omitempty"`
	ID         string        `json:"id,omitempty"` // runtime-specific identifier (LM Studio)

	kind string // LM Studio: "llm" or "embedding" (which worker hosts it)
}

// FindRunning detects loaded models from processes and runtime APIs.
func FindRunning(s Stores) []Running {
	home, _ := os.UserHomeDir()
	ollamaNames := OllamaBlobNames(s.Ollama)
	resolve := func(p string) string { return nameFromPath(p, s, ollamaNames) }

	procs, _ := proc.ListAll()
	var out []Running
	detected := map[int]bool{}
	lmStudioUp := false
	lmWorkers := map[string][]*proc.Info{} // "llm" / "embedding" → worker processes

	for _, p := range procs {
		if isLMStudioProc(p.Args) {
			lmStudioUp = true
			if kind := lmStudioWorkerKind(p.Args); kind != "" {
				lmWorkers[kind] = append(lmWorkers[kind], p)
			}
			continue
		}
		r, ok := detectProcess(p, s, resolve)
		if !ok {
			continue
		}
		detected[p.PID] = true
		out = append(out, r)
	}

	// Generic: dev processes (python, node, project binaries) holding model files open.
	open := proc.OpenFiles(os.Getuid(), func(path string) bool { return isModelFile(path, s) })
	byPID := map[int]*proc.Info{}
	for _, p := range procs {
		byPID[p.PID] = p
	}
	for pid, files := range open {
		p := byPID[pid]
		if p == nil || detected[pid] || isLMStudioProc(p.Args) {
			continue
		}
		if k := ports.Classify(p.Exe, "", home); k != ports.KindDev && k != ports.KindService && k != ports.KindOther {
			continue
		}
		names := []string{}
		for _, f := range files {
			if n := resolve(f); !containsStr(names, n) {
				names = append(names, n)
			}
		}
		out = append(out, Running{
			Runtime: runtimeFromExe(p.Exe), Model: strings.Join(names, ", "), File: files[0],
			PID: pid, RSS: p.RSS, Uptime: p.Elapsed, Command: ports.Summarize(p.Exe, p.Args, ""),
		})
		detected[pid] = true
	}

	out = mergeOllamaAPI(out)
	if lmStudioUp {
		out = append(out, lmStudioLoaded(lmWorkers)...)
	}

	// Project of the process that launched the model (llama-server started in a repo, etc.).
	var pids []int
	for _, r := range out {
		if r.PID > 0 {
			pids = append(pids, r.PID)
		}
	}
	cwds := proc.Cwds(pids)
	for i := range out {
		if cwd := cwds[out[i].PID]; cwd != "" {
			out[i].Project, out[i].ProjectDir = ports.ResolveProject(cwd, home)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return memOf(out[i]) > memOf(out[j]) })
	return out
}

func memOf(r Running) int64 {
	if r.RSS > r.VRAM {
		return r.RSS
	}
	return r.VRAM
}

// detectProcess recognizes inference servers by their command line.
func detectProcess(p *proc.Info, s Stores, resolve func(string) string) (Running, bool) {
	toks := strings.Fields(p.Args)
	if len(toks) == 0 {
		return Running{}, false
	}
	base := filepath.Base(toks[0])
	args := toks[1:]

	r := Running{PID: p.PID, RSS: p.RSS, Uptime: p.Elapsed, Command: ports.Summarize(p.Exe, p.Args, "")}
	switch {
	case strings.HasPrefix(base, "llama-") || base == "llamafile" || base == "koboldcpp" || base == "whisper-server" ||
		(base == "ollama" && containsStr(args, "runner")):
		r.Runtime = RtLlamaCpp
		r.File = flagValue(args, "-m", "--model")
		if hf := flagValue(args, "-hf", "--hf-repo", "-hfr"); hf != "" && r.File == "" {
			r.Model = hf
		}
		r.Port, _ = strconv.Atoi(flagValue(args, "--port"))
		r.Context, _ = strconv.Atoi(flagValue(args, "-c", "--ctx-size"))
		// Ollama runs llama-server (or `ollama runner`) on blobs from its own store.
		if base == "ollama" || strings.Contains(p.Args, "Ollama.app/") ||
			(r.File != "" && s.Ollama != "" && strings.HasPrefix(r.File, s.Ollama+"/")) {
			r.Runtime = RtOllama
			r.Port = 0 // internal runner port; the API port is filled in by mergeOllamaAPI
		}
	case containsAny(p.Args, "mlx_lm", "mlx-lm", "mlx_vlm", "mlx-vlm"):
		r.Runtime = RtMLX
		r.Model = flagValue(args, "--model") // not -m: that's python's module flag here
		r.Port, _ = strconv.Atoi(flagValue(args, "--port"))
	case base == "vllm" || containsAny(p.Args, "vllm.entrypoints", "vllm serve", "sglang.launch_server"):
		r.Runtime = RtVLLM
		r.Model = flagValue(args, "--model", "--model-path")
		if r.Model == "" && len(args) > 1 && args[0] == "serve" {
			r.Model = args[1]
		}
		r.Port, _ = strconv.Atoi(flagValue(args, "--port"))
	default:
		return Running{}, false
	}
	if r.Model == "" && r.File != "" {
		r.Model = resolve(r.File)
	}
	if r.Model == "" {
		r.Model = "(알 수 없음)"
	}
	return r, true
}

// flagValue returns the value of the first matching flag ("-m x" or "--model=x").
func flagValue(args []string, names ...string) string {
	for i, a := range args {
		for _, n := range names {
			if a == n && i+1 < len(args) {
				return args[i+1]
			}
			if strings.HasPrefix(a, n+"=") {
				return a[len(n)+1:]
			}
		}
	}
	return ""
}

// nameFromPath turns a model file path into a readable model name.
func nameFromPath(p string, s Stores, ollamaNames map[string]string) string {
	if s.Ollama != "" && strings.HasPrefix(p, filepath.Join(s.Ollama, "blobs")+"/") {
		sha := strings.TrimPrefix(filepath.Base(p), "sha256-")
		if n := ollamaNames[sha]; n != "" {
			return n
		}
		if len(sha) > 12 {
			sha = sha[:12]
		}
		return "ollama blob " + sha
	}
	if i := strings.Index(p, "/models--"); i >= 0 {
		rest := p[i+len("/models--"):]
		repo, _, _ := strings.Cut(rest, "/")
		repo = strings.Replace(repo, "--", "/", 1)
		return repo + " (" + filepath.Base(p) + ")"
	}
	if s.LMStudio != "" && strings.HasPrefix(p, s.LMStudio+"/") {
		rel := strings.TrimPrefix(p, s.LMStudio+"/")
		parts := strings.SplitN(rel, "/", 3)
		if len(parts) >= 2 {
			return parts[0] + "/" + parts[1]
		}
	}
	return filepath.Base(p)
}

func isModelFile(p string, s Stores) bool {
	lp := strings.ToLower(p)
	if strings.HasSuffix(lp, ".gguf") || strings.HasSuffix(lp, ".safetensors") {
		return true
	}
	return s.Ollama != "" && strings.HasPrefix(p, filepath.Join(s.Ollama, "blobs")+"/sha256-")
}

func runtimeFromExe(exe string) string {
	b := strings.ToLower(filepath.Base(exe))
	if strings.HasPrefix(b, "python") {
		return "python"
	}
	return b
}

func isLMStudioProc(args string) bool {
	return strings.Contains(args, "LM Studio.app/") || strings.Contains(args, "/.lmstudio/") ||
		strings.HasPrefix(filepath.Base(strings.Fields(args + " x")[0]), "llmster")
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// ---- Ollama API --------------------------------------------------------------

// OllamaBase returns the Ollama API base URL, honoring OLLAMA_HOST.
func OllamaBase() string {
	h := os.Getenv("OLLAMA_HOST")
	if h == "" {
		return "http://127.0.0.1:11434"
	}
	if !strings.Contains(h, "://") {
		h = "http://" + h
	}
	if strings.Count(h, ":") < 2 { // no port
		h += ":11434"
	}
	return strings.TrimSuffix(strings.Replace(h, "0.0.0.0", "127.0.0.1", 1), "/")
}

type ollamaPS struct {
	Models []struct {
		Name          string    `json:"name"`
		Size          int64     `json:"size"`
		SizeVRAM      int64     `json:"size_vram"`
		ExpiresAt     time.Time `json:"expires_at"`
		ContextLength int       `json:"context_length"`
	} `json:"models"`
}

func mergeOllamaAPI(out []Running) []Running {
	var ps ollamaPS
	if !getJSON(OllamaBase()+"/api/ps", &ps) {
		return out
	}
	port := 11434
	if u := OllamaBase(); strings.Count(u, ":") >= 2 {
		port, _ = strconv.Atoi(u[strings.LastIndexByte(u, ':')+1:])
	}
	for _, m := range ps.Models {
		exp := m.ExpiresAt
		matched := false
		for i := range out {
			if out[i].Runtime == RtOllama && out[i].Model == m.Name {
				out[i].VRAM, out[i].Expires, out[i].Port = m.SizeVRAM, &exp, port
				if m.ContextLength > 0 {
					out[i].Context = m.ContextLength
				}
				matched = true
				break
			}
		}
		if !matched {
			out = append(out, Running{Runtime: RtOllama, Model: m.Name, VRAM: m.SizeVRAM,
				Expires: &exp, Port: port, Context: m.ContextLength})
		}
	}
	return out
}

func getJSON(url string, v any) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == 200 && json.NewDecoder(resp.Body).Decode(v) == nil
}

// ---- LM Studio ---------------------------------------------------------------

// lmStudioWorkerKind recognizes LM Studio's model worker processes
// (".internal/utils/node … lib/llmworker.js" / "embeddingworker.js").
func lmStudioWorkerKind(args string) string {
	switch {
	case strings.Contains(args, "embeddingworker.js"):
		return "embedding"
	case strings.Contains(args, "llmworker.js"):
		return "llm"
	}
	return ""
}

func lmsPath() string {
	if p, err := exec.LookPath("lms"); err == nil {
		return p
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".lmstudio", "bin", "lms")
}

func runLMS(args ...string) []byte {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, lmsPath(), args...).Output()
	if err != nil {
		return nil
	}
	return raw
}

// lmStudioLoaded asks `lms ps --json`. Only called when LM Studio is already
// running, so the CLI never has to start LM Studio's daemon.
func lmStudioLoaded(workers map[string][]*proc.Info) []Running {
	out := parseLMSPS(runLMS("ps", "--json"))
	if len(out) == 0 {
		return nil
	}
	var status struct {
		Running bool `json:"running"`
		Port    int  `json:"port"`
	}
	if json.Unmarshal(runLMS("server", "status", "--json"), &status) == nil && status.Running {
		for i := range out {
			out[i].Port = status.Port
		}
	}
	// Attach the worker process when it hosts exactly one loaded model of its
	// kind; with several models per worker we can't split the memory.
	perKind := map[string]int{}
	for _, r := range out {
		perKind[r.kind]++
	}
	for i := range out {
		ws := workers[out[i].kind]
		if len(ws) == 1 && perKind[out[i].kind] == 1 {
			out[i].PID, out[i].RSS, out[i].Uptime = ws[0].PID, ws[0].RSS, ws[0].Elapsed
		}
	}
	return out
}

func parseLMSPS(raw []byte) []Running {
	var items []map[string]any
	if json.Unmarshal(raw, &items) != nil {
		return nil
	}
	str := func(m map[string]any, keys ...string) string {
		for _, k := range keys {
			if v, ok := m[k].(string); ok && v != "" {
				return v
			}
		}
		return ""
	}
	num := func(m map[string]any, keys ...string) int64 {
		for _, k := range keys {
			if v, ok := m[k].(float64); ok {
				return int64(v)
			}
		}
		return 0
	}
	var out []Running
	for _, it := range items {
		r := Running{
			Runtime: RtLMStudio,
			ID:      str(it, "identifier", "instanceReference"),
			Model:   str(it, "modelKey", "identifier", "displayName", "path"),
			File:    str(it, "path"),
			VRAM:    num(it, "sizeBytes"),
			Context: int(num(it, "contextLength", "maxContextLength")),
			kind:    "llm",
		}
		if t := str(it, "type"); t == "embedding" || t == "embeddings" {
			r.kind = "embedding"
		}
		if r.Model != "" {
			out = append(out, r)
		}
	}
	return out
}
