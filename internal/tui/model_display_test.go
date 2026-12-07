package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/discover"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/pricing"
)

// namedModelCatalog attaches published human names to the test catalog. The
// claude provider names its bare ids, and fireworks names a full OpenCode path.
func namedModelCatalog(t *testing.T) Catalog {
	t.Helper()
	cfg := testConfig()
	cfg.Harness["opencode"] = config.HarnessConfig{Tiers: map[string]string{
		"mid": "fireworks-ai/accounts/fireworks/models/glm-5p3",
	}}
	prices, err := pricing.Parse(strings.NewReader(`{
		"anthropic": {"models": {
			"sonnet": {"name": "Claude Sonnet 4.5", "cost": {"input": 3, "output": 15}}
		}},
		"fireworks-ai": {"models": {
			"accounts/fireworks/models/glm-5p3": {
				"name": "GLM 5.3",
				"cost": {"input": 1.4, "output": 4.4}
			}
		}}
	}`))
	require.NoError(t, err)
	return NewCatalog(cfg, nil).WithPrices(prices)
}

func TestStyledRoleLabelUsesConcreteModelNames(t *testing.T) {
	t.Parallel()
	catalog := namedModelCatalog(t)

	tests := []struct {
		name string
		role orchestrate.Role
		want string
	}{
		{
			name: "known tier name",
			role: orchestrate.Role{Harness: "claude", Tier: "mid"},
			want: "claude · Claude Sonnet 4.5",
		},
		{
			name: "known exact id",
			role: orchestrate.Role{
				Harness: "opencode",
				Model:   "fireworks-ai/accounts/fireworks/models/glm-5p3",
			},
			want: "opencode · GLM 5.3",
		},
		{
			name: "unknown exact id",
			role: orchestrate.Role{
				Harness: "opencode",
				Model:   "fireworks-ai/accounts/fireworks/models/ember-1",
			},
			want: "opencode · fireworks-ai/ember-1",
		},
		{
			name: "tier without a published name",
			role: orchestrate.Role{Harness: "claude", Tier: "top"},
			want: "claude · opus",
		},
		{
			name: "harness default",
			role: orchestrate.Role{Harness: "claude"},
			want: "claude · default",
		},
		{
			name: "unresolved saved tier",
			role: orchestrate.Role{Harness: "claude", Tier: "gone"},
			want: "claude · model unavailable",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, test.want, plain(styledRoleLabel(test.role, catalog)))
		})
	}
}

func TestStyledRoleLabelShowsEffortLevels(t *testing.T) {
	t.Parallel()
	catalog := namedModelCatalog(t)

	tests := []struct {
		name string
		role orchestrate.Role
		want string
	}{
		{
			name: "tier and effort",
			role: orchestrate.Role{Harness: "claude", Tier: "mid", Effort: "high"},
			want: "claude · Claude Sonnet 4.5 · high",
		},
		{
			name: "harness default names its effort",
			role: orchestrate.Role{Harness: "claude", Effort: "medium"},
			want: "claude · medium",
		},
		{
			name: "harness default without effort",
			role: orchestrate.Role{Harness: "claude"},
			want: "claude · default",
		},
		{
			name: "unresolved tier keeps its effort",
			role: orchestrate.Role{Harness: "claude", Tier: "gone", Effort: "low"},
			want: "claude · model unavailable · low",
		},
		{
			name: "antigravity slug carries its own effort",
			role: orchestrate.Role{Harness: "agy", Model: "claude-sonnet-5-5-high", Effort: "high"},
			want: "agy · claude-sonnet-5-5-high",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, test.want, plain(styledRoleLabel(test.role, catalog)))
		})
	}
}

func TestRolePillsKeepPerRoleEffort(t *testing.T) {
	t.Parallel()
	form := &roleForm{opts: formOptions{catalog: namedModelCatalog(t)}}

	pills := plain(form.rolePills([]orchestrate.Role{
		{Harness: "claude", Tier: "mid", Effort: "medium"},
		{Harness: "claude", Tier: "mid", Effort: "high"},
	}))

	assert.Equal(t, "claude · Claude Sonnet 4.5 · medium + claude · Claude Sonnet 4.5 · high", pills)
}

func TestRolePillsUseConcreteNamesForMultipleReviewers(t *testing.T) {
	t.Parallel()
	form := &roleForm{opts: formOptions{catalog: namedModelCatalog(t)}}

	pills := plain(form.rolePills([]orchestrate.Role{
		{Harness: "claude", Tier: "mid"},
		{Harness: "opencode", Tier: "mid"},
	}))

	assert.Equal(t, "claude · Claude Sonnet 4.5 + opencode · GLM 5.3", pills)
	assert.NotContains(t, pills, "[mid]", "a compact summary carries no tier badge")
}

func TestModelMenuShowsConcreteNamesWithoutTierBadge(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Harness["opencode"] = config.HarnessConfig{Tiers: map[string]string{
		"mid": "fireworks-ai/accounts/fireworks/models/glm-5p3",
	}}
	catalog := NewCatalog(cfg, []discover.HarnessInfo{{
		Name:      "opencode",
		Installed: true,
		Models:    []string{"openai/unknown"},
	}}).WithPrices(namedModelCatalog(t).Prices())
	editor := newRoleEditor(catalog, orchestrate.Role{Harness: "opencode", Tier: "mid"}, 0, 100)
	editor.Update(tea.KeyPressMsg{Code: tea.KeyTab})

	view := plain(editor.View(100))
	assert.Contains(t, view, "GLM 5.3", "a configured favorite shows its published name")
	assert.Contains(t, view, "id fireworks-ai/accounts/fireworks/models/glm-5p3",
		"the exact id stays in its secondary location")
	assert.NotContains(t, view, "[mid]", "the menu never prints the tier alias")

	editor.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	view = plain(editor.View(100))
	assert.Contains(t, view, "unknown", "an unknown name falls back to a readable id")
	assert.Contains(t, view, "openai", "the provider gets its own column")
	assert.Contains(t, view, "id openai/unknown")
}

func TestRoleLabelsTruncateNarrowPanes(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Harness["claude"] = config.HarnessConfig{Tiers: map[string]string{
		"mid": "sonnet",
		"top": "opus",
	}}
	prices, err := pricing.Parse(strings.NewReader(`{
		"anthropic": {"models": {
			"sonnet": {"name": "Claude Sonnet 4.5 with an Extremely Long Published Display Name", "cost": {"input": 3, "output": 15}},
			"opus": {"name": "Claude Opus 4.5 with an Extremely Long Published Display Name", "cost": {"input": 3, "output": 15}}
		}}
	}`))
	require.NoError(t, err)
	catalog := NewCatalog(cfg, nil).WithPrices(prices)
	require.Equal(t, "Claude Opus 4.5 with an Extremely Long Published Display Name",
		catalog.NameFor("claude", "opus"))
	roles := orchestrate.Roles{
		Worker: orchestrate.Role{Harness: "claude", Tier: "mid"},
		Reviewers: []orchestrate.Role{
			{Harness: "claude", Tier: "top"},
			{Harness: "claude", Tier: "mid"},
		},
		MaxRounds: 3,
		Cadence:   config.CadencePhase,
	}
	start := planStart(1)
	start.Choices[1].Roles = roles
	form := newRoleForm(formOptions{
		catalog: catalog,
		change:  "rate-limit-api",
		mode:    "careful",
		start:   start,
		brief:   rosterBrief(),
	})

	assert.Contains(t, plain(form.launchpadReviewerValue(form.launchpadRoles())),
		"Claude Opus 4.5 with an Extremely Long Published Display Name")
	workspace := plain(form.View(60))
	assert.Contains(t, workspace, "…", "long concrete names are clipped, not wrapped")
	for line := range strings.SplitSeq(workspace, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 60, "no label overflows a narrow screen")
	}
}
