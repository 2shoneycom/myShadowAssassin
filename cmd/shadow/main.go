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
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/2shoneycom/myShadowAssassin/internal/pkgs"
	"github.com/2shoneycom/myShadowAssassin/internal/platform"
	"github.com/2shoneycom/myShadowAssassin/internal/ports"
	"github.com/2shoneycom/myShadowAssassin/internal/proc"
	"github.com/2shoneycom/myShadowAssassin/internal/tui"
	"github.com/2shoneycom/myShadowAssassin/internal/ui"
)

// Set at release time by goreleaser / `make build` via -ldflags -X.
var (
	version = "dev"
	commit  = ""
	date    = ""
)

const usage = `shadow — 개발 머신에 숨어 있는 것들을 찾아냅니다.

사용법:
  shadow                                 대화형 화면 (1 패키지 · 2 프로세스 · 3 포트 · 4 모델) — 터미널에서 실행 시
  shadow tui [pkg|procs|ports|models]    대화형 화면을 해당 탭으로 열기

  1) 패키지
  shadow pkg [대상...] [--flat] [--top N] [--json] [--root DIR] [--refresh]
                                         설치된 패키지·런타임·캐시·프로젝트 의존성과 용량
                                         대상: {{TARGETS}}
                                               또는 npm pip uv gem cargo gradle … (없으면 매니저별 요약)
                                         프로젝트 폴더 크기는 캐시됨 (--refresh 로 재측정)
  shadow pkg rm <ID>... | <manager> <이름[@버전]>... [-y] [--all] [--with-containers]
                                         공식 명령으로 삭제 (재생성 가능한 폴더는 휴지통으로)
                                         ID는 상세 목록의 ID 열 (공백 있는 이름도 ID로 쉽게 지정)
                                         docker 이미지를 중지된 컨테이너가 쓰면 --with-containers 로 함께 삭제(볼륨 유지)
  shadow pkg clean [대상|all] [-y]        캐시 정리 (npm cache clean, brew cleanup, uv cache clean …)

  2) 프로세스
  shadow procs [--tree] [--all] [--json] 개발 중에 내가 실행한 프로세스 (python main.py, npm run dev, gcc …)
                                         상태(실행·백그라운드·정지됨·고아 / Windows: 실행·터미널 없음·고아), 시작한 곳, 프로젝트
  shadow procs kill <PID>... [-f] [-y]   작업 종료 (작업 PID면 하위 프로세스까지, 하위 PID면 그것만)

  3) 포트
  shadow ports [--all] [--json]          내가 띄운 서버·포트 목록
  shadow ports kill <port>... [flags]    포트를 점유한 프로세스/컨테이너 종료
        --pid      인자를 포트가 아닌 PID로 해석
    -f, --force    SIGTERM 후에도 살아 있으면 SIGKILL (Windows는 항상 즉시 종료)
    -y, --yes      확인 없이 진행

  4) 모델
  shadow models [-r|-d|--dup] [--json]   로컬 AI 모델 (메모리에 올라간 것 + 디스크)
        -r, --running  실행 중인 모델만
        -d, --disk     디스크 모델만
            --dup      중복 저장된 모델만
  shadow models stop <이름|PID>... [-f] [-y] [--all]
                                         모델 언로드 (Ollama/LM Studio는 언로드, 그 외는 프로세스 종료)
                                         이름이 여러 모델에 맞으면 --all 없이는 진행하지 않음
  shadow models rm <ID|이름>... [-y]     디스크의 모델 삭제 (ID는 models -d 의 ID 열)
                                         Ollama는 ollama rm(서버가 켜져 있어야 함), 그 외는 영구 삭제
                                         실행 중인 모델과 LM Studio 기본 포함 모델은 지우지 않음

  shadow update [--check]                최신 버전으로 업데이트 (Homebrew 설치면 brew update && brew upgrade 실행)
  shadow version
`

// usageText fills in the package targets available on this OS.
func usageText() string {
	return strings.Replace(usage, "{{TARGETS}}", strings.Join(pkgs.CollectorNames(), " "), 1)
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stdin); err != nil {
		fmt.Fprintln(os.Stderr, "shadow:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer, in io.Reader) error {
	if len(args) == 0 {
		if isTerminal() {
			return tui.Run("")
		}
		return cmdPorts(nil, out) // piped: keep a plain-text default
	}
	if m, ok := modeOf(args[0]); ok {
		if err := platform.Check(m); err != nil {
			return err
		}
	}
	switch args[0] {
	case "tui", "ui":
		start := ""
		if len(args) > 1 {
			start = args[1]
		}
		return tui.Run(start)
	case "procs", "proc", "process", "ps":
		if len(args) > 1 && args[1] == "kill" {
			return cmdProcsKill(args[2:], out, in)
		}
		return cmdProcs(args[1:], out)
	case "ports", "port", "p":
		if len(args) > 1 && args[1] == "kill" {
			return cmdPortsKill(args[2:], out, in)
		}
		return cmdPorts(args[1:], out)
	case "models", "model", "m":
		if len(args) > 1 {
			switch args[1] {
			case "stop":
				return cmdModelsStop(args[2:], out, in)
			case "rm", "remove":
				return cmdModelsRm(args[2:], out, in)
			}
		}
		return cmdModels(args[1:], out)
	case "pkg", "pkgs":
		if len(args) > 1 {
			switch args[1] {
			case "rm", "remove":
				return cmdPkgRm(args[2:], out, in)
			case "clean":
				return cmdPkgClean(args[2:], out, in)
			}
		}
		return cmdPkg(args[1:], out)
	case "update", "upgrade":
		return cmdUpdate(args[1:], out)
	case "version", "--version", "-v":
		fmt.Fprintln(out, versionString())
		return nil
	case "help", "--help", "-h":
		fmt.Fprint(out, usageText())
		return nil
	default:
		fmt.Fprint(os.Stderr, usageText())
		return fmt.Errorf("알 수 없는 명령: %s", args[0])
	}
}

// modeOf maps a subcommand to its mode, for the per-OS support check.
func modeOf(cmd string) (platform.Mode, bool) {
	switch cmd {
	case "procs", "proc", "process", "ps":
		return platform.Procs, true
	case "ports", "port", "p":
		return platform.Ports, true
	case "models", "model", "m":
		return platform.Models, true
	case "pkg", "pkgs":
		return platform.Pkg, true
	}
	return "", false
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
	if err := platform.Check(platform.Ports); err != nil {
		return err
	}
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

// isTerminal: both stdin and stdout are terminals (the TUI needs keys and a screen).
func isTerminal() bool {
	for _, f := range []*os.File{os.Stdin, os.Stdout} {
		fi, err := f.Stat()
		if err != nil || fi.Mode()&os.ModeCharDevice == 0 {
			return false
		}
	}
	return true
}

// versionString: "shadow 0.5.0 (abc1234, 2026-12-01)". For plain `go build`
// without ldflags it falls back to the VCS info Go embeds in the binary.
func versionString() string {
	v, c, d := version, commit, date
	if bi, ok := debug.ReadBuildInfo(); ok && c == "" {
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				c = s.Value
			case "vcs.time":
				d = s.Value
			case "vcs.modified":
				if s.Value == "true" {
					v += "+dirty"
				}
			}
		}
	}
	if len(c) > 7 {
		c = c[:7]
	}
	if len(d) > 10 {
		d = d[:10]
	}
	out := "shadow " + strings.TrimPrefix(v, "v")
	if c != "" || d != "" {
		out += " (" + strings.Trim(c+", "+d, ", ") + ")"
	}
	return out
}
