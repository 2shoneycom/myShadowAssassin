package platform

import "testing"

func TestSupportedOn(t *testing.T) {
	for _, m := range []Mode{Pkg, Procs, Ports, Models} {
		if !supportedOn("darwin", m) {
			t.Errorf("darwin %s: want supported", m)
		}
		if checkOn("darwin", m) != nil {
			t.Errorf("darwin %s: want no error", m)
		}
		if supportedOn("windows", m) != windows[m] {
			t.Errorf("windows %s: want %v", m, windows[m])
		}
		if err := checkOn("windows", m); (err == nil) != windows[m] {
			t.Errorf("windows %s: error %v", m, err)
		}
	}
}
