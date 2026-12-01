package tui

import "charm.land/lipgloss/v2"

// ANSI 16-color palette so the TUI follows the user's terminal theme
// (light or dark) instead of hard-coding RGB values.
var (
	cAccent = lipgloss.Color("6") // cyan
	cGreen  = lipgloss.Color("2")
	cYellow = lipgloss.Color("3")
	cRed    = lipgloss.Color("1")
	cBlue   = lipgloss.Color("4")
	cDim    = lipgloss.Color("8") // bright black / gray

	stPlain  = lipgloss.NewStyle()
	stDim    = lipgloss.NewStyle().Foreground(cDim)
	stAccent = lipgloss.NewStyle().Foreground(cAccent)
	stGreen  = lipgloss.NewStyle().Foreground(cGreen)
	stYellow = lipgloss.NewStyle().Foreground(cYellow)
	stRed    = lipgloss.NewStyle().Foreground(cRed)
	stBlue   = lipgloss.NewStyle().Foreground(cBlue)

	stHeader = lipgloss.NewStyle().Bold(true)
	stCursor = lipgloss.NewStyle().Reverse(true)
	stTitle  = lipgloss.NewStyle().Bold(true).Reverse(true)
	stTabOn  = lipgloss.NewStyle().Bold(true).Foreground(cAccent).Underline(true)
	stTabOff = lipgloss.NewStyle().Foreground(cDim)
	stRule   = lipgloss.NewStyle().Foreground(cDim)
	stBox    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cAccent).Padding(0, 1)
)

func kindStyle(kind string) lipgloss.Style {
	switch kind {
	case "dev", "cache":
		return stGreen
	case "service", "image", "container", "volume":
		return stYellow
	case "docker", "runtime":
		return stBlue
	case "deps", "build":
		return stAccent
	}
	return stDim
}

func bindStyle(bind string) lipgloss.Style {
	if bind == "all" {
		return stYellow
	}
	return stDim
}
