//go:build !windows

package pkgs

import (
	"path/filepath"
	"testing"
)

func TestCaskApps(t *testing.T) {
	p := filepath.Join(t.TempDir(), "r.json")
	mkfile(t, p, `{"uninstall_artifacts":[{"app":["LibreOffice.app"]},{"binary":["/x/gengal"]},{"zap":[{"trash":"~/x"}]}]}`)
	if got := caskApps(p); len(got) != 1 || got[0] != "LibreOffice.app" {
		t.Errorf("got %v", got)
	}
}

func TestSimImagesAndRuntimeLabel(t *testing.T) {
	text := `{
  "images" => [
    0 => {
      "path" => {
        "relative" => "file:///Library/Developer/CoreSimulator/Images/060E.dmg"
      }
      "runtimeInfo" => {
        "build" => "21A342"
        "bundleIdentifier" => "com.apple.CoreSimulator.SimRuntime.iOS-17-0"
      }
      "sourceURL" => {
        "relative" => "file:///Library/Developer/CoreSimulator/Cryptex/Images/Inbox/4B05.dmg"
      }
    }
  ]
}`
	imgs := parseSimImages(text)
	if len(imgs) != 1 || imgs[0].path != "/Library/Developer/CoreSimulator/Images/060E.dmg" || imgs[0].build != "21A342" {
		t.Fatalf("got %+v", imgs)
	}
	if l := runtimeLabel(imgs[0].bundleID); l != "iOS 17.0" {
		t.Errorf("label = %q", l)
	}
	if l := runtimeLabel("com.apple.CoreSimulator.SimRuntime.watchOS-10-2"); l != "watchOS 10.2" {
		t.Errorf("label = %q", l)
	}
}
