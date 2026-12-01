//go:build !windows

package ports

import "strings"

const (
	foldCase       = false
	homePrivateDir = "Library"
	argv0Optional  = false // argv[0] is always there (a login shell's is "-zsh")
)

// ps joins argv with spaces, unquoted.
func splitArgs(s string) []string { return strings.Fields(s) }
