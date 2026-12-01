package pkgs

import (
	"errors"
	"fmt"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procSHFileOperation = windows.NewLazySystemDLL("shell32.dll").NewProc("SHFileOperationW")

// shFileOpStruct is SHFILEOPSTRUCTW (natural alignment on 64-bit Windows).
type shFileOpStruct struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

const (
	foDelete           = 0x3
	fofSilent          = 0x4    // no progress window
	fofNoConfirmation  = 0x10   // shadow already asked
	fofAllowUndo       = 0x40   // to the Recycle Bin
	fofNoErrorUI       = 0x400  // errors come back as a return code
	fofWantNukeWarning = 0x4000 // but warn before anything would be deleted for good
)

// MoveToTrash sends p to the Recycle Bin (user decision, ARCHITECTURE D17-4).
// If it cannot be recycled (too big for the bin, a drive without one), Windows
// asks before deleting it permanently — it is never deleted silently.
func MoveToTrash(p string) error {
	abs, err := filepath.Abs(p)
	if err != nil {
		return err
	}
	if !exists(abs) {
		return fmt.Errorf("휴지통으로 이동 실패 (%s): 없는 경로", p)
	}
	from, err := windows.UTF16FromString(abs)
	if err != nil {
		return err
	}
	from = append(from, 0) // the list is double-NUL terminated
	op := shFileOpStruct{
		wFunc:  foDelete,
		pFrom:  &from[0],
		fFlags: fofAllowUndo | fofNoConfirmation | fofSilent | fofNoErrorUI | fofWantNukeWarning,
	}
	r, _, _ := procSHFileOperation.Call(uintptr(unsafe.Pointer(&op)))
	switch {
	case op.fAnyOperationsAborted != 0:
		return fmt.Errorf("휴지통으로 이동 취소됨 (%s)", p)
	case r != 0:
		return fmt.Errorf("휴지통으로 이동 실패 (%s): 오류 0x%X", p, r)
	case exists(abs):
		return errors.New("휴지통으로 이동 실패: 경로가 그대로 남아 있음 (" + p + ")")
	}
	return nil
}
