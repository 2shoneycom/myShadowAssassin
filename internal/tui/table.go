package tui

import (
	"sort"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/2shoneycom/myShadowAssassin/internal/ui"
)

// row is one line of a list. cells are plain text; styles (optional, same
// length) color each cell. data points at the underlying object.
type row struct {
	cells  []string
	styles []lipgloss.Style
	data   any
	search string // lowercased text used by the filter
}

// column describes a table column.
type column struct {
	title string
	max   int  // max width (0 = natural)
	right bool // right-align (sizes, numbers)
	flex  bool // takes the remaining width
}

// sortOpt is a named ordering of rows.
type sortOpt struct {
	name string
	less func(a, b row) bool
}

// list is a filterable, sortable, scrollable table.
type list struct {
	cols    []column
	all     []row
	rows    []row // after filter + sort
	cursor  int
	offset  int
	filter  string
	sorts   []sortOpt
	sortIdx int
}

func (l *list) setRows(rows []row) {
	var key any
	if sel := l.selected(); sel != nil {
		key = sel.data
	}
	for i := range rows {
		rows[i].search = strings.ToLower(strings.Join(rows[i].cells, " "))
	}
	l.all = rows
	l.apply()
	// Keep the cursor on the same object after a refresh when possible.
	if key != nil {
		for i, r := range l.rows {
			if sameData(r.data, key) {
				l.cursor = i
				break
			}
		}
	}
	l.clamp()
}

func (l *list) apply() {
	f := strings.ToLower(strings.TrimSpace(l.filter))
	l.rows = l.rows[:0]
	for _, r := range l.all {
		if f == "" || matchAll(r.search, f) {
			l.rows = append(l.rows, r)
		}
	}
	if len(l.sorts) > 0 {
		s := l.sorts[l.sortIdx%len(l.sorts)]
		sort.SliceStable(l.rows, func(i, j int) bool { return s.less(l.rows[i], l.rows[j]) })
	}
	l.clamp()
}

func matchAll(hay, query string) bool {
	for _, w := range strings.Fields(query) {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	return true
}

func (l *list) clamp() {
	if l.cursor >= len(l.rows) {
		l.cursor = len(l.rows) - 1
	}
	if l.cursor < 0 {
		l.cursor = 0
	}
}

func (l *list) move(d, height int) {
	l.cursor += d
	l.clamp()
	l.scroll(height)
}

func (l *list) scroll(height int) {
	if height < 1 {
		height = 1
	}
	if l.cursor < l.offset {
		l.offset = l.cursor
	}
	if l.cursor >= l.offset+height {
		l.offset = l.cursor - height + 1
	}
	if l.offset < 0 {
		l.offset = 0
	}
}

func (l *list) selected() *row {
	if l.cursor < 0 || l.cursor >= len(l.rows) {
		return nil
	}
	return &l.rows[l.cursor]
}

func (l *list) sortName() string {
	if len(l.sorts) == 0 {
		return ""
	}
	return l.sorts[l.sortIdx%len(l.sorts)].name
}

// render draws the header and the visible rows within width × height.
func (l *list) render(width, height int) string {
	n := len(l.cols)
	widths := make([]int, n)
	for i, c := range l.cols {
		widths[i] = ui.Width(c.title)
	}
	for _, r := range l.all {
		for i := 0; i < n && i < len(r.cells); i++ {
			if w := ui.Width(r.cells[i]); w > widths[i] {
				widths[i] = w
			}
		}
	}
	used := 0
	flex := -1
	for i, c := range l.cols {
		if c.max > 0 && widths[i] > c.max {
			widths[i] = c.max
		}
		if c.flex {
			flex = i
			continue
		}
		used += widths[i] + 2
	}
	if flex >= 0 {
		widths[flex] = width - used - 2
		if widths[flex] < 8 {
			widths[flex] = 8
		}
	}

	var b strings.Builder
	header := make([]string, n)
	for i, c := range l.cols {
		header[i] = cellText(c.title, widths[i], c.right)
	}
	b.WriteString(stHeader.Render(clip(strings.Join(header, "  "), width)))
	b.WriteByte('\n')

	l.scroll(height)
	end := l.offset + height
	if end > len(l.rows) {
		end = len(l.rows)
	}
	for idx := l.offset; idx < end; idx++ {
		r := l.rows[idx]
		parts := make([]string, n)
		for i := 0; i < n; i++ {
			text := ""
			if i < len(r.cells) {
				text = r.cells[i]
			}
			text = cellText(text, widths[i], l.cols[i].right)
			if idx != l.cursor && i < len(r.styles) {
				text = r.styles[i].Render(text)
			}
			parts[i] = text
		}
		line := strings.Join(parts, "  ")
		if idx == l.cursor {
			line = cursorLine(clip(line, width))
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	for i := end - l.offset; i < height; i++ {
		b.WriteByte('\n')
	}
	return b.String()
}

// cursorLine highlights the selected row (reverse video), except a size bar:
// "█" fills its cell with the text color, so reversed it would turn into a
// hole of background color. The bar is left un-reversed and stays solid.
func cursorLine(s string) string {
	i := strings.Index(s, ui.BarBlock)
	if i < 0 {
		i = strings.Index(s, ui.BarTick)
	}
	if i < 0 {
		return stCursor.Render(s)
	}
	j := i
	for {
		switch {
		case strings.HasPrefix(s[j:], ui.BarBlock):
			j += len(ui.BarBlock)
			continue
		case strings.HasPrefix(s[j:], ui.BarTick):
			j += len(ui.BarTick)
			continue
		}
		break
	}
	return stCursor.Render(s[:i]) + s[i:j] + stCursor.Render(s[j:])
}

func cellText(s string, w int, right bool) string {
	s = ui.Truncate(s, w)
	pad := strings.Repeat(" ", max(0, w-ui.Width(s)))
	if right {
		return pad + s
	}
	return s + pad
}

func clip(s string, w int) string {
	if ui.Width(s) <= w {
		return s + strings.Repeat(" ", w-ui.Width(s))
	}
	return ui.Truncate(s, w)
}

func sameData(a, b any) bool {
	switch x := a.(type) {
	case keyed:
		y, ok := b.(keyed)
		return ok && x.key() == y.key()
	}
	return false
}

// keyed lets rows keep the cursor across refreshes.
type keyed interface{ key() string }
