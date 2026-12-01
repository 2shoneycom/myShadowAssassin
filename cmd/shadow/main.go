// Command shadow shows what's hiding on your dev machine:
// installed packages (pkg), servers & ports (ports), and local AI models (models).
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"myshadowassassin/internal/ports"
	"myshadowassassin/internal/proc"
	"myshadowassassin/internal/ui"
)

const version = "0.02"

const usage = `shadow — 개발 머신에 숨어 있는 것들을 찾아냅니다.

사용법:
  shadow ports [--all] [--json]          내가 띄운 서버·포트 목록
  shadow ports kill <port>... [flags]    포트를 점유한 프로세스/컨테이너 종료
        --pid      인자를 포트가 아닌 PID로 해석
    -f, --force    SIGTERM 후에도 살아 있으면 SIGKILL
    -y, --yes      확인 없이 진행
  shadow models [-r|-d|--dup] [--json]   로컬 AI 모델 (메모리에 올라간 것 + 디스크)
        -r, --running  실행 중인 모델만
        -d, --disk     디스크 모델만
            --dup      중복 저장된 모델만
  shadow models stop <이름|PID>... [-f] [-y] [--all]
                                         모델 언로드 (Ollama/LM Studio는 언로드, 그 외는 프로세스 종료)
                                         이름이 여러 모델에 맞으면 --all 없이는 진행하지 않음
  shadow pkg                             (예정) 설치된 패키지와 용량
  shadow version
`

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stdin); err != nil {
		fmt.Fprintln(os.Stderr, "shadow:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer, in io.Reader) error {
	if len(args) == 0 {
		return cmdPorts(nil, out)
	}
	switch args[0] {
	case "ports", "port", "p":
		if len(args) > 1 && args[1] == "kill" {
			return cmdPortsKill(args[2:], out, in)
		}
		return cmdPorts(args[1:], out)
	case "models", "model", "m":
		if len(args) > 1 && args[1] == "stop" {
			return cmdModelsStop(args[2:], out, in)
		}
		return cmdModels(args[1:], out)
	case "pkg":
		fmt.Fprintf(out, "'%s' 모드는 아직 구현 전입니다. (docs/DEV_PLAN.md 참고)\n", args[0])
		return nil
	case "version", "--version", "-v":
		fmt.Fprintln(out, "shadow v"+version)
		return nil
	case "help", "--help", "-h":
		fmt.Fprint(out, usage)
		return nil
	default:
		fmt.Fprint(os.Stderr, usage)
		return fmt.Errorf("알 수 없는 명령: %s", args[0])
	}
}

// parseFlags parses flags that may appear before or after positional args.
func parseFlags(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func cmdPorts(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("ports", flag.ContinueOnError)
	all := fs.Bool("all", false, "show every listening port, including system/app/tool")
	fs.BoolVar(all, "a", false, "alias of --all")
	asJSON := fs.Bool("json", false, "JSON output")
	if _, err := parseFlags(fs, args); err != nil {
		return err
	}

	list, err := ports.Collect()
	if err != nil {
		return err
	}
	shown := list[:0:0]
	hidden := 0
	for _, l := range list {
		if *all || l.Kind.Visible() {
			shown = append(shown, l)
		} else {
			hidden++
		}
	}

	if *asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(shown)
	}
	renderPorts(out, shown, hidden, *all)
	return nil
}

func renderPorts(out io.Writer, list []ports.Listener, hidden int, all bool) {
	color := ui.ColorEnabled()
	if len(list) == 0 {
		fmt.Fprintln(out, "내가 띄운 서버가 없습니다.")
	} else {
		header := []string{"PORT", "PID", "KIND", "PROJECT", "COMMAND", "UPTIME", "MEM", "BIND"}
		t := &ui.Table{Header: header, Color: color, MaxWidth: []int{0, 0, 0, 40, 60, 0, 0, 0}}
		for _, l := range list {
			pid, mem, up := "-", "-", "-"
			if l.PID > 0 {
				pid = strconv.Itoa(l.PID)
			}
			if l.RSS > 0 {
				mem = ui.Bytes(l.RSS)
			}
			if l.Uptime > 0 {
				up = ui.Duration(l.Uptime)
			} else if l.Container != nil {
				up = strings.TrimPrefix(l.Container.Status, "Up ")
			}
			project := l.Project
			if project == "" {
				project = "-"
			}
			t.Add(
				ui.Cell{Text: ":" + strconv.Itoa(l.Port), Style: ui.Bold + ui.Cyan},
				ui.Cell{Text: pid, Style: ui.Dim},
				ui.Cell{Text: string(l.Kind), Style: kindStyle(l.Kind)},
				ui.Cell{Text: project},
				ui.Cell{Text: l.Command},
				ui.Cell{Text: up, Style: ui.Dim},
				ui.Cell{Text: mem, Style: ui.Dim},
				ui.Cell{Text: bindLabel(l.Addrs), Style: bindStyle(l.Addrs)},
			)
		}
		t.Render(out)
	}
	if hidden > 0 && !all {
		msg := fmt.Sprintf("\n시스템·앱·에디터 포트 %d개 숨김 (--all 로 모두 보기)\n", hidden)
		if color {
			msg = ui.Dim + msg + ui.Reset
		}
		fmt.Fprint(out, msg)
	}
}

func kindStyle(k ports.Kind) string {
	switch k {
	case ports.KindDev:
		return ui.Green
	case ports.KindService:
		return ui.Yellow
	case ports.KindDocker:
		return ui.Blue
	default:
		return ui.Dim
	}
}

// bindLabel: "local" when only loopback, "all" when exposed on every interface.
func bindLabel(addrs []string) string {
	if len(addrs) == 0 {
		return "-"
	}
	for _, a := range addrs {
		if a == "*" || a == "0.0.0.0" || a == "[::]" {
			return "all"
		}
	}
	allLoop := true
	for _, a := range addrs {
		if !(strings.HasPrefix(a, "127.") || a == "[::1]" || a == "localhost") {
			allLoop = false
		}
	}
	if allLoop {
		return "local"
	}
	return strings.Join(addrs, ",")
}

func bindStyle(addrs []string) string {
	if bindLabel(addrs) == "all" {
		return ui.Yellow
	}
	return ui.Dim
}

func cmdPortsKill(args []string, out io.Writer, in io.Reader) error {
	fs := flag.NewFlagSet("ports kill", flag.ContinueOnError)
	byPID := fs.Bool("pid", false, "treat arguments as PIDs")
	force := fs.Bool("force", false, "SIGKILL if SIGTERM fails")
	fs.BoolVar(force, "f", false, "alias of --force")
	yes := fs.Bool("yes", false, "skip confirmation")
	fs.BoolVar(yes, "y", false, "alias of --yes")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return errors.New("종료할 포트(또는 --pid 와 PID)를 지정하세요")
	}

	var targets []ports.Listener
	if *byPID {
		pids := []int{}
		for _, a := range pos {
			n, err := strconv.Atoi(a)
			if err != nil {
				return fmt.Errorf("잘못된 PID: %s", a)
			}
			pids = append(pids, n)
		}
		infos, _ := proc.Lookup(pids)
		for _, p := range pids {
			info := infos[p]
			if info == nil {
				return fmt.Errorf("PID %d 프로세스가 없습니다", p)
			}
			targets = append(targets, ports.Listener{PID: p, Proc: info,
				Command: ports.Summarize(info.Exe, info.Args, info.Cwd)})
		}
	} else {
		all, err := ports.Collect()
		if err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, a := range pos {
			n, err := strconv.Atoi(strings.TrimPrefix(a, ":"))
			if err != nil {
				return fmt.Errorf("잘못된 포트: %s", a)
			}
			found := ports.FindByPort(all, n)
			if len(found) == 0 {
				return fmt.Errorf("포트 %d 를 점유한 프로세스가 없습니다", n)
			}
			for _, l := range found {
				id := targetID(l)
				if !seen[id] {
					seen[id] = true
					targets = append(targets, l)
				}
			}
		}
	}

	fmt.Fprintln(out, "종료 대상:")
	for _, l := range targets {
		fmt.Fprintf(out, "  %s\n", describeTarget(l))
		if !l.Kind.Visible() && l.Kind != "" && l.Container == nil {
			fmt.Fprintf(out, "    ⚠ %s 프로세스입니다 (내가 띄운 서버가 아닐 수 있음)\n", l.Kind)
		}
	}
	if !*yes && !confirm(out, in, "진행할까요? [y/N] ") {
		fmt.Fprintln(out, "취소했습니다.")
		return nil
	}

	failed := 0
	for _, l := range targets {
		if err := ports.Stop(l, *force, 3*time.Second); err != nil {
			failed++
			fmt.Fprintf(out, "  ✗ %s: %v\n", targetID(l), err)
		} else {
			fmt.Fprintf(out, "  ✓ %s 종료\n", targetID(l))
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d개 종료 실패", failed)
	}
	return nil
}

func targetID(l ports.Listener) string {
	if l.Container != nil {
		return "container " + l.Container.Name
	}
	return "pid " + strconv.Itoa(l.PID)
}

func describeTarget(l ports.Listener) string {
	var b strings.Builder
	if l.Port > 0 {
		fmt.Fprintf(&b, ":%d  ", l.Port)
	}
	b.WriteString(targetID(l))
	b.WriteString("  ")
	b.WriteString(ui.Truncate(l.Command, 80))
	if l.ProjectDir != "" {
		b.WriteString("  (" + ui.TildePath(l.ProjectDir) + ")")
	}
	return b.String()
}

func confirm(out io.Writer, in io.Reader, prompt string) bool {
	fmt.Fprint(out, prompt)
	line, _ := bufio.NewReader(in).ReadString('\n')
	ans := strings.ToLower(strings.TrimSpace(line))
	return ans == "y" || ans == "yes"
}
