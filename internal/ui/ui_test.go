package ui

import (
	"testing"
	"time"
)

func TestWidthTruncate(t *testing.T) {
	if Width("한글ab") != 6 {
		t.Errorf("Width = %d", Width("한글ab"))
	}
	if got := Truncate("한글프로젝트", 7); got != "한글프…" {
		t.Errorf("Truncate = %q", got)
	}
}

func TestFormat(t *testing.T) {
	if Bytes(512) != "512B" || Bytes(1536) != "1.5KB" || Bytes(134*1024*1024) != "134MB" {
		t.Errorf("Bytes: %s %s %s", Bytes(512), Bytes(1536), Bytes(134*1024*1024))
	}
	if Duration(26*time.Minute) != "26m" || Duration(3*time.Hour+5*time.Minute) != "3h05m" || Duration(50*time.Hour) != "2d02h" {
		t.Error("Duration")
	}
}
