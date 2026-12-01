package pkgs

import (
	"os"
	"path/filepath"
)

// Default locations that differ between macOS and Windows.

// localAppData is %LOCALAPPDATA% (~\AppData\Local), appData %APPDATA% (~\AppData\Roaming).
func localAppData(e *Env) string { return envDir("LOCALAPPDATA", e.H("AppData", "Local")) }
func appData(e *Env) string      { return envDir("APPDATA", e.H("AppData", "Roaming")) }

func envDir(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func defaultGoBuildCache(e *Env) string { return filepath.Join(localAppData(e), "go-build") }

func defaultAndroidSDK(e *Env) string { return filepath.Join(localAppData(e), "Android", "Sdk") }

const systemRubyLabel = "ruby"

// systemGemDirs: RubyInstaller installs (C:\Ruby33-x64\lib\ruby\gems\3.3.0\gems).
func systemGemDirs() []string {
	d, _ := filepath.Glob(`C:\Ruby*\lib\ruby\gems\*\gems`)
	return d
}

// systemGemBin: the gem command of the ruby owning gemsDir
// (<root>\lib\ruby\gems\<ver>\gems: five levels up).
func systemGemBin(gemsDir string) string {
	root := gemsDir
	for range 5 {
		root = filepath.Dir(root)
	}
	return filepath.Join(root, "bin", "gem.cmd")
}

// dockerVMDisks: Docker Desktop's WSL disks (data, and the engine distro).
func dockerVMDisks(e *Env) []string {
	d := filepath.Join(localAppData(e), "Docker", "wsl")
	return []string{filepath.Join(d, "disk", "docker_data.vhdx"), filepath.Join(d, "main", "ext4.vhdx")}
}
