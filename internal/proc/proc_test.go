package proc

import (
	"os"
	"testing"
	"time"
)

func TestParseEtime(t *testing.T) {
	cases := map[string]time.Duration{
		"22:49":       22*time.Minute + 49*time.Second,
		"01:02:03":    time.Hour + 2*time.Minute + 3*time.Second,
		"06-16:10:48": 6*24*time.Hour + 16*time.Hour + 10*time.Minute + 48*time.Second,
	}
	for in, want := range cases {
		if got, err := ParseEtime(in); err != nil || got != want {
			t.Errorf("ParseEtime(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	if _, err := ParseEtime("bogus"); err == nil {
		t.Error("expected error")
	}
}

func TestParsePSLineWithSpaces(t *testing.T) {
	info, ok := parsePSLine("  640     1  18648 18-19:01:02 /System/Library/CoreServices/Control Center.app/Contents/MacOS/Control Center")
	if !ok || info.PID != 640 || info.RSS != 18648*1024 || info.Exe != "/System/Library/CoreServices/Control Center.app/Contents/MacOS/Control Center" {
		t.Errorf("got %+v ok=%v", info, ok)
	}
}

func TestLookupSelf(t *testing.T) {
	pid := os.Getpid()
	m, err := Lookup([]int{pid, 999999, 0})
	if err != nil {
		t.Fatal(err)
	}
	info := m[pid]
	if info == nil || info.Cwd == "" || info.Args == "" {
		t.Fatalf("self lookup incomplete: %+v", info)
	}
	if _, ok := m[999999]; ok {
		t.Error("nonexistent pid should be omitted")
	}
}
