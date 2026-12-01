//go:build !windows

package pkgs

import "path/filepath"

// Default locations that differ between macOS and Windows.

func defaultGoBuildCache(e *Env) string { return e.H("Library", "Caches", "go-build") }

func defaultAndroidSDK(e *Env) string { return e.H("Library", "Android", "sdk") }

const systemRubyLabel = "brew ruby"

// systemGemDirs: Homebrew ruby's gems (outside Cellar).
func systemGemDirs() []string {
	d, _ := filepath.Glob("/opt/homebrew/lib/ruby/gems/*/gems")
	return d
}

func systemGemBin(gemsDir string) string { return "/opt/homebrew/opt/ruby/bin/gem" }

// dockerVMDisks: where Docker Desktop / OrbStack keep their VM disk.
func dockerVMDisks(e *Env) []string {
	return []string{
		e.H("Library", "Containers", "com.docker.docker", "Data", "vms", "0", "data", "Docker.raw"),
		e.H(".orbstack", "data"),
	}
}
