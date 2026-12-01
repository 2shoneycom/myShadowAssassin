//go:build !windows

package ports

import "strings"

const (
	foldCase       = false
	homePrivateDir = "Library"
)

// ps joins argv with spaces, unquoted.
func splitArgs(s string) []string { return strings.Fields(s) }
