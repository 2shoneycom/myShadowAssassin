package ports

import (
	"path/filepath"
	"strings"
)

// Kind is the category of a listening process. See ARCHITECTURE.md D3.
type Kind string

const (
	KindDev     Kind = "dev"     // a dev server I started (node, python, project binaries…)
	KindService Kind = "service" // DB / infra / local AI server
	KindDocker  Kind = "docker"  // a port published by a container
	KindTool    Kind = "tool"    // editor extensions & helpers (VS Code, Cursor…)
	KindApp     Kind = "app"     // regular macOS apps
	KindSystem  Kind = "system"  // macOS system daemons
	KindOther   Kind = "other"
)

// Visible reports whether this kind is shown without --all.
func (k Kind) Visible() bool {
	return k == KindDev || k == KindService || k == KindDocker
}

var dockerBackends = map[string]bool{
	"com.docker.backend": true,
	"com.docker.vpnkit":  true,
	"vpnkit-bridge":      true,
	"OrbStack Helper":    true,
	"orbstack-helper":    true,
}

var toolPathMarkers = []string{
	"/.vscode/extensions/",
	"/.vscode-server/",
	"/.cursor/extensions/",
	"/.cursor-server/",
	"/.windsurf/extensions/",
	"/.antigravity/extensions/",
	"/.lmstudio/",                   // LM Studio's bundled node workers
	"/Library/Application Support/", // helper binaries apps keep under ~/Library
}

var serviceNames = map[string]bool{
	"postgres": true, "postmaster": true, "redis-server": true, "valkey-server": true,
	"mysqld": true, "mariadbd": true, "mongod": true, "mongos": true, "memcached": true,
	"nginx": true, "httpd": true, "caddy": true, "traefik": true, "minio": true,
	"etcd": true, "consul": true, "vault": true, "nats-server": true, "kafka": true,
	"clickhouse": true, "clickhouse-server": true, "influxd": true, "meilisearch": true,
	"typesense-server": true, "qdrant": true, "supabase": true,
	"ollama": true, "llama-server": true, "llama-cli": true, "lms": true,
	"mlx_lm.server": true, "vllm": true,
}

var runtimeNames = map[string]bool{
	"node": true, "bun": true, "deno": true, "ruby": true, "java": true,
	"php": true, "php-fpm": true, "perl": true, "dotnet": true, "beam.smp": true,
	"erl": true, "elixir": true, "uvicorn": true, "gunicorn": true, "hypercorn": true,
	"flask": true, "hugo": true, "air": true, "wrangler": true, "workerd": true,
	"esbuild": true, "turbo": true, "next-server": true, "rails": true, "puma": true,
	"jupyter": true, "jupyter-lab": true, "streamlit": true, "gradio": true,
}

var systemPrefixes = []string{"/System/", "/usr/libexec/", "/usr/sbin/", "/sbin/", "/Library/Apple/"}

// Classify decides the Kind of a process from its executable path and cwd.
// Rules are evaluated top to bottom; the first match wins.
func Classify(exe, cwd, home string) Kind {
	base := filepath.Base(exe)

	if dockerBackends[base] {
		return KindDocker
	}
	for _, m := range toolPathMarkers {
		if strings.Contains(exe, m) {
			return KindTool
		}
	}
	// Inference runners bundled inside an AI app (Ollama's llama-server on a
	// random port) are internals of that app, not servers I started.
	if strings.Contains(exe, "Ollama.app/Contents/") {
		return KindApp
	}
	if serviceNames[base] {
		return KindService
	}
	if isRuntime(base) || isGoRunBinary(exe) {
		return KindDev
	}
	if strings.Contains(exe, ".app/Contents/") {
		return KindApp
	}
	for _, p := range systemPrefixes {
		if strings.HasPrefix(exe, p) {
			return KindSystem
		}
	}
	if underHome(exe, home) || underHome(cwd, home) {
		return KindDev
	}
	return KindOther
}

func isRuntime(base string) bool {
	if runtimeNames[base] {
		return true
	}
	// python, python3, python3.12, Python
	return strings.HasPrefix(strings.ToLower(base), "python")
}

// `go run` builds into $TMPDIR/go-build…/exe/<name>.
func isGoRunBinary(exe string) bool {
	return strings.Contains(exe, "/go-build") && strings.Contains(exe, "/exe/")
}

// underHome: p is inside home, but not home itself and not ~/Library.
func underHome(p, home string) bool {
	if p == "" || home == "" || !strings.HasPrefix(p, home+"/") {
		return false
	}
	return !strings.HasPrefix(p, home+"/Library/")
}
