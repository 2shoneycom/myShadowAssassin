package ports

import "strings"

// Kind is the category of a listening process. See ARCHITECTURE.md D3.
type Kind string

const (
	KindDev     Kind = "dev"     // a dev server I started (node, python, project binaries…)
	KindService Kind = "service" // DB / infra / local AI server
	KindDocker  Kind = "docker"  // a port published by a container
	KindTool    Kind = "tool"    // editor extensions & helpers (VS Code, Cursor…)
	KindApp     Kind = "app"     // regular apps
	KindSystem  Kind = "system"  // OS daemons and services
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

// inSet looks a program name up in one of the name sets; on Windows names are
// matched case-insensitively (keys are lower case).
func inSet(set map[string]bool, name string) bool {
	return set[name] || (foldCase && set[strings.ToLower(name)])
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

// Classify decides the Kind of a process from its executable path and cwd.
// Rules are evaluated top to bottom; the first match wins. The OS-specific
// predicates (isBundledRunner, isApp, isSystem) are in classify_*.go.
func Classify(exe, cwd, home string) Kind {
	base := exeName(exe)

	if inSet(dockerBackends, base) {
		return KindDocker
	}
	for _, m := range toolPathMarkers {
		if hasMarker(exe, m) {
			return KindTool
		}
	}
	// Inference runners bundled inside an AI app (Ollama's llama-server on a
	// random port) are internals of that app, not servers I started.
	if isBundledRunner(exe) {
		return KindApp
	}
	if inSet(serviceNames, base) {
		return KindService
	}
	if isRuntime(base) || isGoRunBinary(exe) {
		return KindDev
	}
	if isApp(exe, home) {
		return KindApp
	}
	if isSystem(exe) {
		return KindSystem
	}
	if underHome(exe, home) || underHome(cwd, home) {
		return KindDev
	}
	return KindOther
}

func isRuntime(base string) bool {
	if inSet(runtimeNames, base) {
		return true
	}
	// python, python3, python3.12, Python
	return strings.HasPrefix(strings.ToLower(base), "python")
}

// `go run` builds into $TMPDIR/go-build…/exe/<name> (%TEMP%\go-build…\exe\<name>.exe).
func isGoRunBinary(exe string) bool {
	return hasMarker(exe, "/go-build") && hasMarker(exe, "/exe/")
}
