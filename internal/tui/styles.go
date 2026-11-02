package tui

import "charm.land/lipgloss/v2"

// Palette shared by the picker and the dashboard.
var (
	colorPink   = lipgloss.Color("#F780E2")
	colorCyan   = lipgloss.Color("#00D7FF")
	colorGreen  = lipgloss.Color("#3AD900")
	colorRed    = lipgloss.Color("#FF5F5F")
	colorYellow = lipgloss.Color("#FFD75F")
	colorMuted  = lipgloss.Color("#6C6C6C")
	colorText   = lipgloss.Color("#E4E4E4")
	colorLine   = lipgloss.Color("#3A3A3A")
)

var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorPink)

	subtleStyle = lipgloss.NewStyle().
			Foreground(colorMuted)

	labelStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorCyan)

	valueStyle = lipgloss.NewStyle().
			Foreground(colorText)

	selectedStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorPink)

	focusStyle = lipgloss.NewStyle().
			Padding(0, 1).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorCyan)

	idleStyle = lipgloss.NewStyle().
			Padding(0, 1).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorLine)

	okStyle = lipgloss.NewStyle().
		Foreground(colorGreen)

	failStyle = lipgloss.NewStyle().
			Foreground(colorRed)

	warnStyle = lipgloss.NewStyle().
			Foreground(colorYellow)

	hintKeyStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorCyan)

	hintStyle = lipgloss.NewStyle().
			Foreground(colorMuted)

	barStyle = lipgloss.NewStyle().
			Foreground(colorCyan)
)
