package ports

import (
	"os"
	"path/filepath"
	"testing"
)

const winHome = `C:\Users\me`

// Cases modeled on a real Windows machine's listening processes (2026-12-01).
func TestClassifyWindows(t *testing.T) {
	cases := []struct {
		exe, cwd string
		want     Kind
	}{
		{`C:\Users\me\AppData\Local\Programs\Python\Python312\python.exe`, `C:\Users\me\code\AI\services\tts`, KindDev},
		{`C:\Program Files\nodejs\node.exe`, `C:\Users\me\code\web`, KindDev},
		{`NODE.EXE`, ``, KindDev}, // case-insensitive names
		{`C:\Users\me\AppData\Local\Temp\go-build123\b001\exe\main.exe`, `C:\Users\me\api`, KindDev},
		{`C:\Users\me\code\api\target\debug\server.exe`, `C:\Users\me\code\api`, KindDev},
		{`c:\users\me\code\tool.exe`, ``, KindDev}, // case-insensitive paths
		{`C:\Program Files\PostgreSQL\16\bin\postgres.exe`, `C:\Program Files\PostgreSQL\16\data`, KindService},
		{`C:\Users\me\AppData\Local\Programs\Ollama\ollama.exe`, `C:\Users\me`, KindApp},
		{`C:\Program Files\Docker\Docker\resources\com.docker.backend.exe`, `C:\`, KindDocker},
		{`C:\Users\me\.vscode\extensions\ms-python.python-2026.1\python-env-tools\bin\pet.exe`, `C:\Users\me\code`, KindTool},
		{`C:\Users\me\AppData\Local\Programs\Microsoft VS Code\Code.exe`, `C:\Users\me\code`, KindApp},
		{`C:\Program Files (x86)\Steam\steam.exe`, `C:\Program Files (x86)\Steam`, KindApp},
		{`C:\Users\me\AppData\Roaming\Helper\helper.exe`, `C:\Users\me\AppData\Roaming\Helper`, KindApp},
		{`C:\Windows\System32\svchost.exe`, `C:\Windows\system32`, KindSystem},
		{`System`, ``, KindSystem}, // protected: only the image name is readable
		{`lsass.exe`, ``, KindSystem},
		{`C:\Riot Games\Riot Client\RiotClientServices.exe`, `C:\Riot Games\Riot Client`, KindOther},
	}
	for _, c := range cases {
		if got := Classify(c.exe, c.cwd, winHome); got != c.want {
			t.Errorf("Classify(%q, %q) = %s, want %s", c.exe, c.cwd, got, c.want)
		}
	}
}

func TestSummarizeWindows(t *testing.T) {
	py := `C:\Users\me\AppData\Local\Programs\Python\Python312\python.exe`
	cases := []struct{ exe, args, cwd, want string }{
		{py, `"` + py + `" "C:\Users\me\code\AI\services\tts\server.py" --port 8880 --model Qwen/Qwen3-TTS`,
			`C:\Users\me\code\AI\services\tts`, "python server.py --port 8880 --model Qwen/Qwen3-TTS"},
		{py, `"` + py + `" "C:\Users\me\code\AI\services\tts\server.py"`, `c:\users\me\code\ai`, "python services/tts/server.py"},
		{`C:\p\.venv\Scripts\python.exe`, `C:\p\.venv\Scripts\python.exe C:\p\.venv\Scripts\uvicorn.exe app:app`, `C:\p`, "python uvicorn app:app"},
		{`C:\Program Files\nodejs\node.exe`, `"C:\Program Files\nodejs\node.exe" C:\p\web\node_modules\vite\bin\vite.js`, `C:\p\web`, "node vite.js"},
		{`C:\Windows\System32\svchost.exe`, ``, ``, "svchost"},
		// Seen live: WSL's localhost relay has no program name in its command line.
		{`C:\Program Files\WSL\wslrelay.exe`, ` --mode 1 --vm-id {d67695cf} --handle 2508`, ``, "wslrelay --mode 1 --vm-id {d67695cf} --handle 2508"},
	}
	for _, c := range cases {
		if got := Summarize(c.exe, c.args, c.cwd); got != c.want {
			t.Errorf("Summarize(%q) = %q, want %q", c.args, got, c.want)
		}
	}
}

func TestResolveProjectSkipsAppData(t *testing.T) {
	h := t.TempDir()
	d := filepath.Join(h, "AppData", "Local", "x")
	os.MkdirAll(d, 0o755)
	if n, _ := ResolveProject(d, h); n != "" {
		t.Errorf("AppData is not a project: %q", n)
	}
	if n, _ := ResolveProject(`C:\`, h); n != "" {
		t.Errorf("drive root: %q", n)
	}
}
