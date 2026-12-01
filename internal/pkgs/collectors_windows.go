package pkgs

// Collectors in display order. Homebrew, Xcode and CocoaPods are macOS only;
// winget, scoop, chocolatey and Visual Studio/NuGet come in DEV_PLAN 7-5b.
var Collectors = []Collector{
	{"node", collectNode},
	{"python", collectPython},
	{"go", collectGo},
	{"ruby", collectRuby},
	{"rust", collectRust},
	{"java", collectJava},
	{"docker", collectDocker},
	{"projects", collectProjects},
}
