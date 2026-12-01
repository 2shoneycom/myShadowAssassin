package pkgs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

func nodeLabel(manager, version string) string {
	if version == "" {
		return manager
	}
	return "node " + version
}

type nodePkg struct{ name, version, path string }

// globalNodePackages lists packages (including @scope/name) in a node_modules dir.
func globalNodePackages(dir string) []nodePkg {
	var out []nodePkg
	for _, name := range entries(dir) {
		p := filepath.Join(dir, name)
		if strings.HasPrefix(name, "@") {
			for _, sub := range entries(p) {
				out = append(out, readNodePkg(name+"/"+sub, filepath.Join(p, sub)))
			}
			continue
		}
		if isDir(p) {
			out = append(out, readNodePkg(name, p))
		}
	}
	return out
}

func readNodePkg(name, path string) nodePkg {
	pkg := nodePkg{name: name, path: path}
	if raw, err := os.ReadFile(filepath.Join(path, "package.json")); err == nil {
		var pj struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(raw, &pj) == nil {
			pkg.version = pj.Version
		}
	}
	return pkg
}
