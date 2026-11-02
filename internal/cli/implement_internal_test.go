package cli

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/tui"
)

// styleNames lists the names in order.
func styleNames(styles []tui.StyleChoice) []string {
	names := make([]string, 0, len(styles))
	for _, style := range styles {
		names = append(names, style.Name)
	}
	return names
}

func TestStartChoicesIncludesSingleAndModes(t *testing.T) {
	t.Parallel()
	cfg := config.Config{DefaultHarness: "claude"}

	styles, initial, err := startChoices(cfg, "", implementFlags{})
	require.NoError(t, err)

	assert.Equal(t, tui.StyleSingle, initial.Style)
	assert.Equal(t, "claude", initial.Roles.Worker.Harness)
	names := styleNames(styles)
	assert.Contains(t, names, tui.StyleSingle)
	assert.Contains(t, names, "balanced")
	assert.Contains(t, names, "extreme")
}

func TestStartChoicesAppliesModeFlags(t *testing.T) {
	t.Parallel()
	cfg := config.Config{DefaultHarness: "claude"}
	flags := implementFlags{
		worker:    "claude@opus",
		reviewers: []string{"opencode:mid"},
	}

	styles, initial, err := startChoices(cfg, "balanced", flags)
	require.NoError(t, err)

	assert.Equal(t, "balanced", initial.Style)
	assert.Equal(t, orchestrate.Role{Harness: "claude", Model: "opus"}, initial.Roles.Worker)
	assert.Equal(t, []orchestrate.Role{{Harness: "opencode", Tier: "mid"}}, initial.Roles.Reviewers)
	assert.NotContains(t, styleNames(styles), tui.StyleSingle,
		"role and ui flags rule out a single session")
}

func TestStartChoicesCustomMode(t *testing.T) {
	t.Parallel()
	cfg := config.Config{
		DefaultHarness: "claude",
		Implement: config.ImplementConfig{
			Modes: map[string]config.ModeConfig{
				"review-heavy": {Extends: "balanced", MaxRounds: 5},
			},
		},
	}

	styles, initial, err := startChoices(cfg, "review-heavy", implementFlags{})
	require.NoError(t, err)

	assert.Equal(t, "review-heavy", initial.Style)
	assert.Equal(t, 5, initial.Roles.MaxRounds)
	assert.Contains(t, styleNames(styles), "review-heavy")
}

func TestDefaultSelectionMode(t *testing.T) {
	t.Parallel()
	cfg := config.Config{DefaultHarness: "claude"}

	selection, err := defaultSelection(cfg, "balanced", implementFlags{})
	require.NoError(t, err)

	assert.Equal(t, "balanced", selection.Style)
	assert.Equal(t, orchestrate.Role{Harness: "claude", Tier: "mid"}, selection.Roles.Worker)
	assert.Equal(t, []orchestrate.Role{{Harness: "claude", Tier: "top"}}, selection.Roles.Reviewers)
	assert.Equal(t, 3, selection.Roles.MaxRounds)
}

func TestStartChoicesNeedsHarness(t *testing.T) {
	t.Parallel()

	_, _, err := startChoices(config.Config{}, "", implementFlags{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no harness selected")
}
