package tui

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/2shoneycom/myShadowAssassin/internal/models"
	"github.com/2shoneycom/myShadowAssassin/internal/pkgs"
	"github.com/2shoneycom/myShadowAssassin/internal/platform"
	"github.com/2shoneycom/myShadowAssassin/internal/ports"
	"github.com/2shoneycom/myShadowAssassin/internal/proc"
	"github.com/2shoneycom/myShadowAssassin/internal/procs"
	"github.com/2shoneycom/myShadowAssassin/internal/ui"
)

// ---- row payloads (keyed so the cursor survives refreshes) --------------------

type portRow struct{ l ports.Listener }

func (r portRow) key() string {
	if r.l.Container != nil {
		return "c:" + r.l.Container.Name + ":" + strconv.Itoa(r.l.Port)
	}
	return fmt.Sprintf("p:%d:%d", r.l.PID, r.l.Port)
}

type procRow struct{ j procs.Job }

func (r procRow) key() string { return fmt.Sprintf("j:%d", r.j.PID) }

type runRow struct{ r models.Running }

func (r runRow) key() string { return fmt.Sprintf("r:%s:%d:%s", r.r.Runtime, r.r.PID, r.r.Model) }

type diskRow struct{ m models.DiskModel }

func (r diskRow) key() string { return "d:" + r.m.Source + ":" + r.m.Name }

type groupRow struct{ g pkgs.Group }

func (r groupRow) key() string { return "g:" + r.g.Manager + ":" + r.g.Kind }

type itemRow struct{ it pkgs.Item }

func (r itemRow) key() string { return "i:" + r.it.ID }

// ---- loaders ----------------------------------------------------------------------

type portsLoaded struct {
	list []ports.Listener
	err  error
}

type procsLoaded struct {
	jobs []procs.Job
	err  error
}

func loadProcs(all bool) tea.Cmd {
	return func() tea.Msg {
		if err := platform.Check(platform.Procs); err != nil {
			return procsLoaded{err: err}
		}
		jobs, err := procs.Collect(procs.Options{All: all})
		return procsLoaded{jobs, err}
	}
}

type modelsLoaded struct {
	running []models.Running
	disk    models.DiskReport
	err     error
}

type pkgsLoaded struct {
	items     []pkgs.Item
	cacheHits int
	took      time.Duration
	err       error
}

func loadPorts() tea.Msg {
	if err := platform.Check(platform.Ports); err != nil {
		return portsLoaded{err: err}
	}
	l, err := ports.Collect()
	return portsLoaded{l, err}
}

func loadModels() tea.Msg {
	if err := platform.Check(platform.Models); err != nil {
		return modelsLoaded{err: err}
	}
	s := models.DefaultStores()
	return modelsLoaded{running: models.FindRunning(s), disk: models.ScanDisk(s)}
}

func loadPkgs(refresh bool) tea.Cmd {
	return func() tea.Msg {
		if err := platform.Check(platform.Pkg); err != nil {
			return pkgsLoaded{err: err}
		}
		env := pkgs.NewEnv()
		env.Refresh = refresh
		t := time.Now()
		items := pkgs.Collect(env, nil)
		return pkgsLoaded{items: items, cacheHits: env.CacheHits, took: time.Since(t)}
	}
}

// ---- rows ---------------------------------------------------------------------------

var portCols = []column{{title: "PORT"}, {title: "PID", right: true}, {title: "KIND"}, {title: "PROJECT", max: 34},
	{title: "UPTIME", right: true}, {title: "MEM", right: true}, {title: "BIND"}, {title: "COMMAND", flex: true}}

func portRows(list []ports.Listener, all bool) (rows []row, hidden int) {
	for _, l := range list {
		if !all && !l.Kind.Visible() {
			hidden++
			continue
		}
		pid, up, mem, project := "-", "-", "-", "-"
		if l.PID > 0 {
			pid = strconv.Itoa(l.PID)
		}
		if l.Uptime > 0 {
			up = ui.Duration(l.Uptime)
		} else if l.Container != nil {
			up = strings.TrimPrefix(l.Container.Status, "Up ")
		}
		if l.RSS > 0 {
			mem = ui.Bytes(l.RSS)
		}
		if l.Project != "" {
			project = l.Project
		}
		bind := "local"
		for _, a := range l.Addrs {
			if a == "*" || a == "0.0.0.0" || a == "[::]" {
				bind = "all"
			}
		}
		rows = append(rows, row{
			cells:  []string{":" + strconv.Itoa(l.Port), pid, string(l.Kind), project, up, mem, bind, l.Command},
			styles: []lipgloss.Style{stAccent.Bold(true), stDim, kindStyle(string(l.Kind)), stPlain, stDim, stDim, bindStyle(bind), stPlain},
			data:   portRow{l},
		})
	}
	return rows, hidden
}

var procCols = []column{{title: "PID", right: true}, {title: "STATE"}, {title: "FROM", max: 12}, {title: "PROJECT", max: 28},
	{title: "CPU", right: true}, {title: "MEM", right: true}, {title: "UPTIME", right: true}, {title: "PORTS", max: 16}, {title: "COMMAND", flex: true}}

func procRows(jobs []procs.Job) []row {
	var rows []row
	for _, j := range jobs {
		project := j.Project
		if project == "" {
			project = "-"
		}
		cmd := j.Command
		if n := len(j.Members) - 1; n > 0 {
			cmd += fmt.Sprintf("  (+%d)", n)
		}
		var ps []string
		for _, p := range j.Ports {
			ps = append(ps, ":"+strconv.Itoa(p))
		}
		st := stGreen
		switch j.State {
		case procs.StateStopped, procs.StateOrphan:
			st = stRed
		case procs.StateNoTTY, procs.StateBG:
			st = stYellow
		}
		rows = append(rows, row{
			cells: []string{strconv.Itoa(j.PID), procs.StateLabel(j.State), j.From, project,
				fmt.Sprintf("%.1f%%", j.CPU), ui.Bytes(j.RSS), ui.Duration(j.Uptime), strings.Join(ps, " "), cmd},
			styles: []lipgloss.Style{stAccent.Bold(true), st, stDim, stPlain, stDim, stDim, stDim, stAccent, stPlain},
			data:   procRow{j},
		})
	}
	return rows
}

var runCols = []column{{title: "RUNTIME"}, {title: "MODEL", max: 48}, {title: "PID", right: true}, {title: "MEM", right: true},
	{title: "PORT"}, {title: "CTX", right: true}, {title: "UPTIME", right: true}, {title: "PROJECT", flex: true}}

func runRows(list []models.Running) []row {
	var rows []row
	for _, r := range list {
		pid, port, ctx, up, project := "-", "-", "-", "-", "-"
		if r.PID > 0 {
			pid = strconv.Itoa(r.PID)
		}
		if r.Port > 0 {
			port = ":" + strconv.Itoa(r.Port)
		}
		if r.Context > 0 {
			ctx = strconv.Itoa(r.Context)
		}
		if r.Uptime > 0 {
			up = ui.Duration(r.Uptime)
		}
		if r.Project != "" {
			project = r.Project
		}
		mem := r.RSS
		if r.VRAM > mem {
			mem = r.VRAM
		}
		rows = append(rows, row{
			cells:  []string{r.Runtime, r.Model, pid, ui.Bytes(mem), port, ctx, up, project},
			styles: []lipgloss.Style{stGreen, stPlain.Bold(true), stDim, stYellow, stAccent, stDim, stDim, stPlain},
			data:   runRow{r},
		})
	}
	return rows
}

var diskCols = []column{{title: "SOURCE"}, {title: "MODEL", max: 48}, {title: "FORMAT"}, {title: "DETAIL", max: 22},
	{title: "SIZE", right: true}, {title: "DUPLICATE", flex: true}}

func diskRows(rep models.DiskReport) []row {
	var rows []row
	for _, m := range rep.Models {
		dup := ""
		if len(m.DupOf) > 0 {
			dup = "= " + strings.Join(m.DupOf, ", ")
			if m.Likely {
				dup = "≈ " + strings.Join(m.DupOf, ", ")
			}
		}
		rows = append(rows, row{
			cells:  []string{m.Source, m.Name, m.Format, m.Detail, ui.Bytes(m.Size), dup},
			styles: []lipgloss.Style{stDim, stPlain, stGreen, stDim, stYellow, stRed},
			data:   diskRow{m},
		})
	}
	return rows
}

var groupCols = []column{{title: "MANAGER"}, {title: "KIND"}, {title: "ITEMS", right: true}, {title: "SIZE", right: true}, {title: "", flex: true}}

func groupRows(items []pkgs.Item) []row {
	groups := pkgs.Summarize(items)
	var max int64
	for _, g := range groups {
		if g.Size > max {
			max = g.Size
		}
	}
	var rows []row
	for _, g := range groups {
		bar := ""
		if max > 0 && g.Size > 0 {
			bar = ui.Bar(int(float64(g.Size) / float64(max) * 30))
		}
		rows = append(rows, row{
			cells:  []string{g.Manager, g.Kind, strconv.Itoa(g.Items), ui.Bytes(g.Size), bar},
			styles: []lipgloss.Style{stPlain.Bold(true), kindStyle(g.Kind), stDim, stYellow, stDim},
			data:   groupRow{g},
		})
	}
	return rows
}

var itemCols = []column{{title: "ID"}, {title: "KIND"}, {title: "NAME", max: 44}, {title: "VERSION", max: 22},
	{title: "SIZE", right: true}, {title: "NOTE", flex: true}}

func itemRows(items []pkgs.Item, manager, kind string) []row {
	var rows []row
	for _, it := range items {
		if manager != "" && (it.Manager != manager || it.Kind != kind) {
			continue
		}
		note := it.Note
		if !it.Modified.IsZero() {
			note = strings.TrimPrefix(note+" · "+ui.Age(time.Since(it.Modified))+" 수정", " · ")
		}
		name := it.Name
		if manager == "" {
			name = it.Manager + " · " + it.Name
		}
		rows = append(rows, row{
			cells:  []string{it.ID, it.Kind, name, it.Version, ui.Bytes(it.Size), note},
			styles: []lipgloss.Style{stDim, kindStyle(it.Kind), stPlain, stDim, stYellow, stDim},
			data:   itemRow{it},
		})
	}
	return rows
}

// ---- sort options -------------------------------------------------------------------

func sizeOf(r row) int64 {
	switch d := r.data.(type) {
	case groupRow:
		return d.g.Size
	case itemRow:
		return d.it.Size
	case diskRow:
		return d.m.Size
	case runRow:
		return max(d.r.RSS, d.r.VRAM)
	case portRow:
		return d.l.RSS
	case procRow:
		return d.j.RSS
	}
	return 0
}

func byUptime() sortOpt {
	return sortOpt{"오래된 순", func(a, b row) bool { return a.data.(procRow).j.Uptime > b.data.(procRow).j.Uptime }}
}

func byCPU() sortOpt {
	return sortOpt{"CPU", func(a, b row) bool { return a.data.(procRow).j.CPU > b.data.(procRow).j.CPU }}
}

func bySize() sortOpt {
	return sortOpt{"크기", func(a, b row) bool { return sizeOf(a) > sizeOf(b) }}
}

func byCell(name string, i int) sortOpt {
	return sortOpt{name, func(a, b row) bool { return strings.ToLower(a.cells[i]) < strings.ToLower(b.cells[i]) }}
}

func byPort() sortOpt {
	return sortOpt{"포트", func(a, b row) bool { return a.data.(portRow).l.Port < b.data.(portRow).l.Port }}
}

func byAge() sortOpt {
	return sortOpt{"오래된 순", func(a, b row) bool {
		x, y := a.data.(itemRow).it.Modified, b.data.(itemRow).it.Modified
		if x.IsZero() != y.IsZero() {
			return !x.IsZero()
		}
		return x.Before(y)
	}}
}

// ---- actions ------------------------------------------------------------------------

// pending is an action waiting for confirmation.
type pending struct {
	title string
	lines []string
	run   func() (string, error)
	after tab // tab to reload when done
}

type actionDone struct {
	msg   string
	err   error
	after tab
}

func runAction(p *pending) tea.Cmd {
	return func() tea.Msg {
		msg, err := p.run()
		return actionDone{msg, err, p.after}
	}
}

func killAction(l ports.Listener, force bool) *pending {
	target := fmt.Sprintf("pid %d", l.PID)
	if l.Container != nil {
		target = "컨테이너 " + l.Container.Name + " (docker stop)"
	} else {
		target += " (" + proc.StopDesc(force) + ")"
	}
	lines := []string{fmt.Sprintf(":%d  %s", l.Port, l.Command), "→ " + target}
	if l.Project != "" {
		lines = append(lines, "프로젝트: "+l.Project)
	}
	if !l.Kind.Visible() {
		lines = append(lines, fmt.Sprintf("⚠ %s 프로세스입니다 — 내가 띄운 서버가 아닐 수 있음", l.Kind))
	}
	return &pending{title: "포트 종료", lines: lines, after: tabPorts, run: func() (string, error) {
		if err := ports.Stop(l, force, 3*time.Second); err != nil {
			return "", err
		}
		return fmt.Sprintf(":%d 종료됨", l.Port), nil
	}}
}

func killJobAction(j procs.Job, force bool) *pending {
	how := proc.StopDesc(force)
	lines := []string{fmt.Sprintf("pid %d  %s", j.PID, j.Command),
		fmt.Sprintf("상태: %s · 시작: %s", procs.StateLabel(j.State), j.From)}
	if j.Project != "" {
		lines = append(lines, "프로젝트: "+j.Project)
	}
	for _, m := range j.Members[1:] {
		lines = append(lines, fmt.Sprintf("  └ pid %d  %s", m.PID, m.Command))
	}
	lines = append(lines, fmt.Sprintf("→ 프로세스 %d개 종료 (%s)", len(j.Members), how))
	return &pending{title: "프로세스 종료", lines: lines, after: tabProcs, run: func() (string, error) {
		if err := procs.Stop(j, force, 3*time.Second); err != nil {
			return "", err
		}
		return fmt.Sprintf("pid %d 종료 (프로세스 %d개)", j.PID, len(j.Members)), nil
	}}
}

func stopModelAction(r models.Running) *pending {
	lines := []string{fmt.Sprintf("[%s] %s", r.Runtime, r.Model), "→ " + models.Describe(r)}
	if r.Project != "" {
		lines = append(lines, "프로젝트: "+r.Project)
	}
	return &pending{title: "모델 언로드", lines: lines, after: tabModels, run: func() (string, error) {
		if err := models.Stop(r, false); err != nil {
			return "", err
		}
		return r.Model + " 언로드됨", nil
	}}
}

// removeDiskAction deletes a model file/folder from disk (permanently, except
// Ollama which removes through its API). nil plus a reason when not allowed.
func removeDiskAction(d models.DiskModel, all []models.DiskModel, running []models.Running) (*pending, string) {
	stores := models.DefaultStores()
	if why := models.CheckRemovable(d, stores, running); why != "" {
		return nil, d.Name + ": " + why
	}
	lines := []string{fmt.Sprintf("[%s] %s  %s", d.Source, d.Name, ui.Bytes(d.Size)), "→ " + models.RemoveDesc(d)}
	if f := models.Freed(d, all); f != d.Size {
		lines = append(lines, "확보되는 공간 약 "+ui.Bytes(f)+" (나머지는 다른 모델과 공유)")
	}
	if len(d.DupOf) > 0 {
		lines = append(lines, "다른 사본은 남습니다: "+strings.Join(d.DupOf, ", "))
	}
	if b := models.Breaks(d, all); len(b) > 0 {
		lines = append(lines, "⚠ 이 파일을 링크로 쓰는 모델도 사용할 수 없게 됩니다: "+strings.Join(b, ", "))
	}
	if d.Source != models.SrcOllama {
		lines = append(lines, "⚠ 되돌릴 수 없습니다 (다시 받아야 함)")
	}
	freed := models.Freed(d, all)
	return &pending{title: "모델 삭제", lines: lines, after: tabModels, run: func() (string, error) {
		if err := models.RemoveDisk(d, stores); err != nil {
			return "", err
		}
		return fmt.Sprintf("%s 삭제됨 (약 %s 확보)", d.Name, ui.Bytes(freed)), nil
	}}, ""
}

// removeAction returns nil plus a reason when the item can't be removed.
func removeAction(items ...pkgs.Item) (*pending, string) {
	var runnable []pkgs.Item
	var skipped []string
	var total int64
	for _, it := range items {
		if it.Remove == nil || it.Remove.Manual {
			why := "기본 포함 패키지"
			if it.Remove != nil {
				why = it.Remove.Desc
			}
			skipped = append(skipped, it.Name+" — "+why)
			continue
		}
		runnable = append(runnable, it)
		total += it.Size
	}
	if len(runnable) == 0 {
		return nil, "자동 삭제 불가: " + strings.Join(skipped, "; ")
	}
	var lines []string
	for _, it := range runnable {
		label := it.Name
		if it.Version != "" {
			label += "@" + it.Version
		}
		lines = append(lines, fmt.Sprintf("[%s] %s  %s", it.Manager, label, ui.Bytes(it.Size)))
		lines = append(lines, "   → "+it.Remove.Desc)
		if it.Remove.PreReason != "" {
			lines = append(lines, "   ⚠ "+it.Remove.PreReason+" — 컨테이너도 함께 삭제됩니다")
		}
	}
	for _, s := range skipped {
		lines = append(lines, "건너뜀: "+s)
	}
	if len(runnable) > 1 {
		lines = append(lines, "합계 약 "+ui.Bytes(total))
	}
	return &pending{title: "삭제", lines: lines, after: tabPkgs, run: func() (string, error) {
		var out bytes.Buffer
		failed := 0
		var lastErr error
		for _, it := range runnable {
			if err := pkgs.Remove(it, &out); err != nil {
				failed++
				lastErr = fmt.Errorf("%s: %v %s", it.Name, err, lastLine(out.String()))
			}
		}
		if failed > 0 {
			return "", lastErr
		}
		return fmt.Sprintf("%d개 삭제됨 (약 %s)", len(runnable), ui.Bytes(total)), nil
	}}, ""
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
