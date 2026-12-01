package proc

import "errors"

// errNoSignals: stopping processes on Windows arrives with the processes/ports
// modes (DEV_PLAN Phase 7). Until then every stop path refuses.
var errNoSignals = errors.New("Windows에서는 아직 프로세스 종료를 지원하지 않습니다")

func Terminate(pid int) error { return errNoSignals }
func Continue(pid int) error  { return errNoSignals }
func Kill(pid int) error      { return errNoSignals }
func Alive(pid int) bool      { return false }
func IsZombie(pid int) bool   { return false }
