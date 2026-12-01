package ui

import "strings"

// BarBlock draws size bars (one cell each). BarTick stands for a value too
// small for one block; it differs per OS (bar_*.go).
const BarBlock = "█"

// Bar returns a bar of n blocks, or the tick when n is zero.
func Bar(n int) string {
	if n <= 0 {
		return BarTick
	}
	return strings.Repeat(BarBlock, n)
}
