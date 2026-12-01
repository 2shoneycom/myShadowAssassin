package pkgs

import (
	"path/filepath"
	"testing"
)

// winEnv builds a fake user profile and points %LOCALAPPDATA% / %APPDATA% at it.
func winEnv(t *testing.T) (e *Env, la, ad string) {
	home := t.TempDir()
	la, ad = filepath.Join(home, "AppData", "Local"), filepath.Join(home, "AppData", "Roaming")
	t.Setenv("LOCALAPPDATA", la)
	t.Setenv("APPDATA", ad)
	for _, k := range []string{"UV_PYTHON_INSTALL_DIR", "UV_TOOL_DIR", "UV_CACHE_DIR", "PIPX_HOME", "NVM_HOME", "FNM_DIR", "PNPM_HOME"} {
		t.Setenv(k, "")
	}
	return &Env{Home: home, ProjectRoots: []string{home}}, la, ad
}

func distInfo(t *testing.T, site, name, version, top string) {
	info := filepath.Join(site, name+"-"+version+".dist-info")
	mkfile(t, filepath.Join(info, "METADATA"), "Name: "+name+"\nVersion: "+version+"\n\n")
	mkfile(t, filepath.Join(info, "RECORD"), top+"/__init__.py,,\n")
	mkfile(t, filepath.Join(site, top, "__init__.py"), "x")
}

func byName(items []Item) map[string]Item {
	m := map[string]Item{}
	for _, it := range items {
		m[it.Manager+":"+it.Name+":"+it.Version] = it
	}
	return m
}

func TestCollectPythonWindows(t *testing.T) {
	e, la, ad := winEnv(t)
	py := filepath.Join(la, "Programs", "Python", "Python312")
	mkfile(t, filepath.Join(py, "python.exe"), "x")
	distInfo(t, filepath.Join(py, "Lib", "site-packages"), "requests", "2.32.0", "requests")
	distInfo(t, filepath.Join(ad, "Python", "Python312", "site-packages"), "httpie", "3.2.0", "httpie") // pip --user
	uvPy := filepath.Join(ad, "uv", "python", "cpython-3.13.1-windows-x86_64-none")
	mkfile(t, filepath.Join(uvPy, "python.exe"), "x")
	distInfo(t, filepath.Join(uvPy, "Lib", "site-packages"), "pip", "24.0", "pip")
	mkfile(t, filepath.Join(ad, "uv", "tools", "ruff", "pyvenv.cfg"), "x")
	mkfile(t, filepath.Join(la, "uv", "cache", "x"), "x")

	m := byName(collectPython(e))
	if it := m["pip:requests:2.32.0"]; it.Remove == nil || it.Remove.Argv[0] != filepath.Join(py, "python.exe") {
		t.Errorf("requests should be removed with its interpreter: %+v", it)
	}
	if it := m["pip:httpie:3.2.0"]; it.Remove == nil || it.Remove.Argv[0] != filepath.Join(py, "python.exe") || it.Note != "python.org · Python312 (--user)" {
		t.Errorf("--user package should use the python.org interpreter of its version: %+v", it.Remove)
	}
	if it := m["python.org:python:Python312"]; it.Kind != KindRuntime || it.Remove == nil || !it.Remove.Manual {
		t.Errorf("python.org runtime is removed from Settings: %+v", it)
	}
	if it := m["uv:python:cpython-3.13.1-windows-x86_64-none"]; it.Remove == nil || it.Remove.Argv[0] != "uv" {
		t.Errorf("uv runtime: %+v", it)
	}
	if it := m["pip:pip:24.0"]; it.Remove != nil {
		t.Errorf("pip itself is built in: %+v", it)
	}
	if _, ok := m["uv:ruff:"]; !ok {
		t.Error("uv tool missing")
	}
	if it := m["uv:uv 캐시:"]; it.Path != filepath.Join(la, "uv", "cache") {
		t.Errorf("uv cache path: %q", it.Path)
	}
}

func TestCollectNodeWindows(t *testing.T) {
	e, la, ad := winEnv(t)
	v := filepath.Join(ad, "nvm", "v20.11.0")
	mkfile(t, filepath.Join(v, "node.exe"), "x")
	mkfile(t, filepath.Join(v, "node_modules", "npm", "package.json"), `{"version":"10.2.4"}`)
	mkfile(t, filepath.Join(v, "node_modules", "typescript", "package.json"), `{"version":"5.6.3"}`)
	mkfile(t, filepath.Join(ad, "npm", "node_modules", "@scope", "cli", "package.json"), `{"version":"1.0.0"}`)
	mkfile(t, filepath.Join(la, "npm-cache", "_cacache", "x"), "x")
	mkfile(t, filepath.Join(la, "pnpm", "store", "v3", "x"), "x")

	m := byName(collectNode(e))
	if it := m["npm:typescript:5.6.3"]; it.Remove == nil || it.Remove.Argv[0] != filepath.Join(v, "npm.cmd") || it.Note != "전역 (node v20.11.0)" {
		t.Errorf("nvm global package: %+v", it)
	}
	if it := m["npm:npm:10.2.4"]; it.Remove != nil {
		t.Errorf("npm is built into node: %+v", it)
	}
	if it := m["npm:@scope/cli:1.0.0"]; it.Remove == nil || it.Remove.Argv[0] != "npm" || it.Note != "전역 (npm prefix)" {
		t.Errorf("npm prefix global: %+v", it)
	}
	if it := m["node:node:v20.11.0"]; it.Remove == nil || len(it.Remove.Argv) != 3 || it.Remove.Argv[2] != "20.11.0" {
		t.Errorf("nvm-windows runtime: %+v", it.Remove)
	}
	if it := m["npm:npm 캐시:"]; it.Path != filepath.Join(la, "npm-cache", "_cacache") {
		t.Errorf("npm cache path: %q", it.Path)
	}
	if it := m["pnpm:pnpm store:"]; it.Path != filepath.Join(la, "pnpm", "store") {
		t.Errorf("pnpm store path: %q", it.Path)
	}
}

func TestSystemGemBin(t *testing.T) {
	if got := systemGemBin(`C:\Ruby33-x64\lib\ruby\gems\3.3.0\gems`); got != `C:\Ruby33-x64\bin\gem.cmd` {
		t.Errorf("got %q", got)
	}
}
