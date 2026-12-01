//go:build !windows

package pkgs

// Collectors in display order.
var Collectors = []Collector{
	{"node", collectNode},
	{"python", collectPython},
	{"brew", collectBrew},
	{"go", collectGo},
	{"ruby", collectRuby},
	{"rust", collectRust},
	{"java", collectJava},
	{"cocoapods", collectCocoaPods},
	{"xcode", collectXcode},
	{"docker", collectDocker},
	{"projects", collectProjects},
}
