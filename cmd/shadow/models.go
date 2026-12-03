package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/2shoneycom/myShadowAssassin/internal/models"
	"github.com/2shoneycom/myShadowAssassin/internal/ui"
)

func cmdModels(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("models", flag.ContinueOnError)
	onlyRunning := fs.Bool("running", false, "show only models loaded in memory")
	fs.BoolVar(onlyRunning, "r", false, "alias of --running")
	onlyDisk := fs.Bool("disk", false, "show only models on disk")
	fs.BoolVar(onlyDisk, "d", false, "alias of --disk")
	onlyDup := fs.Bool("dup", false, "show only duplicated models on disk")
	asJSON := fs.Bool("json", false, "JSON output")
	if _, err := parseFlags(fs, args); err != nil {
		return err
	}
	showRunning := !*onlyDisk && !*onlyDup
	showDisk := !*onlyRunning

	stores := models.DefaultStores()
	var running []models.Running
	var disk models.DiskReport
	if showRunning {
		running = models.FindRunning(stores)
	}
	if showDisk {
		disk = models.ScanDisk(stores)
		if *onlyDup {
			kept := disk.Models[:0]
			for _, m := range disk.Models {
				if len(m.DupOf) > 0 {
					kept = append(kept, m)
				}
			}
			disk.Models = kept
		}
	}

	if *asJSON {
		payload := map[string]any{}
		if showRunning {
			payload["running"] = running
		}
		if showDisk {
			payload["disk"] = disk
		}
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(payload)
	}

	color := ui.ColorEnabled()
	if showRunning {
		renderRunning(out, running, color)
	}
	if showRunning && showDisk {
		fmt.Fprintln(out)
	}
	if showDisk {
		renderDisk(out, disk, color)
	}
	return nil
}

func section(out io.Writer, title string, color bool) {
	if color {
		fmt.Fprintln(out, ui.Bold+title+ui.Reset)
	} else {
		fmt.Fprintln(out, title)
	}
}

func renderRunning(out io.Writer, list []models.Running, color bool) {
	section(out, "▶ 메모리에 올라간 모델", color)
	if len(list) == 0 {
		fmt.Fprintln(out, "  실행 중인 모델이 없습니다.")
		return
	}
	t := &ui.Table{
		Header:   []string{"RUNTIME", "MODEL", "PID", "MEM", "PORT", "CTX", "UPTIME", "UNLOAD", "PROJECT"},
		Color:    color,
		MaxWidth: []int{0, 50, 0, 0, 0, 0, 0, 0, 30},
	}
	var total int64
	for _, r := range list {
		pid, port, ctx, up, unload, project := "-", "-", "-", "-", "-", "-"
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
		if r.Expires != nil && !r.Expires.IsZero() {
			if d := time.Until(*r.Expires); d > 0 {
				unload = ui.Duration(d) + " 후"
			} else if r.Expires.Year() > 2200 {
				unload = "안 함"
			}
		}
		if r.Project != "" {
			project = r.Project
		}
		mem := r.RSS
		if r.VRAM > mem {
			mem = r.VRAM
		}
		total += mem
		memS := "-"
		if mem > 0 {
			memS = ui.Bytes(mem)
		}
		t.Add(
			ui.Cell{Text: r.Runtime, Style: runtimeStyle(r.Runtime)},
			ui.Cell{Text: r.Model, Style: ui.Bold},
			ui.Cell{Text: pid, Style: ui.Dim},
			ui.Cell{Text: memS, Style: ui.Yellow},
			ui.Cell{Text: port, Style: ui.Cyan},
			ui.Cell{Text: ctx, Style: ui.Dim},
			ui.Cell{Text: up, Style: ui.Dim},
			ui.Cell{Text: unload, Style: ui.Dim},
			ui.Cell{Text: project},
		)
	}
	t.Render(out)
	fmt.Fprintf(out, "\n  모델 %d개 · 메모리 약 %s\n", len(list), ui.Bytes(total))
}

func runtimeStyle(rt string) string {
	switch rt {
	case models.RtOllama:
		return ui.Green
	case models.RtLlamaCpp:
		return ui.Blue
	case models.RtLMStudio:
		return ui.Cyan
	default:
		return ui.Yellow
	}
}

func renderDisk(out io.Writer, rep models.DiskReport, color bool) {
	section(out, "▶ 디스크에 받아둔 모델", color)
	if len(rep.Models) == 0 {
		fmt.Fprintln(out, "  모델이 없습니다.")
		return
	}
	t := &ui.Table{
		Header:   []string{"ID", "SOURCE", "MODEL", "FORMAT", "DETAIL", "SIZE", "DUPLICATE"},
		Color:    color,
		MaxWidth: []int{0, 0, 50, 0, 24, 0, 60},
	}
	for _, m := range rep.Models {
		dup := ""
		if len(m.DupOf) > 0 {
			dup = "= " + strings.Join(m.DupOf, ", ")
			if m.Likely {
				dup = "≈ " + strings.Join(m.DupOf, ", ") + " (크기 일치)"
			}
		}
		t.Add(
			ui.Cell{Text: m.ID, Style: ui.Dim},
			ui.Cell{Text: m.Source, Style: ui.Dim},
			ui.Cell{Text: m.Name},
			ui.Cell{Text: m.Format, Style: formatStyle(m.Format)},
			ui.Cell{Text: m.Detail, Style: ui.Dim},
			ui.Cell{Text: ui.Bytes(m.Size), Style: ui.Yellow},
			ui.Cell{Text: dup, Style: ui.Red},
		)
	}
	t.Render(out)

	srcs := make([]string, 0, len(rep.Totals))
	for s := range rep.Totals {
		srcs = append(srcs, s)
	}
	sort.Slice(srcs, func(i, j int) bool { return rep.Totals[srcs[i]] > rep.Totals[srcs[j]] })
	var parts []string
	for _, s := range srcs {
		parts = append(parts, fmt.Sprintf("%s %s", s, ui.Bytes(rep.Totals[s])))
	}
	if len(parts) > 0 {
		fmt.Fprintf(out, "\n  합계 %s  (%s)\n", ui.Bytes(rep.Total), strings.Join(parts, " · "))
	} else { // only empty entries (an interrupted download)
		fmt.Fprintf(out, "\n  합계 %s\n", ui.Bytes(rep.Total))
	}
	if rep.Wasted > 0 {
		msg := fmt.Sprintf("  중복 사본 %s — 한 곳만 남기면 확보 가능\n", ui.Bytes(rep.Wasted))
		if color {
			msg = ui.Red + msg + ui.Reset
		}
		fmt.Fprint(out, msg)
	}
}

func formatStyle(f string) string {
	switch f {
	case "gguf":
		return ui.Green
	case "mlx":
		return ui.Cyan
	case "config-only", "-":
		return ui.Dim
	}
	return ""
}

func cmdModelsStop(args []string, out io.Writer, in io.Reader) error {
	fs := flag.NewFlagSet("models stop", flag.ContinueOnError)
	force := fs.Bool("force", false, "SIGKILL if SIGTERM fails")
	fs.BoolVar(force, "f", false, "alias of --force")
	yes := fs.Bool("yes", false, "skip confirmation")
	fs.BoolVar(yes, "y", false, "alias of --yes")
	all := fs.Bool("all", false, "stop every model matching a name")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return errors.New("언로드할 모델 이름(일부) 또는 PID를 지정하세요")
	}

	running := models.FindRunning(models.DefaultStores())
	var targets []models.Running
	for _, q := range pos {
		found := models.Match(running, q)
		if len(found) == 0 {
			return fmt.Errorf("'%s' 에 해당하는 실행 중인 모델이 없습니다", q)
		}
		// A name can match models started by other projects: never stop several
		// at once unless explicitly asked, even with -y.
		if len(found) > 1 && !*all {
			fmt.Fprintf(out, "'%s' 에 해당하는 모델이 %d개입니다. PID로 지정하거나 --all 을 붙이세요:\n", q, len(found))
			for _, r := range found {
				fmt.Fprintf(out, "  %s\n", describeRunning(r))
			}
			return errors.New("대상이 모호합니다")
		}
		targets = append(targets, found...)
	}

	fmt.Fprintln(out, "언로드 대상:")
	for _, r := range targets {
		fmt.Fprintf(out, "  %s — %s\n", describeRunning(r), models.Describe(r))
	}
	if !*yes && !confirm(out, in, "진행할까요? [y/N] ") {
		fmt.Fprintln(out, "취소했습니다.")
		return nil
	}
	failed := 0
	for _, r := range targets {
		if err := models.Stop(r, *force); err != nil {
			failed++
			fmt.Fprintf(out, "  ✗ %s: %v\n", r.Model, err)
		} else {
			fmt.Fprintf(out, "  ✓ %s 언로드\n", r.Model)
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d개 실패", failed)
	}
	return nil
}

func describeRunning(r models.Running) string {
	s := fmt.Sprintf("[%s] %s", r.Runtime, r.Model)
	if r.PID > 0 {
		s += fmt.Sprintf("  pid %d", r.PID)
	}
	if r.Project != "" {
		s += "  (" + r.Project + ")"
	}
	return s
}

// shadow models rm <ID|이름>... — delete models on disk that are not running.
func cmdModelsRm(args []string, out io.Writer, in io.Reader) error {
	fs := flag.NewFlagSet("models rm", flag.ContinueOnError)
	yes := fs.Bool("yes", false, "skip confirmation")
	fs.BoolVar(yes, "y", false, "alias of --yes")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return errors.New("삭제할 모델의 ID(shadow models -d 의 ID 열) 또는 이름을 지정하세요")
	}

	stores := models.DefaultStores()
	disk := models.ScanDisk(stores)
	running := models.FindRunning(stores)
	var targets []models.DiskModel
	for _, q := range pos {
		found := models.MatchDisk(disk.Models, q)
		if len(found) == 0 {
			return fmt.Errorf("'%s' 에 해당하는 디스크 모델이 없습니다 (shadow models -d 로 ID 확인)", q)
		}
		// Deletion is permanent: a name matching several models never deletes them all.
		if len(found) > 1 {
			fmt.Fprintf(out, "'%s' 에 해당하는 모델이 %d개입니다. ID로 지정하세요:\n", q, len(found))
			for _, m := range found {
				fmt.Fprintf(out, "  %s  [%s] %s  %s\n", m.ID, m.Source, m.Name, ui.Bytes(m.Size))
			}
			return errors.New("대상이 모호합니다")
		}
		m := found[0]
		if why := models.CheckRemovable(m, stores, running); why != "" {
			return fmt.Errorf("%s: %s", m.Name, why)
		}
		targets = append(targets, m)
	}

	fmt.Fprintln(out, "삭제 대상:")
	for _, m := range targets {
		for _, l := range diskRemoveLines(m, disk.Models) {
			fmt.Fprintln(out, "  "+l)
		}
	}
	if !*yes && !confirm(out, in, "진행할까요? [y/N] ") {
		fmt.Fprintln(out, "취소했습니다.")
		return nil
	}
	failed := 0
	for _, m := range targets {
		if err := models.RemoveDisk(m, stores); err != nil {
			failed++
			fmt.Fprintf(out, "  ✗ %s: %v\n", m.Name, err)
		} else {
			fmt.Fprintf(out, "  ✓ %s 삭제 (약 %s 확보)\n", m.Name, ui.Bytes(models.Freed(m, disk.Models)))
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d개 실패", failed)
	}
	return nil
}

// diskRemoveLines describes one deletion for the confirmation.
func diskRemoveLines(m models.DiskModel, all []models.DiskModel) []string {
	lines := []string{
		fmt.Sprintf("[%s] %s  %s", m.Source, m.Name, ui.Bytes(m.Size)),
		"   → " + models.RemoveDesc(m),
	}
	if f := models.Freed(m, all); f != m.Size {
		lines = append(lines, "   확보되는 공간 약 "+ui.Bytes(f)+" (나머지는 다른 모델과 공유)")
	}
	if len(m.DupOf) > 0 {
		lines = append(lines, "   다른 사본은 남습니다: "+strings.Join(m.DupOf, ", "))
	}
	if b := models.Breaks(m, all); len(b) > 0 {
		lines = append(lines, "   ⚠ 이 파일을 링크로 쓰는 모델도 사용할 수 없게 됩니다: "+strings.Join(b, ", "))
	}
	return lines
}
