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
	colorSoft   = lipgloss.Color("#B8B8B8")
	colorText   = lipgloss.Color("#E4E4E4")
	colorLine   = lipgloss.Color("#3A3A3A")
	colorCodeBg = lipgloss.Color("236")
	colorCodeFg = lipgloss.Color("252")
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

	keyPillStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorText).
			Background(colorCodeBg).
			Padding(0, 1)

	doneTextStyle = lipgloss.NewStyle().
			Foreground(colorMuted)

	activeTextStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorText)

	barStyle = lipgloss.NewStyle().
			Foreground(colorCyan)

	codeStyle = lipgloss.NewStyle().
			Background(colorCodeBg).
			Foreground(colorCodeFg)

	italicStyle = lipgloss.NewStyle().
			Italic(true).
			Foreground(colorSoft)

	readBadgeStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorCyan)

	editBadgeStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorYellow)

	bashBadgeStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorGreen)
)
