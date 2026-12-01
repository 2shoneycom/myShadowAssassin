// Package platform says which modes work on the running OS. macOS supports
// every mode; Windows support is added one mode at a time (DEV_PLAN Phase 7).
package platform

import (
	"fmt"
	"runtime"
)

// Mode is one of shadow's four modes.
type Mode string

const (
	Pkg    Mode = "pkg"
	Procs  Mode = "procs"
	Ports  Mode = "ports"
	Models Mode = "models"
)

var names = map[Mode]string{Pkg: "패키지", Procs: "프로세스", Ports: "포트", Models: "모델"}

// windows lists the modes already ported to Windows.
var windows = map[Mode]bool{Pkg: true, Ports: true, Procs: true, Models: true}

// Supported reports whether mode works on the running OS.
func Supported(m Mode) bool { return supportedOn(runtime.GOOS, m) }

func supportedOn(goos string, m Mode) bool {
	if goos == "windows" {
		return windows[m]
	}
	return true
}

// Check returns an error explaining that mode is not available on this OS yet.
func Check(m Mode) error { return checkOn(runtime.GOOS, m) }

func checkOn(goos string, m Mode) error {
	if supportedOn(goos, m) {
		return nil
	}
	return fmt.Errorf("%s 모드는 Windows에서 아직 지원하지 않습니다", names[m])
}
