package ports

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseLsofListen(t *testing.T) {
	raw := "p585\ncrapportd\nf8\nn*:55213\nf9\nn*:55213\np18913\ncnode\nf30\nn[::1]:3000\n"
	got := parseLsofListen([]byte(raw))
	if len(got) != 3 {
		t.Fatalf("got %d sockets, want 3", len(got))
	}
	if got[2].pid != 18913 || got[2].port != 3000 || got[2].addr != "[::1]" || got[2].comm != "node" {
		t.Errorf("unexpected socket: %+v", got[2])
	}
}

func TestParseDockerPS(t *testing.T) {
	raw := `{"ID":"c79","Image":"pgvector/pgvector:pg16","Names":"pdfbrief-db","Ports":"127.0.0.1:5434->5432/tcp","Status":"Up 30 hours","Labels":"com.docker.compose.project=pdf,com.docker.compose.project.working_dir=/Users/me/pdf"}
{"ID":"abc","Image":"nginx","Names":"web","Ports":"0.0.0.0:8080-8081->80-81/tcp, :::8080-8081->80-81/tcp, 0.0.0.0:9000->9000/udp","Status":"Up","Labels":""}`
	m := parseDockerPS([]byte(raw))
	if c := m[5434]; c == nil || c.Name != "pdfbrief-db" || c.ContainerPort != "5432/tcp" || c.WorkingDir != "/Users/me/pdf" {
		t.Errorf("5434: %+v", c)
	}
	if c := m[8081]; c == nil || c.ContainerPort != "81/tcp" {
		t.Errorf("8081: %+v", c)
	}
	if _, ok := m[9000]; ok {
		t.Error("udp port should be ignored")
	}
}

func TestSummarize(t *testing.T) {
	cases := []struct{ exe, args, cwd, want string }{
		{"/p/.venv/bin/python", "/p/.venv/bin/python /p/.venv/bin/uvicorn app.main:app --port 8000", "/p", "python uvicorn app.main:app --port 8000"},
		{"node", "node /p/web/node_modules/.bin/vite", "/p/web", "node vite"},
		{"node", "node /p/web/server/index.js", "/p/web", "node server/index.js"},
		{"/Applications/A B.app/Contents/MacOS/A B", "/Applications/A B.app/Contents/MacOS/A B --flag", "/", "A B --flag"},
		{"/usr/bin/x", "", "", "x"},
	}
	for _, c := range cases {
		if got := Summarize(c.exe, c.args, c.cwd); got != c.want {
			t.Errorf("Summarize(%q) = %q, want %q", c.args, got, c.want)
		}
	}
}

func TestResolveProject(t *testing.T) {
	h := t.TempDir()
	repo := filepath.Join(h, "code", "repo")
	sub := filepath.Join(repo, "apps", "web")
	os.MkdirAll(sub, 0o755)
	os.Mkdir(filepath.Join(repo, ".git"), 0o755)
	plain := filepath.Join(h, "plain")
	os.Mkdir(plain, 0o755)

	if n, p := ResolveProject(sub, h); n != "repo/apps/web" || p != repo {
		t.Errorf("sub: %q %q", n, p)
	}
	if n, p := ResolveProject(repo, h); n != "repo" || p != repo {
		t.Errorf("repo: %q %q", n, p)
	}
	if n, _ := ResolveProject(plain, h); n != "plain" {
		t.Errorf("plain: %q", n)
	}
	if n, _ := ResolveProject("/", h); n != "" {
		t.Errorf("root: %q", n)
	}
	if n, _ := ResolveProject(h, h); n != "" {
		t.Errorf("home: %q", n)
	}
}
