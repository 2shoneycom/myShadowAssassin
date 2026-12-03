// Package models implements mode 4: local AI models — what is loaded in memory
// right now, and what is sitting on disk.
package models

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Source identifies a model store on disk.
const (
	SrcOllama   = "ollama"
	SrcHF       = "huggingface"
	SrcLMStudio = "lmstudio"
	SrcLlamaCpp = "llama.cpp"
)

// DiskModel is one model entry in a store (an Ollama tag, an HF repo, an LM Studio folder…).
type DiskModel struct {
	ID       string   `json:"id"` // short stable id for `models rm <id>` (see diskID)
	Source   string   `json:"source"`
	Name     string   `json:"name"`
	Path     string   `json:"path"`
	Format   string   `json:"format"`           // gguf, mlx, safetensors, pytorch, onnx, config-only
	Detail   string   `json:"detail,omitempty"` // e.g. "1.7B Q4_K_M"
	Size     int64    `json:"size_bytes"`       // bytes of this entry's files
	Files    int      `json:"files"`
	DupOf    []string `json:"duplicate_of,omitempty"` // other entries holding a copy of the same weights
	DupBytes int64    `json:"duplicate_bytes,omitempty"`
	Likely   bool     `json:"duplicate_by_size_only,omitempty"` // matched by size, not by hash

	blobs []blob
}

// blob is one physical file of a model.
type blob struct {
	sha  string // sha256 hex when known from the store layout, else ""
	ino  inode
	size int64
	path string
}

type inode struct{ dev, ino uint64 }

// DiskReport is the result of scanning all model stores.
type DiskReport struct {
	Models []DiskModel       `json:"models"`
	Totals map[string]int64  `json:"totals_by_source"` // unique physical bytes per source
	Total  int64             `json:"total_bytes"`      // unique physical bytes overall
	Wasted int64             `json:"duplicate_bytes"`  // bytes reclaimable by removing duplicate copies
	Roots  map[string]string `json:"roots"`            // source → directory scanned
}

// Stores holds the directories of each model store.
type Stores struct {
	Ollama    string // ~/.ollama/models
	HF        string // ~/.cache/huggingface/hub
	LMStudio  string // ~/.lmstudio/models
	LMBundled string // ~/.lmstudio/.internal/bundled-models (ships with the app)
	LlamaCpp  string // ~/Library/Caches/llama.cpp (Windows: %LOCALAPPDATA%\llama.cpp)
}

// DefaultStores resolves store paths from env vars and app settings.
func DefaultStores() Stores {
	home, _ := os.UserHomeDir()
	s := Stores{
		Ollama:    filepath.Join(home, ".ollama", "models"),
		HF:        filepath.Join(home, ".cache", "huggingface", "hub"),
		LMStudio:  filepath.Join(home, ".lmstudio", "models"),
		LMBundled: filepath.Join(home, ".lmstudio", ".internal", "bundled-models"),
		LlamaCpp:  defaultLlamaCache(home),
	}
	if v := os.Getenv("OLLAMA_MODELS"); v != "" {
		s.Ollama = v
	}
	if v := os.Getenv("HF_HUB_CACHE"); v != "" {
		s.HF = v
	} else if v := os.Getenv("HF_HOME"); v != "" {
		s.HF = filepath.Join(v, "hub")
	}
	if v := os.Getenv("LLAMA_CACHE"); v != "" {
		s.LlamaCpp = v
	}
	if b, err := os.ReadFile(filepath.Join(home, ".lmstudio", "settings.json")); err == nil {
		var st struct {
			DownloadsFolder string `json:"downloadsFolder"`
		}
		if json.Unmarshal(b, &st) == nil && st.DownloadsFolder != "" {
			s.LMStudio = st.DownloadsFolder
		}
	}
	return s
}

// ScanDisk scans every store and cross-references duplicates.
func ScanDisk(s Stores) DiskReport {
	var all []DiskModel
	all = append(all, scanOllama(s.Ollama)...)
	all = append(all, scanHF(s.HF)...)
	all = append(all, scanLMStudio(s.LMStudio, "")...)
	all = append(all, scanLMStudio(s.LMBundled, "앱 기본 포함")...)
	all = append(all, scanLlamaCpp(s.LlamaCpp)...)

	rep := DiskReport{Totals: map[string]int64{}, Roots: map[string]string{}}
	for src, dir := range map[string]string{SrcOllama: s.Ollama, SrcHF: s.HF, SrcLMStudio: s.LMStudio, SrcLlamaCpp: s.LlamaCpp} {
		if isDir(dir) {
			rep.Roots[src] = dir
		}
	}
	rep.Wasted = findDuplicates(all)
	for i := range all {
		all[i].ID = diskID(all[i])
	}
	rep.Models = all

	seen := map[inode]bool{}
	for _, m := range all {
		for _, b := range m.blobs {
			if seen[b.ino] {
				continue
			}
			seen[b.ino] = true
			rep.Totals[m.Source] += b.size
			rep.Total += b.size
		}
	}

	sort.SliceStable(rep.Models, func(i, j int) bool { return rep.Models[i].Size > rep.Models[j].Size })
	return rep
}

// ---- duplicate detection ---------------------------------------------------

// minDupSize: only large files (weights) are considered for duplicate detection.
const minDupSize = 50 << 20

// contentKeys assigns each large blob a content key: its sha256 when the store
// layout tells us (Ollama, HF), otherwise the sha256 of a hashed blob with the
// exact same size (flagged "likely"), otherwise a size-only key.
type keyedBlob struct {
	model  int
	key    string
	likely bool
	blob
}

func contentKeys(all []DiskModel) []keyedBlob {
	shaBySize := map[int64]string{}
	for _, m := range all {
		for _, b := range m.blobs {
			if b.sha != "" && b.size >= minDupSize {
				shaBySize[b.size] = b.sha
			}
		}
	}
	var out []keyedBlob
	for i, m := range all {
		for _, b := range m.blobs {
			if b.size < minDupSize {
				continue
			}
			kb := keyedBlob{model: i, key: b.sha, blob: b}
			if kb.key == "" {
				if sha, ok := shaBySize[b.size]; ok {
					kb.key = sha
				} else {
					kb.key = "size:" + strconv.FormatInt(b.size, 10)
				}
				kb.likely = true
			}
			out = append(out, kb)
		}
	}
	return out
}

// findDuplicates marks entries that hold a copy of weights also stored
// elsewhere as a *different* physical file (hardlinks/symlinks are not copies).
// Returns the bytes reclaimable by keeping one copy of each.
func findDuplicates(all []DiskModel) (wasted int64) {
	byKey := map[string][]keyedBlob{}
	for _, kb := range contentKeys(all) {
		byKey[kb.key] = append(byKey[kb.key], kb)
	}
	for _, group := range byKey {
		inodes := map[inode]int64{}
		for _, kb := range group {
			inodes[kb.ino] = kb.size
		}
		if len(inodes) < 2 {
			continue
		}
		first := true
		for _, size := range inodes {
			if !first {
				wasted += size
			}
			first = false
		}
		for _, kb := range group {
			m := &all[kb.model]
			m.DupBytes += kb.size
			m.Likely = m.Likely || kb.likely
			for _, o := range group {
				if o.ino == kb.ino {
					continue
				}
				label := all[o.model].Source + ":" + all[o.model].Name
				if !containsStr(m.DupOf, label) {
					m.DupOf = append(m.DupOf, label)
				}
			}
		}
	}
	return wasted
}

// ---- Ollama ----------------------------------------------------------------

type ollamaManifest struct {
	Layers []struct {
		MediaType string `json:"mediaType"`
		Digest    string `json:"digest"`
		Size      int64  `json:"size"`
	} `json:"layers"`
	Config struct {
		Digest string `json:"digest"`
		Size   int64  `json:"size"`
	} `json:"config"`
}

// OllamaBlobNames maps model-layer sha256 → model name ("qwen3:8b").
func OllamaBlobNames(root string) map[string]string {
	res := map[string]string{}
	for _, m := range scanOllama(root) {
		for _, b := range m.blobs {
			if b.size >= minDupSize && b.sha != "" {
				if _, ok := res[b.sha]; !ok {
					res[b.sha] = m.Name
				}
			}
		}
	}
	return res
}

func scanOllama(root string) []DiskModel {
	var out []DiskModel
	seenName := map[string]bool{}
	for _, mdir := range []string{"manifests", "manifests-v2"} {
		base := filepath.Join(root, mdir)
		filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			rel, _ := filepath.Rel(base, p)
			name := ollamaName(rel)
			if name == "" || seenName[name] {
				return nil
			}
			raw, err := os.ReadFile(p)
			if err != nil {
				return nil
			}
			var man ollamaManifest
			if json.Unmarshal(raw, &man) != nil {
				return nil
			}
			seenName[name] = true
			m := DiskModel{Source: SrcOllama, Name: name, Path: p, Format: "gguf"}
			modelDigest := ""
			for _, l := range man.Layers {
				sha := strings.TrimPrefix(l.Digest, "sha256:")
				b, ok := statBlob(filepath.Join(root, "blobs", "sha256-"+sha), sha)
				if !ok {
					continue
				}
				m.blobs = append(m.blobs, b)
				m.Size += b.size
				m.Files++
				if l.MediaType == "application/vnd.ollama.image.model" && modelDigest == "" {
					modelDigest = sha
				}
			}
			if m.Files == 0 {
				return nil
			}
			m.Detail = ollamaDetail(root, modelDigest)
			out = append(out, m)
			return nil
		})
	}
	return out
}

// ollamaName: "registry.ollama.ai/library/qwen3/8b" → "qwen3:8b",
// "hf.co/unsloth/X/Q4" → "hf.co/unsloth/X:Q4", "registry.ollama.ai/me/m/latest" → "me/m:latest".
func ollamaName(rel string) string {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) < 3 {
		return ""
	}
	host, tag := parts[0], parts[len(parts)-1]
	repo := parts[1 : len(parts)-1]
	switch host {
	case "registry.ollama.ai", "ollama.com":
		if len(repo) > 1 && repo[0] == "library" {
			repo = repo[1:]
		}
		return strings.Join(repo, "/") + ":" + tag
	}
	return host + "/" + strings.Join(repo, "/") + ":" + tag
}

var ggufFileTypes = map[int]string{
	0: "F32", 1: "F16", 2: "Q4_0", 3: "Q4_1", 7: "Q8_0", 8: "Q5_0", 9: "Q5_1",
	10: "Q2_K", 11: "Q3_K_S", 12: "Q3_K_M", 13: "Q3_K_L", 14: "Q4_K_S", 15: "Q4_K_M",
	16: "Q5_K_S", 17: "Q5_K_M", 18: "Q6_K", 19: "IQ2_XXS", 20: "IQ2_XS", 24: "IQ1_S",
	25: "IQ4_NL", 26: "IQ3_S", 28: "IQ4_XS", 32: "BF16", 38: "MXFP4",
}

// ollamaDetail reads Ollama's cached GGUF metadata (models/metadata/sha256-<digest>.json).
func ollamaDetail(root, digest string) string {
	if digest == "" {
		return ""
	}
	raw, err := os.ReadFile(filepath.Join(root, "metadata", "sha256-"+digest+".json"))
	if err != nil {
		return ""
	}
	var meta struct {
		KV map[string]any `json:"kv"`
	}
	if json.Unmarshal(raw, &meta) != nil {
		return ""
	}
	var parts []string
	if s, ok := meta.KV["general.size_label"].(string); ok && s != "" {
		parts = append(parts, s)
	}
	if ft, ok := meta.KV["general.file_type"].(float64); ok {
		if q, ok := ggufFileTypes[int(ft)]; ok {
			parts = append(parts, q)
		}
	}
	return strings.Join(parts, " ")
}

// ---- Hugging Face hub cache ------------------------------------------------

var hex64 = regexp.MustCompile(`^[0-9a-f]{64}$`)

func scanHF(root string) []DiskModel {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var out []DiskModel
	for _, e := range entries {
		name, ok := strings.CutPrefix(e.Name(), "models--")
		if !ok || !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name())
		m := DiskModel{Source: SrcHF, Name: strings.Replace(name, "--", "/", 1), Path: dir}

		blobDir := filepath.Join(dir, "blobs")
		bents, _ := os.ReadDir(blobDir)
		for _, be := range bents {
			if strings.HasSuffix(be.Name(), ".incomplete") {
				m.Detail = "다운로드 미완료 파일 있음"
			}
			sha := ""
			if hex64.MatchString(be.Name()) {
				sha = be.Name() // LFS etag = sha256 of content
			}
			if b, ok := statBlob(filepath.Join(blobDir, be.Name()), sha); ok {
				m.blobs = append(m.blobs, b)
				m.Size += b.size
				m.Files++
			}
		}
		var names []string
		filepath.WalkDir(filepath.Join(dir, "snapshots"), func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				names = append(names, d.Name())
			}
			return nil
		})
		m.Format = detectFormat(m.Name, names)
		if q := quantsFromNames(names); q != "" && m.Detail == "" {
			m.Detail = q
		}
		out = append(out, m)
	}
	return out
}

// ---- LM Studio --------------------------------------------------------------

// scanLMStudio scans a publisher/repo tree. note, when set, is shown in Detail.
func scanLMStudio(root, note string) []DiskModel {
	pubs, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var out []DiskModel
	for _, pub := range pubs {
		if !pub.IsDir() || strings.HasPrefix(pub.Name(), ".") {
			continue
		}
		repos, _ := os.ReadDir(filepath.Join(root, pub.Name()))
		for _, r := range repos {
			if !r.IsDir() {
				continue
			}
			dir := filepath.Join(root, pub.Name(), r.Name())
			m := DiskModel{Source: SrcLMStudio, Name: pub.Name() + "/" + r.Name(), Path: dir}
			var names []string
			filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return nil
				}
				names = append(names, d.Name())
				if b, ok := statBlob(p, ""); ok {
					m.blobs = append(m.blobs, b)
					m.Size += b.size
					m.Files++
				}
				return nil
			})
			m.Format = detectFormat(m.Name, names)
			m.Detail = quantsFromNames(names)
			if note != "" {
				m.Detail = strings.TrimPrefix(m.Detail+" · "+note, " · ")
			}
			out = append(out, m)
		}
	}
	return out
}

// ---- llama.cpp download cache (-hf) ----------------------------------------

func scanLlamaCpp(root string) []DiskModel {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var out []DiskModel
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".gguf") {
			continue
		}
		p := filepath.Join(root, e.Name())
		b, ok := statBlob(p, "")
		if !ok {
			continue
		}
		out = append(out, DiskModel{
			Source: SrcLlamaCpp, Name: strings.TrimSuffix(e.Name(), ".gguf"), Path: p,
			Format: "gguf", Detail: quantsFromNames([]string{e.Name()}),
			Size: b.size, Files: 1, blobs: []blob{b},
		})
	}
	return out
}

// ---- helpers -----------------------------------------------------------------

// statBlob follows symlinks and records size + inode.
func statBlob(p, sha string) (blob, bool) {
	fi, err := os.Stat(p)
	if err != nil || !fi.Mode().IsRegular() {
		return blob{}, false
	}
	b := blob{sha: sha, size: fi.Size(), path: p}
	id, alloc, ok := fileID(p, fi)
	if !ok {
		// Unknown identity: treat the path as its own file, never as a copy
		// of another (a shared zero key would merge every blob into one).
		id = pathID(p)
	}
	b.ino = id
	// Allocated size can be smaller than logical size for sparse/compressed files.
	if alloc > 0 && alloc < b.size {
		b.size = alloc
	}
	return b, true
}

func detectFormat(repo string, names []string) string {
	has := func(ext string) bool {
		for _, n := range names {
			if strings.HasSuffix(strings.ToLower(n), ext) {
				return true
			}
		}
		return false
	}
	switch {
	case has(".gguf"):
		return "gguf"
	case has(".safetensors") && strings.Contains(strings.ToLower(repo), "mlx"):
		return "mlx"
	case has(".safetensors"):
		return "safetensors"
	case has(".onnx"):
		return "onnx"
	case has(".bin"), has(".pt"), has(".pth"):
		return "pytorch"
	case len(names) > 0:
		return "config-only"
	}
	return "-"
}

var quantRe = regexp.MustCompile(`(?i)(UD-)?(IQ\d_[A-Z]+|Q\d_K(_[SMLX]+)?|Q\d_\d|BF16|F16|F32|MXFP4|\d+bit)`)

// quantsFromNames extracts quantization labels from weight file names.
func quantsFromNames(names []string) string {
	var qs []string
	for _, n := range names {
		ln := strings.ToLower(n)
		if !strings.HasSuffix(ln, ".gguf") || strings.HasPrefix(ln, "mmproj") {
			continue
		}
		if q := quantRe.FindString(n); q != "" && !containsStr(qs, strings.ToUpper(q)) {
			qs = append(qs, strings.ToUpper(q))
		}
	}
	return strings.Join(qs, ", ")
}

func containsStr(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}
