package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/2shoneycom/myShadowAssassin/internal/pkgs"
	"github.com/2shoneycom/myShadowAssassin/internal/ports"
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
