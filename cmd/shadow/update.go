package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/2shoneycom/myShadowAssassin/internal/update"
)

// shadow update [--check] — upgrade to the latest release with the same tool
// that installed shadow. Only Homebrew installs are upgraded automatically;
// for go install / source builds the right command is shown instead.
func cmdUpdate(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	checkOnly := fs.Bool("check", false, "only check whether a newer version exists")
	if _, err := parseFlags(fs, args); err != nil {
		return err
	}

	fmt.Fprintf(out, "현재 버전: %s\n", versionString())
	rel, err := update.Latest(context.Background())
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "최신 릴리스: %s  (%s)\n", rel.Tag, rel.URL)

	cmp, comparable := update.Compare(version, rel.Tag)
	switch {
	case comparable && cmp >= 0:
		fmt.Fprintln(out, "이미 최신 버전입니다.")
		return nil
	case !comparable:
		fmt.Fprintf(out, "현재 버전(%s)은 릴리스 빌드가 아니라 비교할 수 없습니다.\n", version)
	}
	if *checkOnly {
		fmt.Fprintln(out, "업데이트하려면: shadow update")
		return nil
	}

	exe, _ := os.Executable()
	switch update.Detect(exe) {
	case update.MethodBrew:
		brew := update.BrewPath(exe)
		// `brew update` first: without it Homebrew may still see the old cask
		// version from its last tap fetch and report nothing to upgrade.
		for _, step := range [][]string{{"update"}, {"upgrade", "--cask", update.CaskName}} {
			fmt.Fprintf(out, "\n$ brew %s\n", joinArgs(step))
			cmd := exec.Command(brew, step...)
			cmd.Stdout, cmd.Stderr = out, out
			if err := cmd.Run(); err != nil {
				return fmt.Errorf("brew %s 실패: %w", joinArgs(step), err)
			}
		}
		// Report the version of the freshly installed binary. Ask through the
		// <prefix>/bin/shadow link: the old Caskroom version dir (our own exe
		// path) is removed by the upgrade.
		link := filepath.Join(filepath.Dir(brew), "shadow")
		if v, err := exec.Command(link, "version").Output(); err == nil {
			fmt.Fprintf(out, "\n✓ 업데이트 완료: %s", v)
		} else {
			fmt.Fprintln(out, "\n✓ 업데이트 완료 — shadow version 으로 확인하세요")
		}
		return nil
	case update.MethodScoop:
		// `scoop update` (the buckets) first, like `brew update`. Scoop installs
		// the new version in its own folder and repoints "current", so the
		// running exe is not overwritten.
		for _, step := range [][]string{{"update"}, {"update", update.ScoopApp}} {
			fmt.Fprintf(out, "\n$ scoop %s\n", joinArgs(step))
			cmd := exec.Command("scoop", step...)
			cmd.Stdout, cmd.Stderr = out, out
			if err := cmd.Run(); err != nil {
				return fmt.Errorf("scoop %s 실패: %w", joinArgs(step), err)
			}
		}
		if v, err := exec.Command("shadow", "version").Output(); err == nil { // through Scoop's shim
			fmt.Fprintf(out, "\n✓ 업데이트 완료: %s", v)
		} else {
			fmt.Fprintln(out, "\n✓ 업데이트 완료 — shadow version 으로 확인하세요")
		}
		return nil
	case update.MethodGoInstall:
		fmt.Fprintln(out, "\ngo install 로 설치되어 있습니다. 다음으로 업데이트하세요:")
		fmt.Fprintf(out, "  go install github.com/%s/cmd/shadow@latest\n", update.Repo)
	default:
		if runtime.GOOS == "windows" {
			fmt.Fprintf(out, "\n이 실행 파일(%s)은 Scoop으로 설치된 것이 아닙니다.\n", exe)
			fmt.Fprintln(out, "Scoop으로 설치하면 이후 shadow update 로 자동 업데이트됩니다:")
			fmt.Fprintf(out, "  scoop bucket add %s %s\n  scoop install %s\n", update.ScoopBucket, update.ScoopBucketURL, update.ScoopApp)
			fmt.Fprintln(out, "소스에서 빌드했다면: git pull 후 go build -o bin\\shadow.exe ./cmd/shadow")
			return nil
		}
		fmt.Fprintf(out, "\n이 실행 파일(%s)은 Homebrew로 설치된 것이 아닙니다.\n", exe)
		fmt.Fprintln(out, "Homebrew로 설치하면 이후 shadow update 로 자동 업데이트됩니다:")
		fmt.Fprintf(out, "  brew install %s\n", update.TapCask)
		fmt.Fprintln(out, "소스에서 빌드했다면: git pull && make install")
	}
	return nil
}

func joinArgs(a []string) string { return strings.Join(a, " ") }
