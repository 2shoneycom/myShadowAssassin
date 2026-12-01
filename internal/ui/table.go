package ui

import (
	"io"
	"os"
	"strings"
	"unicode/utf8"
)

// Color codes (ANSI). Applied only when color output is enabled.
const (
	Reset  = "\x1b[0m"
	Bold   = "\x1b[1m"
	Dim    = "\x1b[2m"
	Red    = "\x1b[31m"
	Green  = "\x1b[32m"
	Yellow = "\x1b[33m"
	Blue   = "\x1b[34m"
	Cyan   = "\x1b[36m"
)

// ColorEnabled reports whether stdout is a terminal and NO_COLOR is unset.
func ColorEnabled() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

// Cell is a table cell with an optional ANSI style.
type Cell struct {
	Text  string
	Style string
}

// Table renders aligned columns, accounting for wide (CJK) characters.
type Table struct {
	Header   []string
	Rows     [][]Cell
	MaxWidth []int // optional per-column max width (0 = unlimited)
	Color    bool
}

func (t *Table) Add(cells ...Cell) { t.Rows = append(t.Rows, cells) }

func (t *Table) Render(w io.Writer) {
	n := len(t.Header)
	widths := make([]int, n)
	for i, h := range t.Header {
		widths[i] = Width(h)
	}
	for _, r := range t.Rows {
		for i := 0; i < n && i < len(r); i++ {
			if cw := Width(t.cellText(i, r[i].Text)); cw > widths[i] {
				widths[i] = cw
			}
		}
	}

	var b strings.Builder
	for i, h := range t.Header {
		t.writeCell(&b, h, Bold, widths[i], i == n-1)
	}
	b.WriteByte('\n')
	for _, r := range t.Rows {
		for i := 0; i < n; i++ {
			var c Cell
			if i < len(r) {
				c = r[i]
			}
			t.writeCell(&b, t.cellText(i, c.Text), c.Style, widths[i], i == n-1)
		}
		b.WriteByte('\n')
	}
	io.WriteString(w, b.String())
}

func (t *Table) cellText(col int, s string) string {
	if col < len(t.MaxWidth) && t.MaxWidth[col] > 0 {
		return Truncate(s, t.MaxWidth[col])
	}
	return s
}

func (t *Table) writeCell(b *strings.Builder, s, style string, width int, last bool) {
	if t.Color && style != "" {
		b.WriteString(style)
		b.WriteString(s)
		b.WriteString(Reset)
	} else {
		b.WriteString(s)
	}
	if !last {
		b.WriteString(strings.Repeat(" ", width-Width(s)+2))
	}
}

// Width returns the display width of s in terminal columns.
func Width(s string) int {
	w := 0
	for _, r := range s {
		w += runeWidth(r)
	}
	return w
}

// Pad truncates/pads s to exactly w display columns.
func Pad(s string, w int) string {
	s = Truncate(s, w)
	return s + strings.Repeat(" ", w-Width(s))
}

// Truncate shortens s to at most max columns, ending with "…" when cut.
func Truncate(s string, max int) string {
	if Width(s) <= max {
		return s
	}
	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := runeWidth(r)
		if w+rw > max-1 {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	b.WriteString("…")
	return b.String()
}

func runeWidth(r rune) int {
	if r == utf8.RuneError || r < 0x20 {
		return 0
	}
	// Wide ranges: Hangul, CJK, fullwidth forms, common emoji.
	switch {
	case r >= 0x1100 && r <= 0x115F,
		r >= 0x2E80 && r <= 0xA4CF,
		r >= 0xAC00 && r <= 0xD7A3,
		r >= 0xF900 && r <= 0xFAFF,
		r >= 0xFE30 && r <= 0xFE4F,
		r >= 0xFF00 && r <= 0xFF60,
		r >= 0xFFE0 && r <= 0xFFE6,
		r >= 0x1F300 && r <= 0x1FAFF,
		r >= 0x20000 && r <= 0x3FFFD:
		return 2
	}
	return 1
}
