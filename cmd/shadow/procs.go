package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/2shoneycom/myShadowAssassin/internal/procs"
	"github.com/2shoneycom/myShadowAssassin/internal/ui"
)

func cmdProcs(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("procs", flag.ContinueOnError)
	all := fs.Bool("all", false, "also show editor tools and other user processes")
	fs.BoolVar(all, "a", false, "alias of --all")
	tree := fs.Bool("tree", false, "show every process of each job")
	fs.BoolVar(tree, "t", false, "alias of --tree")
	asJSON := fs.Bool("json", false, "JSON output")
	if _, err := parseFlags(fs, args); err != nil {
		return err
	}
	jobs, err := procs.Collect(procs.Options{All: *all})
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(jobs)
	}
	renderProcs(out, jobs, *tree)
	return nil
}

func stateStyle(s string) string {
	switch s {
	case procs.StateStopped, procs.StateOrphan:
		return ui.Red
	case procs.StateNoTTY, procs.StateBG:
		return ui.Yellow
	}
	return ui.Green
}

func portsText(ps []int) string {
	var s []string
	for _, p := range ps {
		s = append(s, ":"+strconv.Itoa(p))
	}
	return strings.Join(s, " ")
}

func renderProcs(out io.Writer, jobs []procs.Job, tree bool) {
	color := ui.ColorEnabled()
	if len(jobs) == 0 {
		fmt.Fprintln(out, "실행 중인 개발 프로세스가 없습니다.")
		return
	}
	t := &ui.Table{
		Header:   []string{"PID", "STATE", "FROM", "PROJECT", "COMMAND", "CPU", "MEM", "UPTIME", "PORTS"},
		Color:    color,
		MaxWidth: []int{0, 0, 12, 30, 56, 0, 0, 0, 20},
	}
	for _, j := range jobs {
		cmd := j.Command
		if n := len(j.Members) - 1; n > 0 && !tree {
			cmd += fmt.Sprintf("  (+%d)", n)
		}
		project := j.Project
		if project == "" {
			project = "-"
		}
		t.Add(
			ui.Cell{Text: strconv.Itoa(j.PID), Style: ui.Bold + ui.Cyan},
			ui.Cell{Text: procs.StateLabel(j.State), Style: stateStyle(j.State)},
			ui.Cell{Text: j.From, Style: ui.Dim},
			ui.Cell{Text: project},
			ui.Cell{Text: cmd},
			ui.Cell{Text: fmt.Sprintf("%.1f%%", j.CPU), Style: ui.Dim},
			ui.Cell{Text: ui.Bytes(j.RSS), Style: ui.Dim},
			ui.Cell{Text: ui.Duration(j.Uptime), Style: ui.Dim},
			ui.Cell{Text: portsText(j.Ports), Style: ui.Cyan},
		)
		if tree {
			for _, m := range j.Members[1:] {
				t.Add(
					ui.Cell{Text: strconv.Itoa(m.PID), Style: ui.Dim},
					ui.Cell{}, ui.Cell{}, ui.Cell{},
					ui.Cell{Text: strings.Repeat("  ", m.Depth-1) + "└ " + m.Command, Style: ui.Dim},
					ui.Cell{Text: fmt.Sprintf("%.1f%%", m.CPU), Style: ui.Dim},
					ui.Cell{Text: ui.Bytes(m.RSS), Style: ui.Dim},
					ui.Cell{},
					ui.Cell{Text: portsText(m.Ports), Style: ui.Cyan},
				)
			}
		}
	}
	t.Render(out)
	stopped := 0
	for _, j := range jobs {
		if j.State == procs.StateStopped || j.State == procs.StateOrphan {
			stopped++
		}
	}
	msg := fmt.Sprintf("\n  작업 %d개", len(jobs))
	if stopped > 0 {
		msg += fmt.Sprintf(" · 정지됨/고아 %d개 (잊힌 프로세스일 수 있음)", stopped)
	}
	msg += "\n  종료: shadow procs kill <PID>   하위 프로세스 보기: --tree"
	if color {
		msg = ui.Dim + msg + ui.Reset
	}
	fmt.Fprintln(out, msg)
}

// shadow procs kill <PID>... [-f] [-y] — a job root PID stops the whole job,
// a member PID stops only that process. PIDs only: no name matching.
func cmdProcsKill(args []string, out io.Writer, in io.Reader) error {
	fs := flag.NewFlagSet("procs kill", flag.ContinueOnError)
	force := fs.Bool("force", false, "SIGKILL what survives SIGTERM")
	fs.BoolVar(force, "f", false, "alias of --force")
	yes := fs.Bool("yes", false, "skip confirmation")
	fs.BoolVar(yes, "y", false, "alias of --yes")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return errors.New("종료할 PID를 지정하세요 (shadow procs 의 PID 열)")
	}
	jobs, err := procs.Collect(procs.Options{All: true})
	if err != nil {
		return err
	}
	var targets []procs.Job
	for _, a := range pos {
		pid, err := strconv.Atoi(a)
		if err != nil {
			return fmt.Errorf("잘못된 PID: %s", a)
		}
		j, ok := procs.Find(jobs, pid)
		if !ok {
			return fmt.Errorf("PID %d 는 개발 프로세스 목록에 없습니다 (shadow procs --all 로 확인)", pid)
		}
		targets = append(targets, j)
	}

	fmt.Fprintln(out, "종료 대상:")
	for _, j := range targets {
		fmt.Fprintf(out, "  pid %d  %s  [%s · %s]", j.PID, ui.Truncate(j.Command, 70), procs.StateLabel(j.State), j.From)
		if j.Project != "" {
			fmt.Fprintf(out, "  (%s)", j.Project)
		}
		fmt.Fprintln(out)
		for _, m := range j.Members[1:] {
			fmt.Fprintf(out, "    └ pid %d  %s\n", m.PID, ui.Truncate(m.Command, 70))
		}
	}
	if !*yes && !confirm(out, in, "진행할까요? [y/N] ") {
		fmt.Fprintln(out, "취소했습니다.")
		return nil
	}
	failed := 0
	for _, j := range targets {
		if err := procs.Stop(j, *force, 3*time.Second); err != nil {
			failed++
			fmt.Fprintf(out, "  ✗ pid %d: %v\n", j.PID, err)
		} else {
			fmt.Fprintf(out, "  ✓ pid %d 종료 (프로세스 %d개)\n", j.PID, len(j.Members))
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d개 실패", failed)
	}
	return nil
}
