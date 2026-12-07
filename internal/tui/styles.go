package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/kalverra/good-vibes/internal/change"
)

// The shared visual system uses a quiet base: one default text color, two
// grays, and a single accent. Semantic colors are reserved for status and risk
// so a screen has somewhere to draw the eye.
var (
	colorText   = lipgloss.Color("#DCE3EC")
	colorSoft   = lipgloss.Color("#AEB7C4")
	colorMuted  = lipgloss.Color("#6C7684")
	colorAccent = lipgloss.Color("#5FAFFF")
	colorOk     = lipgloss.Color("#7FB37F")
	colorWarn   = lipgloss.Color("#D7B36A")
	colorFail   = lipgloss.Color("#D77A7A")
	colorLine   = lipgloss.Color("#343A43")
	colorCodeBg = lipgloss.Color("236")
	colorCodeFg = lipgloss.Color("252")
)

var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorText)

	subtleStyle = lipgloss.NewStyle().
			Foreground(colorMuted)

	labelStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorSoft)

	valueStyle = lipgloss.NewStyle().
			Foreground(colorText)

	selectedStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorAccent)

	accentStyle = lipgloss.NewStyle().
			Foreground(colorAccent)

	okStyle = lipgloss.NewStyle().
		Foreground(colorOk)

	failStyle = lipgloss.NewStyle().
			Foreground(colorFail)

	warnStyle = lipgloss.NewStyle().
			Foreground(colorWarn)

	hintKeyStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorSoft)

	hintStyle = lipgloss.NewStyle().
			Foreground(colorMuted)

	doneTextStyle = lipgloss.NewStyle().
			Foreground(colorMuted)

	activeTextStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorText)

	barStyle = lipgloss.NewStyle().
			Foreground(colorAccent)

	codeStyle = lipgloss.NewStyle().
			Background(colorCodeBg).
			Foreground(colorCodeFg)

	italicStyle = lipgloss.NewStyle().
			Italic(true).
			Foreground(colorSoft)

	// Stream labels stay quiet and uniform. Errors and passes carry the
	// semantic color; the tool verb itself should not compete with them.
	toolLabelStyle = lipgloss.NewStyle().
			Foreground(colorSoft)
)

// contentMaxWidth is the comfortable reading width for a single column. Wider
// terminals keep margins rather than stretching rows across the screen.
const contentMaxWidth = 88

// wideContentMaxWidth is the reading width for dense tables that need a little
// more room than a single prose column.
const wideContentMaxWidth = 96

// launchpadMaxWidth is the wide reading ceiling for the start screen. It is
// wider than a prose column so the change slug, full model names, and phase
// schedule columns stay intact on standard and wide terminals.
const launchpadMaxWidth = 140

// narrowLaunchpadWidth is the width below which the start screen drops
// secondary metadata (ratings and pair reasons) before shortening model names.
const narrowLaunchpadWidth = 80

// contentWidth caps a single-column layout at maxWidth and falls back to the
// terminal width when the terminal is narrower than the cap. A zero or negative
// maxWidth means the default reading width.
func contentWidth(termWidth, maxWidth int) int {
	if maxWidth <= 0 {
		maxWidth = contentMaxWidth
	}
	if termWidth <= 0 {
		return maxWidth
	}
	if termWidth < maxWidth {
		return termWidth
	}
	return maxWidth
}

// renderHeaderBar draws a title and a right-aligned meta line above one thin
// divider. It keeps both the title and the meta when they fit and truncates the
// title first when they do not.
func renderHeaderBar(title, meta string, width int) string {
	if width <= 0 {
		return ""
	}
	title = strings.TrimSpace(title)
	meta = strings.TrimSpace(meta)

	titleWidth := lipgloss.Width(title)
	metaWidth := lipgloss.Width(meta)
	switch {
	case meta == "":
		title = ansi.Truncate(title, width, "…")
	case titleWidth+metaWidth+2 <= width:
		// Both fit with at least two spaces between them.
	case metaWidth+4 <= width:
		title = ansi.Truncate(title, width-metaWidth-2, "…")
	default:
		meta = ""
		title = ansi.Truncate(title, width, "…")
	}

	left := titleStyle.Render(title)
	right := subtleStyle.Render(meta)
	line := left
	if meta != "" {
		line = left + strings.Repeat(" ", max(width-lipgloss.Width(left)-lipgloss.Width(right), 1)) + right
	}
	line = strings.TrimRight(line, " ")

	rule := subtleStyle.Render(strings.Repeat("─", width))
	return line + "\n" + rule
}

// renderFooterHints draws plain "key action" pairs separated by two spaces. It
// drops pairs that do not fit and clips a partial first pair with an ellipsis.
func renderFooterHints(pairs []KeyHelp, width int) string {
	if width <= 0 || len(pairs) == 0 {
		return ""
	}

	var b strings.Builder
	used := 0
	started := false
	for _, pair := range pairs {
		key := strings.TrimSpace(pair.Key)
		action := strings.TrimSpace(pair.Action)
		if key == "" {
			continue
		}

		piece := hintKeyStyle.Render(key)
		if action != "" {
			piece += hintStyle.Render(" " + action)
		}
		separator := ""
		extra := lipgloss.Width(piece)
		if started {
			separator = "  "
			extra += len(separator)
		}
		if used+extra > width {
			if !started {
				b.WriteString(ansi.Truncate(piece, width, "…"))
			}
			break
		}
		b.WriteString(separator)
		b.WriteString(piece)
		used += extra
		started = true
	}
	return b.String()
}

// riskStyle maps a risk level onto the shared palette. Low risk stays quiet so
// medium and high ratings are the only ones that draw attention.
func riskStyle(level change.Level) lipgloss.Style {
	switch level {
	case change.LevelMedium:
		return warnStyle
	case change.LevelHigh:
		return failStyle
	default:
		return subtleStyle
	}
}

// ratingBadge renders one complexity or risk badge ("c:med", "r:high"), colored
// by its risk tone.
func ratingBadge(prefix string, level change.Level) string {
	badge := level.Badge()
	if badge == "" {
		return ""
	}
	return riskStyle(level).Render(prefix + ":" + badge)
}

// ratingBadges renders compact complexity and risk badges (e.g. "c:med r:high").
func ratingBadges(r change.Ratings) string {
	var parts []string
	if b := ratingBadge("c", r.Complexity); b != "" {
		parts = append(parts, b)
	}
	if b := ratingBadge("r", r.Risk); b != "" {
		parts = append(parts, b)
	}
	return strings.Join(parts, " ")
}
