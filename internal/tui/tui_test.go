package tui

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/2shoneycom/myShadowAssassin/internal/models"
	"github.com/2shoneycom/myShadowAssassin/internal/pkgs"
	"github.com/2shoneycom/myShadowAssassin/internal/ports"
	"github.com/2shoneycom/myShadowAssassin/internal/procs"
	"github.com/2shoneycom/myShadowAssassin/internal/ui"
)

func press(m *model, keys ...string) tea.Cmd {
	var cmd tea.Cmd
	for _, s := range keys {
		var k tea.KeyPressMsg
		switch s {
		case "enter":
			k = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "esc":
			k = tea.KeyPressMsg{Code: tea.KeyEscape}
		case "down":
			k = tea.KeyPressMsg{Code: tea.KeyDown}
		default:
			k = tea.KeyPressMsg{Code: []rune(s)[0], Text: s}
		}
		_, cmd = m.Update(k)
	}
	return cmd
}

func sampleItems() []pkgs.Item {
	items := []pkgs.Item{
		{Manager: "npm", Kind: pkgs.KindCache, Name: "npm 캐시", Size: 300, Remove: &pkgs.Action{Desc: "npm cache clean", Argv: []string{"false"}}},
		{Manager: "xcode", Kind: pkgs.KindRuntime, Name: "Xcode.app", Size: 900, Remove: &pkgs.Action{Desc: "앱 삭제는 직접", Manual: true}},
		{Manager: "docker", Kind: pkgs.KindImage, Name: "oracle", Size: 600,
			Remove: &pkgs.Action{Desc: "docker rm c → docker image rm x", Argv: []string{"false"}, PreReason: "중지된 컨테이너가 사용 중: c",
				Pre: []pkgs.Step{{Desc: "docker rm c", Argv: []string{"false"}}}}},
	}
	for i := range items {
		items[i].ID = string(rune('a'+i)) + "00000"
	}
	return items
}

func TestListFilterSortAndCursorKept(t *testing.T) {
	l := list{cols: itemCols, sorts: []sortOpt{bySize(), byCell("이름", 2)}}
	l.setRows(itemRows(sampleItems(), "", ""))
	if sizeOf(l.rows[0]) != 900 {
		t.Fatalf("default sort by size: %v", l.rows[0].cells)
	}
	l.cursor = 1 // oracle (600)
	l.setRows(itemRows(sampleItems(), "", ""))
	if l.selected().data.(itemRow).it.Name != "oracle" {
		t.Errorf("cursor should stay on the same item after refresh")
	}
	l.filter = "npm 캐시"
	l.apply()
	if len(l.rows) != 1 {
		t.Errorf("filter: %d rows", len(l.rows))
	}
}

func TestRemoveActionRules(t *testing.T) {
	items := sampleItems()
	if p, why := removeAction(items[1]); p != nil || !strings.Contains(why, "앱 삭제는 직접") {
		t.Errorf("manual item must not be runnable: %v %q", p, why)
	}
	p, _ := removeAction(items[2])
	if p == nil || !strings.Contains(strings.Join(p.lines, "\n"), "컨테이너도 함께 삭제") {
		t.Errorf("pre steps must be spelled out in the confirm box: %+v", p)
	}
}

func TestConfirmCancelRunsNothing(t *testing.T) {
	m := newModel()
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	m.Update(pkgsLoaded{items: sampleItems()})
	m.tab = tabPkgs
	press(m, "f") // flat list
	press(m, "/", "o", "r", "a", "enter")
	press(m, "x")
	if m.confirm == nil {
		t.Fatal("x should open the confirm box")
	}
	if cmd := press(m, "n"); cmd != nil || m.confirm != nil || m.running != nil {
		t.Error("n must close the box without running anything")
	}
	press(m, "x")
	if cmd := press(m, "y"); cmd == nil || m.running == nil {
		t.Error("y must start the action")
	}
}

func TestPortsHiddenToggle(t *testing.T) {
	m := newModel()
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	press(m, "3") // ports tab
	m.Update(portsLoaded{list: []ports.Listener{
		{Port: 3000, PID: 10, Kind: ports.KindDev, Command: "node vite"},
		{Port: 7000, PID: 11, Kind: ports.KindApp, Command: "ControlCenter"},
	}})
	if len(m.portList.rows) != 1 || m.portHidden != 1 {
		t.Fatalf("rows=%d hidden=%d", len(m.portList.rows), m.portHidden)
	}
	press(m, "a")
	if len(m.portList.rows) != 2 {
		t.Errorf("a should show all: %d", len(m.portList.rows))
	}
	if out := m.render(); !strings.Contains(out, "ControlCenter") {
		t.Error("render should include the app row")
	}
}

func TestTabOrderAndProcsTab(t *testing.T) {
	m := newModel()
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 30})
	if m.tab != tabPkgs {
		t.Fatalf("default tab = %d, want packages", m.tab)
	}
	out := stripANSI(m.render())
	i1, i2, i3, i4 := strings.Index(out, "1 패키지"), strings.Index(out, "2 프로세스"), strings.Index(out, "3 포트"), strings.Index(out, "4 모델")
	if !(i1 >= 0 && i1 < i2 && i2 < i3 && i3 < i4) {
		t.Errorf("tab order wrong: %d %d %d %d", i1, i2, i3, i4)
	}

	press(m, "2")
	m.Update(procsLoaded{jobs: []procs.Job{{
		PID: 69060, State: procs.StateStopped, From: "VS Code", Project: "AI_Streamer", Command: "uv run hezzi-chat",
		Members: []procs.Member{{PID: 69060, Command: "uv run hezzi-chat", Args: "uv run hezzi-chat", Cwd: "/x"}, {PID: 69068, Depth: 1, Command: "python hezzi-chat"}},
	}}})
	out = stripANSI(m.render())
	for _, want := range []string{"정지됨", "VS Code", "AI_Streamer", "uv run hezzi-chat  (+1)", "하위: 69068 python hezzi-chat"} {
		if !strings.Contains(out, want) {
			t.Errorf("procs tab missing %q", want)
		}
	}
	press(m, "x")
	if m.confirm == nil || !strings.Contains(strings.Join(m.confirm.lines, "\n"), "프로세스 2개 종료") {
		t.Errorf("kill confirm should list the whole job: %+v", m.confirm)
	}
	if cmd := press(m, "n"); cmd != nil || m.confirm != nil {
		t.Error("n must cancel")
	}
	press(m, "tab")
	if m.tab != tabPorts {
		t.Errorf("tab after procs = %d, want ports", m.tab)
	}
}

// A mode not supported on this OS shows its reason in place of the empty list.
func TestUnsupportedModeShowsReason(t *testing.T) {
	m := newModel()
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 30})
	unsupported := errors.New("지원하지 않습니다")
	m.Update(pkgsLoaded{err: unsupported})
	m.Update(procsLoaded{err: unsupported})
	m.Update(portsLoaded{err: unsupported})
	m.Update(modelsLoaded{err: unsupported})
	for _, k := range []string{"1", "2", "3", "4"} {
		press(m, k)
		if out := stripANSI(m.render()); !strings.Contains(out, "오류: 지원하지 않습니다") {
			t.Errorf("tab %s should show the reason:\n%s", k, out)
		}
	}
}

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;:?]*[a-zA-Z]`)

func stripANSI(s string) string { return ansiRe.ReplaceAllString(s, "") }

// The selected row is reversed, but its size bar must not be: a reversed "█"
// turns into a hole of background color (seen on Windows, 2026-12-02).
func TestCursorLineKeepsBarSolid(t *testing.T) {
	bar := ui.Bar(5)
	cases := []struct{ in, pre, mid, post string }{
		{"project  deps  9  26.3GB  " + bar + "    ", "project  deps  9  26.3GB  ", bar, "    "},
		{"pip  package  5  45.9MB  " + ui.BarTick + "  ", "pip  package  5  45.9MB  ", ui.BarTick, "  "},
	}
	for _, c := range cases {
		want := stCursor.Render(c.pre) + c.mid + stCursor.Render(c.post)
		if got := cursorLine(c.in); got != want {
			t.Errorf("cursorLine(%q):\n got %q\nwant %q", c.in, got, want)
		}
	}
	if got := cursorLine("no bar here"); got != stCursor.Render("no bar here") {
		t.Errorf("row without bar: %q", got)
	}
}

// A refresh shows progress, then says it finished (it used to stay at "새로고침…").
func TestRefreshStatusFinishes(t *testing.T) {
	m := newModel()
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	m.Update(pkgsLoaded{items: sampleItems()})
	m.tab = tabPkgs

	press(m, "r")
	if m.loading == nil || !strings.Contains(m.render(), "새로고침 중") {
		t.Fatalf("while loading the status line should say so")
	}
	m.Update(pkgsLoaded{items: sampleItems()})
	if m.loading != nil || !strings.Contains(m.status, "새로고침 완료") {
		t.Errorf("after loading: loading=%v status=%q", m.loading, m.status)
	}

	press(m, "r")
	m.Update(pkgsLoaded{err: errors.New("boom\nline2")})
	if !m.statusErr || !strings.Contains(m.status, "실패: boom line2") {
		t.Errorf("failed refresh: %q", m.status)
	}
}

// The frame never exceeds the terminal, so the tabs line cannot scroll away
// when the context line (e.g. "⠋ 갱신 중" during a refresh) gets long.
func TestFrameFitsScreen(t *testing.T) {
	m := newModel()
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 15})
	m.Update(pkgsLoaded{items: sampleItems(), cacheHits: 12})
	m.tab = tabPkgs
	press(m, "r") // busy with rows → context grows

	lines := strings.Split(m.View().Content, "\n")
	if len(lines) > m.height-1 { // bottom row stays empty
		t.Errorf("frame is %d lines, screen is %d", len(lines), m.height)
	}
	for i, ln := range lines {
		if w := ui.Width(regexp.MustCompile(`\x1b\[[0-9;]*m`).ReplaceAllString(ln, "")); w > m.width {
			t.Errorf("line %d is %d wide (> %d): %q", i, w, m.width, ln)
		}
	}
	if !strings.Contains(lines[0], "shadow") {
		t.Errorf("first line should be the tabs line: %q", lines[0])
	}
}

// Keys typed in Korean input mode (r → ㄱ) are not run; a warning is shown and
// the screen is repainted. A confirm dialog never takes ㅛ as "y".
func TestHangulKeysWarn(t *testing.T) {
	m := newModel()
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	m.Update(pkgsLoaded{items: sampleItems()})
	m.tab = tabPkgs

	cmd := press(m, "ㄱ")
	if m.loading != nil {
		t.Errorf("ㄱ must not start a refresh")
	}
	if !strings.Contains(m.imeWarn, "한글 입력 상태") || !strings.Contains(m.imeWarn, "ㄱ → r") {
		t.Errorf("warning: %q", m.imeWarn)
	}
	if cmd != nil {
		t.Error("no command: clearing the screen during IME composition crashed Terminal.app")
	}
	if !strings.Contains(m.render(), "한글 입력 상태") {
		t.Errorf("warning not on screen")
	}
	if cmd := press(m, "ㅂ"); cmd != nil { // q: must not quit
		t.Error("ㅂ should only warn")
	}

	press(m, "r") // English again: warning goes away, key works
	if m.imeWarn != "" || m.loading == nil {
		t.Errorf("after r: warn=%q loading=%v", m.imeWarn, m.loading)
	}

	m.confirm = &pending{title: "t"}
	press(m, "ㅛ")
	if m.confirm == nil || m.running != nil {
		t.Error("ㅛ must not confirm")
	}
	m.confirm = nil

	press(m, "/", "가", "enter") // Hangul is fine as filter text
	if m.current().filter != "가" {
		t.Errorf("filter: %q", m.current().filter)
	}
}

// x on a disk model opens a permanent-delete confirmation; a loaded Ollama
// model is refused with the reason instead.
func TestDiskModelDelete(t *testing.T) {
	m := newModel()
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	home, _ := os.UserHomeDir()
	lc := models.DiskModel{ID: "abc123", Source: models.SrcLlamaCpp, Name: "lc", Size: 4096,
		Path: filepath.Join(models.DefaultStores().LlamaCpp, "lc.gguf")}
	ol := models.DiskModel{ID: "def456", Source: models.SrcOllama, Name: "qwen3:8b", Size: 8192,
		Path: filepath.Join(home, ".ollama", "models", "manifests", "registry.ollama.ai", "library", "qwen3", "8b")}
	t.Setenv("OLLAMA_MODELS", filepath.Join(home, ".ollama", "models"))
	m.Update(modelsLoaded{disk: models.DiskReport{Models: []models.DiskModel{lc, ol}},
		running: []models.Running{{Runtime: models.RtOllama, Model: "qwen3:8b"}}})
	m.tab = tabModels
	press(m, "v")

	press(m, "x") // largest first: the loaded Ollama model
	if m.confirm != nil || !m.statusErr || !strings.Contains(m.status, "언로드") {
		t.Errorf("loaded model: confirm=%v status=%q", m.confirm, m.status)
	}
	press(m, "down", "x")
	if m.confirm == nil || m.confirm.title != "모델 삭제" ||
		!strings.Contains(strings.Join(m.confirm.lines, "\n"), "되돌릴 수 없습니다") {
		t.Fatalf("confirm: %+v", m.confirm)
	}
	press(m, "n") // never actually delete here
	if m.confirm != nil {
		t.Error("n should cancel")
	}
}
