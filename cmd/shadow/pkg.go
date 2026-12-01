package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/2shoneycom/myShadowAssassin/internal/pkgs"
	"github.com/2shoneycom/myShadowAssassin/internal/ui"
)

// managerGroup maps a manager name shown in the output to the collector that produces it.
var managerGroup = map[string]string{
	"npm": "node", "pnpm": "node", "yarn": "node", "bun": "node", "deno": "node",
	"playwright": "node", "prisma": "node",
	"pip": "python", "uv": "python", "pipx": "python", "poetry": "python", "conda": "python", "pyenv": "python",
	"gem": "ruby", "cargo": "rust", "rustup": "rust",
	"maven": "java", "gradle": "java", "android": "java",
	"swiftpm": "xcode", "project": "projects",
}

// resolveTargets turns CLI names (groups or managers) into collectors to run
// and an optional manager filter.
func resolveTargets(names []string) (groups []string, managers []string, err error) {
	valid := pkgs.CollectorNames()
	for _, n := range names {
		n = strings.ToLower(n)
		switch {
		case contains(valid, n):
			groups = appendUnique(groups, n)
		case managerGroup[n] != "":
			groups = appendUnique(groups, managerGroup[n])
			managers = appendUnique(managers, n)
		default:
			return nil, nil, fmt.Errorf("알 수 없는 대상: %s (가능: %s 또는 npm, pip, uv, gem, cargo, gradle …)",
				n, strings.Join(valid, ", "))
		}
	}
	return groups, managers, nil
}

func cmdPkg(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("pkg", flag.ContinueOnError)
	flat := fs.Bool("flat", false, "list every item, largest first")
	top := fs.Int("top", 0, "show only the N largest items")
	asJSON := fs.Bool("json", false, "JSON output")
	root := fs.String("root", "", "where to look for project dependency dirs (default: home)")
	refresh := fs.Bool("refresh", false, "re-measure project dependency dirs instead of using cached sizes")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	groups, managers, err := resolveTargets(pos)
	if err != nil {
		return err
	}

	env := pkgs.NewEnv()
	if *root != "" {
		env.ProjectRoots = []string{*root}
	}
	env.Refresh = *refresh
	start := time.Now()
	items := pkgs.Collect(env, groups)
	if len(managers) > 0 {
		kept := items[:0]
		for _, it := range items {
			if contains(managers, it.Manager) {
				kept = append(kept, it)
			}
		}
		items = kept
	}
	elapsed := time.Since(start)

	detail := *flat || len(pos) > 0
	if *asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if detail {
			return enc.Encode(items)
		}
		return enc.Encode(map[string]any{"groups": pkgs.Summarize(items), "items": items})
	}

	color := ui.ColorEnabled()
	if detail {
		renderItems(out, items, *top, color)
	} else {
		renderSummary(out, items, color)
	}
	note := fmt.Sprintf("\n스캔 %.1f초", elapsed.Seconds())
	if env.CacheHits > 0 {
		note += fmt.Sprintf(" · 프로젝트 폴더 %d개는 캐시된 크기 (--refresh 로 재측정)", env.CacheHits)
	}
	if color {
		note = ui.Dim + note + ui.Reset
	}
	fmt.Fprintln(out, note)
	return nil
}

func renderSummary(out io.Writer, items []pkgs.Item, color bool) {
	groups := pkgs.Summarize(items)
	t := &ui.Table{Header: []string{"MANAGER", "KIND", "ITEMS", "SIZE", ""}, Color: color}
	var total, max int64
	for _, g := range groups {
		total += g.Size
		if g.Size > max {
			max = g.Size
		}
	}
	for _, g := range groups {
		t.Add(
			ui.Cell{Text: g.Manager, Style: ui.Bold},
			ui.Cell{Text: g.Kind, Style: kindColor(g.Kind)},
			ui.Cell{Text: fmt.Sprint(g.Items), Style: ui.Dim},
			ui.Cell{Text: ui.Bytes(g.Size), Style: ui.Yellow},
			ui.Cell{Text: bar(g.Size, max, 24), Style: ui.Dim},
		)
	}
	t.Render(out)
	fmt.Fprintf(out, "\n  합계 %s · 항목 %d개\n", ui.Bytes(total), len(items))
	hint := "  상세: shadow pkg <node|python|brew|xcode|docker|projects|npm|pip…>   전체: shadow pkg --flat --top 50\n  캐시 정리: shadow pkg clean [대상]   삭제: shadow pkg rm <manager> <이름>"
	if color {
		hint = ui.Dim + hint + ui.Reset
	}
	fmt.Fprintln(out, hint)
}

func renderItems(out io.Writer, items []pkgs.Item, top int, color bool) {
	if len(items) == 0 {
		fmt.Fprintln(out, "항목이 없습니다.")
		return
	}
	var total int64
	for _, it := range items {
		total += it.Size
	}
	shown := items
	if top > 0 && len(shown) > top {
		shown = shown[:top]
	}
	t := &ui.Table{
		Header:   []string{"ID", "MANAGER", "KIND", "NAME", "VERSION", "SIZE", "NOTE"},
		Color:    color,
		MaxWidth: []int{0, 0, 0, 44, 24, 0, 60},
	}
	for _, it := range shown {
		note := it.Note
		if !it.Modified.IsZero() {
			age := ui.Age(time.Since(it.Modified)) + " 수정"
			note = strings.TrimPrefix(note+" · "+age, " · ")
		}
		t.Add(
			ui.Cell{Text: it.ID, Style: ui.Dim},
			ui.Cell{Text: it.Manager, Style: ui.Bold},
			ui.Cell{Text: it.Kind, Style: kindColor(it.Kind)},
			ui.Cell{Text: it.Name},
			ui.Cell{Text: it.Version, Style: ui.Dim},
			ui.Cell{Text: ui.Bytes(it.Size), Style: ui.Yellow},
			ui.Cell{Text: note, Style: ui.Dim},
		)
	}
	t.Render(out)
	if len(shown) < len(items) {
		fmt.Fprintf(out, "\n  상위 %d개 표시 (전체 %d개)", len(shown), len(items))
	}
	fmt.Fprintf(out, "\n  합계 %s · 항목 %d개\n", ui.Bytes(total), len(items))
	fmt.Fprintln(out, "  삭제: shadow pkg rm <ID>...   (이름으로: shadow pkg rm <manager> \"<이름>\")")
}

func kindColor(k string) string {
	switch k {
	case pkgs.KindCache:
		return ui.Green // safe to clear
	case pkgs.KindDeps, pkgs.KindBuild:
		return ui.Cyan
	case pkgs.KindRuntime:
		return ui.Blue
	case pkgs.KindImage, pkgs.KindContainer, pkgs.KindVolume:
		return ui.Yellow
	}
	return ""
}

func bar(v, max int64, width int) string {
	if max <= 0 {
		return ""
	}
	n := int(float64(v) / float64(max) * float64(width))
	if n == 0 && v > 0 {
		return "▏"
	}
	return strings.Repeat("█", n)
}

// shadow pkg rm <id>...                       (ids from the ID column)
// shadow pkg rm <manager> <name[@version]>...  [-y] [--all] [--with-containers]
func cmdPkgRm(args []string, out io.Writer, in io.Reader) error {
	fs := flag.NewFlagSet("pkg rm", flag.ContinueOnError)
	yes := fs.Bool("yes", false, "skip confirmation")
	fs.BoolVar(yes, "y", false, "alias of --yes")
	all := fs.Bool("all", false, "remove every match when a name matches several items")
	withDeps := fs.Bool("with-containers", false, "docker: also remove the stopped containers that use an image")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return errors.New("사용법: shadow pkg rm <ID>...  또는  shadow pkg rm <manager> <이름[@버전]>...")
	}

	// Form 1: ids only (first arg is not a manager/group name).
	if _, _, err := resolveTargets(pos[:1]); err != nil {
		items := pkgs.Collect(pkgs.NewEnv(), nil)
		var targets []pkgs.Item
		for _, id := range pos {
			found := pkgs.MatchID(items, id)
			if len(found) == 0 {
				return fmt.Errorf("ID '%s' 를 찾지 못했습니다 (shadow pkg <대상> 의 ID 열 확인, 또는 shadow pkg rm <manager> <이름>)", id)
			}
			targets = append(targets, found...)
		}
		return confirmAndRemove(out, in, targets, *yes, *withDeps)
	}

	// Form 2: manager + names.
	if len(pos) < 2 {
		return errors.New("사용법: shadow pkg rm <manager> <이름[@버전]>...  (예: shadow pkg rm npm typescript)")
	}
	manager := strings.ToLower(pos[0])
	groups, _, _ := resolveTargets([]string{manager})
	items := pkgs.Collect(pkgs.NewEnv(), groups)
	queries := pos[1:]

	lookup := func(q string) []pkgs.Item {
		if found := pkgs.Match(items, manager, q); len(found) > 0 {
			return found
		}
		return pkgs.MatchID(items, q)
	}
	// Unquoted names with spaces arrive as several args ("시뮬레이터 iOS 18.5"):
	// if they don't all match one by one, try them as a single name.
	if len(queries) > 1 {
		allMatch := true
		for _, q := range queries {
			if len(lookup(q)) == 0 {
				allMatch = false
				break
			}
		}
		if joined := strings.Join(queries, " "); !allMatch && len(lookup(joined)) > 0 {
			queries = []string{joined}
		}
	}

	var targets []pkgs.Item
	for _, q := range queries {
		found := lookup(q)
		if len(found) == 0 {
			sugg := pkgs.Suggest(items, manager, strings.Join(queries, " "))
			if len(sugg) == 0 {
				sugg = pkgs.Suggest(items, manager, q)
			}
			if len(sugg) > 0 {
				fmt.Fprintf(out, "'%s' 와 정확히 일치하는 항목이 없습니다. 이것을 찾으셨나요?\n", q)
				printCandidates(out, sugg)
			}
			return fmt.Errorf("%s 에서 '%s' 를 찾지 못했습니다", manager, q)
		}
		if len(found) > 1 && !*all {
			fmt.Fprintf(out, "'%s' 에 해당하는 항목이 %d개입니다. ID로 지정하거나 --all 을 붙이세요:\n", q, len(found))
			printCandidates(out, found)
			return errors.New("대상이 모호합니다")
		}
		targets = append(targets, found...)
	}
	return confirmAndRemove(out, in, targets, *yes, *withDeps)
}

func printCandidates(out io.Writer, items []pkgs.Item) {
	if len(items) > 10 {
		items = items[:10]
	}
	for _, it := range items {
		fmt.Fprintf(out, "  %s  %s %8s  %s\n", it.ID, ui.Pad(itemLabel(it), 44), ui.Bytes(it.Size), it.Note)
	}
	fmt.Fprintln(out, "  → shadow pkg rm <ID>")
}

// shadow pkg clean [manager|group|all] — clear caches with official commands.
func cmdPkgClean(args []string, out io.Writer, in io.Reader) error {
	fs := flag.NewFlagSet("pkg clean", flag.ContinueOnError)
	yes := fs.Bool("yes", false, "skip confirmation")
	fs.BoolVar(yes, "y", false, "alias of --yes")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	var groups, managers []string
	if len(pos) > 0 && pos[0] != "all" {
		if groups, managers, err = resolveTargets(pos); err != nil {
			return err
		}
	}
	var targets []pkgs.Item
	for _, it := range pkgs.Collect(pkgs.NewEnv(), groups) {
		if it.Kind != pkgs.KindCache || (len(managers) > 0 && !contains(managers, it.Manager)) {
			continue
		}
		if it.Remove == nil || it.Remove.Manual {
			continue
		}
		targets = append(targets, it)
	}
	if len(targets) == 0 {
		fmt.Fprintln(out, "정리할 캐시가 없습니다.")
		return nil
	}
	return confirmAndRemove(out, in, targets, *yes, false)
}

func itemLabel(it pkgs.Item) string {
	if it.Version != "" {
		return it.Name + "@" + it.Version
	}
	return it.Name
}

func confirmAndRemove(out io.Writer, in io.Reader, targets []pkgs.Item, yes, withDeps bool) error {
	sort.SliceStable(targets, func(i, j int) bool { return targets[i].Size > targets[j].Size })
	// Items shadow can't remove (bundled with node, need root, apps…) are only reported.
	var runnable []pkgs.Item
	for _, it := range targets {
		if it.Remove == nil || it.Remove.Manual {
			why := "node/python 기본 포함 패키지"
			if it.Remove != nil {
				why = it.Remove.Desc
			}
			fmt.Fprintf(out, "  건너뜀 [%s] %s — %s\n", it.Manager, itemLabel(it), why)
			continue
		}
		if len(it.Remove.Pre) > 0 && !withDeps {
			fmt.Fprintf(out, "  건너뜀 [%s] %s — %s\n", it.Manager, itemLabel(it), it.Remove.PreReason)
			fmt.Fprintf(out, "         컨테이너도 함께 지우려면 --with-containers 를 붙이세요 → %s\n", it.Remove.Desc)
			continue
		}
		runnable = append(runnable, it)
	}
	if len(runnable) == 0 {
		return errors.New("자동으로 삭제할 수 있는 항목이 없습니다")
	}
	targets = runnable

	var total int64
	fmt.Fprintln(out, "삭제 대상:")
	for _, it := range targets {
		total += it.Size
		fmt.Fprintf(out, "  [%s] %s %8s  → %s\n", it.Manager, ui.Pad(itemLabel(it), 44), ui.Bytes(it.Size), it.Remove.Desc)
	}
	fmt.Fprintf(out, "합계 약 %s\n", ui.Bytes(total))
	if !yes && !confirm(out, in, "진행할까요? [y/N] ") {
		fmt.Fprintln(out, "취소했습니다.")
		return nil
	}
	failed := 0
	for _, it := range targets {
		if err := pkgs.Remove(it, out); err != nil {
			failed++
			fmt.Fprintf(out, "  ✗ %s: %v\n", it.Name, err)
		} else {
			fmt.Fprintf(out, "  ✓ %s\n", it.Name)
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d개 실패", failed)
	}
	return nil
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

func appendUnique(xs []string, s string) []string {
	if contains(xs, s) {
		return xs
	}
	return append(xs, s)
}
