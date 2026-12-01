//go:build !windows

package ports

import "os/exec"

// listenSockets lists listening TCP sockets with lsof.
func listenSockets() ([]socket, error) {
	// lsof exits 1 when nothing matches; treat output as authoritative.
	raw, err := exec.Command("lsof", "-nP", "-iTCP", "-sTCP:LISTEN", "-F", "pcn").Output()
	if err != nil && len(raw) == 0 {
		if _, ok := err.(*exec.ExitError); !ok {
			return nil, err
		}
	}
	return parseLsofListen(raw), nil
}
