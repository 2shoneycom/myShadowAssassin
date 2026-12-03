// Package tui is the interactive view (`shadow` with no arguments): the three
// modes as tabs, with filtering, sorting and confirmed actions on the selected row.
package tui

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/2shoneycom/myShadowAssassin/internal/models"
	"github.com/2shoneycom/myShadowAssassin/internal/pkgs"
	"github.com/2shoneycom/myShadowAssassin/internal/ports"
	"github.com/2shoneycom/myShadowAssassin/internal/procs"
	"github.com/2shoneycom/myShadowAssassin/internal/ui"
)

type tab int

// Tab order is fixed: 1 packages · 2 processes · 3 ports · 4 models.
const (
	tabPkgs tab = iota
	tabProcs
	tabPorts
	tabModels
	numTabs
)

var tabNames = []string{"1 패키지", "2 프로세스", "3 포트", "4 모델"}

// Run starts the TUI on the given tab ("pkg", "procs", "ports", "models").
func Run(start string) error {
	m := newModel()
	switch start {
	case "procs", "proc", "process", "ps":
		m.tab = tabProcs
	case "ports", "port", "p":
		m.tab = tabPorts
	case "models", "model", "m":
		m.tab = tabModels
	}
	_, err := tea.NewProgram(m).Run()
	return err
}

type model struct {
	tab           tab
	width, height int
	spin          int

	// processes
	procData  []procs.Job
	procAll   bool
	procList  list
	procsBusy bool
	procErr   error

	// ports
	portData   []ports.Listener
	portAll    bool
	portHidden int
	portList   list
	portsBusy  bool
	portErr    error

	// models
	runData    []models.Running
	diskData   models.DiskReport
	modelsDisk bool // false: running view, true: disk view
	runList    list
	diskList   list
	modelsBusy bool
	modelsErr  error

	// packages
	pkgItems  []pkgs.Item
	pkgFlat   bool        // false: summary → detail drill-down; true: every item
	pkgGroup  *pkgs.Group // drilled-in group (nil = summary)
	groupList list
	itemList  list
	pkgsBusy  bool
	pkgErr    error
	pkgInfo   string

	// interaction
	filtering bool
	confirm   *pending
	running   *pending
	status    string
	statusErr bool
	showHelp  bool
	loading   *loadJob // a reload the user asked for (r, R, a), shown until it finishes
	imeWarn   string   // set while keys arrive as Hangul (Korean input mode)
}

// loadJob tracks a user-requested reload so the status line can show progress
// and then say it finished.
type loadJob struct {
	tab   tab
	label string
	start time.Time
}

func newModel() *model {
	m := &model{portsBusy: true, modelsBusy: true, pkgsBusy: true, procsBusy: true}
	m.procList = list{cols: procCols, sorts: []sortOpt{byUptime(), byCPU(), bySize(), byCell("프로젝트", 3)}}
	m.portList = list{cols: portCols, sorts: []sortOpt{byPort(), bySize(), byCell("프로젝트", 3)}}
	m.runList = list{cols: runCols, sorts: []sortOpt{bySize(), byCell("런타임", 0)}}
	m.diskList = list{cols: diskCols, sorts: []sortOpt{bySize(), byCell("소스", 0), byCell("이름", 1)}}
	m.groupList = list{cols: groupCols, sorts: []sortOpt{bySize(), byCell("매니저", 0)}}
	m.itemList = list{cols: itemCols, sorts: []sortOpt{bySize(), byCell("이름", 2), byAge()}}
	return m
}

type tickMsg struct{}

func tick() tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m *model) Init() tea.Cmd {
	return tea.Batch(loadPkgs(false), loadProcs(false), loadPorts, loadModels, tick())
}

// current returns the list shown on the active tab.
func (m *model) current() *list {
	switch m.tab {
	case tabProcs:
		return &m.procList
	case tabPorts:
		return &m.portList
	case tabModels:
		if m.modelsDisk {
			return &m.diskList
		}
		return &m.runList
	default:
		if m.pkgFlat || m.pkgGroup != nil {
			return &m.itemList
		}
		return &m.groupList
	}
}

func (m *model) busy() bool {
	switch m.tab {
	case tabProcs:
		return m.procsBusy
	case tabPorts:
		return m.portsBusy
	case tabModels:
		return m.modelsBusy
	}
	return m.pkgsBusy
}

// listHeight: rows available for the table body.
func (m *model) listHeight() int {
	// tabs(1) + blank(1) + table header(1) + rule(1) + detail(3) + status(1) + help(1)
	// + the reserved empty bottom row (see fitScreen)
	h := m.height - 10
	if h < 3 {
		h = 3
	}
	return h
}

func (m *model) reload(t tab, hard bool) tea.Cmd {
	switch t {
	case tabProcs:
		m.procsBusy = true
		return loadProcs(m.procAll)
	case tabPorts:
		m.portsBusy = true
		return loadPorts
	case tabModels:
		m.modelsBusy = true
		return loadModels
	default:
		m.pkgsBusy = true
		return loadPkgs(hard)
	}
}

func (m *model) setStatus(msg string, isErr bool) {
	// Command errors can span lines; the status bar is one line.
	m.status, m.statusErr = strings.Join(strings.Fields(msg), " "), isErr
}

// startLoad reloads a tab and shows "label… (n초)" until it is done.
func (m *model) startLoad(t tab, hard bool, label string) tea.Cmd {
	m.loading = &loadJob{tab: t, label: label, start: time.Now()}
	m.status = ""
	return tea.Batch(m.reload(t, hard), tick())
}

// loaded finishes a user-requested reload of tab t, if one is pending.
func (m *model) loaded(t tab, err error) {
	j := m.loading
	if j == nil || j.tab != t {
		return
	}
	m.loading = nil
	name := tabNames[t][2:] // drop the "1 " prefix
	if err != nil {
		m.setStatus(fmt.Sprintf("✗ %s %s 실패: %v", name, j.label, err), true)
		return
	}
	m.setStatus(fmt.Sprintf("✓ %s %s 완료 · %.1f초 · %s", name, j.label,
		time.Since(j.start).Seconds(), time.Now().Format("15:04:05")), false)
}

// ---- update -------------------------------------------------------------------------

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case tickMsg:
		m.spin++
		if m.portsBusy || m.modelsBusy || m.pkgsBusy || m.procsBusy || m.running != nil {
			return m, tick()
		}
		return m, nil

	case procsLoaded:
		m.procsBusy = false
		m.procData, m.procErr = msg.jobs, msg.err
		m.procList.setRows(procRows(m.procData))
		m.loaded(tabProcs, msg.err)
		return m, nil

	case portsLoaded:
		m.portsBusy = false
		m.portData, m.portErr = msg.list, msg.err
		m.refreshPortRows()
		m.loaded(tabPorts, msg.err)
		return m, nil

	case modelsLoaded:
		m.modelsBusy = false
		m.runData, m.diskData, m.modelsErr = msg.running, msg.disk, msg.err
		m.runList.setRows(runRows(m.runData))
		m.diskList.setRows(diskRows(m.diskData))
		m.loaded(tabModels, msg.err)
		return m, nil

	case pkgsLoaded:
		m.pkgsBusy = false
		m.pkgItems, m.pkgErr = msg.items, msg.err
		m.loaded(tabPkgs, msg.err)
		if msg.err != nil {
			m.pkgInfo = ""
			m.refreshPkgRows()
			return m, nil
		}
		var total int64
		for _, it := range msg.items {
			total += it.Size
		}
		m.pkgInfo = fmt.Sprintf("합계 %s · 항목 %d개 · 스캔 %.1f초", ui.Bytes(total), len(msg.items), msg.took.Seconds())
		if msg.cacheHits > 0 {
			m.pkgInfo += fmt.Sprintf(" (프로젝트 %d개 캐시 — R로 재측정)", msg.cacheHits)
		}
		m.refreshPkgRows()
		return m, nil

	case actionDone:
		m.running, m.loading = nil, nil // the action's result is the status to show
		if msg.err != nil {
			m.setStatus("✗ "+msg.err.Error(), true)
		} else {
			m.setStatus("✓ "+msg.msg, false)
		}
		return m, tea.Batch(m.reload(msg.after, false), tick())

	case tea.KeyPressMsg:
		return m.onKey(msg)
	}
	return m, nil
}

func (m *model) refreshPortRows() {
	rows, hidden := portRows(m.portData, m.portAll)
	m.portHidden = hidden
	m.portList.setRows(rows)
}

func (m *model) refreshPkgRows() {
	m.groupList.setRows(groupRows(m.pkgItems))
	switch {
	case m.pkgFlat:
		m.itemList.setRows(itemRows(m.pkgItems, "", ""))
	case m.pkgGroup != nil:
		m.itemList.setRows(itemRows(m.pkgItems, m.pkgGroup.Manager, m.pkgGroup.Kind))
	}
}

func (m *model) onKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := k.String()
	l := m.current()
	h := m.listHeight()

	// Korean input mode: shortcut keys arrive as Hangul (r → ㄱ, q → ㅂ).
	// Ignore the key and say why; Hangul is still fine as filter text.
	// No tea.ClearScreen here: erasing the screen while the IME holds composing
	// text crashed Terminal.app (SIGBUS, 2026-12-02). The scroll that broke the
	// frame is prevented by the empty bottom row instead (fitScreen).
	if hasHangul(k.Text) {
		if m.filtering {
			l.filter += k.Text
			l.cursor = 0
			l.apply()
			return m, nil
		}
		m.imeWarn = imeHint(k.Text)
		return m, nil
	}
	m.imeWarn = ""

	// Confirmation dialog takes all keys.
	if m.confirm != nil {
		switch key {
		case "y", "Y":
			p := m.confirm
			m.confirm, m.running = nil, p
			m.setStatus("실행 중… "+p.title, false)
			return m, tea.Batch(runAction(p), tick())
		case "n", "N", "esc", "q":
			m.confirm = nil
			m.setStatus("취소했습니다", false)
		}
		return m, nil
	}

	// Filter input.
	if m.filtering {
		switch key {
		case "enter":
			m.filtering = false
		case "esc":
			m.filtering = false
			l.filter = ""
			l.apply()
		case "backspace":
			if r := []rune(l.filter); len(r) > 0 {
				l.filter = string(r[:len(r)-1])
				l.apply()
			}
		default:
			if k.Text != "" {
				l.filter += k.Text
				l.cursor = 0
				l.apply()
			}
		}
		return m, nil
	}

	switch key {
	case "ctrl+c", "q":
		return m, tea.Quit
	case "?":
		m.showHelp = !m.showHelp
	case "1":
		m.tab = tabPkgs
	case "2":
		m.tab = tabProcs
	case "3":
		m.tab = tabPorts
	case "4":
		m.tab = tabModels
	case "tab", "right", "l":
		m.tab = (m.tab + 1) % numTabs
	case "shift+tab", "left", "h":
		m.tab = (m.tab + numTabs - 1) % numTabs
	case "up", "k":
		l.move(-1, h)
	case "down", "j":
		l.move(1, h)
	case "pgup", "ctrl+u":
		l.move(-h, h)
	case "pgdown", "ctrl+d", "space":
		l.move(h, h)
	case "home", "g":
		l.move(-len(l.rows), h)
	case "end", "G":
		l.move(len(l.rows), h)
	case "/":
		m.filtering = true
	case "s":
		if len(l.sorts) > 0 {
			l.sortIdx = (l.sortIdx + 1) % len(l.sorts)
			l.apply()
			m.setStatus("정렬: "+l.sortName(), false)
		}
	case "r":
		return m, m.startLoad(m.tab, false, "새로고침")
	case "R":
		if m.tab == tabPkgs {
			return m, m.startLoad(tabPkgs, true, "전체 재측정(캐시 무시)")
		}
	case "esc", "backspace":
		if m.tab == tabPkgs && (m.pkgGroup != nil || m.pkgFlat) {
			m.pkgGroup, m.pkgFlat = nil, false
			m.itemList.filter = ""
		} else if l.filter != "" {
			l.filter = ""
			l.apply()
		}
	default:
		return m.onTabKey(key)
	}
	return m, nil
}

// onTabKey handles keys specific to the active tab.
func (m *model) onTabKey(key string) (tea.Model, tea.Cmd) {
	sel := m.current().selected()
	switch m.tab {
	case tabProcs:
		switch key {
		case "a":
			m.procAll = !m.procAll
			return m, m.startLoad(tabProcs, false, "다시 불러오기")
		case "x", "X":
			if j, ok := selData[procRow](sel); ok {
				m.confirm = killJobAction(j.j, key == "X")
			}
		}
	case tabPorts:
		switch key {
		case "a":
			m.portAll = !m.portAll
			m.refreshPortRows()
		case "x", "X":
			if sel != nil {
				m.confirm = killAction(sel.data.(portRow).l, key == "X")
			}
		}
	case tabModels:
		switch key {
		case "v", "d":
			m.modelsDisk = !m.modelsDisk
		case "x":
			if sel == nil {
				break
			}
			if r, ok := sel.data.(runRow); ok {
				m.confirm = stopModelAction(r.r)
			} else if p, why := removeDiskAction(sel.data.(diskRow).m, m.diskData.Models, m.runData); p != nil {
				m.confirm = p
			} else {
				m.setStatus("✗ "+why, true)
			}
		}
	case tabPkgs:
		switch key {
		case "enter":
			if g, ok := selData[groupRow](sel); ok {
				m.pkgGroup = &g.g
				m.itemList.cursor, m.itemList.offset, m.itemList.filter = 0, 0, ""
				m.refreshPkgRows()
			}
		case "f":
			m.pkgFlat, m.pkgGroup = !m.pkgFlat, nil
			m.itemList.cursor, m.itemList.offset, m.itemList.filter = 0, 0, ""
			m.refreshPkgRows()
		case "x":
			if it, ok := selData[itemRow](sel); ok {
				p, why := removeAction(it.it)
				if p == nil {
					m.setStatus(why, true)
				} else {
					m.confirm = p
				}
			}
		case "c":
			// Clear every cache in the selected group (summary) or the current list.
			var caches []pkgs.Item
			for _, it := range m.pkgItems {
				if it.Kind != pkgs.KindCache || it.Remove == nil || it.Remove.Manual {
					continue
				}
				if g, ok := selData[groupRow](sel); ok && m.pkgGroup == nil && !m.pkgFlat && it.Manager != g.g.Manager {
					continue
				}
				if m.pkgGroup != nil && it.Manager != m.pkgGroup.Manager {
					continue
				}
				caches = append(caches, it)
			}
			if len(caches) == 0 {
				m.setStatus("정리할 캐시가 없습니다", false)
			} else if p, why := removeAction(caches...); p != nil {
				p.title = "캐시 정리"
				m.confirm = p
			} else {
				m.setStatus(why, true)
			}
		}
	}
	return m, nil
}

func selData[T any](r *row) (T, bool) {
	var zero T
	if r == nil {
		return zero, false
	}
	v, ok := r.data.(T)
	return v, ok
}

// ---- view ---------------------------------------------------------------------------

var spinFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func (m *model) View() tea.View {
	v := tea.NewView(fitScreen(m.render(), m.width, m.height-1))
	v.AltScreen = true
	return v
}

func (m *model) render() string {
	if m.width == 0 {
		return "로딩 중…"
	}
	var b strings.Builder

	// Tabs + context.
	var tabs []string
	for i, n := range tabNames {
		if tab(i) == m.tab {
			tabs = append(tabs, stTabOn.Render(" "+n+" "))
		} else {
			tabs = append(tabs, stTabOff.Render(" "+n+" "))
		}
	}
	title := stTitle.Render(" shadow ")
	b.WriteString(title + " " + strings.Join(tabs, " ") + "  " + stDim.Render(m.context()))
	b.WriteString("\n\n")

	l := m.current()
	h := m.listHeight()
	if m.busy() && len(l.all) == 0 {
		b.WriteString(stDim.Render("  " + spinFrames[m.spin%len(spinFrames)] + " " + m.loadingText()))
		b.WriteString(strings.Repeat("\n", h+1))
	} else if len(l.rows) == 0 {
		empty := m.emptyText()
		if l.filter != "" {
			empty = "필터와 일치하는 항목이 없습니다"
		}
		b.WriteString(stDim.Render("  " + empty))
		b.WriteString(strings.Repeat("\n", h+1))
	} else {
		b.WriteString(l.render(m.width, h))
	}

	// Detail of the selected row (3 lines).
	b.WriteString(m.detail(l.selected()))

	// Status / filter line.
	switch {
	case m.filtering:
		b.WriteString(stAccent.Render("/") + l.filter + stDim.Render("▏  (Enter 확정 · Esc 취소)"))
	case m.imeWarn != "":
		b.WriteString(stRed.Render(clip(m.imeWarn, m.width)))
	case m.running != nil:
		b.WriteString(stYellow.Render(clip(spinFrames[m.spin%len(spinFrames)]+" "+m.status, m.width)))
	case m.loading != nil:
		j := m.loading
		b.WriteString(stYellow.Render(clip(fmt.Sprintf("%s %s %s 중… %.1f초", spinFrames[m.spin%len(spinFrames)],
			tabNames[j.tab][2:], j.label, time.Since(j.start).Seconds()), m.width)))
	case m.status != "":
		if m.statusErr {
			b.WriteString(stRed.Render(clip(m.status, m.width)))
		} else {
			b.WriteString(stGreen.Render(clip(m.status, m.width)))
		}
	case l.filter != "":
		b.WriteString(stDim.Render("필터: " + l.filter + "  (Esc 해제)"))
	}
	b.WriteString("\n")
	b.WriteString(stDim.Render(clip(m.keyHelp(), m.width)))

	out := b.String()
	if m.confirm != nil {
		out = overlay(out, m.confirmBox(), m.width, m.height)
	} else if m.showHelp {
		out = overlay(out, helpBox(), m.width, m.height)
	}
	return out
}

func (m *model) context() string {
	l := m.current()
	parts := []string{}
	switch m.tab {
	case tabProcs:
		if m.procAll {
			parts = append(parts, "에디터 도구 등 포함 (a)")
		} else {
			parts = append(parts, "개발 중에 실행한 프로세스 (a: 전체)")
		}
		stopped := 0
		for _, j := range m.procData {
			if j.State == procs.StateStopped || j.State == procs.StateOrphan {
				stopped++
			}
		}
		if stopped > 0 {
			parts = append(parts, fmt.Sprintf("정지됨/고아 %d개", stopped))
		}
	case tabPorts:
		if m.portAll {
			parts = append(parts, "전체 포트")
		} else if m.portHidden > 0 {
			parts = append(parts, fmt.Sprintf("시스템·앱 %d개 숨김 (a)", m.portHidden))
		}
	case tabModels:
		if m.modelsDisk {
			parts = append(parts, fmt.Sprintf("디스크 · 합계 %s", ui.Bytes(m.diskData.Total)))
			if m.diskData.Wasted > 0 {
				parts = append(parts, "중복 "+ui.Bytes(m.diskData.Wasted))
			}
		} else {
			parts = append(parts, "메모리에 올라간 모델 (v: 디스크 보기)")
		}
	case tabPkgs:
		switch {
		case m.pkgFlat:
			parts = append(parts, "전체 항목")
		case m.pkgGroup != nil:
			parts = append(parts, fmt.Sprintf("%s · %s  (Esc: 요약으로)", m.pkgGroup.Manager, m.pkgGroup.Kind))
		default:
			parts = append(parts, "매니저별 요약")
		}
		if m.pkgInfo != "" {
			parts = append(parts, m.pkgInfo)
		}
	}
	if s := l.sortName(); s != "" {
		parts = append(parts, "정렬: "+s)
	}
	if m.busy() && len(l.all) > 0 {
		parts = append(parts, spinFrames[m.spin%len(spinFrames)]+" 갱신 중")
	}
	return strings.Join(parts, " · ")
}

func (m *model) loadingText() string {
	switch m.tab {
	case tabPkgs:
		return "패키지·캐시 용량 측정 중… (첫 실행은 10초 정도 걸릴 수 있음)"
	case tabModels:
		return "모델 찾는 중…"
	case tabProcs:
		return "프로세스 확인 중…"
	}
	return "포트 확인 중…"
}

func (m *model) emptyText() string {
	switch m.tab {
	case tabProcs:
		if m.procErr != nil {
			return "오류: " + m.procErr.Error()
		}
		return "실행 중인 개발 프로세스가 없습니다 (a: 전체 보기)"
	case tabPorts:
		if m.portErr != nil {
			return "오류: " + m.portErr.Error()
		}
		return "내가 띄운 서버가 없습니다 (a: 전체 보기)"
	case tabModels:
		if m.modelsErr != nil {
			return "오류: " + m.modelsErr.Error()
		}
		if m.modelsDisk {
			return "디스크에 모델이 없습니다"
		}
		return "메모리에 올라간 모델이 없습니다 (v: 디스크 보기)"
	}
	if m.pkgErr != nil {
		return "오류: " + m.pkgErr.Error()
	}
	return "항목이 없습니다"
}

// detail renders 3 lines about the selected row.
func (m *model) detail(r *row) string {
	lines := make([]string, 3)
	if r != nil {
		switch d := r.data.(type) {
		case procRow:
			j := d.j
			root := j.Members[0]
			lines[0] = "명령: " + root.Args
			lines[1] = "경로: " + ui.TildePath(root.Cwd)
			if len(j.Members) > 1 {
				var kids []string
				for _, k := range j.Members[1:] {
					kids = append(kids, fmt.Sprintf("%d %s", k.PID, k.Command))
				}
				lines[2] = "하위: " + strings.Join(kids, " · ")
			} else if j.State == procs.StateStopped {
				lines[2] = "Ctrl+Z로 정지된 상태 — 터미널에서 fg 로 재개하거나 x 로 종료"
			}
		case portRow:
			l := d.l
			if l.Proc != nil {
				lines[0] = "명령: " + l.Proc.Args
				lines[1] = "경로: " + ui.TildePath(l.Proc.Cwd)
			}
			if l.Container != nil {
				lines[0] = fmt.Sprintf("컨테이너: %s  이미지: %s  (%s → %s)", l.Container.Name, l.Container.Image, ":"+fmt.Sprint(l.Port), l.Container.ContainerPort)
				lines[1] = "compose: " + ui.TildePath(l.Container.WorkingDir)
			}
			lines[2] = "주소: " + strings.Join(l.Addrs, ", ")
		case runRow:
			lines[0] = "파일: " + ui.TildePath(d.r.File)
			lines[1] = "명령: " + d.r.Command
			lines[2] = "언로드: " + models.Describe(d.r)
		case diskRow:
			lines[0] = "경로: " + ui.TildePath(d.m.Path)
			lines[1] = strings.TrimSuffix(fmt.Sprintf("ID %s · 파일 %d개 · %s", d.m.ID, d.m.Files, d.m.Detail), " · ")
			if len(d.m.DupOf) > 0 {
				lines[2] = "중복: " + strings.Join(d.m.DupOf, ", ")
			}
		case groupRow:
			lines[0] = fmt.Sprintf("%s · %s — Enter로 항목 보기", d.g.Manager, d.g.Kind)
			if d.g.Kind == pkgs.KindCache {
				lines[1] = "c: 이 매니저의 캐시 정리"
			}
		case itemRow:
			it := d.it
			lines[0] = "경로: " + ui.TildePath(it.Path)
			if it.Remove != nil {
				prefix := "삭제(x): "
				if it.Remove.Manual {
					prefix = "삭제 불가: "
				}
				lines[1] = prefix + it.Remove.Desc
				if it.Remove.PreReason != "" {
					lines[2] = "⚠ " + it.Remove.PreReason
				}
			} else {
				lines[1] = "삭제 불가: 기본 포함 패키지"
			}
			if lines[2] == "" && it.Files > 0 {
				lines[2] = fmt.Sprintf("파일 %d개", it.Files)
			}
		}
	}
	var b strings.Builder
	b.WriteString(stRule.Render(strings.Repeat("─", max(0, m.width))) + "\n")
	for _, ln := range lines[:2] {
		b.WriteString(stDim.Render(clip(" "+ln, m.width)) + "\n")
	}
	if lines[2] != "" {
		b.WriteString(stDim.Render(clip(" "+lines[2], m.width)))
	}
	b.WriteString("\n")
	return b.String()
}

func (m *model) keyHelp() string {
	common := "↑↓ 이동 · / 필터 · s 정렬 · r 새로고침 · 1-4 탭 · ? 도움말 · q 종료"
	switch m.tab {
	case tabProcs:
		return "x 종료 · X 강제 · a 전체 · " + common
	case tabPorts:
		return "x 종료 · X 강제 · a 전체 · " + common
	case tabModels:
		if m.modelsDisk {
			return "x 삭제 · v 실행중/디스크 · " + common
		}
		return "x 언로드 · v 실행중/디스크 · " + common
	default:
		if m.pkgGroup == nil && !m.pkgFlat {
			return "Enter 열기 · f 전체 목록 · c 캐시 정리 · R 재측정 · " + common
		}
		return "x 삭제 · c 캐시 정리 · Esc 뒤로 · f 전체/요약 · " + common
	}
}

func (m *model) confirmBox() string {
	p := m.confirm
	body := stTitle.Render(" "+p.title+" ") + "\n\n" + strings.Join(p.lines, "\n") +
		"\n\n" + stYellow.Render("진행할까요?  y 예 · n 아니오")
	return stBox.Width(min(m.width-4, max(50, longest(p.lines)+6))).Render(body)
}

func helpBox() string {
	text := `공통
  ↑↓ / j k     이동          PgUp PgDn   한 페이지
  1-4 / Tab    탭 전환       /           필터 (여러 단어 = 모두 포함)
  s            정렬 바꾸기   r           새로고침
  q            종료          ?           이 도움말

1 패키지        Enter 매니저 열기 · Esc 뒤로 · f 전체 목록
                x 선택 항목 삭제 · c 캐시 정리 · R 크기 재측정
2 프로세스      x 작업 종료(하위 포함) · X 강제 · a 에디터 도구 등 포함
3 포트          x 종료(SIGTERM) · X 강제(SIGKILL) · a 시스템/앱 포함
4 모델          x 언로드/종료(실행 중) · x 영구 삭제(디스크) · v 전환

삭제·종료는 항상 확인 창을 거치며, 선택한 행 하나에만 적용됩니다.`
	return stBox.Render(text)
}

func longest(lines []string) int {
	n := 0
	for _, l := range lines {
		if w := ui.Width(l); w > n {
			n = w
		}
	}
	return n
}

func hasHangul(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Hangul, r) {
			return true
		}
	}
	return false
}

// dubeolsik maps Korean 2-set keyboard jamo back to the key that was pressed.
var dubeolsik = map[rune]rune{
	'ㅂ': 'q', 'ㅈ': 'w', 'ㄷ': 'e', 'ㄱ': 'r', 'ㅅ': 't', 'ㅛ': 'y', 'ㅕ': 'u', 'ㅑ': 'i', 'ㅐ': 'o', 'ㅔ': 'p',
	'ㅁ': 'a', 'ㄴ': 's', 'ㅇ': 'd', 'ㄹ': 'f', 'ㅎ': 'g', 'ㅗ': 'h', 'ㅓ': 'j', 'ㅏ': 'k', 'ㅣ': 'l',
	'ㅋ': 'z', 'ㅌ': 'x', 'ㅊ': 'c', 'ㅍ': 'v', 'ㅠ': 'b', 'ㅜ': 'n', 'ㅡ': 'm',
	'ㅃ': 'Q', 'ㅉ': 'W', 'ㄸ': 'E', 'ㄲ': 'R', 'ㅆ': 'T', 'ㅒ': 'O', 'ㅖ': 'P',
}

// imeHint is the warning for a key typed in Korean input mode. The key is
// not run (even when the mapping is known): the IME may hold a key back or
// combine several, and a confirm dialog must never take ㅛ as "y".
func imeHint(text string) string {
	msg := "한글 입력 상태입니다 — 한/영 키로 영문으로 바꾼 뒤 다시 눌러 주세요"
	if r := []rune(text); len(r) == 1 {
		if en, ok := dubeolsik[r[0]]; ok {
			msg += fmt.Sprintf(" (%c → %c)", r[0], en)
		}
	}
	return msg
}

// fitScreen keeps the frame inside the terminal: every line is cut at the
// width and extra lines are dropped. A line that wraps makes the frame taller
// than the screen, and the terminal then scrolls the top lines (tabs) away.
//
// View passes height-1 so the bottom row stays empty. Lines are padded to the
// full width, so the hidden cursor can be left at the last cell of the last
// row; a Korean IME draws its composing text (ㅂ) there, the line wraps, and
// the whole screen scrolls up one row behind the renderer's back.
func fitScreen(s string, width, height int) string {
	if width <= 0 || height <= 0 {
		return s
	}
	return lipgloss.NewStyle().MaxWidth(width).MaxHeight(height).Render(s)
}

// overlay draws box centered over base.
func overlay(base, box string, width, height int) string {
	baseLines := strings.Split(base, "\n")
	boxLines := strings.Split(box, "\n")
	top := max(0, (height-len(boxLines))/2)
	bw := lipgloss.Width(box)
	left := max(0, (width-bw)/2)
	for i, bl := range boxLines {
		y := top + i
		if y >= len(baseLines) {
			baseLines = append(baseLines, "")
		}
		baseLines[y] = strings.Repeat(" ", left) + bl
	}
	return strings.Join(baseLines, "\n")
}
