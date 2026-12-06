package tui

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
)

func TestContentWidth(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		termWidth int
		maxWidth  int
		want      int
	}{
		{name: "wide terminal caps at reading width", termWidth: 180, maxWidth: 88, want: 88},
		{name: "exact cap passes through", termWidth: 88, maxWidth: 88, want: 88},
		{name: "narrow terminal uses full width", termWidth: 72, maxWidth: 88, want: 72},
		{name: "custom cap", termWidth: 140, maxWidth: 96, want: 96},
		{name: "unknown terminal width uses cap", termWidth: 0, maxWidth: 88, want: 88},
		{name: "zero max width uses default cap", termWidth: 120, maxWidth: 0, want: 88},
		{name: "negative inputs use the default cap", termWidth: -10, maxWidth: -88, want: 88},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, contentWidth(tt.termWidth, tt.maxWidth))
		})
	}
}

func TestRenderHeaderBarNarrowAndWide(t *testing.T) {
	t.Parallel()
	const (
		title = "Implement  rate-limit-api"
		meta  = "3/7 tasks · $1.20 · 12m"
	)
	for _, width := range []int{20, 40, 60, 88, 180} {
		t.Run(fmt.Sprintf("width_%d", width), func(t *testing.T) {
			t.Parallel()
			out := renderHeaderBar(title, meta, width)
			lines := strings.Split(out, "\n")
			require.Len(t, lines, 2, "header is one title line plus one divider")

			assert.LessOrEqual(t, lipgloss.Width(lines[0]), width, "title line fits")
			assert.Equal(t, width, lipgloss.Width(lines[1]), "divider spans the full width")
			assert.Equal(t, strings.Repeat("─", width), ansi.Strip(lines[1]))
			assert.NotEmpty(t, ansi.Strip(lines[0]))

			plain := ansi.Strip(lines[0])
			if width >= lipgloss.Width(title)+lipgloss.Width(meta)+2 {
				assert.Contains(t, plain, title)
				assert.Contains(t, plain, meta)
			}
			if width >= lipgloss.Width(meta)+4 {
				assert.Contains(t, plain, meta, "meta survives while there is room for it")
			}
		})
	}
}

func TestRenderHeaderBarZeroWidth(t *testing.T) {
	t.Parallel()
	assert.Empty(t, renderHeaderBar("Implement", "1/3 tasks", 0))
}

func TestRenderFooterHintsNarrowAndWide(t *testing.T) {
	t.Parallel()
	pairs := []KeyHelp{
		{Key: "enter", Action: "Start"},
		{Key: "w", Action: "worker"},
		{Key: "r", Action: "reviewer"},
		{Key: "p", Action: "phases"},
		{Key: "esc", Action: "cancel"},
	}

	t.Run("wide keeps every pair", func(t *testing.T) {
		t.Parallel()
		out := renderFooterHints(pairs, 100)
		assert.NotContains(t, out, "\n")
		assert.LessOrEqual(t, lipgloss.Width(out), 100)
		assert.Equal(t, "enter Start  w worker  r reviewer  p phases  esc cancel", ansi.Strip(out))
	})

	t.Run("narrow clips to width", func(t *testing.T) {
		t.Parallel()
		out := renderFooterHints(pairs, 24)
		assert.NotEmpty(t, out)
		assert.NotContains(t, out, "\n")
		assert.LessOrEqual(t, lipgloss.Width(out), 24)
		assert.Contains(t, ansi.Strip(out), "enter")
		assert.NotContains(t, ansi.Strip(out), "esc cancel")
	})

	t.Run("zero width is empty", func(t *testing.T) {
		t.Parallel()
		assert.Empty(t, renderFooterHints(pairs, 0))
	})

	t.Run("no pairs is empty", func(t *testing.T) {
		t.Parallel()
		assert.Empty(t, renderFooterHints(nil, 80))
	})
}

func TestRiskStyle(t *testing.T) {
	t.Parallel()
	assert.Equal(t, subtleStyle, riskStyle(change.LevelLow), "low risk stays quiet")
	assert.Equal(t, subtleStyle, riskStyle(""), "unrated risk stays quiet")
	assert.Equal(t, warnStyle, riskStyle(change.LevelMedium))
	assert.Equal(t, failStyle, riskStyle(change.LevelHigh))
}

func TestRiskBadge(t *testing.T) {
	t.Parallel()
	assert.Empty(t, riskBadge(""))
	assert.Equal(t, subtleStyle.Render("r:low"), riskBadge(change.LevelLow))
	assert.Equal(t, warnStyle.Render("r:med"), riskBadge(change.LevelMedium))
	assert.Equal(t, failStyle.Render("r:high"), riskBadge(change.LevelHigh))
}

func TestStatusStyle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		status string
		want   lipgloss.Style
	}{
		{status: "pass", want: okStyle},
		{status: "PASSED", want: okStyle},
		{status: "done", want: okStyle},
		{status: "hold", want: warnStyle},
		{status: "running", want: accentStyle},
		{status: "waiting", want: subtleStyle},
		{status: "failed", want: failStyle},
		{status: "stopped", want: failStyle},
		{status: "unknown", want: subtleStyle},
		{status: "", want: subtleStyle},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, statusStyle(tt.status), "status %q", tt.status)
	}
}

func TestStatusBadge(t *testing.T) {
	t.Parallel()
	assert.Empty(t, statusBadge("   "))
	assert.Equal(t, okStyle.Render("pass"), statusBadge(" pass "))
	assert.Equal(t, warnStyle.Render("hold"), statusBadge("hold"))
	assert.Equal(t, failStyle.Render("failed"), statusBadge("failed"))
	assert.Equal(t, subtleStyle.Render("queued"), statusBadge("queued"))
}
