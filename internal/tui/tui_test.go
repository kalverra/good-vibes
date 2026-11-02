package tui

import (
	"errors"
	"fmt"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/discover"
	"github.com/kalverra/good-vibes/internal/implement"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/pricing"
	"github.com/kalverra/good-vibes/internal/quality"
)

// testConfig is a small config with two harnesses and tiers.
func testConfig() config.Config {
	return config.Config{
		DefaultHarness: "claude",
		Harness: map[string]config.HarnessConfig{
			"claude": {
				Tiers: map[string]string{"mid": "sonnet", "top": "opus"},
			},
			"opencode": {
				Tiers: map[string]string{"mid": "gpt-5"},
			},
		},
	}
}

// testCatalog builds a small catalog with two harnesses.
func testCatalog() Catalog {
	return NewCatalog(testConfig(), nil)
}

// testRoles is a starting lineup for the picker.
func testRoles() orchestrate.Roles {
	return orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
		MaxRounds: 3,
	}
}

// press builds one key event.
func press(code rune, text string) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code, Text: text}
}

// enter is the enter key event.
func enter() tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: tea.KeyEnter}
}

// plain strips ANSI styling so a test can look for text across style changes.
func plain(view string) string {
	return ansi.Strip(view)
}

func TestRoleFormAddsAndRemovesReviewers(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog:    testCatalog(),
		initial:    testRoles(),
		change:     "rate-limit-api",
		mode:       "balanced",
		phaseLabel: "choose the starting lineup",
		maxRounds:  3,
	})

	form.Update(press('a', "a"))
	assert.Len(t, form.roles.Reviewers, 2)
	assert.Equal(t, 2, form.cursor, "the new reviewer is selected")

	form.Update(press('d', "d"))
	assert.Len(t, form.roles.Reviewers, 1)

	form.Update(press('s', "s"))
	require.True(t, form.finished)
	require.NotNil(t, form.result)
	assert.Equal(t, testRoles().Worker, form.result.Worker)
	assert.Len(t, form.result.Reviewers, 1)
}

func TestRoleFormShowsPlanAndChangesStyle(t *testing.T) {
	t.Parallel()
	brief := &implement.Brief{
		Phase: change.Phase{
			Name:   "Phase 2: API",
			Number: 2,
			Tasks: []change.Task{
				{Text: "Add the limit middleware", Line: 10},
				{Text: "Test the limit middleware", Line: 11},
			},
		},
		Next: change.Task{Text: "Add the limit middleware", Line: 10},
		Handoff: &change.Handoff{
			Name: "phase-1.md",
			Body: "Storage landed.\n\nMore notes for the next phase.\n",
		},
		Done:  1,
		Total: 3,
	}
	styles := []StyleChoice{
		{
			Name:  StyleSingle,
			Label: "single session",
			Roles: orchestrate.Roles{Worker: orchestrate.Role{Harness: "claude"}, MaxRounds: 3},
		},
		{Name: "balanced", Label: "balanced", Roles: testRoles()},
	}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		initial: testRoles(),
		change:  "rate-limit-api",
		mode:    "balanced",
		style:   "balanced",
		styles:  styles,
		brief:   brief,
	})

	view := form.View(100)
	assert.Contains(t, view, "Plan")
	assert.Contains(t, view, "Phase 2: API")
	assert.Contains(t, view, "1/3 tasks")
	assert.Contains(t, view, "Add the limit middleware")
	assert.Contains(t, plain(view), "next [ ] Add the limit middleware")
	assert.NotContains(t, plain(view), "▸ [ ]", "the plan is read-only and has no cursor")
	assert.Contains(t, view, "Handoff: phase-1.md")
	assert.Contains(t, view, "Storage landed.")
	assert.Contains(t, view, "Run")
	assert.Contains(t, view, "balanced")

	// Left moves to the single session style and drops reviewers.
	form.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	assert.Equal(t, StyleSingle, form.styleName())
	assert.True(t, form.single())
	assert.Empty(t, form.roles.Reviewers)
	view = form.View(100)
	assert.Contains(t, view, "Harness")
	assert.NotContains(t, view, "Reviewers")
	assert.NotContains(t, view, "+ add reviewer")

	// Right returns to the mode and reloads its lineup.
	form.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	assert.Equal(t, "balanced", form.styleName())
	assert.Len(t, form.roles.Reviewers, 1)

	form.Update(press('s', "s"))
	require.True(t, form.finished)
	require.NotNil(t, form.result)
	assert.Equal(t, testRoles().Worker, form.result.Worker)
	assert.Len(t, form.result.Reviewers, 1)
}

func TestRoleFormPreviewWithoutHandoff(t *testing.T) {
	t.Parallel()
	brief := &implement.Brief{
		Phase: change.Phase{Name: "Phase 1: Storage", Number: 1, Tasks: []change.Task{
			{Text: "Add the rate_limits table", Line: 4},
		}},
		Next:  change.Task{Text: "Add the rate_limits table", Line: 4},
		Total: 1,
	}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		initial: testRoles(),
		change:  "rate-limit-api",
		mode:    "balanced",
		style:   "balanced",
		styles: []StyleChoice{
			{Name: "balanced", Label: "balanced", Roles: testRoles()},
		},
		brief: brief,
	})

	view := form.View(100)
	assert.Contains(t, view, "Phase 1: Storage")
	assert.Contains(t, view, "none yet")
	assert.Contains(t, view, "Add the rate_limits table")
}

func TestRoleFormShowsResumeInfo(t *testing.T) {
	t.Parallel()
	brief := &implement.Brief{
		Phase: change.Phase{Name: "Phase 2: API", Number: 2, Tasks: []change.Task{
			{Text: "Add the limit middleware", Line: 10},
		}},
		Next:  change.Task{Text: "Add the limit middleware", Line: 10},
		Total: 3,
	}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		initial: testRoles(),
		change:  "rate-limit-api",
		mode:    "balanced",
		style:   "balanced",
		styles: []StyleChoice{
			{Name: "balanced", Label: "balanced", Roles: testRoles()},
		},
		brief: brief,
		resume: &ResumeInfo{
			ID:         "20261102-120000-abcd",
			Phase:      2,
			Task:       1,
			Round:      1,
			StopReason: "max rounds (3) reached",
		},
	})

	view := form.View(100)
	assert.Contains(t, view, "Resume")
	assert.Contains(t, view, "run 20261102-120000-abcd")
	assert.Contains(t, view, "phase 2 task 1")
	assert.Contains(t, view, "round 1")
	assert.Contains(t, view, "Stopped")
	assert.Contains(t, view, "max rounds (3) reached")
	assert.Contains(t, view, " resume")
	assert.Contains(t, view, " cancel")
	assert.NotContains(t, view, "←/→ style", "a resume fixes the run's mode")
}

func TestPlanWindowKeepsNextTaskVisible(t *testing.T) {
	t.Parallel()
	tasks := make([]change.Task, 20)
	for i := range tasks {
		tasks[i] = change.Task{Line: i + 1}
	}
	brief := &implement.Brief{Phase: change.Phase{Tasks: tasks}, Next: tasks[15]}

	start, end := planWindow(brief)
	assert.Equal(t, 8, start)
	assert.Equal(t, 20, end, "the window reaches the end so the next task is visible")

	brief.Next = tasks[1]
	start, end = planWindow(brief)
	assert.Equal(t, 0, start)
	assert.Equal(t, 12, end)
}

func TestRoleFormCustomModel(t *testing.T) {
	t.Parallel()
	initial := testRoles()
	initial.Worker = orchestrate.Role{Harness: "claude", Model: "anthropic/claude-opus-4.5"}

	form := newRoleForm(formOptions{
		catalog:   testCatalog(),
		initial:   initial,
		change:    "rate-limit-api",
		mode:      "balanced",
		maxRounds: 3,
	})

	form.Update(enter())
	require.NotNil(t, form.editor)
	assert.True(t, form.editor.custom, "an unconfigured model opens the custom field")
	assert.Equal(t, "anthropic/claude-opus-4.5", form.editor.input.Value())

	form.Update(enter())
	assert.Nil(t, form.editor)
	assert.Equal(t, orchestrate.Role{
		Harness: "claude",
		Model:   "anthropic/claude-opus-4.5",
	}, form.roles.Worker)
}

func TestRoleEditorSwitchesHarnessAndModel(t *testing.T) {
	t.Parallel()
	editor := newRoleEditor(testCatalog(), orchestrate.Role{Harness: "claude", Tier: "mid"}, 0, 100)
	require.NotNil(t, editor)

	// Down moves from claude to opencode in the sorted harness list.
	editor.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	assert.Equal(t, "opencode", editor.harnesses[editor.harness].Name)

	editor.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	assert.Equal(t, 1, editor.focus)

	editor.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	editor.Update(enter())
	require.True(t, editor.done)
	assert.Equal(t, orchestrate.Role{Harness: "opencode", Model: "gpt-5"}, editor.role)
}

func TestRoleFormShowsHintsAndRoles(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog:    testCatalog(),
		initial:    testRoles(),
		change:     "rate-limit-api",
		mode:       "balanced",
		phaseLabel: "choose the starting lineup",
		maxRounds:  3,
	})
	view := form.View(100)
	assert.Contains(t, view, "Agents")
	assert.Contains(t, view, "rate-limit-api")
	assert.Contains(t, view, "Worker")
	assert.Contains(t, plain(view), "claude · [mid] sonnet")
	assert.Contains(t, view, "Reviewers")
	assert.Contains(t, view, "start run")
}

func TestDashboardRendersRunningAgents(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	roles := testRoles()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Mode:      "balanced",
		Roles:     roles,
		MaxRounds: 3,
		Now:       func() time.Time { return now },
	})
	model.width = 100
	model.height = 30

	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventTaskStarted,
		Phase:     1,
		PhaseName: "Storage",
		Task:      1,
		TaskText:  "Add the rate_limits table",
		Round:     1,
		MaxRounds: 3,
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventWorkerStarted,
		Agent:     0,
		AgentRole: roles.Worker,
		State:     orchestrate.AgentWorking,
		Detail:    "reading the design",
	})
	model.apply(orchestrate.Event{
		Kind:   orchestrate.EventLog,
		Log:    "opened docs/reference/schema.md",
		Detail: "worker",
	})

	view := model.render()
	assert.Contains(t, view, "good-vibes implement")
	assert.Contains(t, view, "rate-limit-api")
	assert.Contains(t, view, "Storage")
	assert.Contains(t, view, "Add the rate_limits table")
	assert.Contains(t, view, "worker · claude · mid")
	assert.Contains(t, view, "reviewer 1 · claude · top")
	assert.Contains(t, view, "working")
	assert.Contains(t, view, "activity")
	assert.Contains(t, view, "opened docs/reference/schema.md")
}

func TestDashboardPipelineApprovesTask(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	roles := testRoles()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Mode:      "balanced",
		Roles:     roles,
		MaxRounds: 3,
		Now:       func() time.Time { return now },
	})

	model.apply(orchestrate.Event{Kind: orchestrate.EventTaskStarted})
	model.apply(orchestrate.Event{Kind: orchestrate.EventWorkerStarted, Agent: 0})
	model.apply(orchestrate.Event{Kind: orchestrate.EventWorkerDone, Agent: 0})
	model.apply(orchestrate.Event{Kind: orchestrate.EventVerifyStarted})
	model.apply(orchestrate.Event{Kind: orchestrate.EventVerifyDone, Verify: "passed"})
	assert.Equal(t, stageReview, model.stage)

	model.apply(orchestrate.Event{Kind: orchestrate.EventReviewStarted, Agent: 1})
	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventReviewDone,
		Agent: 1,
		State: orchestrate.AgentPassed,
	})
	assert.Equal(t, stageApproved, model.stage)
	assert.True(t, model.allReviewersPassed())
}

func TestDashboardPhasePickerReturnsRoles(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Mode:      "balanced",
		Roles:     roles,
		MaxRounds: 3,
		Now:       time.Now,
	})
	response := make(chan *orchestrate.Roles, 1)
	model.openPick(phasePickMsg{
		request: orchestrate.RoleRequest{
			Change:    "rate-limit-api",
			Mode:      "balanced",
			Phase:     2,
			PhaseName: "API",
			MaxRounds: 3,
			Current:   roles,
		},
		response: response,
	})
	require.NotNil(t, model.form)

	model.form.submit()
	model.Update(struct{}{})
	select {
	case picked := <-response:
		require.NotNil(t, picked)
		assert.Equal(t, roles.Worker, picked.Worker)
	case <-time.After(time.Second):
		t.Fatal("the dashboard never returned the picked roles")
	}
	assert.Nil(t, model.form)
}

func TestCatalogMergesDiscovery(t *testing.T) {
	t.Parallel()
	discovered := []discover.HarnessInfo{
		{Name: "agy", Installed: false},
		{Name: "claude", Installed: true, Models: []string{"sonnet", "opus"}},
		{Name: "generic", Installed: false},
		{Name: "opencode", Installed: true, Models: []string{"gpt-5"}},
	}

	catalog := NewCatalog(testConfig(), discovered)
	require.Len(t, catalog.Harnesses, 2, "an uninstalled, unconfigured harness is hidden")

	claude, ok := catalog.Harness("claude")
	require.True(t, ok)
	assert.True(t, claude.Installed)
	assert.False(t, claude.Missing())
	assert.Equal(t, []ModelChoice{
		{Label: "sonnet (mid)", Tier: "mid", Model: "sonnet"},
		{Label: "opus (top)", Tier: "top", Model: "opus"},
	}, claude.Models, "favorites come first and discovered duplicates are skipped")

	opencode, ok := catalog.Harness("opencode")
	require.True(t, ok)
	assert.Equal(t, []ModelChoice{
		{Label: "gpt-5 (mid)", Tier: "mid", Model: "gpt-5"},
	}, opencode.Models)
}

func TestCatalogMarksConfiguredButMissing(t *testing.T) {
	t.Parallel()
	discovered := []discover.HarnessInfo{
		{Name: "agy", Installed: true, Models: []string{"agy-1"}},
		{Name: "claude", Installed: false, Models: []string{"stale-model"}},
		{Name: "generic", Installed: false},
		{Name: "opencode", Installed: false},
	}

	catalog := NewCatalog(testConfig(), discovered)
	claude, ok := catalog.Harness("claude")
	require.True(t, ok, "a configured harness stays visible")
	assert.True(t, claude.Checked)
	assert.True(t, claude.Missing())
	assert.Equal(t, []ModelChoice{
		{Label: "sonnet (mid)", Tier: "mid", Model: "sonnet"},
		{Label: "opus (top)", Tier: "top", Model: "opus"},
	}, claude.Models, "a missing binary keeps its tiers but not stale discovered models")

	_, ok = catalog.Harness("opencode")
	assert.True(t, ok, "opencode has configured tiers, so it stays too")

	first := catalog.First()
	assert.Equal(t, "agy", first.Name, "the picker starts on an installed harness")
}

func TestCatalogAppliesIgnores(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Implement.IgnoreHarnesses = []string{"agy"}
	cfg.Harness["claude"] = config.HarnessConfig{
		Tiers:  map[string]string{"top": "opus"},
		Ignore: []string{"old-model"},
	}
	discovered := []discover.HarnessInfo{
		{Name: "agy", Installed: true, Models: []string{"agy-1"}},
		{Name: "claude", Installed: true, Models: []string{"old-model", "new-model", "opus"}},
		{Name: "generic", Installed: false},
		{Name: "opencode", Installed: false},
	}

	catalog := NewCatalog(cfg, discovered)
	_, ok := catalog.Harness("agy")
	assert.False(t, ok, "an ignored harness is hidden")

	claude, ok := catalog.Harness("claude")
	require.True(t, ok)
	assert.Equal(t, []ModelChoice{
		{Label: "opus (top)", Tier: "top", Model: "opus"},
		{Label: "new-model", Model: "new-model"},
	}, claude.Models)
}

func TestCatalogWithoutDiscoveryKeepsConfig(t *testing.T) {
	t.Parallel()
	catalog := NewCatalog(testConfig(), nil)
	var names []string
	for _, choice := range catalog.Harnesses {
		names = append(names, choice.Name)
		assert.False(t, choice.Checked)
		assert.False(t, choice.Missing(), "nothing is known to be missing")
	}
	assert.Equal(t, []string{"agy", "claude", "opencode"}, names)
}

func TestRoleFormAppliesDiscoveredCatalog(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog:   testCatalog(),
		initial:   testRoles(),
		change:    "rate-limit-api",
		mode:      "balanced",
		maxRounds: 3,
	})
	discovered := []discover.HarnessInfo{
		{Name: "claude", Installed: true, Models: []string{"sonnet", "opus", "haiku"}},
		{Name: "opencode", Installed: true, Models: []string{"gpt-5"}},
	}

	form.Update(catalogMsg{catalog: NewCatalog(testConfig(), discovered)})

	claude, ok := form.opts.catalog.Harness("claude")
	require.True(t, ok)
	assert.Equal(t, []ModelChoice{
		{Label: "sonnet (mid)", Tier: "mid", Model: "sonnet"},
		{Label: "opus (top)", Tier: "top", Model: "opus"},
		{Label: "haiku", Model: "haiku"},
	}, claude.Models)
	assert.NotContains(t, form.View(100), "discovery unavailable")
}

func TestRoleFormShowsDiscoveryUnavailable(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog:   testCatalog(),
		initial:   testRoles(),
		change:    "rate-limit-api",
		mode:      "balanced",
		maxRounds: 3,
	})

	form.Update(catalogMsg{err: errors.New("boom")})

	assert.Contains(t, form.View(100), "discovery unavailable")
	assert.Equal(t, "sonnet (mid)", form.opts.catalog.Harnesses[1].Models[0].Label)
}

func TestRoleFormMarksMissingHarness(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog: NewCatalog(testConfig(), []discover.HarnessInfo{
			{Name: "claude", Installed: false},
			{Name: "opencode", Installed: true, Models: []string{"gpt-5"}},
		}),
		initial:   testRoles(),
		change:    "rate-limit-api",
		mode:      "balanced",
		maxRounds: 3,
	})

	view := plain(form.View(100))
	assert.Contains(t, view, "claude · [mid] sonnet (not installed)")
	opencode, ok := form.opts.catalog.Harness("opencode")
	require.True(t, ok)
	assert.Equal(t, []ModelChoice{{Label: "gpt-5 (mid)", Tier: "mid", Model: "gpt-5"}}, opencode.Models)
}

func TestParseModelID(t *testing.T) {
	t.Parallel()
	tests := []struct {
		id       string
		provider string
		name     string
		kind     string
	}{
		{
			id:       "fireworks-ai/accounts/fireworks/models/glm-5p3",
			provider: "fireworks-ai",
			name:     "glm-5p3",
			kind:     "models",
		},
		{
			id:       "fireworks-ai/accounts/fireworks/routers/glm-5p3-fast",
			provider: "fireworks-ai",
			name:     "glm-5p3-fast",
			kind:     "routers",
		},
		{id: "github-copilot/claude-haiku-4.5", provider: "github-copilot", name: "claude-haiku-4.5"},
		{id: "openai/gpt-4.1", provider: "openai", name: "gpt-4.1"},
		{id: "sonnet", name: "sonnet"},
		{id: "foo/bar/baz", provider: "foo", name: "bar/baz"},
	}
	for _, test := range tests {
		t.Run(test.id, func(t *testing.T) {
			t.Parallel()
			got := parseModelID(test.id)
			assert.Equal(t, test.provider, got.Provider)
			assert.Equal(t, test.name, got.Name)
			assert.Equal(t, test.kind, got.Kind)
		})
	}
}

func TestRoleLabelShortensProviderPath(t *testing.T) {
	t.Parallel()
	role := orchestrate.Role{
		Harness: "opencode",
		Model:   "fireworks-ai/accounts/fireworks/models/glm-5p3",
	}
	assert.Equal(t, "opencode · fireworks-ai/glm-5p3", RoleLabel(role))
}

func TestRoleEditorTagsModelSourceAndKind(t *testing.T) {
	t.Parallel()
	catalog := Catalog{Harnesses: []HarnessChoice{{
		Name: "opencode",
		Models: []ModelChoice{
			{Label: "glm", Model: "fireworks-ai/accounts/fireworks/models/glm-5p3"},
			{Label: "glm route", Model: "fireworks-ai/accounts/fireworks/routers/glm-5p3-fast"},
			{Label: "sonnet (mid)", Tier: "mid", Model: "sonnet"},
		},
	}}}
	editor := newRoleEditor(catalog, orchestrate.Role{Harness: "opencode"}, 0, 100)
	editor.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	editor.Update(tea.KeyPressMsg{Code: tea.KeyDown})

	view := plain(editor.View(100))
	assert.Contains(t, view, "[fireworks-ai] glm-5p3")
	assert.Contains(t, view, "[router]")
	assert.Contains(t, view, "[mid] sonnet")
	assert.Contains(t, view, "id fireworks-ai/accounts/fireworks/models/glm-5p3")
}

func TestRoleEditorScrollsLongModelList(t *testing.T) {
	t.Parallel()
	models := make([]ModelChoice, 40)
	for i := range models {
		models[i] = ModelChoice{
			Label: fmt.Sprintf("model-%02d", i),
			Model: fmt.Sprintf("openai/model-%02d", i),
		}
	}
	catalog := Catalog{Harnesses: []HarnessChoice{{Name: "opencode", Models: models}}}
	editor := newRoleEditor(catalog, orchestrate.Role{Harness: "opencode"}, 0, 100)
	editor.setSize(100, 24)
	editor.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	for range 25 {
		editor.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}

	view := plain(editor.View(100))
	assert.Contains(t, view, "↑ ", "the window leaves a note for rows above")
	assert.Contains(t, view, "↓ ", "the window leaves a note for rows below")
	assert.Contains(t, view, "model-24", "the selected row stays visible")
	assert.NotContains(t, view, "model-00", "the first row scrolls out of view")
}

func TestRoleFormShowsModelBehindTier(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Harness["opencode"] = config.HarnessConfig{Tiers: map[string]string{
		"top":  "fireworks-ai/accounts/fireworks/models/ember-1",
		"mid":  "fireworks-ai/accounts/fireworks/routers/glm-5p3-fast",
		"fast": "openai/gpt-5-nano",
	}}
	form := newRoleForm(formOptions{
		catalog: NewCatalog(cfg, nil),
		initial: orchestrate.Roles{
			Worker: orchestrate.Role{Harness: "opencode", Tier: "top"},
			Reviewers: []orchestrate.Role{
				{Harness: "opencode", Tier: "mid"},
				{Harness: "opencode", Tier: "fast"},
			},
			MaxRounds: 3,
		},
		change:    "rate-limit-api",
		mode:      "balanced",
		maxRounds: 3,
	})

	view := plain(form.View(100))
	assert.Contains(t, view, "opencode · [top] [fireworks-ai] ember-1")
	assert.Contains(t, view, "opencode · [mid] [fireworks-ai] glm-5p3-fast [router]")
	assert.Contains(t, view, "opencode · [fast] [openai] gpt-5-nano")
}

func TestCatalogModelForKeepsIgnoredTier(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Harness["opencode"] = config.HarnessConfig{
		Tiers:  map[string]string{"top": "openai/gpt-5"},
		Ignore: []string{"openai/gpt-5"},
	}
	catalog := NewCatalog(cfg, nil)

	choice, ok := catalog.Harness("opencode")
	require.True(t, ok)
	assert.Empty(t, choice.Models, "the ignored model stays out of the menu")
	assert.Equal(t, "openai/gpt-5", catalog.ModelFor(
		orchestrate.Role{Harness: "opencode", Tier: "top"},
	), "a role can still name a tier the menu hides")
}

func TestRoleFormShowsTierPrice(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Harness["opencode"] = config.HarnessConfig{Tiers: map[string]string{
		"top": "fireworks-ai/accounts/fireworks/models/ember-1",
	}}
	prices := pricing.New(map[string]map[string]pricing.Price{
		"fireworks-ai": {
			"accounts/fireworks/models/ember-1": {Input: 0.15, Output: 0.5},
		},
	})
	form := newRoleForm(formOptions{
		catalog: NewCatalog(cfg, nil).WithPrices(prices),
		initial: orchestrate.Roles{
			Worker:    orchestrate.Role{Harness: "opencode", Tier: "top"},
			MaxRounds: 3,
		},
		change:    "rate-limit-api",
		mode:      "balanced",
		maxRounds: 3,
	})

	view := plain(form.View(100))
	assert.Contains(t, view, "opencode · [top] [fireworks-ai] ember-1 · $0.15/$0.50")
}

func TestRoleEditorShowsModelPrice(t *testing.T) {
	t.Parallel()
	catalog := Catalog{Harnesses: []HarnessChoice{{
		Name: "opencode",
		Models: []ModelChoice{
			{Label: "gpt-5", Model: "openai/gpt-5"},
			{Label: "unknown", Model: "openai/unknown"},
		},
	}}}
	catalog = catalog.WithPrices(pricing.New(map[string]map[string]pricing.Price{
		"openai": {"gpt-5": {Input: 1.25, Output: 10, CacheRead: 0.125}},
	}))
	editor := newRoleEditor(catalog, orchestrate.Role{Harness: "opencode"}, 0, 100)
	editor.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	editor.Update(tea.KeyPressMsg{Code: tea.KeyDown})

	view := plain(editor.View(100))
	assert.Contains(t, view, "$1.25/$10.00")
	assert.Contains(t, view, "$1.25 in · $10.00 out per 1M · cache read $0.125")
}

func TestRoleEditorShowsMissingPrice(t *testing.T) {
	t.Parallel()
	catalog := Catalog{Harnesses: []HarnessChoice{{
		Name: "opencode",
		Models: []ModelChoice{
			{Label: "known", Model: "openai/gpt-5"},
			{Label: "unknown", Model: "openai/unknown"},
		},
	}}}
	catalog = catalog.WithPrices(pricing.New(map[string]map[string]pricing.Price{
		"openai": {"gpt-5": {Input: 1.25, Output: 10}},
	}))
	editor := newRoleEditor(catalog, orchestrate.Role{Harness: "opencode"}, 0, 100)
	editor.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	editor.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	editor.Update(tea.KeyPressMsg{Code: tea.KeyDown})

	view := plain(editor.View(100))
	assert.Contains(t, view, "price unavailable")
}

func TestRoleEditorShowsQuality(t *testing.T) {
	t.Parallel()
	catalog := Catalog{Harnesses: []HarnessChoice{{
		Name: "opencode",
		Models: []ModelChoice{
			{Label: "glm-5p3", Model: "fireworks-ai/accounts/fireworks/models/glm-5p3"},
			{Label: "unknown", Model: "openai/unknown"},
		},
	}}}
	catalog = catalog.WithQuality(quality.New([]quality.Score{{
		Name:    "GLM-5.3 (Max)",
		Slug:    "glm-5-3",
		Creator: "z-ai",
		Evaluations: map[string]float64{
			"artificial_analysis_intelligence_index": 31.7,
			"artificial_analysis_engineering_index":  37.6,
		},
		OutputTokensPerSecond:   new(80.07),
		TimeToFirstTokenSeconds: new(2.22),
		Price:                   &quality.Price{Input: 1.4, Output: 4.4},
	}}))
	editor := newRoleEditor(catalog, orchestrate.Role{
		Harness: "opencode", Model: "fireworks-ai/accounts/fireworks/models/glm-5p3",
	}, 0, 100)

	view := plain(editor.View(100))
	assert.Contains(t, view, "IQ 31.7 · 80 t/s")
	assert.Contains(t, view, "Intelligence 31.7 · 80 tok/s · TTFT 2.2s")
	assert.Contains(t, view, "Capability indexes: engineering 37.6")
	assert.Contains(t, view, quality.Attribution)
	assert.Contains(t, view, "Artificial Analysis list price $1.40 in · $4.40 out per 1M")
}

func TestRoleEditorShowsNoQualityMatch(t *testing.T) {
	t.Parallel()
	catalog := Catalog{Harnesses: []HarnessChoice{{
		Name:   "opencode",
		Models: []ModelChoice{{Label: "unknown", Model: "openai/unknown"}},
	}}}
	catalog = catalog.WithQuality(quality.New([]quality.Score{{
		Name: "GLM-5.3", Slug: "glm-5-3",
		Evaluations: map[string]float64{"artificial_analysis_intelligence_index": 31.7},
	}}))
	editor := newRoleEditor(catalog, orchestrate.Role{
		Harness: "opencode", Model: "openai/unknown",
	}, 0, 100)

	view := plain(editor.View(100))
	assert.Contains(t, view, "Artificial Analysis: no confident match")
	assert.Contains(t, view, quality.Attribution)
}

func TestModelRowDropsQualityBeforePrice(t *testing.T) {
	t.Parallel()
	score := &quality.Score{
		Evaluations:           map[string]float64{"artificial_analysis_intelligence_index": 60},
		OutputTokensPerSecond: new(150.0),
	}
	label := plain(modelRowLabel(
		"gpt-5", &pricing.Price{Input: 1.25, Output: 10}, score, 40,
	))
	assert.NotContains(t, label, "IQ", "a narrow row drops the score")
	assert.Contains(t, label, "$1.25/$10.00", "the price stays when it fits")
}

func TestRoleFormShowsQuality(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Harness["opencode"] = config.HarnessConfig{Tiers: map[string]string{
		"top": "fireworks-ai/accounts/fireworks/models/glm-5p3",
	}}
	catalog := NewCatalog(cfg, nil).WithQuality(quality.New([]quality.Score{{
		Name:                  "GLM-5.3 (Max)",
		Slug:                  "glm-5-3",
		Creator:               "z-ai",
		Evaluations:           map[string]float64{"artificial_analysis_intelligence_index": 31.7},
		OutputTokensPerSecond: new(80.0),
	}}))
	form := newRoleForm(formOptions{
		catalog: catalog,
		initial: orchestrate.Roles{
			Worker:    orchestrate.Role{Harness: "opencode", Tier: "top"},
			MaxRounds: 3,
		},
		change:    "rate-limit-api",
		mode:      "balanced",
		maxRounds: 3,
	})

	view := plain(form.View(100))
	assert.Contains(t, view, "IQ 31.7 · 80 t/s")
	assert.Contains(t, view, quality.Attribution)
}

func TestRoleEditorRebuildsAfterDiscovery(t *testing.T) {
	t.Parallel()
	editor := newRoleEditor(testCatalog(), orchestrate.Role{Harness: "claude", Tier: "mid"}, 0, 100)
	editor.Update(tea.KeyPressMsg{Code: tea.KeyTab})

	editor.replaceCatalog(NewCatalog(testConfig(), []discover.HarnessInfo{
		{Name: "claude", Installed: true, Models: []string{"sonnet", "opus", "haiku"}},
		{Name: "opencode", Installed: true, Models: []string{"gpt-5"}},
	}))

	assert.Equal(t, "claude", editor.harnesses[editor.harness].Name)
	var labels []string
	for _, model := range editor.models {
		labels = append(labels, model.Label)
	}
	assert.Contains(t, labels, "haiku")
	assert.Equal(t, "sonnet (mid)", editor.models[editor.model].Label)
}

func TestPickerModelAppliesRefreshedCatalog(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog:   testCatalog(),
		initial:   testRoles(),
		change:    "rate-limit-api",
		mode:      "balanced",
		maxRounds: 3,
	})
	model := &pickerModel{form: form}
	model.refresh = func() tea.Msg {
		return catalogMsg{catalog: NewCatalog(testConfig(), []discover.HarnessInfo{
			{Name: "claude", Installed: true, Models: []string{"haiku"}},
			{Name: "opencode", Installed: true, Models: []string{"gpt-5"}},
		})}
	}

	require.NotNil(t, model.Init(), "Init starts discovery when a refresh is set")
	model.Update(model.Init()())

	claude, ok := form.opts.catalog.Harness("claude")
	require.True(t, ok)
	assert.Equal(t, []ModelChoice{
		{Label: "sonnet (mid)", Tier: "mid", Model: "sonnet"},
		{Label: "opus (top)", Tier: "top", Model: "opus"},
		{Label: "haiku", Model: "haiku"},
	}, claude.Models)
}
