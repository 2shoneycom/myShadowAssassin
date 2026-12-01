//go:build !windows

package ports

import "testing"

const home = "/Users/me"

func TestClassify(t *testing.T) {
	cases := []struct {
		exe, cwd string
		want     Kind
	}{
		{"node", "/Users/me/proj/web", KindDev},
		{"/Users/me/proj/.venv/bin/python", "/Users/me/proj", KindDev},
		{"/opt/homebrew/bin/python3.12", "/", KindDev},
		{"/var/folders/x/T/go-build123/b001/exe/main", "/Users/me/api", KindDev},
		{"/Users/me/proj/target/debug/server", "/Users/me/proj", KindDev},
		{"/opt/homebrew/opt/postgresql@16/bin/postgres", "/", KindService},
		{"/Applications/Postgres.app/Contents/Versions/16/bin/postgres", "/", KindService},
		{"/opt/homebrew/bin/ollama", "/", KindService},
		{"/Applications/Ollama.app/Contents/Resources/llama-server", "/", KindApp},
		{"/Applications/Ollama.app/Contents/Resources/ollama", "/", KindApp},
		{"/Applications/Docker.app/Contents/MacOS/com.docker.backend", "/", KindDocker},
		{"/Users/me/.vscode/extensions/anthropic.claude-code-2.1/resources/native-binary/claude", "/Users/me/proj", KindTool},
		{"/Applications/Visual Studio Code.app/Contents/Frameworks/Code Helper (Plugin).app/Contents/MacOS/Code Helper (Plugin)", "/", KindApp},
		{"/Applications/Notion.app/Contents/MacOS/Notion", "/", KindApp},
		{"/System/Library/CoreServices/ControlCenter.app/Contents/MacOS/ControlCenter", "/", KindApp},
		{"/usr/libexec/rapportd", "/", KindSystem},
		{"/opt/homebrew/opt/syncthing/bin/syncthing", "/", KindOther},
		{"/opt/homebrew/bin/something", "/Users/me/Library/Containers/x", KindOther},
		{"/Users/me/.lmstudio/.internal/utils/node", "/", KindTool},
		{"/Users/me/Library/Application Support/Claude/node", "/", KindTool},
	}
	for _, c := range cases {
		if got := Classify(c.exe, c.cwd, home); got != c.want {
			t.Errorf("Classify(%q, %q) = %s, want %s", c.exe, c.cwd, got, c.want)
		}
	}
}
