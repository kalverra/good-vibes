package tui

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/discover"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/implement"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/pricing"
	"github.com/kalverra/good-vibes/internal/quality"
	"github.com/kalverra/good-vibes/internal/runview"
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

// dashboardView builds the run view fields the HUD reads.
func dashboardView(done, total int, cost float64, hasCost bool) *runview.View {
	return &runview.View{
		TasksDone:  done,
		TasksTotal: total,
		Usage:      orchestrate.Usage{CostUSD: cost, HasCost: hasCost},
	}
}

// viewUsage builds saved run usage for a phase or task.
func viewUsage(d time.Duration, cost float64) orchestrate.Usage {
	return orchestrate.Usage{
		DurationMS: d.Milliseconds(),
		CostUSD:    cost,
		HasCost:    true,
	}
}

// usageBreakdown builds run usage with all four token kinds, two priced models,
// and two priced roles.
func usageBreakdown() orchestrate.Usage {
	return orchestrate.Usage{
		InputTokens:      1_000_000,
		OutputTokens:     12_000,
		CacheReadTokens:  940_000,
		CacheWriteTokens: 5_000,
		CostUSD:          0.42,
		HasCost:          true,
		Models: map[string]orchestrate.Usage{
			"claude-opus-4": {
				InputTokens: 900_000, OutputTokens: 10_000, CostUSD: 0.30, HasCost: true,
			},
			"claude-sonnet-4-5": {
				InputTokens: 100_000, OutputTokens: 2_000, CostUSD: 0.12, HasCost: true,
			},
		},
		Roles: map[string]orchestrate.Usage{
			"worker": {
				DurationMS: 7 * 60 * 1000, CostUSD: 0.30, HasCost: true,
			},
			"reviewer-1": {
				DurationMS: 2 * 60 * 1000, CostUSD: 0.12, HasCost: true,
			},
		},
	}
}

// usageWithLedger adds the model, command, and gate splits to usageBreakdown.
// The buckets sum to DurationMS: worker model 6m, commands 3m, worker other 1m,
// gate checks 2m, review 2m, and other 2m.
func usageWithLedger() orchestrate.Usage {
	usage := usageBreakdown()
	usage.DurationMS = 16 * 60 * 1000
	usage.ModelMS = 6 * 60 * 1000
	usage.CommandMS = 3 * 60 * 1000
	usage.VerifyMS = 2 * 60 * 1000
	worker := usage.Roles["worker"]
	worker.DurationMS = 10 * 60 * 1000
	worker.ModelMS = 6 * 60 * 1000
	worker.CommandMS = 3 * 60 * 1000
	usage.Roles["worker"] = worker
	return usage
}

// viewPhase builds one run-view phase and counts its tasks.
func viewPhase(
	number int,
	name string,
	state runview.PhaseState,
	usage orchestrate.Usage,
	tasks ...runview.Task,
) runview.Phase {
	phase := runview.Phase{Number: number, Name: name, State: state, Usage: usage, Tasks: tasks}
	for _, task := range tasks {
		phase.TasksTotal++
		if task.Done {
			phase.TasksDone++
		}
	}
	return phase
}

// doneTask builds a finished task with the usage its checkpoint saved.
func doneTask(text string, duration time.Duration, cost float64, hasCost bool) runview.Task {
	return runview.Task{
		Text: text,
		Done: true,
		Usage: orchestrate.Usage{
			DurationMS: duration.Milliseconds(),
			CostUSD:    cost,
			HasCost:    hasCost,
		},
	}
}

// openTask builds an unfinished task.
func openTask(text string) runview.Task {
	return runview.Task{Text: text}
}

// viewOf builds a run view from phases and fills its run totals.
func viewOf(phases ...runview.Phase) *runview.View {
	view := &runview.View{Phases: phases}
	for _, phase := range phases {
		view.TasksDone += phase.TasksDone
		view.TasksTotal += phase.TasksTotal
	}
	return view
}

// feedDashboardView sets the loaded view without going through a save event.
func feedDashboardView(model *dashModel, view *runview.View) {
	model.runView = view
}

// fixtureView loads the shared parallel-group fixture through runview.Load, the
// same path `status --json` uses.
func fixtureView(t *testing.T) *runview.View {
	t.Helper()
	root := t.TempDir()
	source := filepath.Join("..", "runview", "testdata", "project")
	require.NoError(t, os.CopyFS(root, os.DirFS(source)))

	runs := filepath.Join(root, ".good-vibes", "runs")
	require.NoError(t, filepath.WalkDir(runs, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(path) //nolint:gosec // path is inside the temp fixture
		if err != nil {
			return err
		}
		content = []byte(strings.ReplaceAll(string(content), "{{project}}", filepath.ToSlash(root)))
		return os.WriteFile(path, content, 0o600) //nolint:gosec // test temp fixture
	}))

	loaded, err := config.Load(config.Options{
		Dir:            root,
		UserConfigPath: filepath.Join(root, "absent.toml"),
		Environ:        []string{},
	})
	require.NoError(t, err)
	view, err := runview.Load(loaded.Config, root, "parallel-change", "")
	require.NoError(t, err)
	return view
}

// loadDashboardView sends one state event and applies the view load it starts.
func loadDashboardView(t *testing.T, model *dashModel, view *runview.View) {
	t.Helper()
	model.opts.LoadView = func(string) (*runview.View, error) { return view, nil }
	_, cmd := model.Update(eventMsg{event: orchestrate.Event{Kind: orchestrate.EventState, RunID: "run-1"}})
	require.NotNil(t, cmd)
	_, cmd = model.Update(cmd())
	require.Nil(t, cmd)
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

// openPhaseRow opens the Phase Customizer on a zero-based phase row.
func openPhaseRow(form *roleForm, index int) {
	form.customizer = true
	form.selectCustomizerRow(index)
}

// openFinalRow opens the Phase Customizer on the final gate row.
func openFinalRow(form *roleForm) {
	form.customizer = true
	form.selectCustomizerRow(len(form.customizerPhases()))
}

// dashboardRow returns the first plain line that satisfies match.
func dashboardRow(view string, match func(string) bool) string {
	for line := range strings.SplitSeq(view, "\n") {
		if match(line) {
			return line
		}
	}
	return ""
}

// verifyStripRow returns the COMPONENTS strip's verify row, matched on its role word
// so the test does not depend on the gutter's spacing.
func verifyStripRow(view string) string {
	return dashboardRow(plain(view), func(line string) bool { return stripRowHasRole(line, "verify") })
}

// gateStripRow returns the components table's old gate row. It is kept only so
// the removal test can assert the duplicate row is gone.
func gateStripRow(view string) string {
	return dashboardRow(plain(view), func(line string) bool { return stripRowHasRole(line, "gate") })
}

// stripRowHasRole reports whether line is a strip row whose role column is role:
// a leading gutter symbol, then the role word.
func stripRowHasRole(line, role string) bool {
	fields := strings.Fields(line)
	return len(fields) >= 2 && (fields[0] == "─" || fields[0] == "Σ") && fields[1] == role
}

// dashboardLine returns the first plain line that contains needle.
func dashboardLine(view, needle string) string {
	return dashboardRow(view, func(line string) bool { return strings.Contains(line, needle) })
}

func TestRoleFormAddsAndRemovesReviewers(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	roles.Cadence = config.CadencePhase
	form := newRoleForm(formOptions{
		catalog:    testCatalog(),
		initial:    roles,
		change:     "rate-limit-api",
		mode:       "careful",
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
	start := &orchestrate.StartPlan{
		Initial: 1,
		Choices: []orchestrate.StartChoice{
			{
				Style: StyleSingle,
				Label: "single session",
				Roles: orchestrate.Roles{Worker: orchestrate.Role{Harness: "claude"}, MaxRounds: 3},
			},
			{Style: StyleOrchestrated, Label: "careful", Profile: "careful", Roles: testRoles()},
		},
	}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   start,
		brief:   brief,
	})

	view := form.View(100)
	assert.NotContains(t, view, "Next up", "a fresh start screen shows no raw task excerpt")
	assert.NotContains(t, plain(view), "Add the limit middleware")
	assert.NotContains(t, plain(view), "Phase 2: API")
	assert.NotContains(t, plain(view), "▸ [ ]", "the plan is read-only and has no cursor")
	assert.Contains(t, view, "Preset")
	assert.Contains(t, view, "careful")

	// Left moves to the single session style and drops reviewers.
	form.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	assert.Equal(t, StyleSingle, form.styleName())
	assert.True(t, form.single())
	assert.Empty(t, form.roles.Reviewers)
	view = form.View(100)
	assert.Contains(t, view, "Harness")
	assert.NotContains(t, view, "Reviewers")
	assert.NotContains(t, view, "+ add reviewer")

	// Right returns to the orchestrated choice and reloads its lineup.
	form.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	assert.Equal(t, StyleOrchestrated, form.styleName())
	assert.Equal(t, "careful", form.styleProfile())
	assert.Len(t, form.roles.Reviewers, 1)

	form.Update(press('s', "s"))
	require.True(t, form.finished)
	require.NotNil(t, form.result)
	assert.Equal(t, testRoles().Worker, form.result.Worker)
	assert.Len(t, form.result.Reviewers, 1)
}

func TestRoleFormHeaderRendering(t *testing.T) {
	t.Parallel()
	brief := groupedBrief()
	brief.Done = 2
	brief.Total = 6
	start := &orchestrate.StartPlan{
		Choices: []orchestrate.StartChoice{
			{
				Style:   StyleOrchestrated,
				Label:   "orchestrated",
				Profile: "careful",
				Roles:   testRoles(),
				Teams:   2,
			},
			{
				Style: StyleSingle,
				Label: "single session",
				Roles: orchestrate.Roles{Worker: orchestrate.Role{Harness: "claude"}},
			},
		},
	}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "orchestrated",
		start:   start,
		brief:   brief,
	})

	header := form.renderHeader(120)
	plainHeader := plain(header)

	// Calm header bar with a full-width rule.
	assert.Contains(t, plainHeader, "Implement  rate-limit-api")
	assert.Contains(t, plainHeader, "6 phases")
	assert.Contains(t, plainHeader, "2/6 tasks")
	assert.Contains(t, plainHeader, "max 3 rounds")
	assert.Contains(t, plainHeader, "─")

	// Verify the full view uses this header and shows team count once.
	view := plain(form.View(120))
	assert.Contains(t, view, "Implement  rate-limit-api")
	assert.Contains(t, view, "Teams")
	assert.Contains(t, view, "2/3")
	assert.NotContains(t, view, "Change:", "the header no longer repeats an old label")
	assert.NotContains(t, view, "Mode:", "the preset row names the mode")
}

func TestRoleFormHeaderStyleSwitching(t *testing.T) {
	t.Parallel()
	start := &orchestrate.StartPlan{
		Choices: []orchestrate.StartChoice{
			{
				Style:   StyleOrchestrated,
				Label:   "orchestrated",
				Profile: "orchestrated",
				Roles:   testRoles(),
			},
			{
				Style: StyleSingle,
				Label: "single session",
				Roles: orchestrate.Roles{Worker: orchestrate.Role{Harness: "claude"}},
			},
		},
	}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "orchestrated",
		start:   start,
	})

	// Initial orchestrated mode has a round budget.
	plainHeader := plain(form.renderHeader(100))
	assert.Contains(t, plainHeader, "max 3 rounds")

	// Switch to single session from the preset row.
	form.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	plainHeader = plain(form.renderHeader(100))
	assert.NotContains(t, plainHeader, "max 3 rounds", "single session hides max rounds")

	// Switch back to orchestrated.
	form.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	plainHeader = plain(form.renderHeader(100))
	assert.Contains(t, plainHeader, "max 3 rounds")
}

func TestRoleFormHeaderResumeAndOmissions(t *testing.T) {
	t.Parallel()
	start := &orchestrate.StartPlan{
		Choices: []orchestrate.StartChoice{
			{
				Style: StyleOrchestrated,
				Label: "careful",
				Roles: testRoles(),
			},
		},
	}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		initial: testRoles(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   start,
		resume: &ResumeInfo{
			ID:         "20261102-120000-abcd",
			Phase:      2,
			Task:       1,
			Round:      1,
			StopReason: "max rounds (3) reached",
		},
	})

	plainHeader := plain(form.renderHeader(100))
	assert.Contains(t, plainHeader, "Resume  rate-limit-api")
	assert.NotContains(t, plainHeader, "Resume: run", "the body owns the concise resume line")
	assert.NotContains(t, plainHeader, "◂", "a resume fixes the run's lineup")
	assert.Contains(t, plain(form.View(100)), "Resume at")
	assert.Contains(t, plain(form.View(100)), "Phase 2 · task 1 · round 1")
	assert.Contains(t, plain(form.View(100)), "stopped: max rounds (3) reached")
	// No parallel groups in brief, so Teams is omitted.
	assert.NotContains(t, plain(form.View(100)), "Teams")
}

func TestRoleFormLaunchpadLayout(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   planStart(1),
		brief:   rosterBrief(),
	})
	require.True(t, form.planning)

	view := plain(form.View(130))

	assert.Contains(t, view, "Implement  rate-limit-api")
	assert.Contains(t, view, "Preset")
	assert.Contains(t, view, "Worker")
	assert.Contains(t, view, "Reviewers")
	assert.Contains(t, view, "Cadence")
	assert.NotContains(t, view, "Next up", "a fresh launchpad shows no raw task excerpt")
	assert.NotContains(t, view, "Store the row")
	assert.NotContains(t, view, "1. Phases", "the Launchpad has no master pane")
	assert.NotContains(t, view, "2. Run Assignment", "the Launchpad has no detail pane")

	// The header rule spans the widened reading width, not the old 88-column
	// prose cap.
	lines := strings.Split(view, "\n")
	require.GreaterOrEqual(t, len(lines), 2)
	assert.Equal(t, 130, ansi.StringWidth(lines[1]), "the header rule uses the launchpad width")

	for line := range strings.SplitSeq(view, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 130, "no line may overflow terminal width: %q", line)
	}
}

func TestRoleFormLaunchpadNarrow(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   planStart(1),
		brief:   rosterBrief(),
	})
	require.True(t, form.planning)

	view := plain(form.View(70))

	assert.Contains(t, view, "Implement")
	assert.Contains(t, view, "Worker")
	assert.Contains(t, view, "Reviewers")
	assert.NotContains(t, view, "Next up")
	assert.NotContains(t, view, "Store the row")

	// No line exceeds the narrowed terminal.
	for line := range strings.SplitSeq(view, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 70, "no line may overflow 70 columns")
	}
}

func TestRoleFormLaunchpadModelNamesAcrossWidths(t *testing.T) {
	t.Parallel()
	worker := orchestrate.Role{
		Harness: "opencode",
		Model:   "accounts/fireworks/models/deepseek-v4p1-flash-1017",
	}
	reviewer := orchestrate.Role{
		Harness: "claude",
		Model:   "accounts/opencode/models/a-very-long-reviewer-model-name",
	}
	form := runScopeForm(t, worker, []orchestrate.Role{reviewer})
	form.opts.change = "launchpad-start-screen-redesign"

	for _, width := range []int{130, 100, 72} {
		view := plain(form.View(width))
		assert.Contains(t, view, "Worker", "at %d columns", width)
		assert.Contains(t, view, "Reviewers", "at %d columns", width)
		assert.Contains(t, view, "deepseek-v4p1-flash-1017", "the worker model is not clipped at %d", width)
		assert.Contains(t, view, "a-very-long-reviewer-model-name", "the reviewer model is not clipped at %d", width)

		lines := strings.Split(view, "\n")
		require.GreaterOrEqual(t, len(lines), 2)
		assert.Equal(t, width, ansi.StringWidth(lines[1]), "the header rule uses the launchpad width at %d", width)
		for line := range strings.SplitSeq(view, "\n") {
			assert.LessOrEqual(t, ansi.StringWidth(line), width,
				"no line may overflow %d columns: %q", width, line)
		}
	}

	for _, width := range []int{130, 100} {
		assert.Contains(t, plain(form.View(width)), "launchpad-start-screen-redesign",
			"the change slug stays whole at %d columns", width)
	}
}

func TestRoleFormLaunchpadNarrowDropsSecondaryMetadata(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	plan := testFinalStartPlan(t, roles, nil)
	idx := plan.Initial
	plan.Choices[idx].Pair = &orchestrate.PairRecord{
		Name:      "deep",
		Worker:    roles.Worker,
		Reviewers: append([]orchestrate.Role(nil), roles.Reviewers...),
		Source:    orchestrate.PairSourceHistory,
		Reason:    "cheapest worker over the high floor",
	}
	brief := rosterBrief()
	brief.Ratings = change.Ratings{Complexity: change.LevelMedium, Risk: change.LevelMedium}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   plan,
		brief:   brief,
	})

	wide := plain(form.View(130))
	assert.Contains(t, wide, "Pair: deep · used")
	assert.Contains(t, wide, "cheapest worker over the high floor")
	assert.Contains(t, wide, "c:med")
	assert.Contains(t, wide, "r:med")

	narrow := plain(form.View(72))
	assert.Contains(t, narrow, "Pair: deep · used", "the preset source badge survives")
	assert.NotContains(t, narrow, "cheapest worker over the high floor", "the pair reason yields to model names")
	assert.NotContains(t, narrow, "c:med", "ratings yield to the header's slug and phase counts")
	assert.NotContains(t, narrow, "r:med")
	for line := range strings.SplitSeq(narrow, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 72, "no line may overflow 72 columns: %q", line)
	}
}

// planSchedulePhases is a three-phase TODO with one review cadence per timing.
func planSchedulePhases() []change.Phase {
	return []change.Phase{
		{
			Name: "Phase 1: Expose parsed review findings", Number: 1,
			Complexity: change.LevelLow, Risk: change.LevelLow,
			Tasks: []change.Task{
				{Text: "Parse findings", Line: 10},
				{Text: "Show findings", Line: 11},
			},
		},
		{
			Name: "Phase 2: Stage bar and active components", Number: 2,
			Complexity: change.LevelMedium, Risk: change.LevelMedium,
			Tasks: []change.Task{{Text: "Stage the bar", Line: 20}},
		},
		{
			Name: "Phase 3: Cost and stats, responsive", Number: 3,
			Complexity: change.LevelMedium, Risk: change.LevelLow,
			Tasks: []change.Task{{Text: "Show costs", Line: 30}},
		},
	}
}

// planScheduleBrief is the start-screen brief for the schedule tests.
func planScheduleBrief(phases []change.Phase) *implement.Brief {
	total := 0
	for _, phase := range phases {
		total += len(phase.Tasks)
	}
	return &implement.Brief{
		Phase:  phases[0],
		Next:   phases[0].Tasks[0],
		Phases: phases,
		Total:  total,
	}
}

// planScheduleForm builds a start screen whose final gate runs the docs pass.
func planScheduleForm(
	t *testing.T,
	phases []change.Phase,
	roster []orchestrate.PhaseLineup,
) *roleForm {
	t.Helper()
	roles := testRoles()
	plan := testFinalStartPlan(t, roles, roster)
	idx := plan.Initial
	plan.Choices[idx].FinalConfig = &config.FinalConfig{DocsPass: true}
	return newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "launchpad-start-screen-redesign",
		mode:    "careful",
		start:   plan,
		brief:   planScheduleBrief(phases),
	})
}

func TestRoleFormLaunchpadPlanShowsSchedule(t *testing.T) {
	t.Parallel()
	worker := orchestrate.Role{
		Harness: "opencode",
		Model:   "accounts/fireworks/models/deepseek-v4p1-flash-1017",
	}
	reviewer := orchestrate.Role{
		Harness: "claude",
		Model:   "accounts/opencode/models/claude-sonnet-5-5",
	}
	phases := planSchedulePhases()
	roster := []orchestrate.PhaseLineup{
		{
			Phase: 1, PhaseName: phases[0].Name, Worker: worker,
			Reviewers: []orchestrate.Role{reviewer}, Cadence: config.CadenceChange,
		},
		{
			Phase: 2, PhaseName: phases[1].Name, Worker: worker,
			Reviewers: []orchestrate.Role{reviewer}, Cadence: config.CadencePhase,
		},
		{
			Phase: 3, PhaseName: phases[2].Name, Worker: worker,
			Reviewers: []orchestrate.Role{reviewer}, Cadence: config.CadenceTask,
		},
	}
	form := planScheduleForm(t, phases, roster)
	require.True(t, form.planning)

	view := plain(form.View(130))
	for _, want := range []string{
		"P1", "Expose parsed review findings",
		"P2", "Stage bar and active components",
		"P3", "Cost and stats, responsive",
		"FG", "Final gate", "whole change",
		"final gate", "per phase", "per task",
		"deepseek-v4p1-flash-1017", "claude-sonnet-5-5", "docs",
	} {
		assert.Contains(t, view, want)
	}
	assert.NotContains(t, view, "Phase 1:", "the schedule title drops the repeated phase number")
	assert.NotContains(t, view, "Next up", "a fresh start screen has no raw task excerpt")

	for _, width := range []int{130, 100, 72} {
		for line := range strings.SplitSeq(plain(form.View(width)), "\n") {
			assert.LessOrEqual(t, ansi.StringWidth(line), width,
				"no line may overflow %d columns: %q", width, line)
		}
	}
}

func TestRoleFormLaunchpadPlanFoldsLongPlans(t *testing.T) {
	t.Parallel()
	worker := orchestrate.Role{
		Harness: "opencode",
		Model:   "accounts/fireworks/models/deepseek-v4p1-flash-1017",
	}
	reviewer := orchestrate.Role{
		Harness: "claude",
		Model:   "accounts/opencode/models/claude-sonnet-5-5",
	}
	const count = 10
	phases := make([]change.Phase, count)
	roster := make([]orchestrate.PhaseLineup, count)
	for i := range phases {
		number := i + 1
		phases[i] = change.Phase{
			Name:   fmt.Sprintf("Phase %d: Task %d", number, number),
			Number: number,
			Tasks:  []change.Task{{Text: fmt.Sprintf("Do task %d", number), Line: number}},
		}
		cadence := config.CadencePhase
		if number == count {
			cadence = config.CadenceChange
		}
		roster[i] = orchestrate.PhaseLineup{
			Phase: number, PhaseName: phases[i].Name, Worker: worker,
			Reviewers: []orchestrate.Role{reviewer}, Cadence: cadence,
		}
	}
	form := planScheduleForm(t, phases, roster)
	form.Update(tea.WindowSizeMsg{Width: 130, Height: 20})

	view := plain(form.View(130))
	assert.Contains(t, view, "+5 more (press p for all)", "a long plan folds behind a count")
	assert.Contains(t, view, "Final gate", "the final gate stays visible")
	assert.Contains(t, view, "FG")
	assert.NotContains(t, view, "P6", "rows past the height budget fold away")
	for line := range strings.SplitSeq(view, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 130, "no line may overflow: %q", line)
	}
	assert.LessOrEqual(t, strings.Count(view, "\n")+1, 20, "the folded plan fits the window height")
	assert.Contains(t, view, "esc cancel", "the footer stays on screen after folding")
}

func TestRoleFormLaunchpadPlanFoldsFinishedResumePhases(t *testing.T) {
	t.Parallel()
	worker := orchestrate.Role{
		Harness: "opencode",
		Model:   "accounts/fireworks/models/deepseek-v4p1-flash-1017",
	}
	reviewer := orchestrate.Role{
		Harness: "claude",
		Model:   "accounts/opencode/models/claude-sonnet-5-5",
	}
	const count = 12
	phases := make([]change.Phase, count)
	roster := make([]orchestrate.PhaseLineup, count)
	saved := make([]runview.Phase, count)
	for i := range phases {
		number := i + 1
		phases[i] = change.Phase{
			Name:   fmt.Sprintf("Phase %d: Task %d", number, number),
			Number: number,
			Tasks:  []change.Task{{Text: fmt.Sprintf("Do task %d", number), Line: number}},
		}
		cadence := config.CadencePhase
		if number == 1 {
			// A change-cadence phase gives the plan a final gate to keep visible.
			cadence = config.CadenceChange
		}
		roster[i] = orchestrate.PhaseLineup{
			Phase: number, PhaseName: phases[i].Name, Worker: worker,
			Reviewers: []orchestrate.Role{reviewer}, Cadence: cadence,
		}
		state := runview.PhaseDone
		switch {
		case number == 9:
			state = runview.PhaseActive
		case number > 9:
			state = runview.PhaseQueued
		}
		usage := orchestrate.Usage{}
		if state == runview.PhaseDone {
			usage = viewUsage(6*time.Minute, 0.20)
		}
		saved[i] = viewPhase(number, phases[i].Name, state, usage, openTask("Do task"))
	}
	form := planScheduleForm(t, phases, roster)
	form.opts.resume = &ResumeInfo{
		ID: "20261207-160721-launchpad-start-screen-redesign", Phase: 9, Task: 1, Round: 1,
		DocsPass: true, View: viewOf(saved...),
	}
	form.Update(tea.WindowSizeMsg{Width: 130, Height: 20})

	view := plain(form.View(130))
	assert.Contains(t, view, "↑ 8 earlier phases", "finished phases fold behind one count")
	assert.Contains(t, dashboardLine(view, "P9 "), "▸", "the phase a resume continues stays visible")
	assert.Contains(t, view, "Final gate", "the final gate stays visible")
	assert.Empty(t, dashboardLine(view, "P1 "), "the first finished phase folds away")
	assert.NotContains(t, view, "P10", "a queued phase past the budget folds too")
	assert.Contains(t, view, "+3 more (press p for all)")
	for line := range strings.SplitSeq(view, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 130, "no line may overflow: %q", line)
	}
	assert.LessOrEqual(t, strings.Count(view, "\n")+1, 20, "the folded resume plan fits the window height")
	assert.Contains(t, view, "esc cancel", "the footer stays on screen after folding")
}

func TestRoleFormLaunchpadPlanFoldsResumeWithPairAndStop(t *testing.T) {
	t.Parallel()
	worker := orchestrate.Role{
		Harness: "opencode",
		Model:   "accounts/fireworks/models/deepseek-v4p1-flash-1017",
	}
	reviewer := orchestrate.Role{
		Harness: "claude",
		Model:   "accounts/opencode/models/claude-sonnet-5-5",
	}
	const count = 10
	phases := make([]change.Phase, count)
	roster := make([]orchestrate.PhaseLineup, count)
	saved := make([]runview.Phase, count)
	for i := range phases {
		number := i + 1
		phases[i] = change.Phase{
			Name:   fmt.Sprintf("Phase %d: Task %d", number, number),
			Number: number,
			Tasks:  []change.Task{{Text: fmt.Sprintf("Do task %d", number), Line: number}},
		}
		cadence := config.CadencePhase
		if number == 1 {
			cadence = config.CadenceChange
		}
		roster[i] = orchestrate.PhaseLineup{
			Phase: number, PhaseName: phases[i].Name, Worker: worker,
			Reviewers: []orchestrate.Role{reviewer}, Cadence: cadence,
		}
		state := runview.PhaseDone
		switch {
		case number == 8:
			state = runview.PhaseActive
		case number > 8:
			state = runview.PhaseQueued
		}
		usage := orchestrate.Usage{}
		if state == runview.PhaseDone {
			usage = viewUsage(6*time.Minute, 0.20)
		}
		saved[i] = viewPhase(number, phases[i].Name, state, usage, openTask("Do task"))
	}
	plan := testFinalStartPlan(t, testRoles(), roster)
	idx := plan.Initial
	plan.Choices[idx].FinalConfig = &config.FinalConfig{DocsPass: true}
	plan.Choices[idx].Pair = &orchestrate.PairRecord{
		Name:      "deep",
		Worker:    worker,
		Reviewers: []orchestrate.Role{reviewer},
		Source:    orchestrate.PairSourceHistory,
		Reason:    "cheapest worker over the high floor",
	}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "launchpad-start-screen-redesign",
		mode:    "careful",
		start:   plan,
		brief:   planScheduleBrief(phases),
	})
	form.opts.resume = &ResumeInfo{
		ID: "20261207-160721-launchpad-start-screen-redesign", Phase: 8, Task: 1, Round: 1,
		DocsPass: true, StopReason: "max rounds (3) reached", View: viewOf(saved...),
	}
	form.Update(tea.WindowSizeMsg{Width: 130, Height: 20})

	view := plain(form.View(130))
	assert.Contains(t, view, "Pair: deep · used")
	assert.Contains(t, view, "stopped: max rounds (3) reached")
	assert.Contains(t, view, "Final gate", "the final gate stays visible")
	assert.LessOrEqual(t, strings.Count(view, "\n")+1, 20, "the folded resume plan fits the window height")
	assert.Contains(t, view, "esc cancel", "the footer stays on screen after folding")
	for line := range strings.SplitSeq(view, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 130, "no line may overflow: %q", line)
	}
}

func TestRoleFormLaunchpadPlanMarksResumePosition(t *testing.T) {
	t.Parallel()
	worker := orchestrate.Role{
		Harness: "opencode",
		Model:   "accounts/fireworks/models/deepseek-v4p1-flash-1017",
	}
	reviewer := orchestrate.Role{
		Harness: "claude",
		Model:   "accounts/opencode/models/claude-sonnet-5-5",
	}
	phases := planSchedulePhases()
	roster := []orchestrate.PhaseLineup{
		{
			Phase: 1, PhaseName: phases[0].Name, Worker: worker,
			Reviewers: []orchestrate.Role{reviewer}, Cadence: config.CadenceChange,
		},
		{
			Phase: 2, PhaseName: phases[1].Name, Worker: worker,
			Reviewers: []orchestrate.Role{reviewer}, Cadence: config.CadencePhase,
		},
		{
			Phase: 3, PhaseName: phases[2].Name, Worker: worker,
			Reviewers: []orchestrate.Role{reviewer}, Cadence: config.CadenceTask,
		},
	}
	roles := orchestrate.Roles{
		Worker: worker, Reviewers: []orchestrate.Role{reviewer}, MaxRounds: 3,
	}
	plan := &orchestrate.ResumePlan{
		RunID:  "20261207-160721-launchpad-start-screen-redesign",
		Roles:  roles,
		Roster: roster,
		Final: &orchestrate.FinalLineup{
			Worker: worker, Reviewers: []orchestrate.Role{reviewer}, MaxRounds: 3,
		},
	}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "launchpad-start-screen-redesign",
		mode:    "careful",
		start: &orchestrate.StartPlan{Choices: []orchestrate.StartChoice{{
			Style: StyleOrchestrated, Label: "resume", Roles: roles,
		}}},
		brief:  planScheduleBrief(phases),
		plan:   plan,
		resume: &ResumeInfo{ID: plan.RunID, Phase: 2, Task: 1, Round: 1, DocsPass: true},
	})
	require.True(t, form.planning)

	view := plain(form.View(130))
	assert.Contains(t, view, "✓", "completed phases carry a check")
	assert.Contains(t, view, "▸", "the phase a resume continues is marked")
	assert.Contains(t, view, "○", "queued phases stay quiet")
	assert.Contains(t, view, "FG")
	assert.Contains(t, view, "docs", "a resumed gate still names the docs pass")
}

func TestRoleFormResumeLaunchpadShowsProgress(t *testing.T) {
	t.Parallel()
	worker := orchestrate.Role{
		Harness: "opencode",
		Model:   "accounts/fireworks/models/deepseek-v4p1-flash-1017",
	}
	reviewer := orchestrate.Role{
		Harness: "claude",
		Model:   "accounts/opencode/models/claude-sonnet-5-5",
	}
	phases := planSchedulePhases()
	roster := []orchestrate.PhaseLineup{
		{
			Phase: 1, PhaseName: phases[0].Name, Worker: worker,
			Reviewers: []orchestrate.Role{reviewer}, Cadence: config.CadenceChange,
		},
		{
			Phase: 2, PhaseName: phases[1].Name, Worker: worker,
			Reviewers: []orchestrate.Role{reviewer}, Cadence: config.CadencePhase,
		},
		{
			Phase: 3, PhaseName: phases[2].Name, Worker: worker,
			Reviewers: []orchestrate.Role{reviewer}, Cadence: config.CadenceTask,
		},
	}
	roles := orchestrate.Roles{
		Worker: worker, Reviewers: []orchestrate.Role{reviewer}, MaxRounds: 3,
	}
	plan := &orchestrate.ResumePlan{
		RunID:  "20261207-160721-launchpad-start-screen-redesign",
		Roles:  roles,
		Roster: roster,
		Final: &orchestrate.FinalLineup{
			Worker: worker, Reviewers: []orchestrate.Role{reviewer}, MaxRounds: 3,
		},
	}
	view := viewOf(
		viewPhase(1, phases[0].Name, runview.PhaseDone, viewUsage(18*time.Minute, 0.62),
			doneTask("Parse findings", 9*time.Minute, 0.31, true),
			doneTask("Show findings", 9*time.Minute, 0.31, true),
		),
		viewPhase(2, phases[1].Name, runview.PhaseActive, viewUsage(4*time.Minute, 0.15),
			openTask("Stage the bar"),
		),
		viewPhase(3, phases[2].Name, runview.PhaseQueued, orchestrate.Usage{},
			openTask("Show costs"),
		),
	)
	view.Usage = viewUsage(42*time.Minute, 1.24)
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "launchpad-start-screen-redesign",
		mode:    "careful",
		start: &orchestrate.StartPlan{Choices: []orchestrate.StartChoice{{
			Style: StyleOrchestrated, Label: "resume", Roles: roles,
		}}},
		brief: planScheduleBrief(phases),
		plan:  plan,
		resume: &ResumeInfo{
			ID: plan.RunID, Phase: 2, Task: 1, Round: 1, DocsPass: true,
			StopReason: "max rounds (3) reached", View: view,
		},
	})
	require.True(t, form.planning)

	rendered := plain(form.View(130))
	for _, want := range []string{
		"Resume at", "Phase 2: Stage bar and active components", "task 1 · round 1",
		"stopped: max rounds (3) reached",
		"Spent $1.24", "42m active", "2/4 tasks",
		"2/2", "18m", "$0.62",
	} {
		assert.Contains(t, rendered, want)
	}
	assert.NotContains(t, rendered, "Next up", "a resume shows the plan and its progress, not a raw task excerpt")

	phase1 := dashboardLine(rendered, "P1")
	assert.Contains(t, phase1, "✓", "a finished phase carries a check")
	assert.Contains(t, phase1, "2/2")
	phase2 := dashboardLine(rendered, "P2")
	assert.Contains(t, phase2, "▸", "the phase a resume continues is marked")
	assert.Contains(t, phase2, "0/1", "an active phase shows its progress")
	phase3 := dashboardLine(rendered, "P3")
	assert.Contains(t, phase3, "○", "a queued phase stays quiet")
	assert.Contains(t, phase3, "c:med", "a queued phase keeps its ratings")
	assert.Contains(t, phase3, "r:low", "a queued phase keeps its ratings")

	for _, width := range []int{130, 100, 72} {
		for line := range strings.SplitSeq(plain(form.View(width)), "\n") {
			assert.LessOrEqual(t, ansi.StringWidth(line), width,
				"no line may overflow %d columns: %q", width, line)
		}
	}
}

func TestRoleFormBoundaryUsesWideLaunchpadWidth(t *testing.T) {
	t.Parallel()
	worker := orchestrate.Role{
		Harness: "opencode",
		Model:   "accounts/fireworks/models/deepseek-v4p1-flash-1017",
	}
	reviewer := orchestrate.Role{
		Harness: "claude",
		Model:   "accounts/opencode/models/claude-sonnet-5-5",
	}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		initial: orchestrate.Roles{
			Worker:    worker,
			Reviewers: []orchestrate.Role{reviewer},
			Cadence:   config.CadencePhase,
			MaxRounds: 3,
		},
		change: "launchpad-start-screen-redesign",
		mode:   "careful",
	})

	view := plain(form.View(130))
	assert.Contains(t, view, "Agents")
	assert.Contains(t, view, "deepseek-v4p1-flash-1017")
	assert.Contains(t, view, "claude-sonnet-5-5")
	assert.Contains(t, view, "launchpad-start-screen-redesign")
	for line := range strings.SplitSeq(view, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 130, "no line may overflow 130 columns: %q", line)
	}
	rule := dashboardRow(view, func(line string) bool {
		return ansi.StringWidth(line) == 130 && strings.Contains(line, "─")
	})
	assert.NotEmpty(t, rule, "the boundary header rule spans the widened reading width")
}

func TestRoleFormSingleSessionSpansFullWidth(t *testing.T) {
	t.Parallel()
	start := &orchestrate.StartPlan{
		Choices: []orchestrate.StartChoice{
			{
				Style: StyleSingle,
				Label: "single session",
				Roles: orchestrate.Roles{Worker: orchestrate.Role{Harness: "claude"}},
			},
		},
	}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   start,
		brief:   rosterBrief(),
	})
	require.False(t, form.planning, "single session disables multi-phase planning")

	view := plain(form.View(100))

	// The master phases pane is gone; the single-session Launchpad is one column.
	assert.NotContains(t, view, "1. Phases")
	assert.Contains(t, view, "Harness")
	assert.NotContains(t, view, "Reviewers")
	assert.NotContains(t, view, "Cadence")

	for line := range strings.SplitSeq(view, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 100)
	}
}

func TestRoleFormLaunchpadKeys(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   planStart(1),
		brief:   rosterBrief(),
	})
	require.True(t, form.planning)

	// Left/right cycle presets without a pane focus or tab.
	form.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	assert.Equal(t, StyleSingle, form.styleName())
	form.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	assert.Equal(t, StyleOrchestrated, form.styleName())

	// w and r open the model picker for the run-wide worker and reviewer.
	form.Update(press('w', "w"))
	require.NotNil(t, form.editor)
	assert.Equal(t, 0, form.editor.target)
	form.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	require.Nil(t, form.editor)
	form.Update(press('r', "r"))
	require.NotNil(t, form.editor)
	assert.Equal(t, 1, form.editor.target)
	form.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	require.Nil(t, form.editor)

	// Enter starts the run; esc cancels it.
	form.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.True(t, form.finished)
	require.NotNil(t, form.result)

	other := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   planStart(1),
		brief:   rosterBrief(),
	})
	other.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	require.True(t, other.finished)
	assert.Nil(t, other.result)
}

func TestRoleFormLaunchpadSingleSessionKeys(t *testing.T) {
	t.Parallel()
	start := planStart(0)
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		start:   start,
		brief:   rosterBrief(),
	})
	require.True(t, form.single())
	assert.Contains(t, plain(form.View(100)), "Harness")
	assert.NotContains(t, plain(form.View(100)), "Reviewers")
	assert.NotContains(t, plain(form.View(100)), "Cadence")

	// The reviewer and cadence keys are inert for a single session.
	form.Update(press('r', "r"))
	assert.Nil(t, form.editor)
	before := form.runCadence()
	form.Update(press('c', "c"))
	assert.Equal(t, before, form.runCadence())
}

func TestRoleFormScopesInputToLaunchpad(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	roles.Cadence = config.CadencePhase
	start := groupedStart(1)
	start.Choices[1].Roles = roles
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		start:   start,
		brief:   groupedBrief(),
	})
	reviewers := len(form.runRoles.Reviewers)

	form.Update(press('a', "a"))
	assert.Len(t, form.runRoles.Reviewers, reviewers+1, "a adds a run-wide reviewer")
	assert.Len(t, form.roles.Reviewers, reviewers+1, "the edit reaches the current phase")

	form.Update(press('d', "d"))
	assert.Len(t, form.runRoles.Reviewers, reviewers, "d removes the last run-wide reviewer")

	form.Update(press('t', "t"))
	assert.Equal(t, 2, form.teams, "t owns the team count")

	form.Update(press('w', "w"))
	require.NotNil(t, form.editor)
	assert.Equal(t, scopeRun, form.scope, "w edits the run-wide worker")
	form.Update(tea.KeyPressMsg{Code: tea.KeyEscape})

	form.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	assert.Equal(t, 0, form.phase, "the Launchpad has no row cursor to move")
}

func TestRoleFormShowsSuggestedFinalWorker(t *testing.T) {
	t.Parallel()
	final := &orchestrate.FinalLineup{
		Worker:       orchestrate.Role{Harness: "claude", Tier: "top"},
		Reviewers:    []orchestrate.Role{{Harness: "opencode", Tier: "mid"}},
		WorkerSource: orchestrate.FinalWorkerSourceSuggested,
		WorkerReason: "high-rated change",
	}
	start := planStart(1)
	start.Choices[1].Final = final
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   start,
		brief:   rosterBrief(),
	})

	openFinalRow(form)
	view := plain(form.View(120))
	assert.Contains(t, view, "Final gate")
	assert.Contains(t, view, "suggested · high-rated change")
}

func TestRoleFormCadenceControlsFinalGate(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   testFinalStartPlan(t, testRoles(), nil),
		brief:   rosterBrief(),
	})
	require.True(t, form.planning)
	require.Equal(t, "change", form.cadence())

	openPhaseRow(form, 0)
	view := plain(form.View(120))
	assert.Contains(t, view, "Final gate")
	assert.Contains(t, view, "default", "change rows hide their own reviewers")

	// Cycle phase 1 to phase cadence: it reviews early, while phase 2 still
	// defers to the final gate.
	form.cycleCadence()
	require.Equal(t, "phase", form.cadence())
	view = plain(form.View(120))
	assert.Contains(t, view, "Final gate")
	assert.Contains(t, view, "claude · opus", "early-review rows show reviewer pills")
	assert.Contains(t, view, "final gate")

	sel := submitSelection(t, form)
	require.NotNil(t, sel.Roster)
	first, _ := orchestrate.FindLineup(sel.Roster, 1)
	second, _ := orchestrate.FindLineup(sel.Roster, 2)
	assert.Equal(t, config.CadencePhase, first.Cadence)
	assert.Equal(t, config.CadenceChange, second.Cadence)
	require.NotNil(t, sel.Final)
	assert.Equal(t, orchestrate.FinalReviewersFromRun, sel.Final.ReviewersFrom)
	assert.Equal(t, testRoles().Worker, sel.Final.Worker,
		"the fallback gate inherits the last phase's worker")
}

func TestRoleFormKeepsEditedFinalWorker(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   testFinalStartPlan(t, testRoles(), nil),
		brief:   rosterBrief(),
	})
	openFinalRow(form)
	require.Equal(t, scopeFinal, form.scope)

	chosen := orchestrate.Role{Harness: "opencode", Tier: "mid"}
	form.setRole(0, chosen)
	sel := submitSelection(t, form)
	require.NotNil(t, sel.Final)
	assert.Equal(t, chosen, sel.Final.Worker,
		"a person's final worker choice survives the run-reviewer fallback")
}

func TestRoleFormFinalGateUsesPhaseReviewers(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	roles.Cadence = config.CadenceChange
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   testFinalStartPlan(t, roles, nil),
		brief:   rosterBrief(),
	})

	chosen := orchestrate.Role{Harness: "opencode", Tier: "mid"}
	form.setRole(1, chosen)
	openFinalRow(form)
	assert.Contains(t, plain(form.View(120)), "reviewers from run")

	sel := submitSelection(t, form)
	require.NotNil(t, sel.Final)
	assert.Equal(t, []orchestrate.Role{chosen}, sel.Final.Reviewers,
		"the gate reviews with the agents the person picked")
}

func TestRoleFormClearedFinalReviewersSayNone(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   testFinalStartPlan(t, testRoles(), nil),
		brief:   rosterBrief(),
	})

	// Walk to the final gate row and delete every reviewer.
	openFinalRow(form)
	require.Equal(t, scopeFinal, form.scope)
	for len(form.finalRoles.Reviewers) > 0 {
		form.removeReviewer(1)
	}

	view := plain(form.View(120))
	assert.Contains(t, view, "no review")
	assert.Contains(t, form.View(120), warnStyle.Render("no review"),
		"an unreviewed phase and gate warn")
	assert.NotContains(t, view, "reviewers from run",
		"an emptied gate does not fall back to the run again")

	sel := submitSelection(t, form)
	require.NotNil(t, sel.Final)
	assert.Equal(t, orchestrate.FinalReviewersFromFinal, sel.Final.ReviewersFrom)
	assert.Empty(t, sel.Final.Reviewers)
}

// reviewForm builds a start screen whose roster uses the given cadences.
func reviewForm(cadences []string, final *orchestrate.FinalLineup) *roleForm {
	roles := testRoles()
	start := planStart(1)
	start.Choices[1].Roles = roles
	start.Choices[1].Final = final
	phases := rosterPhases()
	roster := make([]orchestrate.PhaseLineup, 0, len(cadences))
	for i, cadence := range cadences {
		lineup := roles.ForPhase(i+1, phases[i].Name)
		lineup.Cadence = cadence
		roster = append(roster, lineup)
	}
	start.Choices[1].Roster = roster
	return newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   start,
		brief:   rosterBrief(),
	})
}

func TestRoleFormHeaderShowsReviewPlan(t *testing.T) {
	t.Parallel()
	final := &orchestrate.FinalLineup{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
		MaxRounds: 3,
	}
	tests := []struct {
		name     string
		cadences []string
		final    *orchestrate.FinalLineup
		wantMeta string
		wantVal  string
	}{
		{
			name:     "default run",
			cadences: []string{config.CadenceChange, config.CadenceChange},
			final:    final,
			wantMeta: "final gate only",
			wantVal:  "claude · opus",
		},
		{
			name:     "phase cadence",
			cadences: []string{config.CadencePhase, config.CadencePhase},
			wantMeta: "every phase",
			wantVal:  "claude · opus",
		},
		{
			name:     "task cadence",
			cadences: []string{config.CadenceTask, config.CadenceTask},
			wantMeta: "every task",
			wantVal:  "claude · opus",
		},
		{
			name:     "mixed",
			cadences: []string{config.CadenceChange, config.CadencePhase},
			final:    final,
			wantMeta: "custom",
			wantVal:  "claude · opus",
		},
		{
			name:     "no review",
			cadences: []string{config.CadenceChange, config.CadenceChange},
			wantMeta: "verify still runs",
			wantVal:  "no review",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			form := reviewForm(test.cadences, test.final)
			assert.Equal(t, test.wantMeta, form.launchpadReviewerMeta())
			assert.Contains(t, plain(form.launchpadReviewerValue(form.launchpadRoles())), test.wantVal)
			for _, width := range []int{120, 80} {
				view := plain(form.View(width))
				assert.Contains(t, view, test.wantMeta, "at %d columns", width)
				assert.Contains(t, view, test.wantVal, "at %d columns", width)
			}
		})
	}
}

func TestRoleFormShowsSuggestedCadence(t *testing.T) {
	t.Parallel()
	final := &orchestrate.FinalLineup{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
		MaxRounds: 3,
	}
	form := reviewForm([]string{config.CadenceTask}, final)
	form.roster[0].CadenceSource = "suggested"
	form.roster[0].CadenceReason = "risk high, complexity high"

	view := plain(form.View(220))
	assert.Contains(t, view, "suggested · risk hig")
}

// gatePlanForm is a start screen whose final gate falls back to the run's
// reviewers, so its final row says "reviewers from run".
func gatePlanForm(t *testing.T) *roleForm {
	t.Helper()
	return newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   testFinalStartPlan(t, testRoles(), nil),
		brief:   rosterBrief(),
	})
}

// TestRoleFormUnreviewedEarlyCadenceWarns covers a phase or task cadence with
// no reviewers: nothing reviews the phase, so the header and row say so.
func TestRoleFormUnreviewedEarlyCadenceWarns(t *testing.T) {
	t.Parallel()
	for _, cadence := range []string{config.CadencePhase, config.CadenceTask} {
		t.Run(cadence, func(t *testing.T) {
			t.Parallel()
			roles := testRoles()
			roles.Cadence = cadence
			roles.Reviewers = nil
			start := planStart(1)
			start.Choices[1].Roles = roles
			phases := rosterPhases()
			roster := make([]orchestrate.PhaseLineup, 0, len(phases))
			for _, phase := range phases {
				lineup := roles.ForPhase(phase.Number, phase.Name)
				lineup.Cadence = cadence
				roster = append(roster, lineup)
			}
			start.Choices[1].Roster = roster
			form := newRoleForm(formOptions{
				catalog: testCatalog(),
				change:  "rate-limit-api",
				mode:    "careful",
				start:   start,
				brief:   rosterBrief(),
			})
			view := form.View(120)
			assert.Contains(t, plain(view), "no review")
			assert.Contains(t, plain(view), "verify still runs")
			assert.Contains(t, view, warnStyle.Render("no review"),
				"the row warns that nothing reviews")
			openPhaseRow(form, 0)
			table := plain(form.View(120))
			assert.NotContains(t, table, "Final gate",
				"no reviewers anywhere means no gate")
			assert.Contains(t, table, "no review")
		})
	}
}

func TestRoleFormCustomizerFitsAt80Columns(t *testing.T) {
	t.Parallel()
	form := gatePlanForm(t)
	form.customizer = true
	view := plain(form.View(80))
	assert.Contains(t, view, "PHASE")
	assert.Contains(t, view, "Phase 1: Storage")
	assert.Contains(t, view, "Final gate")
	for line := range strings.SplitSeq(view, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 80, "no line may overflow: %q", line)
	}
}

func TestRoleFormChangeCadenceHidesSavedReviewers(t *testing.T) {
	t.Parallel()
	form := gatePlanForm(t)
	form.height = 40
	openPhaseRow(form, 0)
	require.Equal(t, config.CadenceChange, form.cadence())
	require.NotEmpty(t, form.roles.Reviewers)

	form.customizer = false
	view := plain(form.View(200))
	assert.Contains(t, view, "final gate only")
	assert.Contains(t, view, "claude · opus", "the row names the final gate's reviewers")
	assert.NotContains(t, view, "+ Add reviewer")

	// The Launchpad hides the reviewer controls while review defers to the gate.
	before := len(form.roles.Reviewers)
	form.Update(press('a', "a"))
	assert.Len(t, form.roles.Reviewers, before, "a change-cadence phase does not add reviewers")
	form.Update(press('d', "d"))
	assert.Len(t, form.roles.Reviewers, before, "a change-cadence phase does not remove reviewers")

	// c brings the saved reviewers back with their agents.
	form.cycleCadence()
	require.Equal(t, config.CadencePhase, form.cadence())
	view = plain(form.View(120))
	assert.Contains(t, view, "custom", "phase 1 reviews early while phase 2 still defers")
	assert.Contains(t, view, "claude · opus")

	// And c hides them again without dropping them.
	form.cycleCadence() // phase -> task
	form.cycleCadence() // task -> change
	require.Equal(t, config.CadenceChange, form.cadence())
	assert.Len(t, form.roles.Reviewers, before, "the saved reviewers stay in the lineup")
	assert.Contains(t, plain(form.View(200)), "final gate only")

	form.submit()
	require.NotNil(t, form.resultRoster)
	lineup, ok := orchestrate.FindLineup(form.resultRoster, 1)
	require.True(t, ok)
	assert.Equal(t, config.CadenceChange, lineup.Cadence)
	assert.Len(t, lineup.Reviewers, before, "the change phase carries its saved reviewers")
}

func TestBoundaryPickerCyclesCadenceFromAgentsPane(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog:   testCatalog(),
		initial:   testRoles(),
		change:    "rate-limit-api",
		mode:      "careful",
		maxRounds: 3,
		allowKeep: true,
	})
	require.False(t, form.planning, "a boundary picker has no phase roster")
	require.Equal(t, config.CadenceChange, form.cadence())

	view := plain(form.View(100))
	assert.Contains(t, view, "The final gate reviews this phase. Press c to review it on its own.")
	assert.Contains(t, view, "c cadence", "the boundary footer names the cadence key")
	assert.NotContains(t, view, "claude · opus", "the saved reviewer card is hidden")

	before := len(form.roles.Reviewers)
	form.Update(press('a', "a"))
	form.Update(press('d', "d"))
	assert.Len(t, form.roles.Reviewers, before, "hidden reviewers are not editable")

	form.Update(press('c', "c"))
	require.Equal(t, config.CadencePhase, form.cadence())
	view = plain(form.View(100))
	assert.Contains(t, view, "Reviewers")
	assert.Contains(t, view, "claude · opus", "the saved reviewer returns")
	assert.NotContains(t, view, "Press c to review it on its own.")

	form.setRole(1, orchestrate.Role{Harness: "opencode", Tier: "mid"})
	assert.Len(t, form.roles.Reviewers, before, "the visible reviewer is editable")

	form.submit()
	require.NotNil(t, form.result)
	assert.Equal(t, config.CadencePhase, form.result.Cadence, "the boundary returns the new cadence")
	require.Len(t, form.result.Reviewers, before)
	assert.Equal(t, "opencode", form.result.Reviewers[0].Harness)
}

// TestBoundaryPickerUsesRunRoundBudget keeps the pre-run picker's old rule: a
// saved lineup's own budget never replaces the budget the run was started with.
func TestBoundaryPickerUsesRunRoundBudget(t *testing.T) {
	t.Parallel()
	initial := testRoles()
	initial.MaxRounds = 7
	form := newRoleForm(formOptions{
		catalog:   testCatalog(),
		initial:   initial,
		change:    "rate-limit-api",
		mode:      "careful",
		maxRounds: 2,
		allowKeep: true,
	})
	require.False(t, form.planning, "a boundary picker has no phase roster")
	form.roles.MaxRounds = initial.MaxRounds

	assert.Equal(t, 2, form.currentMaxRounds(), "the run's budget wins over the lineup's")
	form.submit()
	require.NotNil(t, form.result)
	assert.Equal(t, 2, form.result.MaxRounds, "the boundary picker returns the run budget")
}

func TestPickRejectsZeroBudget(t *testing.T) {
	t.Parallel()
	_, err := Pick(context.Background(), PickOptions{
		Catalog:   testCatalog(),
		Initial:   testRoles(),
		Change:    "rate-limit-api",
		MaxRounds: 0,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "max_rounds")

	zeroRoles := orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
	}
	_, err = Pick(context.Background(), PickOptions{
		Catalog: testCatalog(),
		Change:  "rate-limit-api",
		Start: &orchestrate.StartPlan{
			Initial: 1,
			Choices: []orchestrate.StartChoice{
				{Style: StyleSingle, Label: "single", Roles: orchestrate.Roles{Worker: zeroRoles.Worker, MaxRounds: 1}},
				{Style: StyleOrchestrated, Label: "orchestrated", Roles: zeroRoles},
			},
		},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "max_rounds")
}

func TestRoleFormBudgetPrecedence(t *testing.T) {
	t.Parallel()
	zeroRoles := orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
	}
	styleRoles := zeroRoles
	styleRoles.MaxRounds = 4
	start := &orchestrate.StartPlan{
		Initial: 1,
		Choices: []orchestrate.StartChoice{
			{Style: StyleSingle, Label: "single", Roles: orchestrate.Roles{Worker: zeroRoles.Worker, MaxRounds: 1}},
			{Style: StyleOrchestrated, Label: "orchestrated", Roles: styleRoles},
		},
	}

	fromStyle := newRoleForm(formOptions{
		catalog: testCatalog(),
		start:   start,
	})
	assert.Equal(t, 4, fromStyle.currentMaxRounds(), "selected style supplies budget on a start screen")

	lineupRoles := zeroRoles
	lineupRoles.MaxRounds = 5
	fromBoundary := newRoleForm(formOptions{
		catalog:   testCatalog(),
		initial:   lineupRoles,
		maxRounds: 2,
	})
	assert.Equal(t, 2, fromBoundary.currentMaxRounds(), "options budget wins on a boundary picker")
}

func TestRoleFormRatingBadgesTone(t *testing.T) {
	t.Parallel()
	brief := rosterBrief()
	brief.Ratings = change.Ratings{Complexity: change.LevelHigh, Risk: change.LevelMedium}
	brief.Phases[0].Complexity = change.LevelHigh
	brief.Phases[0].Risk = change.LevelLow
	brief.Phases[1].Complexity = ""
	brief.Phases[1].Risk = ""
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		start:   planStart(1),
		brief:   brief,
	})
	openPhaseRow(form, 0)
	rows := form.View(120)
	assert.Contains(t, rows, failStyle.Render("c:high"), "a high complexity rating uses red")
	assert.Equal(t, warnStyle.Render("c:med"), ratingBadge("c", change.LevelMedium), "a medium rating uses amber")
	assert.Contains(t, rows, subtleStyle.Render("r:low"), "a low risk rating stays quiet")

	brief.Ratings = change.Ratings{}
	brief.Phases[0].Complexity = ""
	brief.Phases[0].Risk = ""
	form = newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		start:   planStart(1),
		brief:   brief,
	})
	openPhaseRow(form, 0)
	plainRows := plain(form.View(120))
	assert.NotContains(t, plainRows, "c:", "an unrated change shows no complexity badge")
	assert.NotContains(t, plainRows, "r:", "an unrated change shows no risk badge")
}

func TestRoleFormNoReviewersSaysNone(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	roles.Reviewers = nil
	start := planStart(1)
	start.Choices[1].Roles = roles
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   start,
		brief:   rosterBrief(),
	})
	assert.NotContains(t, plain(form.View(160)), "Final gate", "no reviewers and no final config means no gate")

	view := plain(form.View(160))
	assert.Contains(t, view, "no review")
	assert.NotContains(t, view, "final review")
}

func TestRoleFormAgentCardsSplitIdentityAndTelemetry(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Harness["opencode"] = config.HarnessConfig{Tiers: map[string]string{
		"top": "fireworks-ai/accounts/fireworks/models/glm-5p3",
	}}
	catalog := NewCatalog(cfg, nil).
		WithPrices(pricing.New(map[string]map[string]pricing.Price{
			"fireworks-ai": {
				"accounts/fireworks/models/glm-5p3": {Input: 0.15, Output: 0.5},
			},
		})).
		WithQuality(quality.New([]quality.Score{{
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
			Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "mid"}},
			MaxRounds: 3,
		},
		change:    "rate-limit-api",
		mode:      "careful",
		maxRounds: 3,
	})
	form.Update(press('w', "w"))
	require.NotNil(t, form.editor)
	view := plain(form.editor.View(120))
	assert.Contains(t, view, "$0.15/$0.50")
	assert.Contains(t, view, "31.7")
	assert.Contains(t, view, "80 t/s")
	assert.Contains(t, view, "fireworks-ai")

	form.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	boundary := plain(form.View(120))
	assert.Contains(t, boundary, "opencode · GLM-5.3 (Max)")
	assert.NotContains(t, boundary, "$0.15", "pricing stays in the model picker")
	assert.NotContains(t, boundary, "reviewer 1", "redundant role notes are gone")
	assert.NotContains(t, boundary, "  worker", "the WORKER header already names the role")
}

func TestRoleFormLaunchpadFooter(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	roles.Cadence = config.CadencePhase
	start := groupedStart(1)
	start.Choices[1].Roles = roles
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		start:   start,
		brief:   groupedBrief(),
	})

	footer := plain(form.startHints(200))
	assert.Contains(t, footer, "enter  Start")
	assert.Contains(t, footer, "w worker")
	assert.Contains(t, footer, "r reviewer")
	assert.Contains(t, footer, "c cadence")
	assert.Contains(t, footer, "t teams")
	assert.Contains(t, footer, "esc cancel")

	// A single-session footer drops the reviewer, cadence, and team keys.
	single := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		start:   planStart(0),
		brief:   groupedBrief(),
	})
	footer = plain(single.startHints(200))
	assert.Contains(t, footer, "w worker")
	assert.NotContains(t, footer, "reviewer")
	assert.NotContains(t, footer, "cadence")
	assert.NotContains(t, footer, "teams")
}

func TestRoleFormPhaseCustomizerTable(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   testFinalStartPlan(t, testRoles(), nil),
		brief:   rosterBrief(),
	})
	require.True(t, form.canCustomize())
	require.Contains(t, plain(form.View(100)), "p phases")

	form.Update(press('p', "p"))
	require.True(t, form.customizer)

	view := plain(form.View(100))
	assert.Contains(t, view, "PHASE")
	assert.Contains(t, view, "RISK")
	assert.Contains(t, view, "BUILD")
	assert.Contains(t, view, "REVIEW")
	assert.Contains(t, view, "Phase 1: Storage")
	assert.Contains(t, view, "Phase 2: API")
	assert.Contains(t, view, "Final gate")
	assert.Contains(t, view, "default", "untouched rows stay quiet")
	assert.Contains(t, view, "0/2 tasks", "the context footer names the selected phase")
	assert.Contains(t, view, "[ ] Store the row")
	for _, width := range []int{80, 100, 180} {
		for line := range strings.SplitSeq(plain(form.View(width)), "\n") {
			assert.LessOrEqual(t, ansi.StringWidth(line), width, "no line may overflow %d: %q", width, line)
		}
	}

	// Esc returns to the Launchpad rather than ending the picker, and the
	// Launchpad goes back to the run-wide assignment it shows by default.
	form.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	require.Equal(t, scopePhase, form.scope)
	form.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.False(t, form.customizer)
	assert.False(t, form.finished)
	assert.Equal(t, scopeRun, form.scope, "esc returns to the run, not the last row")
	assert.Equal(t, 0, form.phase, "esc restores the change's current phase")
	launchpad := plain(form.View(100))
	assert.NotContains(t, launchpad, "Next up", "fresh runs show no raw task excerpt")
	assert.Contains(t, launchpad, "Cadence", "the run-wide cadence row returns")

	form.Update(press('w', "w"))
	require.NotNil(t, form.editor)
	assert.Equal(t, scopeRun, form.scope, "w edits the run-wide worker")
	form.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
}

func TestRoleFormPhaseCustomizerOverridesAndResets(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		start:   planStart(1),
		brief:   rosterBrief(),
	})
	form.Update(press('p', "p"))
	form.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	require.Equal(t, scopePhase, form.scope)
	require.Equal(t, 1, form.phase)

	form.setRole(0, orchestrate.Role{Harness: "opencode", Model: "edited"})
	view := plain(form.View(96))
	assert.Contains(t, view, "opencode · edited *", "a phase override is marked")
	lineup, _ := orchestrate.FindLineup(form.roster, 2)
	assert.Equal(t, "edited", lineup.Worker.Model)

	form.Update(press('x', "x"))
	view = plain(form.View(96))
	assert.NotContains(t, view, "edited", "reset restores the run-wide worker")
	lineup, _ = orchestrate.FindLineup(form.roster, 2)
	assert.Equal(t, testRoles().Worker, lineup.Worker)

	// The cadence key edits the selected phase and shows the new value.
	form.Update(press('c', "c"))
	assert.Equal(t, config.CadencePhase, form.roles.Cadence)
	view = plain(form.View(96))
	assert.Contains(t, view, "every phase *")
	form.Update(press('x', "x"))
	lineup, _ = orchestrate.FindLineup(form.roster, 2)
	assert.Equal(t, config.CadenceChange, lineup.Cadence, "reset restores the common cadence")
}

func TestRoleFormPhaseCustomizerGateRow(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		start:   testFinalStartPlan(t, testRoles(), nil),
		brief:   rosterBrief(),
	})
	form.Update(press('p', "p"))
	form.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	form.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	require.Equal(t, scopeFinal, form.scope)
	require.NotNil(t, form.final)

	form.setRole(1, orchestrate.Role{Harness: "opencode", Tier: "mid"})
	view := plain(form.View(96))
	assert.Contains(t, view, "opencode · gpt-5 *", "an edited gate reviewer is marked")
	assert.Contains(t, view, "Final gate ·", "the context footer explains the gate")

	form.Update(press('x', "x"))
	view = plain(form.View(96))
	assert.NotContains(t, view, "opencode · gpt-5", "reset returns the gate to its planned reviewers")
	require.Len(t, form.final.Reviewers, 1)
	assert.Equal(t, testRoles().Reviewers[0], form.final.Reviewers[0])

	// Esc leaves the gate row for the run-wide assignment.
	form.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.False(t, form.customizer)
	assert.Equal(t, scopeRun, form.scope, "esc leaves the gate row for the run")
	assert.Contains(t, plain(form.View(96)), "Cadence", "the run-wide controls return")
	form.Update(press('w', "w"))
	require.NotNil(t, form.editor)
	assert.Equal(t, scopeRun, form.scope, "w edits the run-wide worker")
	form.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
}

func TestRoleFormPhaseCustomizerOnePhase(t *testing.T) {
	t.Parallel()
	phases := rosterPhases()[:1]
	brief := &implement.Brief{
		Phase:  phases[0],
		Next:   phases[0].Tasks[0],
		Phases: phases,
		Total:  2,
	}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		start:   planStart(1),
		brief:   brief,
	})
	require.False(t, form.planning)
	require.True(t, form.canCustomize())

	form.Update(press('p', "p"))
	view := plain(form.View(100))
	assert.Contains(t, view, "Phase 1: Storage")
	assert.NotContains(t, view, "Phase 2: API")

	form.setRole(0, orchestrate.Role{Harness: "opencode", Model: "edited"})
	view = plain(form.View(100))
	assert.Contains(t, view, "opencode · edited *")

	form.Update(press('x', "x"))
	view = plain(form.View(100))
	assert.NotContains(t, view, "edited")
	assert.Equal(t, testRoles().Worker, form.roles.Worker, "reset restores the preset's worker")
}

func TestRoleFormPhaseCustomizerOpensPickerForSelectedRow(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		start:   testFinalStartPlan(t, testRoles(), nil),
		brief:   rosterBrief(),
	})
	form.Update(press('p', "p"))
	form.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	form.Update(press('w', "w"))
	require.NotNil(t, form.editor)
	assert.Contains(t, form.editor.heading(), "Phase 2: API")

	form.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	require.Nil(t, form.editor)

	form.Update(press('r', "r"))
	require.NotNil(t, form.editor)
	assert.Contains(t, form.editor.heading(), "Reviewer (Phase 2: API)")
	form.Update(tea.KeyPressMsg{Code: tea.KeyEscape})

	// s starts the run from the table.
	form.Update(press('s', "s"))
	require.True(t, form.finished)
	require.NotNil(t, form.result)
}

func TestRoleEditorAlignedModelTable(t *testing.T) {
	t.Parallel()
	catalog := Catalog{Harnesses: []HarnessChoice{{
		Name: "opencode",
		Models: []ModelChoice{
			{Label: "glm", Model: "fireworks-ai/accounts/fireworks/models/glm-5p3"},
		},
	}}}
	catalog = catalog.WithPrices(pricing.New(map[string]map[string]pricing.Price{
		"fireworks-ai": {
			"accounts/fireworks/models/glm-5p3": {Input: 1.4, Output: 4.4},
		},
	}))
	catalog = catalog.WithQuality(quality.New([]quality.Score{{
		Name:                  "GLM-5.3 (Max)",
		Slug:                  "glm-5-3",
		Creator:               "z-ai",
		Evaluations:           map[string]float64{"artificial_analysis_intelligence_index": 31.7},
		OutputTokensPerSecond: new(80.0),
	}}))
	editor := newRoleEditor(catalog, orchestrate.Role{
		Harness: "opencode", Model: "fireworks-ai/accounts/fireworks/models/glm-5p3",
	}, 1, 100)
	editor.targetLabel = "Reviewer (Phase 2: API)"

	view := plain(editor.View(100))
	assert.Contains(t, view, "Select Reviewer (Phase 2: API)")
	for _, header := range []string{"MODEL", "PROVIDER", "COST (in/out)", "IQ", "SPEED"} {
		assert.Contains(t, view, header)
	}
	assert.Contains(t, view, "fireworks-ai")
	assert.Contains(t, view, "GLM-5.3 (Max)")
	assert.Contains(t, view, "$1.40/$4.40")
	assert.Contains(t, view, "IQ 31.7")
	assert.Contains(t, view, "80 t/s")
	for _, width := range []int{80, 100} {
		for line := range strings.SplitSeq(plain(editor.View(width)), "\n") {
			assert.LessOrEqual(t, ansi.StringWidth(line), width, "no line may overflow %d: %q", width, line)
		}
	}
}

// rosterPhases is a two-phase TODO for roster tests.
func rosterPhases() []change.Phase {
	return []change.Phase{
		{
			Name: "Phase 1: Storage", Number: 1,
			Tasks: []change.Task{
				{Text: "Store the row", Line: 10},
				{Text: "Docs: none (test)", Line: 11},
			},
		},
		{
			Name: "Phase 2: API", Number: 2,
			Tasks: []change.Task{
				{Text: "Serve the row", Line: 20},
				{Text: "Docs: none (test)", Line: 21},
			},
		},
	}
}

// rosterBrief is the start-screen plan for roster tests.
func rosterBrief() *implement.Brief {
	phases := rosterPhases()
	return &implement.Brief{
		Phase:  phases[0],
		Next:   phases[0].Tasks[0],
		Phases: phases,
		Done:   0,
		Total:  4,
	}
}

// planStart offers a single session and one orchestrated choice.
func planStart(initial int) *orchestrate.StartPlan {
	return &orchestrate.StartPlan{
		Initial: initial,
		Choices: []orchestrate.StartChoice{
			{
				Style: StyleSingle,
				Label: "single session",
				Roles: orchestrate.Roles{
					Worker:    orchestrate.Role{Harness: "claude"},
					MaxRounds: 1,
				},
			},
			{Style: StyleOrchestrated, Label: "careful", Profile: "careful", Roles: testRoles()},
		},
	}
}

// testFinalStartPlan builds a StartPlan with config populated so Draft can
// replan the final gate from the roster.
func testFinalStartPlan(
	t *testing.T,
	roles orchestrate.Roles,
	roster []orchestrate.PhaseLineup,
) *orchestrate.StartPlan {
	t.Helper()
	cfg := config.Config{
		DefaultHarness: roles.Worker.Harness,
		Implement: config.ImplementConfig{
			Style:         config.StyleOrchestrated,
			Worker:        roles.Worker.String(),
			ReviewCadence: roles.Cadence,
			MaxRounds:     roles.MaxRounds,
		},
	}
	for _, r := range roles.Reviewers {
		cfg.Implement.Reviewers = append(cfg.Implement.Reviewers, r.String())
	}
	plan, err := orchestrate.PlanStart(orchestrate.StartInput{Config: cfg})
	require.NoError(t, err)
	if len(roster) > 0 {
		idx := plan.Initial
		plan.Choices[idx].Roster = orchestrate.CloneLineups(roster)
		plan.Choices[idx].Final, err = plan.Choices[idx].PlanFinal(roster)
		require.NoError(t, err)
	}
	return &plan
}

// submitSelection submits form and returns the resulting Selection.
func submitSelection(t *testing.T, form *roleForm) *Selection {
	t.Helper()
	form.submit()
	require.True(t, form.finished, "submit should finish form, got errMsg=%q", form.errMsg)
	require.NotNil(t, form.result)
	return &Selection{
		Style:   form.styleName(),
		Profile: form.styleProfile(),
		Roles:   *form.result,
		Roster:  form.resultRoster,
		Final:   form.resultFinal,
		Pair:    form.resultPair,
		Teams:   form.selectionTeams(),
		Plan:    form.resultPlan,
	}
}

func TestStyleSelectionUsesProfile(t *testing.T) {
	t.Parallel()
	careful := testRoles()
	careful.MaxRounds = 5
	careful.Reviewers = append(careful.Reviewers, orchestrate.Role{Harness: "opencode", Tier: "mid"})
	start := &orchestrate.StartPlan{
		Initial: 2,
		Choices: []orchestrate.StartChoice{
			{
				Style: StyleSingle,
				Label: "single session",
				Roles: orchestrate.Roles{Worker: orchestrate.Role{Harness: "claude"}, MaxRounds: 1},
			},
			{Style: StyleOrchestrated, Label: "orchestrated", Roles: testRoles()},
			{Style: StyleOrchestrated, Label: "careful", Profile: "careful", Roles: careful},
		},
	}

	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		start:   start,
	})

	assert.Equal(t, StyleOrchestrated, form.styleName())
	assert.Equal(t, "careful", form.styleProfile())
	want := careful
	want.Cadence = config.CadenceChange
	assert.Equal(t, want, form.roles)
	assert.Contains(t, plain(form.View(100)), "careful")
}

func TestDashboardHUDShowsProfile(t *testing.T) {
	t.Parallel()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       time.Now,
	})

	header := plain(model.renderHeader(120))
	assert.Contains(t, header, "Implement  rate-limit-api  · careful")

	model.profile = ""
	header = plain(model.renderHeader(120))
	assert.Contains(t, header, "Implement  rate-limit-api")
	assert.NotContains(t, header, " · careful")
}

func TestRoleFormPlansEveryPhase(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	roles.Cadence = config.CadencePhase
	start := planStart(1)
	start.Choices[1].Roles = roles
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   start,
		brief:   rosterBrief(),
	})
	require.True(t, form.planning)

	openPhaseRow(form, 0)
	view := plain(form.View(100))
	assert.Contains(t, view, "Phase 1: Storage")
	assert.Contains(t, view, "Phase 2: API")
	assert.NotContains(t, view, "Serve the row")

	openPhaseRow(form, 1)
	assert.Equal(t, 1, form.phase)
	view = plain(form.View(100))
	assert.Contains(t, view, "Serve the row")
	assert.NotContains(t, view, "Store the row")

	form.setRole(0, orchestrate.Role{Harness: "opencode", Model: "phase-two"})
	assert.Equal(t, "phase-two", form.roles.Worker.Model)

	sel := submitSelection(t, form)
	require.Len(t, sel.Roster, 2)
	first, _ := orchestrate.FindLineup(sel.Roster, 1)
	second, _ := orchestrate.FindLineup(sel.Roster, 2)
	assert.Equal(t, testRoles().Worker, first.Worker, "editing phase 2 leaves phase 1 alone")
	assert.Equal(t, "phase-two", second.Worker.Model)
}

// ratingRosterStart offers a by rating choice with a per-phase roster.
func ratingRosterStart(t *testing.T, initial int) *orchestrate.StartPlan {
	t.Helper()
	quick := testRoles()
	quick.Worker = orchestrate.Role{Harness: "claude", Model: "quick-worker"}
	quick.Reviewers = []orchestrate.Role{{Harness: "claude", Model: "quick-reviewer"}}
	quick.Cadence = config.CadenceChange

	careful := testRoles()
	careful.Worker = orchestrate.Role{Harness: "claude", Model: "careful-worker"}
	careful.Reviewers = []orchestrate.Role{{Harness: "claude", Model: "careful-reviewer"}}
	careful.Cadence = config.CadencePhase

	roster := []orchestrate.PhaseLineup{
		{
			Phase:     1,
			PhaseName: "Phase 1: Storage",
			Worker:    quick.Worker,
			Reviewers: quick.Reviewers,
			Cadence:   quick.Cadence,
			Profile:   "quick",
		},
		{
			Phase:     2,
			PhaseName: "Phase 2: API",
			Worker:    careful.Worker,
			Reviewers: careful.Reviewers,
			Cadence:   careful.Cadence,
			Profile:   "careful",
		},
	}
	ratingPlan := testFinalStartPlan(t, testRoles(), roster)
	byRating := ratingPlan.Choices[ratingPlan.Initial]
	byRating.Label = "by rating"

	return &orchestrate.StartPlan{
		Initial: initial,
		Choices: []orchestrate.StartChoice{
			{
				Style: StyleSingle,
				Label: "single session",
				Roles: orchestrate.Roles{Worker: orchestrate.Role{Harness: "claude"}, MaxRounds: 1},
			},
			byRating,
			{Style: StyleOrchestrated, Label: "orchestrated", Roles: testRoles()},
		},
	}
}

func TestRoleFormRatingRosterAndBadges(t *testing.T) {
	t.Parallel()
	brief := rosterBrief()
	brief.Ratings = change.Ratings{Complexity: change.LevelHigh, Risk: change.LevelMedium}
	brief.Phases[0].Complexity = change.LevelLow
	brief.Phases[1].Complexity = change.LevelHigh
	brief.Phases[1].Risk = change.LevelMedium

	form := newRoleForm(formOptions{
		catalog:       testCatalog(),
		change:        "rate-limit-api",
		start:         ratingRosterStart(t, 1),
		brief:         brief,
		profileName:   "quick",
		profileSource: "complexity/risk",
	})

	require.True(t, form.planning)

	header := plain(form.renderHeader(160))
	assert.Contains(t, header, "c:high r:med")
	assert.NotContains(t, header, "Ratings:")
	assert.Contains(t, plain(form.View(160)), "quick from complexity/risk")

	openPhaseRow(form, 0)
	rows := plain(form.View(160))
	assert.Contains(t, rows, "c:low")
	openPhaseRow(form, 1)
	rows = plain(form.View(160))
	assert.Contains(t, rows, "c:high r:med")
	assert.NotContains(t, rows, "(from change)")

	// Navigating away keeps the prefill; editing the phase clears it.
	openPhaseRow(form, 0)
	first, _ := orchestrate.FindLineup(form.roster, 1)
	assert.Equal(t, "quick", first.Profile)
	form.setRole(0, orchestrate.Role{Harness: "claude", Model: "edited"})
	first, _ = orchestrate.FindLineup(form.roster, 1)
	assert.Empty(t, first.Profile, "an edit clears the profile that prefilled the phase")

	sel := submitSelection(t, form)
	first, _ = orchestrate.FindLineup(sel.Roster, 1)
	second, _ := orchestrate.FindLineup(sel.Roster, 2)
	assert.Empty(t, first.Profile)
	assert.Equal(t, "careful", second.Profile)
}

func TestRoleFormStyleChangeUsesRatingRoster(t *testing.T) {
	t.Parallel()
	start := planStart(1)
	start.Choices = append(start.Choices, ratingRosterStart(t, 1).Choices[1])
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		start:   start,
		brief:   rosterBrief(),
	})
	for _, lineup := range form.roster {
		assert.NotEqual(t, "quick", lineup.Profile, "the careful profile fills every phase")
	}

	form.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	assert.Equal(t, "by rating", form.styleLabel())
	sel := submitSelection(t, form)
	first, _ := orchestrate.FindLineup(sel.Roster, 1)
	assert.Equal(t, "quick", first.Profile)
	second, _ := orchestrate.FindLineup(sel.Roster, 2)
	assert.Equal(t, "careful", second.Profile)
	assert.Equal(t, config.CadencePhase, second.Cadence, "the phase keeps its profile's cadence")
}

func TestRoleFormCustomizerShowsPhaseRatingsAndReasons(t *testing.T) {
	t.Parallel()
	brief := rosterBrief()
	brief.Phases[0].Complexity = change.LevelLow
	brief.Phases[0].ComplexityReason = "(mechanical rename)"
	brief.Phases[0].Risk = change.LevelHigh
	brief.Phases[0].RiskReason = "(public feed contract)"
	brief.Phases[1].Complexity = change.LevelMedium
	brief.Phases[1].ComplexityReason = "(touches parser)"

	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		start:   planStart(1),
		brief:   brief,
	})

	openPhaseRow(form, 0)
	first := plain(form.View(80))
	assert.Contains(t, first, "c:low")
	assert.Contains(t, first, "r:high")
	assert.Contains(t, first, "public feed contract")
	assert.Contains(t, first, "Store the row", "the next task sits below the ratings")

	// Moving to phase 2 updates the note to phase 2's ratings and omits unset Risk.
	openPhaseRow(form, 1)
	second := plain(form.View(80))
	assert.Contains(t, second, "c:med")
	assert.Contains(t, second, "touches parser")
	assert.NotContains(t, second, "r:")

	// Narrow panes fit the context lines without overflowing width.
	openPhaseRow(form, 0)
	for line := range strings.SplitSeq(plain(form.View(60)), "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 60, "no line may overflow: %q", line)
	}
}

func TestRoleFormEditsFinalGateRow(t *testing.T) {
	t.Parallel()
	final := &orchestrate.FinalLineup{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "top"},
		Reviewers: []orchestrate.Role{{Harness: "opencode", Tier: "mid"}},
		MaxRounds: 2,
	}
	start := planStart(1)
	start.Choices[1].Final = final
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   start,
		brief:   rosterBrief(),
	})

	openFinalRow(form)
	view := plain(form.View(120))
	assert.Contains(t, view, "Final gate")
	assert.Equal(t, final.Worker, form.finalRoles.Worker)
	assert.NotEqual(t, final.Worker, form.roles.Worker, "the final gate has its own lineup")

	require.Equal(t, scopeFinal, form.scope)

	form.setRole(0, orchestrate.Role{Harness: "claude", Model: "final-opus"})
	require.NotNil(t, form.final)
	assert.Equal(t, "final-opus", form.final.Worker.Model)

	form.setRole(1, orchestrate.Role{Harness: "claude", Tier: "fast"})
	assert.Equal(t, "final", form.final.ReviewersFrom,
		"editing the final reviewers records that they came from final config")

	first, ok := orchestrate.FindLineup(form.roster, 1)
	require.True(t, ok)
	assert.Equal(t, "claude", first.Worker.Harness)
	assert.Empty(t, first.Worker.Model, "editing the gate leaves the phase roster alone")

	form.addReviewer()
	require.Len(t, form.finalRoles.Reviewers, 2)

	form.Update(press('s', "s"))
	require.True(t, form.finished)
	require.NotNil(t, form.resultFinal)
	assert.Equal(t, "final-opus", form.resultFinal.Worker.Model)
	assert.Len(t, form.resultFinal.Reviewers, 2)
	assert.Equal(t, 2, form.resultFinal.MaxRounds, "the final budget is preserved")
}

func TestRoleFormStyleChangeSwapsFinalGate(t *testing.T) {
	t.Parallel()
	first := &orchestrate.FinalLineup{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "top"},
		MaxRounds: 2,
	}
	second := &orchestrate.FinalLineup{
		Worker:    orchestrate.Role{Harness: "opencode", Tier: "mid"},
		MaxRounds: 3,
	}
	start := planStart(1)
	start.Choices[1].Final = first
	start.Choices = append(start.Choices, orchestrate.StartChoice{
		Style:   StyleOrchestrated,
		Label:   "fast",
		Profile: "fast",
		Roles:   testRoles(),
		Final:   second,
		Teams:   1,
	})
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   start,
		brief:   rosterBrief(),
	})
	require.NotNil(t, form.final)
	assert.Equal(t, first.Worker, form.finalRoles.Worker)

	form.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	require.NotNil(t, form.final)
	assert.Equal(t, second.Worker, form.final.Worker)
	assert.Equal(t, second.Worker, form.finalRoles.Worker)
}

func TestRoleFormSinglePhaseCanEditFinalGate(t *testing.T) {
	t.Parallel()
	phases := rosterPhases()[:1]
	brief := &implement.Brief{
		Phase:  phases[0],
		Next:   phases[0].Tasks[0],
		Phases: phases,
		Total:  2,
	}
	final := &orchestrate.FinalLineup{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "top"},
		Reviewers: []orchestrate.Role{{Harness: "opencode", Tier: "mid"}},
		MaxRounds: 2,
	}
	start := planStart(1)
	start.Choices[1].Final = final
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   start,
		brief:   brief,
	})
	require.False(t, form.planning, "one phase needs no phase plan")
	require.NotNil(t, form.final)

	openFinalRow(form)
	assert.Contains(t, plain(form.View(120)), "Final gate")
	require.Equal(t, scopeFinal, form.scope, "the final row is reachable without a phase plan")
	form.setRole(0, orchestrate.Role{Harness: "claude", Model: "single-final"})
	require.Equal(t, "single-final", form.finalRoles.Worker.Model)

	openPhaseRow(form, 0)
	require.NotEqual(t, scopeFinal, form.scope, "the next row returns to the current lineup")

	openFinalRow(form)
	require.Equal(t, scopeFinal, form.scope)
	form.Update(press('s', "s"))
	require.True(t, form.finished)
	require.NotNil(t, form.resultFinal)
	assert.Equal(t, "single-final", form.resultFinal.Worker.Model)
	assert.Equal(t, testRoles().Worker, form.result.Worker,
		"the phase lineup stays separate from the final gate")
}

func TestRoleFormResumeKeepsSavedFinalGate(t *testing.T) {
	t.Parallel()
	saved := &orchestrate.FinalLineup{
		Worker:    orchestrate.Role{Harness: "claude", Model: "saved-final"},
		Reviewers: []orchestrate.Role{{Harness: "opencode", Model: "saved-final-review"}},
		MaxRounds: 4,
	}
	plan := &orchestrate.ResumePlan{
		RunID: "run-1",
		Roles: testRoles(),
		Final: saved,
		Teams: 1,
	}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   planStart(1),
		brief:   rosterBrief(),
		resume:  &ResumeInfo{ID: "run-1"},
		plan:    plan,
	})
	require.NotNil(t, form.final)
	assert.Equal(t, "saved-final", form.final.Worker.Model)

	// Move to the final gate row, change its worker, and submit.
	openFinalRow(form)
	require.Equal(t, scopeFinal, form.scope)
	form.setRole(0, orchestrate.Role{Harness: "claude", Model: "edited-final"})
	form.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	form.Update(press('s', "s"))
	require.True(t, form.finished)
	require.NotNil(t, form.resultPlan)
	require.NotNil(t, form.resultPlan.Final)
	assert.Equal(t, "edited-final", form.resultPlan.Final.Worker.Model)
	assert.Equal(t, "saved-final-review", form.resultPlan.Final.Reviewers[0].Model)
	assert.Equal(t, 4, form.resultPlan.Final.MaxRounds)
	assert.Equal(t, "run-1", form.resultPlan.RunID, "the plan keeps its run id")
}

func TestRoleFormSingleSessionHasNoRoster(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   planStart(0),
		brief:   rosterBrief(),
	})
	require.False(t, form.planning)
	assert.Empty(t, form.roster)

	sel := submitSelection(t, form)
	assert.Empty(t, sel.Roster)
}

func TestRoleFormResumeKeepsSavedRoster(t *testing.T) {
	t.Parallel()
	saved := []orchestrate.PhaseLineup{
		{
			Phase:     1,
			PhaseName: "Storage",
			Worker:    orchestrate.Role{Harness: "claude", Model: "saved-one"},
			Reviewers: []orchestrate.Role{{Harness: "claude", Model: "saved-review"}},
		},
		{
			Phase:     2,
			PhaseName: "API",
			Worker:    orchestrate.Role{Harness: "claude", Model: "saved-two"},
		},
	}
	plan := &orchestrate.ResumePlan{
		RunID:  "run-1",
		Roles:  saved[0].Roles(3),
		Roster: saved,
		Teams:  1,
	}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start: &orchestrate.StartPlan{
			Choices: []orchestrate.StartChoice{
				{Style: StyleOrchestrated, Label: "careful", Profile: "careful", Roles: testRoles()},
			},
		},
		brief:  rosterBrief(),
		resume: &ResumeInfo{ID: "run-1"},
		plan:   plan,
	})
	require.True(t, form.planning)
	require.Len(t, form.roster, 2)
	assert.Equal(t, "saved-one", form.roles.Worker.Model)

	openPhaseRow(form, 0)
	assert.Equal(t, "saved-one", form.roles.Worker.Model)
	openPhaseRow(form, 1)
	assert.Equal(t, "saved-two", form.roles.Worker.Model)

	form.Update(press('s', "s"))
	require.True(t, form.finished)
	require.NotNil(t, form.resultPlan)
	require.Len(t, form.resultPlan.Roster, 2)
	assert.Equal(t, "saved-two", form.resultPlan.Roster[1].Worker.Model)
}

func TestRoleFormResumeWithoutRosterKeepsBoundaryPicker(t *testing.T) {
	t.Parallel()
	plan := &orchestrate.ResumePlan{RunID: "run-1", Roles: testRoles(), Teams: 1}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start: &orchestrate.StartPlan{
			Choices: []orchestrate.StartChoice{
				{Style: StyleOrchestrated, Label: "careful", Profile: "careful", Roles: testRoles()},
			},
		},
		brief:  rosterBrief(),
		resume: &ResumeInfo{ID: "run-1"},
		plan:   plan,
	})
	require.False(t, form.planning, "an old run keeps the per-phase picker")

	form.Update(press('s', "s"))
	require.True(t, form.finished)
	require.NotNil(t, form.resultPlan)
	assert.Empty(t, form.resultPlan.Roster)
}

func TestRoleFormResumeKeepsSavedAgentOutsideCatalog(t *testing.T) {
	t.Parallel()
	legacy := orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "legacy", Model: "old-model"},
		Reviewers: []orchestrate.Role{{Harness: "legacy", Tier: "top"}},
		MaxRounds: 3,
	}
	plan := &orchestrate.ResumePlan{RunID: "run-1", Roles: legacy, Teams: 1}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start: &orchestrate.StartPlan{
			Choices: []orchestrate.StartChoice{{Style: StyleOrchestrated, Label: "careful", Roles: legacy}},
		},
		brief:  rosterBrief(),
		resume: &ResumeInfo{ID: "run-1"},
		plan:   plan,
	})

	assert.Equal(t, legacy.Worker, form.roles.Worker,
		"a saved agent the catalog does not list stays the default")

	form.Update(press('w', "w"))
	require.NotNil(t, form.editor)
	require.NotEmpty(t, form.editor.harnesses)
	assert.Equal(t, "legacy", form.editor.harnesses[form.editor.harness].Name,
		"the editor offers the saved harness instead of swapping it")

	// The saved model opens the custom field; one esc leaves it and the second
	// closes the editor.
	form.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	form.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	form.Update(press('s', "s"))
	require.True(t, form.finished, form.errMsg)
	require.NotNil(t, form.resultPlan)
	assert.Equal(t, legacy.Worker, form.resultPlan.Roles.Worker)
}

func TestRoleFormResumeCancelReturnsNoPlan(t *testing.T) {
	t.Parallel()
	plan := &orchestrate.ResumePlan{RunID: "run-1", Roles: testRoles(), Teams: 1}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start: &orchestrate.StartPlan{
			Choices: []orchestrate.StartChoice{{Style: StyleOrchestrated, Label: "careful", Roles: testRoles()}},
		},
		brief:  rosterBrief(),
		resume: &ResumeInfo{ID: "run-1"},
		plan:   plan,
	})

	form.Update(press('q', "q"))

	require.True(t, form.finished)
	assert.Nil(t, form.result)
	assert.Nil(t, form.resultPlan)
}

func TestRoleFormStyleChangeBuildsAndClearsRoster(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   planStart(0),
		brief:   rosterBrief(),
	})
	require.False(t, form.planning)

	form.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	require.True(t, form.planning)
	require.Len(t, form.roster, 2)

	form.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	require.False(t, form.planning)
	assert.Empty(t, form.roster)
}

// groupedPhases is a TODO with a one-phase base group and a three-phase panel
// group, so the widest group is three.
func groupedPhases() []change.Phase {
	names := []string{
		"Phase 1: Intro",
		"Phase 2: Base A",
		"Phase 3: Base B",
		"Phase 4: Panel A",
		"Phase 5: Panel B",
		"Phase 6: Panel C",
	}
	groups := []string{"", "base", "base", "panel", "panel", "panel"}
	phases := make([]change.Phase, len(names))
	for i := range names {
		phases[i] = change.Phase{
			Name:   names[i],
			Number: i + 1,
			Group:  groups[i],
			Tasks:  []change.Task{{Text: "Do " + names[i], Line: 10 + i}},
		}
	}
	return phases
}

// groupedBrief is the start-screen plan for team-count tests.
func groupedBrief() *implement.Brief {
	phases := groupedPhases()
	return &implement.Brief{
		Phase:  phases[0],
		Next:   phases[0].Tasks[0],
		Phases: phases,
		Total:  len(phases),
	}
}

// groupedStart offers a single session, the current config, and a careful
// profile with a wider team count.
func groupedStart(initial int) *orchestrate.StartPlan {
	start := planStart(initial)
	start.Choices[0].Teams = 1
	start.Choices[1].Teams = 1
	start.Choices = append(start.Choices, orchestrate.StartChoice{
		Style:   StyleOrchestrated,
		Label:   "careful",
		Profile: "careful",
		Roles:   testRoles(),
		Teams:   3,
	})
	return start
}

func TestRoleFormHidesTeamsWithoutGroup(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   planStart(1),
		brief:   rosterBrief(),
	})

	require.False(t, form.showTeams())
	view := plain(form.View(120))
	assert.NotContains(t, view, "teams")
	assert.NotContains(t, view, "+/-")
}

func TestRoleFormShowsTeamsGuidanceForSingleSession(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   groupedStart(0),
		brief:   groupedBrief(),
	})

	require.False(t, form.showTeams())
	view := plain(form.View(120))
	assert.NotContains(t, view, "Teams", "a single session has no team row")

	form.Update(press('t', "t"))
	assert.Contains(t, plain(form.View(120)), "teams need an orchestrated run")
	assert.Equal(t, 1, form.teams, "the count does not move for a single session")
}

func TestRoleFormChangesTeamsWithinWidestGroup(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		start:   groupedStart(1),
		brief:   groupedBrief(),
	})
	require.True(t, form.showTeams())
	assert.Equal(t, 3, form.teamLimit(), "the panel group is the widest")
	assert.Equal(t, 1, form.teams)

	view := plain(form.View(120))
	assert.Contains(t, view, "Teams")
	assert.Contains(t, view, "1/3")
	assert.Contains(t, view, "t teams")

	form.Update(press('t', "t"))
	assert.Equal(t, 2, form.teams)
	form.Update(press('t', "t"))
	assert.Equal(t, 3, form.teams, "the count reaches the widest group")
	assert.Contains(t, plain(form.View(120)), "3/3")
	form.Update(press('t', "t"))
	assert.Equal(t, 1, form.teams, "t wraps to one after the widest group")

	form.Update(press('t', "t"))
	form.Update(press('-', "-"))
	assert.Equal(t, 1, form.teams, "the count stops at one")
	form.Update(press('-', "-"))
	assert.Equal(t, 1, form.teams, "the count never leaves its range")
	assert.Contains(t, plain(form.View(120)), "1/3")

	form.Update(press('=', "="))
	assert.Equal(t, 2, form.teams, "= raises the count like +")
}

func TestRoleFormTeamsSelection(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		start:   groupedStart(1),
		brief:   groupedBrief(),
	})
	require.Equal(t, 1, form.teams)

	for range 2 {
		form.Update(press('t', "t"))
	}
	require.Equal(t, 3, form.teams)
	form.Update(press('t', "t"))
	require.Equal(t, 1, form.teams, "t cycles back to one at the limit")
	for range 2 {
		form.Update(press('+', "+"))
	}
	require.Equal(t, 3, form.teams)
	form.Update(press('-', "-"))
	require.Equal(t, 2, form.teams)

	sel := submitSelection(t, form)
	assert.Equal(t, 2, sel.Teams, "the selection carries the team count")
}

func TestRoleFormStyleChangeLoadsTeamCount(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		start:   groupedStart(1),
		brief:   groupedBrief(),
	})
	require.Equal(t, 1, form.teams)

	form.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	assert.Equal(t, "careful", form.styleProfile())
	assert.Equal(t, 3, form.teams, "the selected profile's count replaces the old one")

	form.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	assert.Equal(t, 1, form.teams)
}

func TestRoleFormResumeStartsFromSavedTeams(t *testing.T) {
	t.Parallel()
	start := &orchestrate.StartPlan{Choices: groupedStart(2).Choices[2:]}
	plan := &orchestrate.ResumePlan{
		RunID: "run-1",
		Roles: testRoles(),
		Teams: 2,
	}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   start,
		brief:   groupedBrief(),
		resume:  &ResumeInfo{ID: "run-1"},
		plan:    plan,
	})
	require.Equal(t, 2, form.teams, "the saved count seeds the preview")
	assert.Contains(t, plain(form.View(120)), "2/3")

	model := &pickerModel{form: form, width: 120}
	model.Update(press('t', "t"))
	model.Update(press('s', "s"))
	require.NotNil(t, model.result)
	require.NotNil(t, model.result.Plan)
	assert.Equal(t, 3, model.result.Plan.Teams, "a changed count returns in the plan")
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
		change:  "rate-limit-api",
		mode:    "careful",
		start: &orchestrate.StartPlan{
			Choices: []orchestrate.StartChoice{
				{Style: StyleOrchestrated, Label: "careful", Profile: "careful", Roles: testRoles()},
			},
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

	view := plain(form.View(100))
	assert.Contains(t, view, "Resume")
	assert.Contains(t, view, "Resume at")
	assert.Contains(t, view, "Phase 2: API · task 1 · round 1")
	assert.Contains(t, view, "stopped: max rounds (3) reached")
	assert.Contains(t, view, "esc cancel")
	assert.NotContains(t, view, "←/→ change mode", "a resume fixes the run's lineup")
}

func TestRoleFormResumeFinalGateStage(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	phases := []change.Phase{
		{Number: 1, Name: "Phase 1: Storage", Tasks: []change.Task{{Text: "Task 1", Done: true, Line: 5}}},
		{Number: 2, Name: "Phase 2: API", Tasks: []change.Task{{Text: "Task 2", Done: true, Line: 10}}},
	}
	brief := &implement.Brief{
		Phases: phases,
		Phase:  phases[1],
		Done:   2,
		Total:  2,
	}
	plan := &orchestrate.ResumePlan{
		RunID: "run-1",
		Roles: roles,
		Roster: []orchestrate.PhaseLineup{
			roles.ForPhase(1, "Phase 1: Storage"),
			roles.ForPhase(2, "Phase 2: API"),
		},
		Final: &orchestrate.FinalLineup{
			Worker:    roles.Worker,
			Reviewers: roles.Reviewers,
			MaxRounds: 3,
		},
		Teams: 1,
	}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start: &orchestrate.StartPlan{
			Choices: []orchestrate.StartChoice{
				{Style: StyleOrchestrated, Label: "careful", Profile: "careful", Roles: roles},
			},
		},
		brief: brief,
		plan:  plan,
		resume: &ResumeInfo{
			ID:         "run-1",
			Phase:      2,
			Task:       1,
			Round:      3,
			Stage:      StageFinalGate,
			StopReason: "max rounds (3) reached",
		},
	})

	assert.Equal(t, scopeFinal, form.scope)

	wide := plain(form.View(140))
	assert.Contains(t, wide, "Resume at")
	assert.Contains(t, wide, "final gate · round 3")
	assert.NotContains(t, wide, "Phase 2: API · task 1")

	narrow := plain(form.View(70))
	assert.Contains(t, narrow, "Resume at")
	assert.Contains(t, narrow, "final gate · round 3")
	assert.NotContains(t, narrow, "Phase 2: API · task 1")

	// A customizer round trip keeps a gate resume on the gate.
	form.Update(press('p', "p"))
	require.True(t, form.customizer)
	form.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	require.False(t, form.customizer)
	assert.Equal(t, scopeFinal, form.scope, "a gate resume returns to the gate")
}

func TestRoleFormResumeIntegrationStage(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	brief := &implement.Brief{
		Phase: change.Phase{Name: "Phase 1: Storage", Number: 1, Tasks: []change.Task{
			{Text: "Task 1", Done: true, Line: 5},
		}},
		Done:  1,
		Total: 1,
	}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		initial: roles,
		change:  "rate-limit-api",
		mode:    "careful",
		start: &orchestrate.StartPlan{
			Choices: []orchestrate.StartChoice{
				{Style: StyleOrchestrated, Label: "careful", Profile: "careful", Roles: roles},
			},
		},
		brief: brief,
		resume: &ResumeInfo{
			ID:         "run-1",
			Phase:      1,
			Task:       1,
			Round:      2,
			Stage:      StageIntegration,
			StopReason: "max rounds (3) reached",
		},
	})

	view := plain(form.View(120))
	assert.Contains(t, view, "Resume at")
	assert.Contains(t, view, "integration · round 2")
	assert.NotContains(t, view, "Phase 1: Storage · task 1")
}

func TestRoleFormCustomModel(t *testing.T) {
	t.Parallel()
	initial := testRoles()
	initial.Worker = orchestrate.Role{Harness: "claude", Model: "anthropic/claude-opus-4.5"}

	form := newRoleForm(formOptions{
		catalog:   testCatalog(),
		initial:   initial,
		change:    "rate-limit-api",
		mode:      "careful",
		maxRounds: 3,
	})

	form.Update(press('w', "w"))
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

func TestRoleEditorCyclesEffort(t *testing.T) {
	t.Parallel()
	editor := newRoleEditor(testCatalog(), orchestrate.Role{Harness: "claude", Tier: "mid"}, 0, 100)

	view := plain(editor.View(100))
	assert.Contains(t, view, "Effort  default")
	assert.Contains(t, view, "e effort", "the hint appears for a harness that forwards effort")

	for _, want := range []string{"low", "medium", "high", "xhigh", "max", ""} {
		editor.Update(press('e', "e"))
		assert.Equal(t, want, editor.effort)
	}

	editor.Update(press('e', "e"))
	assert.Equal(t, "low", editor.effort)
	assert.Contains(t, plain(editor.View(100)), "Effort  low")
}

func TestRoleEditorAntigravityIgnoresEffort(t *testing.T) {
	t.Parallel()
	catalog := Catalog{Harnesses: []HarnessChoice{{
		Name:   "agy",
		Models: []ModelChoice{{Label: "sonnet high", Model: "claude-sonnet-5-5-high"}},
	}}}
	editor := newRoleEditor(catalog, orchestrate.Role{
		Harness: "agy", Model: "claude-sonnet-5-5-high", Effort: "high",
	}, 0, 100)

	assert.Empty(t, editor.effort, "agy encodes effort in its model slug")
	editor.Update(press('e', "e"))
	assert.Empty(t, editor.effort, "the effort key is a no-op on agy")
	view := plain(editor.View(100))
	assert.NotContains(t, view, "Effort  ")
	assert.NotContains(t, view, "e effort")
}

func TestRoleEditorClearsEffortSwitchingToAntigravity(t *testing.T) {
	t.Parallel()
	catalog := Catalog{Harnesses: []HarnessChoice{
		{Name: "claude", Models: []ModelChoice{{Label: "sonnet", Model: "sonnet"}}},
		{Name: "agy", Models: []ModelChoice{{Label: "sonnet high", Model: "claude-sonnet-5-5-high"}}},
	}}
	editor := newRoleEditor(catalog, orchestrate.Role{
		Harness: "claude", Model: "sonnet", Effort: "medium",
	}, 0, 100)
	require.Equal(t, "medium", editor.effort)

	editor.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	require.Equal(t, "agy", editor.harnesses[editor.harness].Name)
	assert.Empty(t, editor.effort, "an effort the harness cannot apply must be cleared")
	assert.Empty(t, editor.role.Effort)
}

func TestRoleEditorKeepsEffortThroughModelSelection(t *testing.T) {
	t.Parallel()
	catalog := Catalog{Harnesses: []HarnessChoice{{
		Name: "claude",
		Models: []ModelChoice{
			{Label: "sonnet", Model: "sonnet"},
			{Label: "opus", Model: "opus"},
		},
	}}}
	editor := newRoleEditor(catalog, orchestrate.Role{
		Harness: "claude", Model: "sonnet", Effort: "high",
	}, 0, 100)
	editor.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	editor.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	editor.Update(enter())

	require.True(t, editor.done)
	assert.Equal(t, orchestrate.Role{Harness: "claude", Model: "opus", Effort: "high"}, editor.role)

	custom := newRoleEditor(catalog, orchestrate.Role{
		Harness: "claude", Model: "opus-4.6", Effort: "max",
	}, 0, 100)
	require.True(t, custom.custom)
	custom.Update(enter())
	require.True(t, custom.done)
	assert.Equal(t, orchestrate.Role{Harness: "claude", Model: "opus-4.6", Effort: "max"}, custom.role)
}

func TestRoleEditorShowsOpencodeEffortWarning(t *testing.T) {
	t.Parallel()
	catalog := Catalog{Harnesses: []HarnessChoice{{
		Name:   "opencode",
		Models: []ModelChoice{{Label: "sonnet", Model: "anthropic/claude-sonnet-4.5"}},
	}}}
	editor := newRoleEditor(catalog, orchestrate.Role{
		Harness: "opencode", Model: "anthropic/claude-sonnet-4.5", Effort: "high",
	}, 0, 100)

	view := plain(editor.View(100))
	assert.Contains(t, view, `opencode interactive ignores effort "high"`)
}

// effortRoster is a two-phase roster whose phases share models but not effort,
// so run-scope and customizer tests can see the levels next to the names.
func effortRoster() []orchestrate.PhaseLineup {
	roster := mixedRoster()
	roster[0].Worker.Effort = "medium"
	roster[0].Reviewers[0].Effort = "high"
	roster[1].Worker = orchestrate.Role{Harness: "claude", Effort: "max"}
	roster[1].Reviewers[0].Effort = "xhigh"
	return roster
}

func TestRoleFormLaunchpadShowsRoleEffort(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	roles.Worker.Effort = "medium"
	roles.Reviewers[0].Effort = "high"
	roles.Cadence = config.CadencePhase
	start := planStart(1)
	start.Choices[1].Roles = roles
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   start,
		brief:   rosterBrief(),
	})

	view := plain(form.View(120))
	assert.Contains(t, view, "claude · sonnet · medium", "the worker row names its effort")
	assert.Contains(t, view, "claude · opus · high", "the reviewer row names its effort")
	assert.Contains(t, view, "sonnet · medium", "the schedule's worker column names its effort")
	assert.Contains(t, view, "opus · high", "the schedule's review column names its effort")

	for _, width := range []int{60, 80, 120} {
		for line := range strings.SplitSeq(plain(form.View(width)), "\n") {
			assert.LessOrEqual(t, ansi.StringWidth(line), width, "no line may overflow %d: %q", width, line)
		}
	}
}

func TestRoleFormBoundaryShowsRoleEffort(t *testing.T) {
	t.Parallel()
	form := &roleForm{
		opts: formOptions{catalog: testCatalog(), change: "rate-limit-api", mode: "careful"},
		roles: orchestrate.Roles{
			Worker:    orchestrate.Role{Harness: "claude", Tier: "mid", Effort: "medium"},
			Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top", Effort: "high"}},
			Cadence:   config.CadencePhase,
		},
	}

	view := plain(form.View(100))
	assert.Contains(t, view, "claude · sonnet · medium", "the worker row names its effort")
	assert.Contains(t, view, "claude · opus · high", "the reviewer row names its effort")

	for _, width := range []int{50, 60, 100} {
		for line := range strings.SplitSeq(plain(form.View(width)), "\n") {
			assert.LessOrEqual(t, ansi.StringWidth(line), width, "no line may overflow %d: %q", width, line)
		}
	}
}

func TestRoleFormCustomizerShowsRoleEffort(t *testing.T) {
	t.Parallel()
	roster := effortRoster()
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   testFinalStartPlan(t, roster[0].Roles(3), roster),
		brief:   rosterBrief(),
	})
	form.Update(press('p', "p"))

	view := plain(form.View(96))
	assert.Contains(t, view, "claude · max *", "a harness default override names its effort")
	assert.Contains(t, view, "xhigh", "the reviewer cell names its effort")

	for _, width := range []int{80, 96} {
		for line := range strings.SplitSeq(plain(form.View(width)), "\n") {
			assert.LessOrEqual(t, ansi.StringWidth(line), width, "no line may overflow %d: %q", width, line)
		}
	}
}

func TestRoleFormMixedEffortRosterMarksMixed(t *testing.T) {
	t.Parallel()
	roster := effortRoster()
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   testFinalStartPlan(t, roster[0].Roles(3), roster),
		brief:   rosterBrief(),
	})

	assert.True(t, form.runWorkerMixed, "the same models at different efforts are a mixed worker buffer")
	assert.True(t, form.runReviewersMixed, "the same reviewers at different efforts are a mixed reviewer buffer")

	view := plain(form.View(120))
	assert.Contains(t, view, "Mixed across phases")
	assert.Contains(t, view, "sonnet · medium", "the first phase's worker effort stays visible")
	assert.Contains(t, view, "claude · max", "the second phase's harness default names its effort")
}

func TestRoleFormResumeShowsSavedRoleEffort(t *testing.T) {
	t.Parallel()
	roster := effortRoster()
	plan := &orchestrate.ResumePlan{
		RunID:  "run-1",
		Roles:  roster[0].Roles(3),
		Roster: roster,
		Teams:  1,
	}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start: &orchestrate.StartPlan{
			Choices: []orchestrate.StartChoice{{
				Style:   StyleOrchestrated,
				Label:   "careful",
				Profile: "careful",
				Roles:   plan.Roles,
			}},
		},
		brief:  rosterBrief(),
		resume: &ResumeInfo{ID: "run-1"},
		plan:   plan,
	})

	view := plain(form.View(120))
	assert.Contains(t, view, "claude · sonnet · medium", "the saved worker effort survives the resume")
	assert.Contains(t, view, "claude · opus · high", "the saved reviewer effort survives the resume")

	form.Update(press('s', "s"))
	require.True(t, form.finished, form.errMsg)
	require.NotNil(t, form.resultPlan)
	assert.Equal(t, "max", form.resultPlan.Roster[1].Worker.Effort, "the resumed roster keeps its effort")
	assert.Equal(t, "xhigh", form.resultPlan.Roster[1].Reviewers[0].Effort)
}

func TestDashboardComponentsShowRoleEffort(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	roles.Worker.Effort = "medium"
	roles.Reviewers[0].Effort = "high"
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Roles:     roles,
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.width = 140
	model.height = 36

	strip := plain(model.renderComponents(140))
	worker := dashboardLine(strip, "worker")
	reviewer := dashboardLine(strip, "reviewer 1")
	require.NotEmpty(t, worker)
	require.NotEmpty(t, reviewer)
	assert.Contains(t, worker, "sonnet · medium", "the worker row names its effort")
	assert.Contains(t, reviewer, "opus · high", "the reviewer row names its effort")

	for _, width := range []int{60, 80, 140} {
		for line := range strings.SplitSeq(plain(model.renderComponents(width)), "\n") {
			assert.LessOrEqual(t, ansi.StringWidth(line), width, "no line may overflow %d: %q", width, line)
		}
	}
}

func TestRoleFormGateMode(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog:     testCatalog(),
		initial:     testRoles(),
		change:      "rate-limit-api",
		mode:        "careful",
		maxRounds:   3,
		gate:        true,
		finalVerify: false,
	})

	view := plain(form.View(100))
	assert.Contains(t, view, "Final Gate Assignment")
	assert.Contains(t, view, "Reviews the whole change after the last phase.")
	assert.Contains(t, view, "Reviewers")
	assert.NotContains(t, view, "Agents")

	// The gate has no cadence, so the key changes nothing.
	form.cycleCadence()
	assert.Empty(t, form.roles.Cadence)

	// Clearing the last reviewer with no verify commands warns that the gate
	// has nothing to run.
	form.cursor = 1
	form.Update(press('d', "d"))
	require.Empty(t, form.roles.Reviewers)
	view = form.View(100)
	assert.Contains(t, plain(view), "none · the gate has nothing to run")
	assert.Contains(t, view, warnStyle.Render("none · the gate has nothing to run"))
	assert.NotContains(t, plain(view), "verify still runs")
}

func TestRoleFormGateModeKeepsVerifyTone(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog:     testCatalog(),
		initial:     orchestrate.Roles{Worker: testRoles().Worker, MaxRounds: 3},
		change:      "rate-limit-api",
		mode:        "careful",
		maxRounds:   3,
		gate:        true,
		finalVerify: true,
	})

	view := plain(form.View(100))
	assert.Contains(t, view, "Reviewers")
	assert.Contains(t, view, "verify still runs")
	assert.NotContains(t, view, "the gate has nothing to run")
}

func TestRoleFormShowsHintsAndRoles(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog:    testCatalog(),
		initial:    testRoles(),
		change:     "rate-limit-api",
		mode:       "careful",
		phaseLabel: "choose the starting lineup",
		maxRounds:  3,
	})
	view := form.View(100)
	assert.Contains(t, view, "Agents")
	assert.Contains(t, view, "rate-limit-api")
	assert.Contains(t, view, "Worker")
	assert.Contains(t, plain(view), "claude · sonnet")
	assert.Contains(t, view, "Reviewers")
	assert.Contains(t, view, "Start")
}

func TestDashboardRendersRunningAgents(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	roles := testRoles()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       func() time.Time { return now },
	})
	model.width = 160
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

	view := plain(model.render())
	assert.Contains(t, view, "Implement")
	assert.Contains(t, view, "rate-limit-api")
	assert.Contains(t, view, "Storage")
	assert.Contains(t, view, "Add the rate_limits table")
	assert.Contains(t, view, "COMPONENTS")
	assert.Contains(t, view, "worker")
	assert.Contains(t, view, "sonnet")
	assert.Contains(t, view, "reviewer 1")
	assert.Contains(t, view, "opus", "the reviewer keeps its model badge")
	assert.Contains(t, view, "working")
	assert.NotContains(t, view, "Event Log", "the Event Log waits behind the log key")

	model.Update(press('l', "l"))
	logged := plain(model.render())
	assert.Contains(t, logged, "Event Log")
	assert.Contains(t, logged, "opened docs/reference")
}

func TestDashboardShowsRatingBadges(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       func() time.Time { return now },
	})
	model.width = 160
	model.height = 30
	model.phase = 1
	model.task = 1

	phase1 := viewPhase(1, "Phase 1: Storage", runview.PhaseActive, orchestrate.Usage{}, openTask("Add it"))
	phase1.Complexity = change.LevelHigh
	phase1.Risk = change.LevelLow
	phase2 := viewPhase(2, "Phase 2: API", runview.PhaseQueued, orchestrate.Usage{}, openTask("Route it"))
	phase2.Complexity = change.LevelMedium
	phase2.Risk = change.LevelHigh
	phase3 := viewPhase(3, "Phase 3: Docs", runview.PhaseQueued, orchestrate.Usage{}, openTask("Doc it"))
	view := viewOf(phase1, phase2, phase3)
	view.Ratings = change.Ratings{Complexity: change.LevelHigh, Risk: change.LevelHigh}
	feedDashboardView(model, view)

	rendered := plain(model.render())
	assert.Contains(t, rendered, "Implement  rate-limit-api  c:high r:high",
		"the dashboard header shows the change complexity and risk badges")
	assert.Contains(t, rendered, "▾ P1  Storage", "the active phase row names its number and title")
	assert.Contains(t, rendered, "P2  API", "queued phase rows name their number and title")
	assert.Contains(t, rendered, "c:med r:high",
		"queued phase rows show their complexity and risk badges")
	assert.Contains(t, rendered, "P3  Docs", "unrated phase rows still render")
	assert.NotContains(t, dashboardLine(rendered, "P3  Docs"), "c:", "unrated phase rows omit rating badges")

	focusSummary := plain(model.renderFocusSummary(160))
	assert.Contains(t, focusSummary, "Implement  rate-limit-api  c:high r:high",
		"the focus summary shows the change complexity and risk badges")

	compactPlan := plain(model.renderCompactPlan(160))
	assert.Contains(t, compactPlan, "Phase 1: Storage  c:high r:low  (0/1 tasks)",
		"the active phase header shows its complexity and risk badges")
}

func TestDashboardShowsOneRowPerRunningLane(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       func() time.Time { return now },
	})
	model.width = 160
	model.height = 30

	lanes := []runview.Lane{
		{
			Number: 1, Phase: 3, PhaseName: "Phase 3: Add the export command",
			Task: 2, TaskText: "Wire the export", Round: 1, MaxRounds: 3,
			TasksTotal: 3, Status: orchestrate.LaneRunning,
		},
		{
			Number: 2, Phase: 4, PhaseName: "Phase 4: Add the dashboard panel",
			Task: 1, TaskText: "Draw the panel", Round: 2, MaxRounds: 3,
			TasksTotal: 2, Status: orchestrate.LaneRunning,
		},
	}
	feedDashboardView(model, &runview.View{Lanes: lanes})

	rendered := plain(model.render())
	assert.Contains(t, rendered, "Lanes")
	assert.Contains(t, rendered, "2 running")
	assert.Contains(t, rendered, "lane 1")
	assert.Contains(t, rendered, "Phase 3: Add the export command")
	assert.Contains(t, rendered, "Wire the export")
	assert.Contains(t, rendered, "lane 2")
	assert.Contains(t, rendered, "Phase 4: Add the dashboard panel")
	assert.Contains(t, rendered, "task 1/2  round 2/3")

	// A lane that lands or finishes drops out of the next view's running set.
	feedDashboardView(model, &runview.View{Lanes: lanes[1:]})
	rendered = plain(model.render())
	assert.NotContains(t, rendered, "lane 1")
	assert.Contains(t, rendered, "lane 2")
	assert.Contains(t, rendered, "1 running")
}

func TestDashboardShowsCheckRows(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       func() time.Time { return now },
	})
	model.width = 160
	model.height = 30

	model.apply(orchestrate.Event{Kind: orchestrate.EventTaskStarted, Phase: 1, Task: 1})
	model.apply(orchestrate.Event{Kind: orchestrate.EventVerifyStarted})
	model.apply(orchestrate.Event{
		Kind: orchestrate.EventCheck,
		Lane: 0,
		Checks: []orchestrate.CheckState{
			{Name: "lint", State: orchestrate.CheckPassed, DurationMS: 2000},
			{Name: "test", State: orchestrate.CheckRunning, StartedAt: now.Add(-12 * time.Second).Format(time.RFC3339)},
		},
	})
	model.apply(orchestrate.Event{
		Kind: orchestrate.EventCheck,
		Lane: 1,
		Checks: []orchestrate.CheckState{
			{Name: "lint", State: orchestrate.CheckPassed, DurationMS: 2000},
			{Name: "test", State: orchestrate.CheckFailed, DurationMS: 3000},
		},
	})
	feedDashboardView(model, &runview.View{
		Phases: []runview.Phase{viewPhase(
			1, "Phase 1: Storage", runview.PhaseActive, orchestrate.Usage{}, openTask("Add the store"),
		)},
		Lanes: []runview.Lane{{
			Number: 1, Phase: 1, PhaseName: "Phase 1: Storage", Task: 1, TaskText: "Add the store",
			Round: 1, MaxRounds: 3, TasksTotal: 2, Status: orchestrate.LaneRunning,
		}},
	})

	rendered := plain(model.render())
	assert.Contains(t, model.checkLine(), "lint ✓ 2s · test ● 12s",
		"the sequential cursor shows the live check line")
	assert.Contains(t, rendered, "verify lint ✓ 2s · test ✗ 3s", "a lane row shows its own check line")

	model.apply(orchestrate.Event{
		Kind: orchestrate.EventCheck,
		Lane: 0,
		Checks: []orchestrate.CheckState{
			{Name: "lint", State: orchestrate.CheckPassed, DurationMS: 2000},
			{Name: "test", State: orchestrate.CheckFailed, DurationMS: 3000},
		},
	})
	model.apply(orchestrate.Event{Kind: orchestrate.EventVerifyDone, Verify: "failed: test"})
	require.NotEmpty(t, model.logs)
	assert.Equal(t, "verify: lint ✓ 2s · test ✗ 3s", model.logs[len(model.logs)-1].text,
		"the plain log prints the check line with the verify result")

	// A pass the gate reused keeps the word in the line and marks the verify
	// chip with ↺.
	model.apply(orchestrate.Event{
		Kind: orchestrate.EventCheck,
		Lane: 0,
		Checks: []orchestrate.CheckState{
			{Name: "lint", State: orchestrate.CheckPassed, DurationMS: 2000},
			{Name: "test", State: orchestrate.CheckPassed, DurationMS: 3000, Reused: true, ReusedFrom: "agent p1 t1"},
		},
	})
	model.apply(orchestrate.Event{Kind: orchestrate.EventVerifyDone, Verify: "passed"})
	assert.Contains(t, model.checkLine(), "test ✓ reused", "the check line names the reused pass")
	assert.True(t, model.verifyReused(), "a reused pass marks the verify step with ↺")
}

func TestDashboardRecoversFromOutOfOrderCheckEvents(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       func() time.Time { return now },
	})
	model.width = 160
	model.height = 30

	model.apply(orchestrate.Event{Kind: orchestrate.EventTaskStarted, Phase: 1, Task: 1})
	model.apply(orchestrate.Event{Kind: orchestrate.EventVerifyStarted})

	settled := []orchestrate.CheckState{
		{Name: "lint", State: orchestrate.CheckPassed, DurationMS: 2000},
		{Name: "test", State: orchestrate.CheckPassed, DurationMS: 3000},
	}
	// Two parallel checks finish together: the newest rows arrive first, then
	// an older copy from the check that saved before its sibling.
	model.apply(orchestrate.Event{Kind: orchestrate.EventCheck, Checks: settled})
	model.apply(orchestrate.Event{
		Kind: orchestrate.EventCheck,
		Checks: []orchestrate.CheckState{
			{Name: "lint", State: orchestrate.CheckPassed, DurationMS: 2000},
			{Name: "test", State: orchestrate.CheckRunning, StartedAt: now.Add(-12 * time.Second).Format(time.RFC3339)},
		},
	})
	assert.Contains(t, model.checkLine(), "test ●", "the older copy wins until the gate settles")

	model.apply(orchestrate.Event{Kind: orchestrate.EventCheck, Checks: settled})
	model.apply(orchestrate.Event{Kind: orchestrate.EventVerifyDone, Verify: "passed"})

	require.NotEmpty(t, model.logs)
	assert.Equal(t, "verify: lint ✓ 2s · test ✓ 3s", model.logs[len(model.logs)-1].text,
		"the settle event leaves the plain line on the full result")
}

func TestDashboardPipelineApprovesTask(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	roles := testRoles()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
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

func TestDashboardShowsSkippedReview(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       func() time.Time { return now },
	})
	model.width = 160
	model.height = 32

	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventTaskStarted,
		Phase: 1,
		Task:  1,
	})
	feedDashboardView(model, viewOf(viewPhase(
		1, "Phase 1: Storage", runview.PhaseActive, orchestrate.Usage{},
		openTask("Add tests"),
	)))
	model.apply(orchestrate.Event{Kind: orchestrate.EventVerifyDone, Verify: "passed"})
	model.apply(orchestrate.Event{
		Kind:   orchestrate.EventReviewSkipped,
		Detail: "tests and docs only",
	})

	assert.Equal(t, stageApproved, model.stage)
	assert.Equal(t, 1, model.skippedReviews)

	model.Update(press('l', "l"))
	view := plain(model.render())
	assert.Contains(t, view, "review skipped · tests and docs only")
	assert.Contains(t, view, "Approve ✓", "the stage bar shows review and approval complete")
}

func TestDashboardRendersPhasePlanWithTotals(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	clock := start
	roles := testRoles()
	view := viewOf(
		viewPhase(1, "Phase 1: Storage", runview.PhaseDone, viewUsage(10*time.Minute+2*time.Second, 0.24),
			doneTask("Add the table", 5*time.Minute, 0.12, true),
			doneTask("Docs: schema", 5*time.Minute+2*time.Second, 0.12, true),
		),
		viewPhase(2, "Phase 2: API", runview.PhaseActive, viewUsage(7*time.Minute, 0.20),
			doneTask("Serve the row", 5*time.Minute, 0.12, true),
			openTask("Read the reader"),
			openTask("Add the tests"),
		),
		viewPhase(3, "Phase 3: CLI", runview.PhaseQueued, orchestrate.Usage{},
			openTask("Wire the command"),
		),
	)
	view.InFlight = viewUsage(2*time.Minute, 0.08)
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       func() time.Time { return clock },
	})
	model.width = 160
	model.height = 32
	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventRunStarted,
		Phase: 1,
		Roles: roles,
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventTaskStarted,
		Phase:     2,
		PhaseName: "Phase 2: API",
		Task:      2,
		TaskText:  "Read the reader",
		Round:     1,
		MaxRounds: 3,
		Roles:     roles,
	})
	feedDashboardView(model, view)
	clock = start.Add(2 * time.Minute)
	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventUsage,
		Agent: 0,
		Usage: harness.Usage{CostUSD: 0.08, HasCost: true},
	})

	rendered := plain(model.render())
	assert.Contains(t, rendered, "✓ P1  Storage")
	assert.Contains(t, rendered, "$0.24")
	assert.Contains(t, rendered, "10m2s")
	assert.Contains(t, rendered, "▾ P2  API")
	assert.Contains(t, rendered, "Task 2/3", "the stage bar carries the task position")
	assert.Contains(t, rendered, "Read the reader")
	assert.Contains(t, rendered, "working")
	assert.Contains(t, rendered, "Round 1/3")
	assert.Contains(t, rendered, "$0.08")
	assert.Contains(t, rendered, "2m0s")
	assert.Contains(t, rendered, "$0.20", "the phase total comes from the view")
	assert.Contains(t, rendered, "7m0s")
	assert.Contains(t, rendered, "○ P3  CLI")
	assert.Contains(t, rendered, "1 task")
}

func TestDashboardPlanShowsSavedTotalsAfterResume(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	view := viewOf(
		viewPhase(1, "Phase 1: Storage", runview.PhaseDone, orchestrate.Usage{},
			doneTask("Add the table", 0, 0, false),
		),
		viewPhase(2, "Phase 2: API", runview.PhaseActive, viewUsage(5*time.Minute, 0.12),
			doneTask("Serve the row", 5*time.Minute, 0.12, true),
			openTask("Add the tests"),
		),
	)
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.width = 120
	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventTaskStarted,
		Phase: 2,
		Task:  2,
		Roles: roles,
	})
	feedDashboardView(model, view)

	rendered := plain(model.render())
	assert.Contains(t, rendered, "✓ 1 done · $0.12 · 5m0s",
		"a resume folds the completed task totals into one quiet line")
	assert.Contains(t, rendered, "Add the tests")
}

func TestDashboardPlanShowsLandedPhaseTotalsAfterResume(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	view := viewOf(
		viewPhase(1, "Phase 1: Storage", runview.PhaseDone, viewUsage(6*time.Minute, 0.35),
			doneTask("Add the table", 0, 0, false),
			doneTask("Docs: schema", 0, 0, false),
		),
		viewPhase(2, "Phase 2: API", runview.PhaseActive, viewUsage(4*time.Minute, 0.15),
			doneTask("Serve the row", 4*time.Minute, 0.15, true),
			openTask("Add the tests"),
		),
	)
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.width = 120
	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventTaskStarted,
		Phase: 2,
		Task:  2,
		Roles: roles,
	})
	feedDashboardView(model, view)

	rendered := plain(model.render())
	assert.Contains(t, rendered, "✓ P1  Storage")
	assert.Contains(t, rendered, "$0.35")
	assert.Contains(t, rendered, "6m0s", "a resume shows the landed phase total on the phase line")

	loadDashboardView(t, model, dashboardView(1, 2, 0.50, true))
	header := plain(model.renderHeader(120))
	assert.Contains(t, header, "$0.50", "run cost includes the landed phase spend")
}

func TestDashboardPlanWindowsLongRuns(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	phases := make([]runview.Phase, 0, 10)
	for phase := 1; phase <= 10; phase++ {
		tasks := make([]runview.Task, 0, 12)
		for task := 1; task <= 12; task++ {
			tasks = append(tasks, openTask(fmt.Sprintf("Task %d.%d", phase, task)))
		}
		state := runview.PhaseQueued
		if phase == 5 {
			state = runview.PhaseActive
		}
		phases = append(phases, viewPhase(phase, fmt.Sprintf("Phase %d", phase), state, orchestrate.Usage{}, tasks...))
	}
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.width = 140
	model.height = 40
	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventTaskStarted,
		Phase: 5,
		Task:  10,
		Roles: roles,
	})
	feedDashboardView(model, viewOf(phases...))

	rendered := plain(model.render())
	assert.Contains(t, rendered, "P1–P4")
	assert.Contains(t, rendered, "4 phases · 48 tasks", "queued phases before the run fold into one row")
	assert.Contains(t, rendered, "▾ P5")
	assert.Contains(t, rendered, "10. Task 5.10", "the plan shows the active task")
	assert.Contains(t, rendered, "P6–P10")
	assert.Contains(t, rendered, "5 phases · 60 tasks", "queued phases after the run fold into one row")
	assert.NotContains(t, rendered, "Task 1.1", "folded phases hide their task text")
}

func TestDashboardPlanFitsANarrowTerminal(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	view := viewOf(viewPhase(
		1, "Phase 1: A phase with a long name", runview.PhaseActive, orchestrate.Usage{},
		doneTask("A task with a very long description that should be cut before the status", 0, 0, false),
		openTask("Serve the row"),
		openTask("Add the tests"),
	))
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.height = 20
	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventTaskStarted,
		Phase: 1,
		Task:  2,
		Round: 1,
		Roles: roles,
	})
	feedDashboardView(model, view)

	rendered := plain(model.render())
	assert.Contains(t, rendered, "✓ 1 done")
	assert.Contains(t, rendered, "working")
	for line := range strings.SplitSeq(rendered, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 100)
	}
	for line := range strings.SplitSeq(plain(model.renderPlan(40)), "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 40)
	}
}

func TestDashboardPlanMarksStoppedTask(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	clock := start
	roles := testRoles()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       func() time.Time { return clock },
	})
	model.width = 160
	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventTaskStarted,
		Phase: 1,
		Task:  1,
		Roles: roles,
	})
	feedDashboardView(model, viewOf(viewPhase(
		1, "Phase 1: Storage", runview.PhaseActive, orchestrate.Usage{},
		openTask("Add the table"),
	)))
	clock = start.Add(90 * time.Second)
	model.apply(orchestrate.Event{Kind: orchestrate.EventStopped, Detail: "blocked"})

	rendered := plain(model.render())
	assert.Contains(t, rendered, "! stopped")
	assert.Contains(t, rendered, "1m30s")
}

func TestDashboardFooterShowsBlockerRecovery(t *testing.T) {
	t.Parallel()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.apply(orchestrate.Event{
		Kind:   orchestrate.EventStopped,
		RunID:  "20261101-120000-rate-limit-api",
		Change: "rate-limit-api",
		Phase:  2,
		Task:   3,
		Lane:   1,
		Detail: "reviewer-2 needs you: Which files?",
		Blocker: &orchestrate.Blocker{
			Role:     "reviewer-2",
			Agent:    "rate-limit-api-reviewer-2-phase2",
			Question: "Which files should this check cover?",
			Remedy:   "Answer with a path glob.",
		},
	})

	footer := plain(model.renderFooter(120))
	assert.Contains(t, footer, "stopped")
	assert.Contains(t, footer, "reviewer-2-p2 in Herdr agent rate-limit-api-reviewer-2-phase2 needs you")
	assert.Contains(t, footer, "Which files should this check cover?")
	assert.Contains(t, footer, "Answer with a path glob.")
	assert.Contains(t, footer, "Answer the reviewer, then resume.")
	assert.Contains(t, footer, "good-vibes implement rate-limit-api --run 20261101-120000-rate-limit-api")
}

func TestDashboardBlockerFallsBackToTheRunView(t *testing.T) {
	t.Parallel()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.apply(orchestrate.Event{Kind: orchestrate.EventStopped, Detail: "stopped"})
	model.runView = &runview.View{Blocker: &runview.Blocker{
		Role:     "worker",
		Question: "Which environment?",
	}}

	footer := plain(model.renderFooter(120))
	assert.Contains(t, footer, "worker needs you")
	assert.Contains(t, footer, "Which environment?")
}

func TestDashboardFooterShowsLiveHold(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       func() time.Time { return now },
	})
	model.runView = &runview.View{
		Now: now,
		Blocker: &runview.Blocker{
			Role:     "worker",
			Agent:    "rate-limit-api-worker-phase1",
			Question: "Should this deploy to staging?",
			Remedy:   "Answer in the pane.",
		},
		Hold: &runview.Hold{
			Kind:  orchestrate.HoldBlocked,
			Since: now.Add(-2 * time.Minute),
			Until: now.Add(30 * time.Minute),
		},
	}

	footer := plain(model.renderFooter(120))
	assert.Contains(t, footer, "holding")
	assert.Contains(t, footer, "worker in Herdr agent rate-limit-api-worker-phase1 needs you · waiting 2m")
	assert.Contains(t, footer, "Should this deploy to staging?")
	assert.Contains(t, footer, "Open the agent; the run continues by itself.")
	assert.NotContains(t, footer, "resume", "a live hold continues by itself")
}

func TestDashboardFooterShowsExpiredHoldAsStopped(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       func() time.Time { return now },
	})
	model.runID = "20261101-120000-rate-limit-api"
	view := &runview.View{
		Now: now,
		Run: &orchestrate.Run{ID: model.runID, Status: orchestrate.Running},
		Blocker: &runview.Blocker{
			Role:     "worker",
			Question: "Still there?",
		},
	}
	view.Run.Hold = &orchestrate.Hold{
		Kind:  orchestrate.HoldBlocked,
		Since: now.Add(-40 * time.Minute),
		Until: now.Add(-10 * time.Minute),
	}
	model.runView = view

	footer := plain(model.renderFooter(120))
	assert.Contains(t, footer, "stopped")
	assert.Contains(t, footer, "hold deadline passed")
	assert.Contains(t, footer, "worker needs you")
	assert.Contains(t, footer, "good-vibes implement rate-limit-api --run 20261101-120000-rate-limit-api")
}

func TestDashboardActivityShowsKindsAndCollapsesRepeats(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	roles := testRoles()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       func() time.Time { return now },
	})
	model.width = 120
	model.height = 30
	model.apply(orchestrate.Event{Kind: orchestrate.EventTaskStarted})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventWorkerStarted,
		AgentRole: roles.Worker,
		State:     orchestrate.AgentWorking,
	})

	errorEvent := orchestrate.Event{
		Kind:      orchestrate.EventLog,
		Detail:    "worker",
		Agent:     0,
		AgentRole: roles.Worker,
		Note:      harness.NoteError,
		Log:       "the harness failed",
	}
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventLog,
		Detail:    "worker",
		Agent:     0,
		AgentRole: roles.Worker,
		Note:      harness.NoteAction,
		Log:       "read a.go",
	})
	model.apply(errorEvent)
	model.apply(errorEvent)

	model.Update(press('l', "l"))
	view := plain(model.render())
	assert.Contains(t, view, "read")
	assert.Contains(t, view, "a.go")
	assert.Contains(t, view, "! the harness failed ×2")
	assert.Contains(t, view, "the harness failed", "the current action shows in the activity log")
}

func TestWrapInlineStylesCodeAndWraps(t *testing.T) {
	t.Parallel()
	lines := wrapInline("Add the `host` interface in `internal/runner/legacy.go` and keep errors", 34)
	require.NotEmpty(t, lines)
	for _, line := range lines {
		assert.LessOrEqual(t, ansi.StringWidth(line), 34)
		assert.NotContains(t, ansi.Strip(line), "`")
	}
	all := ansi.Strip(strings.Join(lines, " "))
	assert.Contains(t, all, "host")
	assert.Contains(t, all, "internal/runner/legacy.go")
	assert.Contains(t, strings.Join(lines, "\n"), "\x1b[", "code spans carry a style")

	lines = wrapInline("Make `roleAdapter` and `Runner` use `host`; `New` picks the host.", 80)
	all = ansi.Strip(strings.Join(lines, " "))
	assert.Contains(t, all, "host; New")
	assert.Contains(t, all, "Runner use host")
}

func TestDashboardHeaderCarriesRunTotals(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	view := viewOf(viewPhase(
		1, "Phase 1: Storage", runview.PhaseActive, orchestrate.Usage{},
		doneTask("Add the table", 0, 0, false),
		openTask("Serve the row"),
	))
	view.Usage = viewUsage(4*time.Minute, 0.42)
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.width = 120
	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventTaskStarted,
		Phase: 1,
		Task:  2,
		Roles: roles,
	})
	loadDashboardView(t, model, view)

	lines := strings.Split(plain(model.renderHeader(120)), "\n")
	require.Len(t, lines, 2, "a planned run keeps the HUD on one line plus the divider")
	assert.Contains(t, lines[0], "Implement  rate-limit-api")
	assert.Contains(t, lines[0], "1/2 tasks")
	assert.Contains(t, lines[0], "$0.42")
	assert.Regexp(t, `\d+s`, lines[0], "the header carries the elapsed time")
}

func TestDashboardHeaderKeepsVerifyCountAfterStateEvent(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.width = 120

	// The recorder sends this sequence after a failed gate: the verify result,
	// the save that records the failure, then the next worker turn.
	model.apply(orchestrate.Event{
		Kind:           orchestrate.EventVerifyDone,
		Phase:          1,
		Task:           1,
		Round:          1,
		MaxRounds:      3,
		Verify:         "failed: check-1",
		VerifyFails:    1,
		MaxVerifyFails: 3,
	})
	model.apply(orchestrate.Event{
		Kind:           orchestrate.EventState,
		Phase:          1,
		Task:           1,
		Round:          1,
		MaxRounds:      3,
		VerifyFails:    1,
		MaxVerifyFails: 3,
	})
	model.apply(orchestrate.Event{
		Kind:           orchestrate.EventWorkerStarted,
		Phase:          1,
		Task:           1,
		Round:          1,
		MaxRounds:      3,
		VerifyFails:    1,
		MaxVerifyFails: 3,
	})

	header := plain(model.renderHeader(120))
	assert.Contains(t, header, "verify 1/3", "the save keeps the failed verify count")
}

func TestDashboardCoalescesViewLoads(t *testing.T) {
	t.Parallel()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.width = 120

	release := make(chan struct{})
	loads := 0
	views := []*runview.View{
		dashboardView(1, 3, 0.10, true),
		dashboardView(2, 3, 0.20, true),
	}
	model.opts.LoadView = func(string) (*runview.View, error) {
		loads++
		if loads == 1 {
			<-release
		}
		return views[loads-1], nil
	}

	state := eventMsg{event: orchestrate.Event{Kind: orchestrate.EventState, RunID: "run-1"}}
	_, first := model.Update(state)
	require.NotNil(t, first, "the first save starts a load")
	_, cmd := model.Update(state)
	require.Nil(t, cmd, "a trigger during a load is only remembered")
	_, cmd = model.Update(state)
	require.Nil(t, cmd)

	close(release)
	_, cmd = model.Update(first())
	require.NotNil(t, cmd, "a stale trigger starts exactly one follow-up load")
	_, cmd = model.Update(cmd())
	require.Nil(t, cmd)

	assert.Equal(t, 2, loads, "a burst of saves costs one load in flight and one queued")
	require.NotNil(t, model.runView)
	assert.Equal(t, 2, model.runView.TasksDone, "the last view wins")
}

func TestDashboardViewLoadFailureKeepsPreviousView(t *testing.T) {
	t.Parallel()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.width = 120
	loadDashboardView(t, model, dashboardView(1, 2, 0.42, true))
	before := len(model.logs)

	model.opts.LoadView = func(string) (*runview.View, error) {
		return nil, errors.New("state is unreadable")
	}
	_, cmd := model.Update(eventMsg{event: orchestrate.Event{Kind: orchestrate.EventState, RunID: "run-1"}})
	require.NotNil(t, cmd)
	_, cmd = model.Update(cmd())
	require.Nil(t, cmd)

	header := plain(model.renderHeader(120))
	assert.Contains(t, header, "1/2 tasks", "a failed load keeps the previous counts")
	assert.Contains(t, header, "$0.42", "a failed load keeps the previous spend")
	require.Len(t, model.logs, before+1, "a failed load adds one activity line")
	assert.Contains(t, model.logs[len(model.logs)-1].text, "run view: state is unreadable")
}

func TestDashboardHeaderShowsUnknownViewCost(t *testing.T) {
	t.Parallel()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.width = 120
	loadDashboardView(t, model, dashboardView(0, 3, 0, false))

	header := plain(model.renderHeader(120))
	assert.Contains(t, header, "0/3 tasks")
	assert.Contains(t, header, "$—")
}

func TestDashboardPlanAlignsStatusColumn(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	view := viewOf(viewPhase(
		1, "Phase 1: Storage", runview.PhaseActive, orchestrate.Usage{},
		doneTask("Add the rate_limits table", 0, 0, false),
		openTask("Serve the row"),
		openTask("Add the tests"),
	))
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventTaskStarted,
		Phase: 1,
		Task:  2,
		Roles: roles,
	})
	feedDashboardView(model, view)

	lines := strings.Split(plain(model.renderPlan(100)), "\n")
	rendered := strings.Join(lines, "\n")
	assert.Contains(t, rendered, "✓ 1 done", "completed tasks fold into one quiet line")
	assert.Contains(t, rendered, "2. Serve the row", "only the active task keeps a numbered row")
	assert.Contains(t, rendered, "⠋ working")
	assert.NotContains(t, rendered, "Add the tests", "queued tasks stay out of the active phase body")
	for _, line := range lines {
		assert.LessOrEqual(t, ansi.StringWidth(line), 100)
	}
}

func TestDashboardPlanMarksPhasesFromViewState(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	view := viewOf(
		viewPhase(1, "Phase 1: Storage", runview.PhaseDone, orchestrate.Usage{},
			doneTask("Add the table", 0, 0, false),
		),
		viewPhase(2, "Phase 2: Store", runview.PhaseActive, orchestrate.Usage{},
			openTask("Add the store"),
		),
		viewPhase(3, "Phase 3: Export", runview.PhaseDone, orchestrate.Usage{},
			doneTask("Add the export", 0, 0, false),
		),
	)
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       time.Now,
	})
	// The latest event names phase 2, but phase 3 finished first in the group.
	model.apply(orchestrate.Event{Kind: orchestrate.EventTaskStarted, Phase: 2, Task: 1})
	feedDashboardView(model, view)

	lines := strings.Split(plain(model.renderPlan(100)), "\n")
	rendered := strings.Join(lines, "\n")
	assert.Contains(t, dashboardLine(rendered, "P3  Export"), "✓",
		"a done phase wins even when a later event names an earlier phase")
	assert.Contains(t, dashboardLine(rendered, "P2  Store"), "▾")
	assert.NotContains(t, dashboardLine(rendered, "P2  Store"), "✓",
		"an active phase stays open in the view's state")
	assert.Contains(t, dashboardLine(rendered, "P1  Storage"), "✓")
}

func TestDashboardPlanShowsCadenceAndFinalGate(t *testing.T) {
	t.Parallel()
	view := viewOf(
		viewPhase(1, "Phase 1: Storage", runview.PhaseDone, orchestrate.Usage{},
			doneTask("Add the table", 0, 0, false),
		),
		viewPhase(2, "Phase 2: Store", runview.PhaseActive, orchestrate.Usage{},
			openTask("Add the store"),
		),
	)
	view.Phases[1].Cadence = "change"
	view.Final = &runview.FinalGate{
		Stage:         "review",
		Reviewers:     []orchestrate.Role{{Harness: "opencode", Tier: "top"}},
		ReviewersFrom: "run",
		Review:        &runview.Review{Verdict: "approve"},
	}
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.apply(orchestrate.Event{Kind: orchestrate.EventTaskStarted, Phase: 2, Task: 1})
	feedDashboardView(model, view)

	rendered := plain(model.renderPlan(100))
	assert.Contains(t, rendered, "final review")
	assert.Contains(t, rendered, "Final gate")
	assert.Contains(t, rendered, "(review)")
	assert.Contains(t, rendered, "opencode:top")
	assert.Contains(t, rendered, "from run")
	assert.Contains(t, rendered, "review approve")
}

func TestDashboardAgreesWithRunView(t *testing.T) {
	t.Parallel()
	view := fixtureView(t)
	require.Equal(t, 3, view.TasksDone)
	require.Equal(t, 6, view.TasksTotal)
	require.True(t, view.Usage.HasCost)

	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "parallel-change",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.width = 120
	model.height = 40
	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventTaskStarted,
		Phase: view.Position.Phase,
		Task:  view.Position.Task,
	})
	feedDashboardView(model, view)

	rendered := plain(model.render())
	header := plain(model.renderHeader(120))
	assert.Contains(t, header, fmt.Sprintf("%d/%d tasks", view.TasksDone, view.TasksTotal))
	assert.Contains(t, header, formatPlanCost(view.Usage.CostUSD))

	phase2 := dashboardLine(rendered, "P2  Store")
	assert.Contains(t, phase2, formatPlanCost(view.Phases[1].Usage.CostUSD))
	assert.Contains(t, phase2, formatPlanDuration(
		time.Duration(view.Phases[1].Usage.DurationMS)*time.Millisecond,
	))
	assert.Contains(t, dashboardLine(rendered, "P1  Setup"), "✓")
	assert.Contains(t, dashboardLine(rendered, "P2  Store"), "▾")
	phase3 := dashboardLine(rendered, "P3  API")
	assert.Contains(t, phase3, "1 task")
	assert.NotContains(t, phase3, "✓", "a queued phase stays untouched")
}

func TestDashboardPipelineShowsReviewerLoopback(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.width = 160
	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventTaskStarted,
		Phase: 1,
		Task:  1,
		Round: 1,
	})
	feedDashboardView(model, viewOf(viewPhase(
		1, "Phase 1: Storage", runview.PhaseActive, orchestrate.Usage{},
		openTask("Add the table"),
	)))
	model.apply(orchestrate.Event{Kind: orchestrate.EventWorkerStarted, Agent: 0})
	model.apply(orchestrate.Event{Kind: orchestrate.EventWorkerDone, Agent: 0})
	model.apply(orchestrate.Event{Kind: orchestrate.EventVerifyStarted})
	model.apply(orchestrate.Event{Kind: orchestrate.EventVerifyDone, Verify: "passed"})
	model.apply(orchestrate.Event{Kind: orchestrate.EventReviewStarted, Agent: 1})
	model.apply(orchestrate.Event{
		Kind:   orchestrate.EventReviewDone,
		Agent:  1,
		State:  orchestrate.AgentFailed,
		Issues: 3,
	})
	model.apply(orchestrate.Event{
		Kind:   orchestrate.EventFeedback,
		Round:  1,
		Verify: "failed: tests",
	})
	model.apply(orchestrate.Event{Kind: orchestrate.EventWorkerStarted, Agent: 0, Round: 2})

	view := plain(model.render())
	assert.Contains(t, view, "Round 2/3")
	assert.Contains(t, view, "✗ changes · 3 issues", "the reviewer row carries the loopback")
	assert.Contains(t, view, "[✗] 3 issues")
	assert.Contains(t, view, "Review ✗", "the stage bar shows the loopback")
	assert.Contains(t, view, "Fix ", "the stage bar moves the loop to Fix")
	assert.Contains(t, view, "(Round 2: Fixing)", "the worker card names the fix round")
}

func TestDashboardOverviewSplitsActivityAndInspector(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	roles := testRoles()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       func() time.Time { return start },
	})
	model.width = 120
	model.height = 30
	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventTaskStarted,
		Phase: 1,
		Task:  1,
		Round: 1,
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventWorkerStarted,
		At:        start,
		Agent:     0,
		AgentRole: roles.Worker,
		State:     orchestrate.AgentWorking,
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventLog,
		At:        start,
		Agent:     0,
		AgentRole: roles.Worker,
		Detail:    "worker",
		Note:      harness.NoteAction,
		Log:       "read internal/tui/dashboard_render.go",
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventLog,
		At:        start,
		Agent:     0,
		AgentRole: roles.Worker,
		Detail:    "worker",
		Note:      harness.NoteText,
		Log:       "reviewing the split drawer",
	})

	view := plain(model.render())
	assert.NotContains(t, view, "Event Log", "the status view hides the log by default")
	assert.Contains(t, view, "Live Inspector")
	assert.Contains(t, view, "★ following")
	assert.Contains(t, view, "read", "the inspector renders tool badges")
	assert.Contains(t, view, "read  internal/tui/dashboard_render.go", "the inspector shows full tool calls")
	assert.Contains(t, view, "reviewing the split drawer", "the inspector streams thought prose")

	model.Update(press('l', "l"))
	view = plain(model.render())
	assert.Contains(t, view, "Event Log", "l swaps the left pane to the log")

	var eventLogLine, inspectorLine string
	for line := range strings.SplitSeq(view, "\n") {
		if strings.Contains(line, "Event Log") {
			eventLogLine = line
		}
		if strings.Contains(line, "Live Inspector") {
			inspectorLine = line
		}
	}
	require.NotEmpty(t, eventLogLine)
	require.NotEmpty(t, inspectorLine)
	assert.Contains(t, eventLogLine, "│", "the left pane Event Log sits beside the right-hand inspector")
	assert.Contains(t, inspectorLine, "│", "a rule separates the master pane from the full-height inspector")
}

func TestDashboardFocusModeRendersSummaryMinimapAndInspector(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	roles := testRoles()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       func() time.Time { return start },
	})
	model.width = 120
	model.height = 30
	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventRunStarted,
		Phase: 1,
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventTaskStarted,
		Phase:     1,
		PhaseName: "Storage",
		Task:      1,
		TaskText:  "Add the rate_limits table",
		Round:     1,
	})
	feedDashboardView(model, viewOf(viewPhase(
		1, "Phase 1: Storage", runview.PhaseActive, orchestrate.Usage{},
		openTask("Add the rate_limits table"),
		openTask("Serve the row"),
	)))
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventWorkerStarted,
		At:        start,
		Agent:     0,
		AgentRole: roles.Worker,
		State:     orchestrate.AgentWorking,
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventLog,
		At:        start,
		Agent:     0,
		AgentRole: roles.Worker,
		Note:      harness.NoteAction,
		Log:       "read internal/tui/dashboard_render.go",
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventLog,
		At:        start,
		Agent:     0,
		AgentRole: roles.Worker,
		Note:      harness.NoteText,
		Log:       "reviewing the focus split",
	})

	model.view = viewFocus
	view := plain(model.render())
	assert.Contains(t, view, "Implement")
	assert.Contains(t, view, "Phase 1: Storage")
	assert.Contains(t, view, "task 1")
	assert.Contains(t, view, "Pipeline", "the minimap names the vertical pipeline")
	assert.Contains(t, view, "worker")
	assert.Contains(t, view, "gate")
	assert.Contains(t, view, "│", "the minimap stacks its nodes vertically")
	assert.Contains(t, view, "Live Inspector")
	assert.Contains(t, view, "★ following")
	assert.Contains(t, view, "read  internal/tui/dashboard_render.go")
	assert.Contains(t, view, "reviewing the focus split")
	assert.NotContains(t, view, "Serve the row", "Focus Mode collapses the plan to one summary line")

	summary := strings.Split(plain(model.renderFocusSummary(120)), "\n")
	require.Len(t, summary, 2, "the phase summary and its rule are one compact header")

	left, right := model.focusPaneWidths()
	ratio := float64(left) / float64(left+right+3)
	assert.InDelta(t, 0.30, ratio, 0.05, "the minimap takes about 30% of the frame")

	height := model.focusBodyHeight()
	assert.Equal(t, height, strings.Count(model.renderFocusInspector(right, height), "\n")+1,
		"the Live Inspector fills the full pane height")
	assert.Equal(t, height, strings.Count(model.renderMinimap(left, height), "\n")+1,
		"the minimap fills the same body height")
}

func TestDashboardCompactViewportThresholds(t *testing.T) {
	t.Parallel()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       time.Now,
	})

	model.width = 120
	model.height = 30
	assert.False(t, model.compactViewport(), "a normal terminal keeps the split layouts")

	model.width = 80
	assert.False(t, model.compactViewport(), "80 columns is still wide enough")
	model.width = 79
	assert.True(t, model.compactViewport(), "79 columns degrades to one column")

	model.width = 120
	model.height = 20
	assert.False(t, model.compactViewport(), "20 lines is still tall enough")
	model.height = 19
	assert.True(t, model.compactViewport(), "19 lines degrades to one column")

	model.width = 0
	model.height = 0
	assert.False(t, model.compactViewport(), "unknown dimensions do not force the compact layout")
}

// compactTestModel builds a run with a plan, an active worker, and both
// activity and inspector content for compact-layout tests.
func compactTestModel(width, height int) *dashModel {
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	roles := testRoles()
	roles.Reviewers = []orchestrate.Role{
		{Harness: "claude", Tier: "top"},
		{Harness: "claude", Tier: "mid"},
	}
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       func() time.Time { return start },
	})
	model.width = width
	model.height = height
	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventRunStarted,
		Phase: 1,
	})
	feedDashboardView(model, viewOf(viewPhase(
		1, "Phase 1: Storage", runview.PhaseActive, orchestrate.Usage{},
		openTask("Add the rate_limits table"),
		openTask("Serve the row"),
	)))
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventTaskStarted,
		Phase:     1,
		PhaseName: "Storage",
		Task:      1,
		TaskText:  "Add the rate_limits table",
		Round:     1,
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventWorkerStarted,
		At:        start,
		Agent:     0,
		AgentRole: roles.Worker,
		State:     orchestrate.AgentWorking,
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventLog,
		At:        start,
		Agent:     0,
		AgentRole: roles.Worker,
		Detail:    "worker",
		Note:      harness.NoteAction,
		Log:       "read internal/tui/dashboard_render.go",
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventLog,
		At:        start,
		Agent:     0,
		AgentRole: roles.Worker,
		Detail:    "worker",
		Note:      harness.NoteText,
		Log:       "reviewing the compact fallback",
	})
	return model
}

func TestDashboardCompactViewportFallsBackToSingleColumn(t *testing.T) {
	t.Parallel()
	model := compactTestModel(70, 30)
	require.True(t, model.compactViewport())

	view := plain(model.render())
	for line := range strings.SplitSeq(view, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 70, "no line may run past the terminal")
	}
	assert.Contains(t, view, "COMPONENTS", "the compact components table keeps its header")
	assert.NotEmpty(t, dashboardRow(view, func(line string) bool {
		return strings.Contains(line, " worker ")
	}), "the compact table lists each agent")
	assert.NotEmpty(t, verifyStripRow(view), "the compact table keeps the verify row")
	assert.Empty(t, gateStripRow(view), "the duplicate gate row is gone")
	assert.NotContains(t, view, "╭", "the compact layout drops the boxed card row")
	assert.Contains(t, view, "Phase 1: Storage")
	assert.Contains(t, view, "task 1")
	assert.NotContains(t, view, "Add the rate_limits table", "the compact plan drops the task list")
	assert.NotContains(t, view, "Serve the row", "the compact plan drops the task list")

	assert.NotContains(t, view, "Event Log", "the compact status hides the log behind the key")
	inspector := dashboardLine(view, "Live Inspector")
	require.NotEmpty(t, inspector, "the Live Inspector keeps its drawer rows")

	model.Update(press('l', "l"))
	logged := plain(model.render())
	require.NotEmpty(t, dashboardLine(logged, "Event Log"))
	assert.NotContains(t, logged, "Live Inspector", "the compact log takes the whole body")
}

func TestDashboardCompactViewportFitsShortTerminal(t *testing.T) {
	t.Parallel()
	model := compactTestModel(120, 14)
	require.True(t, model.compactViewport())

	view := plain(model.render())
	assert.LessOrEqual(t, len(strings.Split(view, "\n")), 14, "the compact frame fits the terminal height")
	assert.NotContains(t, view, "Event Log", "the log waits behind the key")
	assert.Contains(t, view, "Live Inspector")
	assert.NotContains(t, view, "╭", "the compact layout drops the boxed card row")

	model.Update(press('l', "l"))
	logged := plain(model.render())
	assert.LessOrEqual(t, len(strings.Split(logged, "\n")), 14, "the log frame fits the terminal height")
	assert.Contains(t, logged, "Event Log")
}

func TestDashboardCompactFocusStacksPipelineAboveInspector(t *testing.T) {
	t.Parallel()
	model := compactTestModel(70, 30)
	model.view = viewFocus
	require.True(t, model.compactViewport())

	view := plain(model.render())
	for line := range strings.SplitSeq(view, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 70, "no line may run past the terminal")
	}
	assert.Contains(t, view, "Pipeline")
	assert.Contains(t, view, "Live Inspector")
	assert.Contains(t, view, "read  internal/tui/dashboard_render.go")
	assert.NotContains(t, view, "Serve the row", "Focus Mode still collapses the plan")

	pipeline := dashboardLine(view, "Pipeline")
	require.NotEmpty(t, pipeline)
	assert.NotContains(t, pipeline, "Live Inspector", "the pipeline is its own row, not a side pane")
	inspector := dashboardLine(view, "Live Inspector")
	assert.Equal(t, 70, ansi.StringWidth(inspector), "the inspector spans the whole frame")

	width, visible := model.inspectorViewport(model.focusIndex())
	assert.Equal(t, 70, width, "scrolling clamps to the single-column inspector")
	assert.Positive(t, visible, "the compact inspector exposes stream rows")
}

func TestDashboardCompactFocusFitsShortTerminal(t *testing.T) {
	t.Parallel()
	model := compactTestModel(120, 13)
	model.view = viewFocus
	require.True(t, model.compactViewport())

	view := plain(model.render())
	assert.LessOrEqual(t, len(strings.Split(view, "\n")), 13, "the compact Focus frame fits the terminal height")
	assert.Contains(t, view, "Live Inspector")
	assert.Contains(t, view, "Pipeline")
}

func TestDashboardCompactViewportStaysInsideBounds(t *testing.T) {
	t.Parallel()
	sizes := []struct {
		name          string
		width, height int
	}{
		{name: "narrow width", width: 79, height: 30},
		{name: "short height", width: 120, height: 19},
		{name: "narrow and short", width: 60, height: 12},
		{name: "very narrow", width: 40, height: 20},
	}
	for _, size := range sizes {
		for _, focus := range []bool{false, true} {
			name := size.name + " overview"
			if focus {
				name = size.name + " focus"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				model := compactTestModel(size.width, size.height)
				if focus {
					model.view = viewFocus
				}
				require.True(t, model.compactViewport())

				lines := strings.Split(plain(model.render()), "\n")
				assert.LessOrEqual(t, len(lines), size.height, "the frame fits the terminal height")
				for _, line := range lines {
					assert.LessOrEqual(t, ansi.StringWidth(line), size.width,
						"no line may run past the terminal width")
				}
			})
		}
	}
}

// hostedTestModel builds a desktop-app run with a plan, a running lane, an
// active worker, and activity for status-only layout tests. Native agent panes
// replace the Live Inspector, so no inspector entries are seeded.
func hostedTestModel(width, height int) *dashModel {
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	roles := testRoles()
	roles.Reviewers = []orchestrate.Role{
		{Harness: "claude", Tier: "top"},
		{Harness: "claude", Tier: "mid"},
	}
	model := newDashModel(DashboardOptions{
		Catalog:      testCatalog(),
		Change:       "rate-limit-api",
		Profile:      "careful",
		Roles:        roles,
		MaxRounds:    3,
		Now:          func() time.Time { return start },
		HostedAgents: true,
	})
	model.width = width
	model.height = height
	model.apply(orchestrate.Event{Kind: orchestrate.EventRunStarted, Phase: 1})
	view := viewOf(
		viewPhase(1, "Storage", runview.PhaseActive, orchestrate.Usage{},
			doneTask("Add the rate_limits table", time.Minute, 0.02, true),
			openTask("Serve the row"),
		),
		viewPhase(2, "API", runview.PhaseQueued, orchestrate.Usage{},
			openTask("Expose the endpoint"),
		),
	)
	view.Lanes = []runview.Lane{
		{
			Number: 1, Phase: 1, PhaseName: "Storage", Task: 2, TaskText: "Serve the row",
			Round: 1, MaxRounds: 3, TasksDone: 1, TasksTotal: 2,
			Status: orchestrate.LaneRunning, Worktree: "/work/lane-1",
		},
	}
	feedDashboardView(model, view)
	model.apply(orchestrate.Event{
		Kind: orchestrate.EventTaskStarted, Phase: 1, PhaseName: "Storage", Task: 2,
		TaskText: "Serve the row", Round: 1,
	})
	model.apply(orchestrate.Event{
		Kind: orchestrate.EventWorkerStarted, At: start, Agent: 0,
		AgentRole: roles.Worker, State: orchestrate.AgentWorking,
	})
	model.apply(orchestrate.Event{
		Kind: orchestrate.EventLog, At: start, Agent: 0, AgentRole: roles.Worker,
		Note: harness.NoteAction, Log: "edit internal/tui/dashboard_render.go",
	})
	return model
}

func TestDashboardHostedStatusOnlyLayouts(t *testing.T) {
	t.Parallel()
	sizes := []struct {
		name          string
		width, height int
		compact       bool
	}{
		{name: "wide", width: 140, height: 40},
		{name: "medium", width: 100, height: 30},
		{name: "noncompact boundary", width: 80, height: 20},
		{name: "narrow", width: 79, height: 30, compact: true},
		{name: "short", width: 120, height: 19, compact: true},
		{name: "very narrow", width: 40, height: 20, compact: true},
	}
	for _, size := range sizes {
		t.Run(size.name, func(t *testing.T) {
			t.Parallel()
			model := hostedTestModel(size.width, size.height)
			require.Equal(t, size.compact, model.compactViewport())

			view := plain(model.render())
			assert.NotContains(t, view, "Live Inspector", "native panes replace the inspector")
			lines := strings.Split(view, "\n")
			assert.LessOrEqual(t, len(lines), size.height, "the frame fits the terminal height")
			for _, line := range lines {
				assert.LessOrEqual(t, ansi.StringWidth(line), size.width,
					"no line may run past the terminal width")
			}
			assert.Contains(t, view, "Phase 1: Storage", "the plan stays visible")
			assert.NotContains(t, view, "Event Log", "the Event Log waits behind the log key")
			assert.NotEmpty(t, dashboardRow(view, func(line string) bool {
				return strings.Contains(line, " worker ")
			}), "the hosted table keeps the worker row")
			assert.NotEmpty(t, verifyStripRow(view), "the hosted table keeps the verify row")
			assert.Empty(t, gateStripRow(view), "the duplicate gate row is gone")
			assert.NotContains(t, view, "★", "hosted strips drop pin stars")
			assert.NotContains(t, view, "[1] worker", "hosted strips drop numeric hotkeys")
			if size.compact {
				assert.NotContains(t, view, "╭", "compact drops the boxed card grid")
			} else {
				assert.Contains(t, view, "Lanes")
				assert.Contains(t, view, "lane 1")
				assert.Contains(t, view, "Serve the row", "the wide plan keeps the active task")
			}
		})
	}
}

func TestDashboardHostedResizeSwitchesCompositions(t *testing.T) {
	t.Parallel()
	model := hostedTestModel(140, 40)
	require.False(t, model.compactViewport())
	assert.NotContains(t, plain(model.render()), "Live Inspector")

	model.Update(tea.WindowSizeMsg{Width: 79, Height: 30})
	require.True(t, model.compactViewport())
	compact := plain(model.render())
	assert.NotContains(t, compact, "Live Inspector")
	assert.NotContains(t, compact, "╭")
	assert.Contains(t, compact, "worker")

	model.Update(tea.WindowSizeMsg{Width: 120, Height: 19})
	require.True(t, model.compactViewport())
	assert.NotContains(t, plain(model.render()), "Live Inspector")

	model.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	require.False(t, model.compactViewport())
	wide := plain(model.render())
	assert.NotContains(t, wide, "Live Inspector")
	assert.Contains(t, wide, "Serve the row")
}

func TestDashboardHostedInlineVerification(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	sizes := []struct {
		name          string
		width, height int
	}{
		{name: "wide", width: 120, height: 30},
		{name: "compact", width: 100, height: 19},
	}
	for _, width := range sizes {
		t.Run(width.name, func(t *testing.T) {
			t.Parallel()
			model := hostedTestModel(width.width, width.height)
			model.apply(orchestrate.Event{Kind: orchestrate.EventVerifyStarted})
			model.apply(orchestrate.Event{
				Kind: orchestrate.EventCheck,
				Checks: []orchestrate.CheckState{
					{
						Name:      "lint",
						State:     orchestrate.CheckRunning,
						StartedAt: now.Add(-7 * time.Second).Format(time.RFC3339),
						Log:       "verify-p1-t2.log",
					},
					{
						Name:       "test",
						State:      orchestrate.CheckFailed,
						DurationMS: 4200,
						Log:        "verify-p1-t2.log",
						Tail:       "--- FAIL: TestGate\nexpected 200 got 500",
					},
				},
			})

			view := plain(model.render())
			assert.NotContains(t, view, "Live Inspector")
			assert.Contains(t, view, "lint ● 7s")
			assert.Contains(t, view, "test ✗ 4s")
			assert.Contains(t, view, "--- FAIL: TestGate")
			assert.Contains(t, view, "expected 200 got 500")
			assert.Contains(t, view, "verify-p1-t2.log", "the strip keeps the check log pointer")

			lines := strings.Split(view, "\n")
			lineIndex := func(match func(string) bool) int {
				for i, line := range lines {
					if match(line) {
						return i
					}
				}
				return -1
			}
			components := lineIndex(func(line string) bool { return strings.Contains(line, "── COMPONENTS") })
			verify := lineIndex(func(line string) bool { return stripRowHasRole(line, "verify") })
			require.NotEqual(t, -1, components, "the COMPONENTS header anchors the table")
			require.NotEqual(t, -1, verify, "the verify row anchors the table")
			assert.Contains(t, lines[verify], "fail", "the verify row carries the failure status")
			assert.Less(t, components, verify, "the COMPONENTS header sits above the verify row")
			assert.NotContains(t, view, "── Event Log", "the log waits behind the log key")
			assert.Empty(t, gateStripRow(view), "the duplicate gate row is gone")
		})
	}
}

func TestDashboardVerifyFailureSurvivesTightRowBudget(t *testing.T) {
	t.Parallel()
	failing := func() []orchestrate.CheckState {
		return []orchestrate.CheckState{
			{
				Name:       "test",
				State:      orchestrate.CheckFailed,
				DurationMS: 4200,
				Tail:       "--- FAIL: TestGate\nexpected 200 got 500",
			},
		}
	}
	for _, tc := range []struct {
		name   string
		model  *dashModel
		height int
	}{
		{name: "overview 80x20", model: compactTestModel(80, 20), height: 20},
		{name: "hosted short", model: hostedTestModel(120, 19), height: 19},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.model.apply(orchestrate.Event{Kind: orchestrate.EventVerifyStarted})
			tc.model.apply(orchestrate.Event{Kind: orchestrate.EventCheck, Checks: failing()})

			view := plain(tc.model.render())
			lines := strings.Split(strings.TrimRight(view, "\n"), "\n")
			assert.LessOrEqual(t, len(lines), tc.height, "the frame still fits the terminal")

			verify := verifyStripRow(view)
			require.NotEmpty(t, verify, "the verify row survives a tight budget")
			assert.Contains(t, verify, "fail", "the verify row carries the failure status")
			assert.Contains(t, view, "--- FAIL: TestGate", "the first failure tail line survives")
			assert.Empty(t, gateStripRow(view), "the duplicate gate row is gone")
		})
	}
}

func TestVerifyLogNamePrefersFailedCheck(t *testing.T) {
	t.Parallel()
	checks := []orchestrate.CheckState{
		{Name: "lint", State: orchestrate.CheckPassed, Log: "/tmp/logs/lint.log"},
		{Name: "test", State: orchestrate.CheckFailed, Log: "/tmp/logs/test.log"},
	}
	assert.Equal(t, "test.log", verifyLogName(checks), "the failing check's log wins over a passing log")

	running := []orchestrate.CheckState{
		{Name: "lint", State: orchestrate.CheckPassed, Log: "/tmp/logs/lint.log"},
		{Name: "build", State: orchestrate.CheckRunning, Log: "/tmp/logs/build.log"},
	}
	assert.Equal(t, "build.log", verifyLogName(running), "a running check's log wins over a passing log")

	passed := []orchestrate.CheckState{
		{Name: "lint", State: orchestrate.CheckPassed, Log: "/tmp/logs/lint.log"},
	}
	assert.Equal(t, "lint.log", verifyLogName(passed), "a passing check still names its log")

	model := compactTestModel(140, 30)
	model.apply(orchestrate.Event{Kind: orchestrate.EventVerifyStarted})
	model.apply(orchestrate.Event{Kind: orchestrate.EventCheck, Checks: checks})
	strip := plain(model.renderCompactComponents(140, -1))
	assert.Contains(t, strip, "test.log", "the verify row points at the failing check's log")
	assert.NotContains(t, strip, "lint.log", "the verify row does not point at a passing check's log")
}

func TestDashboardAgentStripRespectsRowBudget(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	roles.Reviewers = []orchestrate.Role{
		{Harness: "claude", Tier: "top"},
		{Harness: "claude", Tier: "mid"},
		{Harness: "claude", Tier: "top"},
	}
	model := newDashModel(DashboardOptions{
		Catalog:      testCatalog(),
		Change:       "rate-limit-api",
		Profile:      "careful",
		Roles:        roles,
		MaxRounds:    3,
		Now:          time.Now,
		HostedAgents: true,
	})
	model.width = 140
	model.height = 30
	model.apply(orchestrate.Event{Kind: orchestrate.EventVerifyStarted})
	model.apply(orchestrate.Event{
		Kind: orchestrate.EventCheck,
		Checks: []orchestrate.CheckState{
			{Name: "test", State: orchestrate.CheckFailed, DurationMS: 4200, Tail: "--- FAIL: TestGate"},
		},
	})

	for _, limit := range []int{1, 2, 3, 4, 5} {
		strip := plain(model.renderCompactComponents(140, limit))
		lines := strings.Split(strip, "\n")
		assert.LessOrEqual(t, len(lines), limit, "limit %d must cap the strip", limit)
		assert.NotEmpty(t, verifyStripRow(strip), "limit %d keeps verify", limit)
		assert.Empty(t, gateStripRow(strip), "limit %d drops the duplicate gate row", limit)
		if limit >= 2 {
			assert.Contains(t, strip, "--- FAIL: TestGate", "limit %d keeps the failure tail", limit)
		}
		if limit <= 2 {
			assert.NotContains(t, strip, "COMPONENTS", "limit %d drops the header before the tail", limit)
		}
		if limit >= 3 {
			assert.Contains(t, strip, "COMPONENTS", "limit %d keeps the header", limit)
		}
		if limit >= 4 {
			assert.Contains(t, strip, "more", "a tight budget folds the hidden agent rows")
		}
	}

	full := plain(model.renderCompactComponents(140, -1))
	assert.Contains(t, full, "worker", "the unlimited table keeps every agent")
	assert.Contains(t, full, "reviewer")
	assert.NotEmpty(t, verifyStripRow(full))
	assert.Empty(t, gateStripRow(full))
}

func TestDashboardHostedKeysIgnoreInspectorControls(t *testing.T) {
	t.Parallel()
	model := hostedTestModel(120, 30)
	attached := false
	model.opts.OpenSession = func(string, harness.Request) (harness.Command, error) {
		attached = true
		return harness.Command{}, errors.New("hosted runs never attach")
	}

	_, cmd := model.Update(press('a', "a"))
	assert.Nil(t, cmd)
	assert.False(t, attached, "a hosted run leaves attach to Herdr")

	for _, key := range []tea.KeyPressMsg{
		press('v', "v"), press('1', "1"), press('2', "2"), press('f', "f"),
		press('j', "j"), press('k', "k"), press('7', "7"),
		{Code: tea.KeyEscape},
	} {
		model.Update(key)
	}
	assert.Equal(t, viewOverview, model.view, "hosted runs never enter Focus Mode")
	assert.True(t, model.autoFollow, "hosted runs never pin an inspector agent")
	assert.Equal(t, 0, model.focusedAgent)
	assert.Equal(t, 0, model.inspector(0).scrollOffset)
	for _, line := range model.logs {
		assert.NotContains(t, line.text, "attach", "no attach error is printed")
	}

	model.Update(press('l', "l"))
	assert.True(t, model.logPane)
	logged := plain(model.render())
	assert.Contains(t, logged, "── Event Log", "l opens the full Event Log")
	model.Update(press('l', "l"))
	assert.False(t, model.logPane)
	assert.NotContains(t, plain(model.render()), "── Event Log", "l returns to the status view")

	footer := plain(model.renderFooter(120))
	assert.Contains(t, footer, "quit")
	assert.Contains(t, footer, "log")
	for _, hint := range []string{"pin", "focus", "attach", "scroll", "follow"} {
		assert.NotContains(t, footer, hint, "inspector-only footer hints disappear")
	}
}

func TestDashboardHostedStripDropsInspectorDecoration(t *testing.T) {
	t.Parallel()
	model := hostedTestModel(140, 40)
	worker := plain(model.renderComponents(96))
	assert.Contains(t, worker, "worker")
	assert.Contains(t, worker, "COMPONENTS")
	assert.NotContains(t, worker, "[1]")
	assert.NotContains(t, worker, "★")

	model.width = 70
	model.height = 30
	compact := plain(model.render())
	assert.NotContains(t, compact, "★")
	assert.NotContains(t, compact, "[1] worker")
}

func TestDashboardHostedCancellation(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name string
		key  tea.KeyPressMsg
	}{
		{name: "q", key: press('q', "q")},
		{name: "ctrl+c", key: tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			model := hostedTestModel(120, 30)
			cancelled := false
			model.cancel = func() { cancelled = true }

			_, cmd := model.Update(test.key)
			require.NotNil(t, cmd, "cancelling quits the dashboard")
			assert.True(t, cancelled)
		})
	}
}

func TestDashboardHostedCompletionHold(t *testing.T) {
	t.Parallel()
	model := hostedTestModel(120, 30)
	model.apply(orchestrate.Event{Kind: orchestrate.EventDone})

	view := plain(model.render())
	assert.Contains(t, view, "run complete")
	assert.NotContains(t, view, "Live Inspector")

	model.Update(holdMsg{})
	require.True(t, model.holding)
	assert.Contains(t, plain(model.renderFooter(120)), "press any key to close")
	_, cmd := model.Update(press('x', "x"))
	assert.NotNil(t, cmd, "any key closes a held frame")
}

func TestDashboardHostedPhasePickerStillWorks(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	model := hostedTestModel(120, 30)
	response := make(chan *orchestrate.Roles, 1)
	model.openPick(phasePickMsg{
		request: orchestrate.RoleRequest{
			Change:    "rate-limit-api",
			Mode:      "careful",
			Phase:     2,
			PhaseName: "API",
			MaxRounds: 3,
			Current:   roles,
		},
		response: response,
	})
	require.NotNil(t, model.form)
	assert.Contains(t, plain(model.View().Content), "Adjust agents")

	model.form.submit()
	model.Update(struct{}{})
	select {
	case picked := <-response:
		require.NotNil(t, picked)
		assert.Equal(t, roles.Worker, picked.Worker)
	case <-time.After(time.Second):
		t.Fatal("the hosted dashboard never returned the picked roles")
	}
	assert.Nil(t, model.form)
}

func TestDashboardCompactInspectorScrollsWithinThePane(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	model := compactTestModel(70, 30)
	for i := range 40 {
		model.inspector(0).addEntry(inspectorEntry{
			at:   start,
			kind: entryTool,
			verb: "read",
			arg:  fmt.Sprintf("tool-%02d", i),
		})
	}

	view := plain(model.render())
	assert.Contains(t, view, "tool-39", "the compact inspector follows the newest line")
	assert.NotContains(t, view, "tool-00", "older lines sit outside the small pane")

	for range 3 {
		model.Update(press('k', "k"))
	}
	assert.Equal(t, 3, model.inspector(0).scrollOffset, "k scrolls the compact inspector")
	view = plain(model.render())
	assert.Contains(t, view, "↑3", "the divider keeps the compact scroll position")
	assert.Contains(t, view, "tool-36", "scrolling reveals older tools")
	assert.NotContains(t, view, "tool-39", "the newest tools leave the pane")

	for range 100 {
		model.Update(press('k', "k"))
	}
	maxOffset := model.maxInspectorScroll(0)
	require.Positive(t, maxOffset)
	assert.Equal(t, maxOffset, model.inspector(0).scrollOffset, "compact scrolling stops at the oldest line")
	assert.Contains(
		t,
		plain(model.render()),
		"reviewing the compact fallback",
		"the oldest entries are visible at the compact limit",
	)

	for range 100 {
		model.Update(press('j', "j"))
	}
	assert.Equal(t, 0, model.inspector(0).scrollOffset, "compact scrolling stops at the live tail")
	assert.Contains(t, plain(model.render()), "tool-39")
}

func TestDashboardKeyboardSwitchesViewsAndPinsInspector(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	roles.Reviewers = []orchestrate.Role{
		{Harness: "claude", Tier: "top"},
		{Harness: "claude", Tier: "mid"},
	}
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.width = 120
	model.height = 30
	require.Equal(t, viewOverview, model.view)
	require.True(t, model.autoFollow)

	model.Update(press('v', "v"))
	assert.Equal(t, viewFocus, model.view, "v opens Focus Mode")
	model.Update(press('v', "v"))
	assert.Equal(t, viewOverview, model.view, "v returns to Overview Mode")

	model.Update(press('2', "2"))
	assert.Equal(t, viewOverview, model.view, "a number pins in place without leaving Overview Mode")
	assert.False(t, model.autoFollow, "a pinned agent stops auto-follow")
	assert.Equal(t, 1, model.focusedAgent)
	view := plain(model.render())
	assert.Contains(t, view, "[PINNED]")
	assert.Contains(t, plain(model.renderComponents(140)), "★",
		"the focused agent's roster row carries the pin badge")

	model.Update(press('f', "f"))
	assert.True(t, model.autoFollow, "f resumes auto-follow")
	assert.Contains(t, plain(model.render()), "★ following")

	model.Update(press('3', "3"))
	assert.Equal(t, viewOverview, model.view)
	assert.False(t, model.autoFollow)
	model.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Equal(t, viewOverview, model.view)
	assert.True(t, model.autoFollow, "esc resumes auto-follow in Overview Mode")

	model.Update(press('v', "v"))
	assert.Equal(t, viewFocus, model.view)
	model.Update(press('1', "1"))
	assert.Equal(t, viewFocus, model.view, "pinning inside Focus Mode stays in Focus Mode")
	assert.Equal(t, 0, model.focusedAgent)
	assert.False(t, model.autoFollow)
	model.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Equal(t, viewOverview, model.view, "esc leaves Focus Mode")
	assert.True(t, model.autoFollow, "esc re-enables auto-follow")
}

func TestDashboardFollowAndEscapeReturnInspectorToTail(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	roles := testRoles()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       func() time.Time { return start },
	})
	model.width = 120
	model.height = 30
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventWorkerStarted,
		At:        start,
		Agent:     0,
		AgentRole: roles.Worker,
		State:     orchestrate.AgentWorking,
	})
	model.view = viewFocus
	model.autoFollow = false
	model.focusedAgent = 0
	for i := range 40 {
		model.inspector(0).addEntry(inspectorEntry{
			at:   start,
			kind: entryTool,
			verb: "read",
			arg:  fmt.Sprintf("tool-%02d", i),
		})
	}

	for range 3 {
		model.Update(press('k', "k"))
	}
	require.Equal(t, 3, model.inspector(0).scrollOffset)

	model.Update(press('f', "f"))
	assert.True(t, model.autoFollow)
	assert.Equal(t, 0, model.inspector(0).scrollOffset, "f returns the stream to the live tail")

	for range 3 {
		model.Update(press('k', "k"))
	}
	require.Equal(t, 3, model.inspector(0).scrollOffset)

	model.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Equal(t, viewOverview, model.view)
	assert.True(t, model.autoFollow)
	assert.Equal(t, 0, model.inspector(0).scrollOffset, "esc also returns the stream to the live tail")
}

func TestDashboardFocusInspectorShowsVerdictBreakdown(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	roles := testRoles()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       func() time.Time { return start },
	})
	model.width = 120
	model.height = 30
	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventTaskStarted,
		Phase: 1,
		Task:  1,
		Round: 1,
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventReviewStarted,
		At:        start,
		Agent:     1,
		AgentRole: roles.Reviewers[0],
		State:     orchestrate.AgentWorking,
	})
	model.apply(orchestrate.Event{
		Kind:       orchestrate.EventReviewDone,
		At:         start,
		Agent:      1,
		AgentRole:  roles.Reviewers[0],
		State:      orchestrate.AgentFailed,
		Issues:     2,
		Intent:     "Adds the store.",
		Good:       []string{"Keeps the seam."},
		IssueItems: []string{"the seam is bypassed", "missing test"},
	})

	model.Update(press('2', "2"))
	model.Update(press('v', "v"))

	view := plain(model.render())
	assert.Contains(t, view, "[PINNED]")
	assert.Contains(t, view, "issues 2 · reviewed 1 · 0 approved")
	assert.Contains(t, view, "verdicts")
	assert.Contains(t, view, "task 1 · round 1 · 2 issues")
	assert.Contains(t, view, "intent Adds the store.")
	assert.Contains(t, view, "good - Keeps the seam.")
	assert.Contains(t, view, "bad - the seam is bypassed")
	assert.Contains(t, view, "bad - missing test")
}

func TestDashboardInspectorScrollsWithKeys(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       func() time.Time { return start },
	})
	model.width = 120
	model.height = 30
	model.view = viewFocus
	for i := range 40 {
		model.inspector(0).addEntry(inspectorEntry{
			at:   start,
			kind: entryTool,
			verb: "read",
			arg:  fmt.Sprintf("tool-%02d", i),
		})
	}

	view := plain(model.render())
	assert.Contains(t, view, "tool-39", "the inspector follows the newest line by default")
	assert.NotContains(t, view, "tool-14", "older lines are outside the pane")

	for range 3 {
		model.Update(press('k', "k"))
	}
	assert.Equal(t, 3, model.inspector(0).scrollOffset, "k scrolls toward older output")
	view = plain(model.render())
	assert.Contains(t, view, "tool-14", "scrolling reveals older tools")
	assert.NotContains(t, view, "tool-39", "the newest tools leave the pane")
	assert.Contains(t, view, "↑3", "the divider shows the scroll position")

	model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	assert.Equal(t, 2, model.inspector(0).scrollOffset, "the down arrow scrolls toward newer output")
	assert.Contains(t, plain(model.render()), "↑2")

	for range 2 {
		model.Update(press('j', "j"))
	}
	assert.Equal(t, 0, model.inspector(0).scrollOffset, "j returns to the live tail")
	assert.Contains(t, plain(model.render()), "tool-39")

	model.Update(press('k', "k"))
	model.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	assert.Equal(t, 2, model.inspector(0).scrollOffset, "the up arrow also scrolls the stream")

	for range 100 {
		model.Update(press('k', "k"))
	}
	maxOffset := model.maxInspectorScroll(0)
	require.Positive(t, maxOffset)
	assert.Equal(t, maxOffset, model.inspector(0).scrollOffset, "scrolling stops at the oldest line")
	assert.Contains(t, plain(model.render()), "tool-00", "the oldest tool is visible at the limit")

	for range 100 {
		model.Update(press('j', "j"))
	}
	assert.Equal(t, 0, model.inspector(0).scrollOffset, "scrolling stops at the live tail")
}

func TestDashboardRosterStripShowsSparklineAndVerdicts(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	clock := start
	roles := testRoles()
	roles.Reviewers = []orchestrate.Role{
		{Harness: "claude", Tier: "top"},
		{Harness: "claude", Tier: "mid"},
	}
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       func() time.Time { return clock },
	})
	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventTaskStarted,
		Phase: 1,
		Task:  1,
		Round: 1,
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventWorkerStarted,
		At:        start,
		Agent:     0,
		AgentRole: roles.Worker,
		State:     orchestrate.AgentWorking,
	})
	clock = start.Add(time.Second)
	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventUsage,
		At:    clock,
		Agent: 0,
		Usage: harness.Usage{OutputTokens: 100},
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventReviewDone,
		At:        clock,
		Agent:     1,
		AgentRole: roles.Reviewers[0],
		State:     orchestrate.AgentPassed,
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventReviewDone,
		At:        clock,
		Agent:     2,
		AgentRole: roles.Reviewers[1],
		State:     orchestrate.AgentFailed,
		Issues:    3,
	})

	strip := plain(model.renderComponents(140))
	var workerRow string
	var reviewerRows []string
	for line := range strings.SplitSeq(strip, "\n") {
		switch {
		case strings.Contains(line, "worker"):
			workerRow = line
		case strings.Contains(line, "reviewer"):
			reviewerRows = append(reviewerRows, line)
		}
	}
	require.NotEmpty(t, workerRow)
	require.Len(t, reviewerRows, 2)

	assert.Contains(t, workerRow, "▁▁▁▁█", "the worker row renders the throughput window")
	assert.Contains(t, reviewerRows[0], "[✔]", "an approving reviewer gets a check pill")
	assert.NotContains(t, reviewerRows[0], "[✗]", "the approving reviewer gets no cross pill")
	assert.Contains(t, reviewerRows[1], "[✗]", "a rejecting reviewer gets a cross pill")
	assert.Contains(t, reviewerRows[1], "3 issues", "the rejecting reviewer's issue count stays visible")
}

func TestDashboardActivityStripsWorktreeAndLabelsTools(t *testing.T) {
	t.Parallel()
	worktree := "/work/.good-vibes/worktrees/herdr-app"
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "herdr-app",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.width = 120
	model.apply(orchestrate.Event{
		Kind:   orchestrate.EventRunStarted,
		Detail: worktree,
	})
	model.apply(orchestrate.Event{
		Kind:   orchestrate.EventLog,
		Detail: "worker",
		Note:   harness.NoteAction,
		Log:    "read " + worktree + "/internal/runner/legacy.go",
	})

	model.Update(press('l', "l"))
	view := plain(model.render())
	assert.Contains(t, view, "read")
	assert.Contains(t, view, "./internal/runner/legacy.go")
	assert.NotContains(t, view, worktree)
}

func TestDashboardRosterStripShowsHotkeys(t *testing.T) {
	t.Parallel()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.agents[0].state = orchestrate.AgentWorking
	model.agents[0].usage = orchestrate.Usage{
		InputTokens:  1000,
		OutputTokens: 200,
		CostUSD:      0.02,
		HasCost:      true,
	}

	roster := plain(model.renderComponents(160))
	assert.Contains(t, roster, "1  worker", "the worker keeps its hotkey column")
	assert.Contains(t, roster, "2  reviewer 1", "the reviewer keeps its hotkey column")
	assert.Contains(t, roster, "reviewer 1")
	assert.NotContains(t, roster, "gate", "the duplicate consensus row is gone")
	assert.Contains(t, roster, "verify", "the components table ends with the verify row")
	lines := strings.Split(roster, "\n")
	assert.GreaterOrEqual(t, len(lines), 4, "the table has a header, agents, and verify rows")
}

func TestDashboardAccumulatesUsagePerAgent(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	clock := start
	roles := testRoles()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       func() time.Time { return clock },
	})
	model.width = 160
	model.height = 30
	model.apply(orchestrate.Event{Kind: orchestrate.EventTaskStarted})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventWorkerStarted,
		AgentRole: roles.Worker,
		State:     orchestrate.AgentWorking,
	})
	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventUsage,
		Agent: 0,
		Usage: harness.Usage{InputTokens: 1000, OutputTokens: 200, CostUSD: 0.002, HasCost: true},
	})
	clock = start.Add(10 * time.Second)
	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventUsage,
		Agent: 0,
		Usage: harness.Usage{InputTokens: 800, OutputTokens: 100, CostUSD: 0.001, HasCost: true},
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventWorkerDone,
		Agent:     0,
		AgentRole: roles.Worker,
		State:     orchestrate.AgentPassed,
	})

	view := plain(model.render())
	assert.Contains(t, view, "2.1k tok")
	assert.Contains(t, view, "$0.0030")
	assert.Contains(t, view, "30 tok/s", "300 output tokens over 10 working seconds")

	model.apply(orchestrate.Event{Kind: orchestrate.EventPhaseStarted, Phase: 2, Roles: roles})
	assert.Contains(t, plain(model.render()), "2.1k tok", "an unchanged role keeps its run totals")

	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventUsage,
		Agent: 1,
		Usage: harness.Usage{InputTokens: 10, OutputTokens: 5},
	})
	view = plain(model.render())
	assert.Contains(t, view, "$—", "a harness that reports no cost keeps the slot")
}

func TestDashboardLogToggleSwapsStatusForEventLog(t *testing.T) {
	t.Parallel()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.width = 120
	model.height = 30
	model.runView = &runview.View{Usage: usageBreakdown()}
	model.apply(orchestrate.Event{Kind: orchestrate.EventTaskStarted, Phase: 1, Task: 1})
	model.apply(orchestrate.Event{
		Kind:   orchestrate.EventLog,
		Detail: "worker",
		Log:    "read the plan",
	})
	require.False(t, model.logPane)

	view := plain(model.render())
	assert.NotContains(t, view, "Event Log", "the overview opens on the status view")
	assert.Contains(t, view, "COST & STATS", "the stats band stays on the primary view")
	assert.Contains(t, view, "Live Inspector")
	assert.Contains(t, view, "l log", "the footer lists the log key")

	model.Update(press('l', "l"))
	require.True(t, model.logPane)
	view = plain(model.render())
	assert.Contains(t, view, "── Event Log")
	assert.Contains(t, view, "read the plan")
	assert.NotContains(t, view, "COST & STATS", "the log replaces the status body")
	assert.Contains(t, view, "Live Inspector", "the headless inspector keeps its pane")
	assert.Contains(t, view, "l status", "the footer offers the way back")
	for line := range strings.SplitSeq(view, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 120, "no line may run past the terminal")
	}
	assert.LessOrEqual(t, len(strings.Split(view, "\n")), 30)

	model.Update(press('l', "l"))
	require.False(t, model.logPane)
	view = plain(model.render())
	assert.NotContains(t, view, "── Event Log")
	assert.Contains(t, view, "COST & STATS")
	assert.Contains(t, view, "l log")
}

func TestDashboardLogToggleClosesOnEscape(t *testing.T) {
	t.Parallel()
	model := statsTestModel(120, 30)
	model.opts.HostedAgents = false
	model.Update(press('l', "l"))
	require.True(t, model.logPane)

	model.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.False(t, model.logPane, "esc closes the Event Log and returns to status")
	assert.Equal(t, viewOverview, model.view)
}

func TestDashboardHostedLogToggleClosesOnEscape(t *testing.T) {
	t.Parallel()
	model := statsTestModel(120, 30)
	require.True(t, model.opts.HostedAgents)

	model.Update(press('l', "l"))
	require.True(t, model.logPane)
	assert.Contains(t, plain(model.render()), "── Event Log")

	model.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.False(t, model.logPane, "esc closes the hosted Event Log")
	assert.NotContains(t, plain(model.render()), "── Event Log")
}

func TestDashboardLogPaneFitsAt80x24(t *testing.T) {
	t.Parallel()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.width = 80
	model.height = 24
	require.False(t, model.compactViewport(), "80x24 keeps the overview split")

	model.Update(press('l', "l"))
	require.True(t, model.logPane)
	view := plain(model.render())
	assert.Contains(t, view, "── Event Log")
	assert.Contains(t, view, "waiting for the first turn")
	for line := range strings.SplitSeq(view, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 80, "no line may run past the terminal")
	}
}

func TestDashboardLogToggleCompactAndFocus(t *testing.T) {
	t.Parallel()
	compact := compactTestModel(70, 30)
	assert.NotContains(t, plain(compact.render()), "Event Log", "the compact status opens without the log")
	compact.Update(press('l', "l"))
	require.True(t, compact.logPane)
	view := plain(compact.render())
	assert.Contains(t, view, "── Event Log")
	assert.Contains(t, view, "l status", "the compact footer offers the way back")
	assert.LessOrEqual(t, len(strings.Split(view, "\n")), 30, "the log frame fits the terminal")
	compact.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.False(t, compact.logPane, "esc returns the compact status view")

	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.width = 120
	model.height = 30
	model.Update(press('v', "v"))
	require.Equal(t, viewFocus, model.view)
	model.Update(press('l', "l"))
	assert.False(t, model.logPane, "Focus Mode ignores the log key")
	assert.NotContains(t, plain(model.renderFooter(120)), "l log")

	model.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	require.Equal(t, viewOverview, model.view)
	model.Update(press('l', "l"))
	require.True(t, model.logPane)
	model.Update(press('v', "v"))
	require.Equal(t, viewFocus, model.view)
	assert.False(t, model.logPane, "entering Focus Mode closes the log")
	model.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	model.Update(press('l', "l"))
	require.True(t, model.logPane)
	model.Update(press('2', "2"))
	assert.True(t, model.logPane, "pinning in place keeps the Event Log visible")
}

func TestDashboardStatsRendersUnpricedModelAndRole(t *testing.T) {
	t.Parallel()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.width = 120
	model.height = 30
	model.runView = &runview.View{Usage: orchestrate.Usage{
		InputTokens:      100_000,
		OutputTokens:     10_000,
		CacheReadTokens:  50_000,
		CacheWriteTokens: 0,
		CostUSD:          0.10,
		HasCost:          true,
		Models: map[string]orchestrate.Usage{
			"mystery-model": {
				InputTokens: 50_000, OutputTokens: 5_000, HasCost: false,
			},
		},
		Roles: map[string]orchestrate.Usage{
			"helper": {
				DurationMS: 60 * 1000, HasCost: false,
			},
		},
	}}

	stats := plain(model.renderStats(70, 40))
	assert.Contains(t, stats, "mystery-model")
	assert.Contains(t, stats, "$—", "an unpriced model prints a dash for spend")
	assert.Contains(t, stats, "helper")
	assert.Contains(t, stats, "1m0s")
	assert.Contains(t, stats, "—", "an unpriced role prints a dash for share")
}

// lineIndex returns the first line whose trimmed text equals want or starts
// with want followed by a space. Pane lines carry a right-hand column, so the
// label is a prefix rather than the whole line.
func lineIndex(view, want string) int {
	for i, line := range strings.Split(view, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == want || strings.HasPrefix(trimmed, want+" ") {
			return i
		}
	}
	return -1
}

func TestDashboardStatsTimeBlock(t *testing.T) {
	t.Parallel()
	model := statsTestModel(140, 40)
	stats := plain(model.renderStats(70, 40))

	stageAt := lineIndex(stats, "By Stage")
	require.NotEqual(t, -1, stageAt, "the stats band names the By Stage table")
	require.NotEqual(t, -1, lineIndex(stats, "By Role"), "the stats band keeps By Role")

	lines := strings.Split(stats, "\n")
	block := lines[stageAt+1:]
	if modelAt := lineIndex(stats, "By Model"); modelAt > stageAt {
		block = lines[stageAt+1 : modelAt]
	}
	rows := []struct {
		label, duration, share, bar string
	}{
		{label: "Worker model", duration: "6m0s", share: "38%", bar: "████░░░░░░"},
		{label: "Worker commands", duration: "3m0s", share: "19%", bar: "██░░░░░░░░"},
		{label: "Worker other", duration: "1m0s", share: "6%", bar: "█░░░░░░░░░"},
		{label: "Verify checks", duration: "2m0s", share: "12%", bar: "█░░░░░░░░░"},
		{label: "Review", duration: "2m0s", share: "12%", bar: "█░░░░░░░░░"},
		{label: "Other", duration: "2m0s", share: "12%", bar: "█░░░░░░░░░"},
	}
	lastAt := 0
	for _, row := range rows {
		at := -1
		for i, line := range block {
			if strings.Contains(line, row.label) {
				at = i
				break
			}
		}
		require.NotEqual(t, -1, at, "the By Stage table lists %s", row.label)
		line := block[at]
		assert.Contains(t, line, row.duration)
		assert.Contains(t, line, row.share)
		assert.Contains(t, line, row.bar)
		assert.GreaterOrEqual(t, at, lastAt, "%s follows the previous bucket", row.label)
		lastAt = at
	}
}

func TestDashboardStatsTimeBlockHiddenWithoutLedger(t *testing.T) {
	t.Parallel()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.width = 120
	model.height = 30
	model.runView = &runview.View{Usage: usageBreakdown()}
	stats := plain(model.renderStats(70, 40))

	assert.NotContains(t, stats, "By Stage", "an old run shows no By Stage table")
	assert.NotContains(t, stats, "Worker model")
	assert.NotContains(t, stats, "Gate checks")
	assert.Contains(t, stats, "By Role", "By Role keeps its place")
}

func TestTimeShareBar(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "░░░░░░░░░░", timeShareBar(0))
	assert.Equal(t, "█████░░░░░", timeShareBar(0.5))
	assert.Equal(t, "██████████", timeShareBar(1))
	assert.Equal(t, "██████████", timeShareBar(1.4), "a share over one fills the bar")
	assert.Equal(t, "░░░░░░░░░░", timeShareBar(-0.2), "a negative share draws nothing")
}

func TestDashboardAttachesToAgentSession(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	var openedName string
	var openedReq harness.Request
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       time.Now,
		OpenSession: func(name string, req harness.Request) (harness.Command, error) {
			openedName = name
			openedReq = req
			return harness.Command{Bin: "true"}, nil
		},
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventSession,
		Agent:     0,
		AgentRole: roles.Worker,
		Session:   "ses_1",
		Dir:       "/work/tree",
	})

	cmd := model.attach(0)

	require.NotNil(t, cmd)
	assert.Equal(t, "claude", openedName)
	assert.Equal(t, "ses_1", openedReq.Session)
	assert.Equal(t, "/work/tree", openedReq.Dir)
	assert.Equal(t, "sonnet", openedReq.Model)
}

func TestDashboardAttachWithoutSessionExplains(t *testing.T) {
	t.Parallel()
	model := newDashModel(DashboardOptions{
		Catalog:     testCatalog(),
		Change:      "rate-limit-api",
		Profile:     "careful",
		Roles:       testRoles(),
		MaxRounds:   3,
		Now:         time.Now,
		OpenSession: func(string, harness.Request) (harness.Command, error) { return harness.Command{}, nil },
	})

	assert.Nil(t, model.attach(0))
	model.Update(press('l', "l"))
	assert.Contains(t, plain(model.render()), "worker has no session yet")
}

func TestDashboardFollowAgentPrefersBlockedThenWorking(t *testing.T) {
	t.Parallel()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       time.Now,
	})
	require.Len(t, model.agents, 2)

	model.agents[0].state = orchestrate.AgentWorking
	model.agents[1].state = orchestrate.AgentBlocked
	assert.Equal(t, 1, model.followAgent(), "a blocked agent needs a person first")

	model.agents[1].state = orchestrate.AgentIdle
	assert.Equal(t, 0, model.followAgent(), "then the working agent")

	model.agents[0].state = orchestrate.AgentPassed
	assert.Equal(t, 0, model.followAgent(), "finally the worker")
}

func TestDashboardInspectorRecordsToolsThoughtsAndVerdicts(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	clock := start
	roles := testRoles()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       func() time.Time { return clock },
	})
	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventTaskStarted,
		Phase: 1,
		Task:  2,
		Round: 1,
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventWorkerStarted,
		Agent:     0,
		AgentRole: roles.Worker,
		State:     orchestrate.AgentWorking,
	})
	clock = start.Add(2 * time.Second)
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventLog,
		At:        clock,
		Agent:     0,
		AgentRole: roles.Worker,
		Note:      harness.NoteAction,
		Log:       "read internal/tui/dashboard.go",
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventLog,
		At:        clock,
		Agent:     0,
		AgentRole: roles.Worker,
		Note:      harness.NoteText,
		Log:       "I reviewed the plan and started with the dashboard state.",
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventLog,
		At:        clock,
		Agent:     0,
		AgentRole: roles.Worker,
		Note:      harness.NoteError,
		Log:       "go test failed: exit 1",
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventReviewDone,
		At:        clock,
		Agent:     1,
		AgentRole: roles.Reviewers[0],
		State:     orchestrate.AgentFailed,
		Issues:    2,
		Intent:    "Adds the store.",
		Good:      []string{"Keeps the seam."},
	})

	worker := model.inspector(0)
	require.Len(t, worker.entries, 3)
	assert.Equal(t, entryTool, worker.entries[0].kind)
	assert.Equal(t, "read", worker.entries[0].verb)
	assert.Equal(t, "internal/tui/dashboard.go", worker.entries[0].arg)
	assert.False(t, worker.entries[0].failed)
	assert.Equal(t, entryThought, worker.entries[1].kind)
	assert.Contains(t, worker.entries[1].text, "I reviewed the plan")
	assert.Equal(t, clock, worker.entries[1].at)
	assert.Equal(t, entryError, worker.entries[2].kind)
	assert.Equal(t, "go test failed: exit 1", worker.entries[2].text)
	assert.True(t, worker.entries[2].failed, "errors keep their place in chronological history")
	worker.scrollOffset = 2
	assert.Equal(t, 2, model.focusedInspector().scrollOffset, "the inspector follows the working worker")

	reviewer := model.inspector(1)
	require.Len(t, reviewer.verdicts, 1)
	assert.Equal(t, 1, reviewer.verdicts[0].phase)
	assert.Equal(t, 2, reviewer.verdicts[0].task)
	assert.Equal(t, 1, reviewer.verdicts[0].round)
	assert.False(t, reviewer.verdicts[0].approved)
	assert.Equal(t, 2, reviewer.verdicts[0].issues)
	assert.Equal(t, "Adds the store.", reviewer.verdicts[0].intent)
	assert.Equal(t, []string{"Keeps the seam."}, reviewer.verdicts[0].good)
}

func TestDashboardInspectorBoundsToolHistory(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       time.Now,
	})
	for i := range inspectorEntryLimit + 25 {
		model.apply(orchestrate.Event{
			Kind:      orchestrate.EventLog,
			Agent:     0,
			AgentRole: roles.Worker,
			Note:      harness.NoteAction,
			Log:       fmt.Sprintf("read file-%03d.go", i),
		})
	}

	entries := model.inspector(0).entries
	require.Len(t, entries, inspectorEntryLimit, "oldest entries fall off the front")
	assert.Equal(t, "file-025.go", entries[0].arg)
	assert.Equal(t, fmt.Sprintf("file-%03d.go", inspectorEntryLimit+24), entries[len(entries)-1].arg)
}

func TestAgentInspectorBoundsVerdictHistory(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	var inspector agentInspector
	for i := range inspectorLogLimit + 50 {
		inspector.addVerdict(taskVerdict{
			at:       start.Add(time.Duration(i) * time.Second),
			phase:    i,
			task:     i,
			round:    1,
			approved: i%2 == 0,
			issues:   i % 3,
		})
	}

	require.Len(t, inspector.verdicts, inspectorLogLimit, "oldest verdicts fall off the front")
	assert.Equal(t, 50, inspector.verdicts[0].phase)
	assert.Equal(t, inspectorLogLimit+49, inspector.verdicts[len(inspector.verdicts)-1].phase)
}

func TestAgentInspectorBoundsThoughtText(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	var inspector agentInspector
	inspector.addThought(start, "   ")
	assert.Empty(t, inspector.entries, "blank prose is ignored")

	line := strings.Repeat("reviewed the diff ", 8)
	for i := range inspectorEntryLimit + 100 {
		inspector.addThought(start.Add(time.Duration(i)*time.Second), fmt.Sprintf("%03d %s.", i, line))
	}

	require.Len(t, inspector.entries, inspectorEntryLimit, "oldest entries fall off the front")
	assert.Contains(
		t,
		inspector.entries[len(inspector.entries)-1].text,
		fmt.Sprintf("%03d ", inspectorEntryLimit+99),
		"the newest prose survives eviction",
	)
	assert.NotContains(t, inspector.entries[0].text, "000 ", "the oldest prose is evicted")
	assert.Equal(
		t,
		start.Add(time.Duration(inspectorEntryLimit+99)*time.Second),
		inspector.entries[len(inspector.entries)-1].at,
	)
}

func TestDashboardLogsFilterAgentNoise(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	roles := testRoles()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       func() time.Time { return start },
	})

	model.apply(orchestrate.Event{Kind: orchestrate.EventRunStarted, Roles: roles})
	model.apply(orchestrate.Event{Kind: orchestrate.EventPhaseStarted, Phase: 1, PhaseName: "Storage"})

	// Agent NoteText and NoteAction must not pollute m.logs.
	for _, note := range []struct {
		kind harness.NoteKind
		text string
	}{
		{harness.NoteText, "..."},
		{harness.NoteText, "*"},
		{harness.NoteText, "-"},
		{harness.NoteText, "Reading dashboard.go"},
		{harness.NoteAction, "read internal/tui/dashboard.go"},
		{harness.NotePlain, "verbose harness detail"},
	} {
		model.apply(orchestrate.Event{
			Kind:      orchestrate.EventLog,
			At:        start,
			Agent:     0,
			AgentRole: roles.Worker,
			Detail:    "worker",
			Note:      note.kind,
			Log:       note.text,
		})
	}

	// Runner notes (zero AgentRole) and agent NoteError must enter m.logs.
	model.apply(orchestrate.Event{
		Kind:   orchestrate.EventLog,
		At:     start,
		Detail: "gv",
		Note:   harness.NotePlain,
		Log:    "checkpoint saved",
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventLog,
		At:        start,
		Agent:     0,
		AgentRole: roles.Worker,
		Detail:    "worker",
		Note:      harness.NoteError,
		Log:       "command exited 1",
	})
	model.apply(orchestrate.Event{Kind: orchestrate.EventApproved})

	texts := make([]string, len(model.logs))
	for i, line := range model.logs {
		texts[i] = line.text
	}
	require.Equal(t, []string{
		"run started · worker claude · mid  r1 claude · top",
		"phase started · Phase 1: Storage",
		"checkpoint saved",
		"command exited 1",
		"task approved",
	}, texts)
}

func TestAgentInspectorChronologicalInterleaving(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	roles := testRoles()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       func() time.Time { return start },
	})

	events := []orchestrate.Event{
		{
			Kind:      orchestrate.EventLog,
			At:        start,
			Agent:     0,
			AgentRole: roles.Worker,
			Note:      harness.NoteAction,
			Log:       "read a.go",
		},
		{
			Kind:      orchestrate.EventLog,
			At:        start.Add(time.Second),
			Agent:     0,
			AgentRole: roles.Worker,
			Note:      harness.NoteText,
			Log:       "Found the bug.",
		},
		{
			Kind:      orchestrate.EventLog,
			At:        start.Add(2 * time.Second),
			Agent:     0,
			AgentRole: roles.Worker,
			Note:      harness.NoteError,
			Log:       "test failed",
		},
		{
			Kind:      orchestrate.EventLog,
			At:        start.Add(3 * time.Second),
			Agent:     0,
			AgentRole: roles.Worker,
			Note:      harness.NoteText,
			Log:       "Fixing now.",
		},
		{
			Kind:      orchestrate.EventLog,
			At:        start.Add(4 * time.Second),
			Agent:     0,
			AgentRole: roles.Worker,
			Note:      harness.NoteAction,
			Log:       "edit a.go",
		},
	}
	for _, ev := range events {
		model.apply(ev)
	}

	entries := model.inspector(0).entries
	require.Len(t, entries, 5)
	assert.Equal(t, entryTool, entries[0].kind)
	assert.Equal(t, entryThought, entries[1].kind)
	assert.Equal(t, entryError, entries[2].kind)
	assert.Equal(t, entryThought, entries[3].kind)
	assert.Equal(t, entryTool, entries[4].kind)

	rendered := plain(strings.Join(model.inspectorStream(0, 80), "\n"))
	lines := strings.Split(rendered, "\n")
	require.Len(t, lines, 5)
	assert.Contains(t, lines[0], "read  a.go")
	assert.Contains(t, lines[1], "› Found the bug.")
	assert.Contains(t, lines[2], "! test failed")
	assert.Contains(t, lines[3], "› Fixing now.")
	assert.Contains(t, lines[4], "edit  a.go")
}

func TestAgentInspectorCleansAndCoalescesFragments(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)

	for _, noise := range []string{"", "   ", "...", "*", "-", "•", "—", "---", "***"} {
		assert.Empty(t, cleanThoughtFragment(noise), "noise token %q should be dropped", noise)
	}
	for _, keep := range []string{"I", "a", "ok", "42", "  hello  "} {
		assert.NotEmpty(t, cleanThoughtFragment(keep), "alphanumeric token %q should be kept", keep)
	}

	var inspector agentInspector
	tokens := []string{
		"...",
		"Checking",
		"*",
		"the",
		"-",
		"cache",
		"•",
		"now.",
		"Next",
		"step",
	}
	for i, tok := range tokens {
		inspector.addThought(start.Add(time.Duration(i)*time.Second), tok)
	}

	require.Len(t, inspector.entries, 2, "sentence punctuation splits coalesced paragraphs")
	assert.Equal(t, "Checking the cache now.", inspector.entries[0].text)
	assert.Equal(t, "Next step", inspector.entries[1].text)

	// Intervening tool call stops coalescing.
	inspector.addEntry(inspectorEntry{at: start, kind: entryTool, verb: "read", arg: "b.go"})
	inspector.addThought(start, "after tool")
	require.Len(t, inspector.entries, 4)
	assert.Equal(t, "after tool", inspector.entries[3].text)

	// Reaching the 240-rune wrap cap starts a new thought entry.
	longChunk := strings.Repeat("word ", 48) // 240 runes
	inspector.addThought(start, longChunk)
	require.Len(t, inspector.entries, 5)
}

func TestDashboardAutoFollowResolvesMostRecentWorkingAgent(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	roles := testRoles()
	roles.Reviewers = []orchestrate.Role{
		{Harness: "claude", Tier: "top"},
		{Harness: "claude", Tier: "mid"},
	}
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       func() time.Time { return start },
	})
	require.Len(t, model.agents, 3)
	assert.Equal(t, viewOverview, model.view, "the dashboard opens in overview mode")

	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventReviewStarted,
		At:        start,
		Agent:     1,
		AgentRole: roles.Reviewers[0],
		State:     orchestrate.AgentWorking,
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventReviewStarted,
		At:        start.Add(time.Second),
		Agent:     2,
		AgentRole: roles.Reviewers[1],
		State:     orchestrate.AgentWorking,
	})

	assert.True(t, model.autoFollow, "auto-follow is the default")
	assert.Equal(t, 2, model.focusIndex(), "the newest working agent wins")

	model.autoFollow = false
	model.focusedAgent = 0
	assert.Equal(t, 0, model.focusIndex(), "a pinned agent overrides auto-follow")

	model.autoFollow = true
	model.agents[2].state = orchestrate.AgentPassed
	assert.Equal(t, 1, model.focusIndex(), "follow the remaining working agent")

	model.agents[1].state = orchestrate.AgentPassed
	model.agents[0].state = orchestrate.AgentBlocked
	assert.Equal(t, 0, model.focusIndex(), "fall back to a blocked agent")

	model.agents[0].state = orchestrate.AgentIdle
	assert.Equal(t, 0, model.focusIndex(), "an idle lineup shows the worker")

	model.autoFollow = false
	model.focusedAgent = 99
	assert.Equal(t, 0, model.focusIndex(), "an out-of-range pin falls back to the worker")

	model.view = viewFocus
	assert.Equal(t, viewFocus, model.view, "focus mode is a later layout of the same state")
}

func TestSparklineRendersThroughputLevels(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "▁▁▁▁▁", sparkline(nil), "an empty window stays at the baseline")
	assert.Equal(t, "▁▁▁▁▁", sparkline([]float64{0, 0, 0, 0, 0}), "no output is flat")
	assert.Equal(t, "▁▂▄▆█", sparkline([]float64{1, 2, 3, 4, 5}), "a rising window climbs the bars")
	assert.Equal(t, "█████", sparkline([]float64{5, 5, 5, 5, 5}), "a constant window holds one level")
	assert.Equal(t, "▁▁▁▄█", sparkline([]float64{10, 20}), "a short window pads on the left")
}

func TestThroughputTrackerComputesRatesAndResets(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	var tracker throughputTracker
	tracker.add(start, 0)
	tracker.add(start.Add(time.Second), 10)
	tracker.add(start.Add(2*time.Second), 30)

	assert.Equal(t, []float64{10, 20}, tracker.rates())
	assert.Equal(t, "▁▁▁▄█", tracker.render())

	tracker.add(start.Add(3*time.Second), 5)
	require.Len(t, tracker.samples, 1, "a counter reset starts a new window")
	assert.Empty(t, tracker.rates())
}

func TestDashboardAttachKeyUsesOpenSession(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	called := false
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       time.Now,
		OpenSession: func(string, harness.Request) (harness.Command, error) {
			called = true
			return harness.Command{Bin: "true"}, nil
		},
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventSession,
		Agent:     0,
		AgentRole: roles.Worker,
		Session:   "ses_1",
		Dir:       "/work/tree",
	})

	_, cmd := model.Update(press('a', "a"))

	require.NotNil(t, cmd)
	assert.True(t, called)
}

func TestDashboardPhasePickerReturnsRoles(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       time.Now,
	})
	response := make(chan *orchestrate.Roles, 1)
	model.openPick(phasePickMsg{
		request: orchestrate.RoleRequest{
			Change:    "rate-limit-api",
			Mode:      "careful",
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

func TestDashboardGatePickerReturnsRoles(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       time.Now,
	})
	response := make(chan *orchestrate.Roles, 1)
	model.openPick(phasePickMsg{
		request: orchestrate.RoleRequest{
			Change:    "rate-limit-api",
			Mode:      "careful",
			MaxRounds: 3,
			Current:   roles,
			Final:     true,
		},
		response: response,
	})
	require.NotNil(t, model.form)
	assert.True(t, model.form.opts.gate)
	assert.Empty(t, model.form.opts.phaseLabel)

	view := plain(model.form.View(100))
	assert.Contains(t, view, "Final Gate Assignment")
	assert.Contains(t, view, "Reviews the whole change after the last phase.")
	assert.Contains(t, view, "Reviewers")

	model.form.cursor = 1
	model.form.Update(press('d', "d"))
	require.Empty(t, model.form.editingRoles().Reviewers)
	model.form.submit()
	model.Update(struct{}{})
	select {
	case picked := <-response:
		require.NotNil(t, picked)
		assert.Equal(t, roles.Worker, picked.Worker)
		assert.Empty(t, picked.Reviewers)
	case <-time.After(time.Second):
		t.Fatal("the dashboard never returned the gate lineup")
	}
	assert.Nil(t, model.form)
}

func TestDashboardGatePickerEscapeKeepsLineup(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       time.Now,
	})
	response := make(chan *orchestrate.Roles, 1)
	model.openPick(phasePickMsg{
		request: orchestrate.RoleRequest{
			Change:    "rate-limit-api",
			Mode:      "careful",
			MaxRounds: 3,
			Current:   roles,
			Final:     true,
		},
		response: response,
	})
	model.form.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	model.Update(struct{}{})
	select {
	case picked := <-response:
		assert.Nil(t, picked, "esc keeps the saved gate lineup")
	case <-time.After(time.Second):
		t.Fatal("the dashboard never closed the gate form")
	}
	assert.Nil(t, model.form)
}

func TestDashboardFooterNamesRoster(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		Roster:    []orchestrate.PhaseLineup{roles.ForPhase(1, "Storage")},
		MaxRounds: 3,
		Now:       time.Now,
	})

	view := plain(model.renderFooter(120))
	assert.Contains(t, view, "agents follow the saved phase roster")
	assert.NotContains(t, view, "editable at each phase boundary")

	model.opts.PickPhases = true
	view = plain(model.renderFooter(120))
	assert.Contains(t, view, "agents are editable at each phase boundary")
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
		{Label: "sonnet", Tier: "mid", Model: "sonnet"},
		{Label: "opus", Tier: "top", Model: "opus"},
	}, claude.Models, "favorites come first and discovered duplicates are skipped")

	opencode, ok := catalog.Harness("opencode")
	require.True(t, ok)
	assert.Equal(t, []ModelChoice{
		{Label: "gpt-5", Tier: "mid", Model: "gpt-5"},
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
		{Label: "sonnet", Tier: "mid", Model: "sonnet"},
		{Label: "opus", Tier: "top", Model: "opus"},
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
		{Label: "opus", Tier: "top", Model: "opus"},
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
		mode:      "careful",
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
		{Label: "sonnet", Tier: "mid", Model: "sonnet"},
		{Label: "opus", Tier: "top", Model: "opus"},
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
		mode:      "careful",
		maxRounds: 3,
	})

	form.Update(catalogMsg{err: errors.New("boom")})

	assert.Contains(t, form.View(100), "discovery unavailable")
	assert.Equal(t, "sonnet", form.opts.catalog.Harnesses[1].Models[0].Label)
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
		mode:      "careful",
		maxRounds: 3,
	})

	view := plain(form.View(100))
	assert.Contains(t, view, "claude · sonnet (not installed)")
	opencode, ok := form.opts.catalog.Harness("opencode")
	require.True(t, ok)
	assert.Equal(t, []ModelChoice{{Label: "gpt-5", Tier: "mid", Model: "gpt-5"}}, opencode.Models)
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
			{Label: "sonnet", Tier: "mid", Model: "sonnet"},
		},
	}}}
	editor := newRoleEditor(catalog, orchestrate.Role{Harness: "opencode"}, 0, 100)
	editor.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	editor.Update(tea.KeyPressMsg{Code: tea.KeyDown})

	view := plain(editor.View(100))
	assert.Contains(t, view, "glm-5p3")
	assert.Contains(t, view, "fireworks-ai", "the provider gets its own column")
	assert.Contains(t, view, "[router]")
	assert.Contains(t, view, "sonnet")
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
	roles := orchestrate.Roles{
		Worker: orchestrate.Role{Harness: "opencode", Tier: "top"},
		Reviewers: []orchestrate.Role{
			{Harness: "opencode", Tier: "mid"},
			{Harness: "opencode", Tier: "fast"},
		},
		MaxRounds: 3,
		Cadence:   config.CadencePhase,
	}
	form := newRoleForm(formOptions{
		catalog:   NewCatalog(cfg, nil),
		initial:   roles,
		change:    "rate-limit-api",
		mode:      "careful",
		maxRounds: 3,
	})

	view := plain(form.View(100))
	assert.Contains(t, view, "opencode · fireworks-ai/ember-1")
	assert.Contains(t, view, "opencode · fireworks-ai/glm-5p3-fast")
	assert.Contains(t, view, "opencode · openai/gpt-5-nano")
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
		mode:      "careful",
		maxRounds: 3,
	})

	view := plain(form.View(100))
	assert.Contains(t, view, "opencode · fireworks-ai/ember-1")

	form.Update(press('w', "w"))
	require.NotNil(t, form.editor)
	assert.Contains(t, plain(form.editor.View(120)), "$0.15/$0.50",
		"the price lives in the model picker")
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
	assert.Contains(t, view, "IQ 31.7")
	assert.Contains(t, view, "80 t/s")
	assert.Contains(t, view, "GLM-5.3 (Max)", "the row uses the published human name")
	assert.Contains(t, view, "Intelligence 31.7 · 80 tok/s · TTFT 2.2s")
	assert.Contains(t, view, "Capability indexes: engineering 37.6")
	assert.Contains(t, view, quality.Attribution)
	assert.Contains(t, view, "Artificial Analysis list price $1.40 in · $4.40 out per 1M")
}

func TestCatalogPrefersProviderModelName(t *testing.T) {
	t.Parallel()
	prices, err := pricing.Parse(strings.NewReader(`{
		"fireworks-ai": {"models": {
			"accounts/fireworks/models/glm-5p3": {
				"name": "GLM 5.3",
				"cost": {"input": 1.4, "output": 4.4}
			}
		}}
	}`))
	require.NoError(t, err)
	scores := quality.New([]quality.Score{{
		Name:                  "GLM-5.3 (Reasoning)",
		Slug:                  "glm-5-3",
		Creator:               "z-ai",
		Evaluations:           map[string]float64{"artificial_analysis_intelligence_index": 31.7},
		OutputTokensPerSecond: new(80.0),
	}})
	catalog := Catalog{Harnesses: []HarnessChoice{{
		Name: "opencode",
		Models: []ModelChoice{{
			Label: "glm", Model: "fireworks-ai/accounts/fireworks/models/glm-5p3",
		}},
	}}}.WithPrices(prices).WithQuality(scores)

	choice := catalog.Harnesses[0].Models[0]
	assert.Equal(t, "GLM 5.3", choice.Name,
		"the provider name is exact; the quality name is only a fallback")
	assert.Equal(t, "GLM 5.3", catalog.NameFor("opencode", choice.Model))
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
		"gpt-5", &pricing.Price{Input: 1.25, Output: 10}, score, 40, true, true,
	))
	assert.NotContains(t, label, "IQ", "a narrow row drops the score")
	assert.Contains(t, label, "$1.25/$10.00", "the price stays when it fits")
}

func TestModelRowAlignsStatsColumns(t *testing.T) {
	t.Parallel()
	score := &quality.Score{
		Evaluations:           map[string]float64{"artificial_analysis_intelligence_index": 32.5},
		OutputTokensPerSecond: new(173.0),
	}
	withScore := plain(modelRowLabel(
		"[fireworks-ai] DeepSeek V4.1 Flash",
		&pricing.Price{Input: 0.3, Output: 1.2}, score, 120, true, true,
	))
	priceOnly := plain(modelRowLabel(
		"[fireworks-ai] GLM-5.3",
		&pricing.Price{Input: 1.4, Output: 4.4}, nil, 120, true, true,
	))

	iq := strings.Index(withScore, "IQ")
	speed := strings.Index(withScore, "173 t/s")
	price := strings.Index(withScore, "$0.30/$1.20")
	require.NotEqual(t, -1, iq)
	require.NotEqual(t, -1, speed)
	require.NotEqual(t, -1, price)
	assert.Less(t, iq, speed, "IQ comes before speed")
	assert.Less(t, speed, price, "speed comes before cost")
	assert.Equal(t, price, strings.Index(priceOnly, "$1.40/$4.40"),
		"a row without a score still puts its price in the same column")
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
		mode:      "careful",
		maxRounds: 3,
	})

	view := plain(form.View(100))
	assert.NotContains(t, view, quality.Attribution,
		"attribution lives in the role editor, not the start screen")

	form.Update(press('w', "w"))
	require.NotNil(t, form.editor)
	picker := plain(form.editor.View(120))
	assert.Contains(t, picker, "IQ 31.7")
	assert.Contains(t, picker, "80 t/s")
	assert.Contains(t, picker, quality.Attribution)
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
	assert.Equal(t, "sonnet", editor.models[editor.model].Label)
}

func TestPickerModelAppliesRefreshedCatalog(t *testing.T) {
	t.Parallel()
	form := newRoleForm(formOptions{
		catalog:   testCatalog(),
		initial:   testRoles(),
		change:    "rate-limit-api",
		mode:      "careful",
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
		{Label: "sonnet", Tier: "mid", Model: "sonnet"},
		{Label: "opus", Tier: "top", Model: "opus"},
		{Label: "haiku", Model: "haiku"},
	}, claude.Models)
}

// runScopeForm is a two-phase orchestrated start with different cadences and
// profile markers, so run-wide edits have something to preserve.
func runScopeForm(t *testing.T, worker orchestrate.Role, reviewers []orchestrate.Role) *roleForm {
	t.Helper()
	roles := orchestrate.Roles{
		Worker:    worker,
		Reviewers: append([]orchestrate.Role(nil), reviewers...),
		MaxRounds: 3,
	}
	roster := []orchestrate.PhaseLineup{
		{
			Phase:     1,
			PhaseName: "Phase 1: Storage",
			Worker:    worker,
			Reviewers: append([]orchestrate.Role(nil), reviewers...),
			Cadence:   config.CadencePhase,
			Profile:   "quick",
		},
		{
			Phase:     2,
			PhaseName: "Phase 2: API",
			Worker:    worker,
			Reviewers: append([]orchestrate.Role(nil), reviewers...),
			Cadence:   config.CadenceChange,
			Profile:   "careful",
		},
	}
	return newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   testFinalStartPlan(t, roles, roster),
		brief:   rosterBrief(),
	})
}

func TestRoleFormOpensOnRunAssignment(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	form := runScopeForm(t, roles.Worker, roles.Reviewers)

	require.True(t, form.planning)
	require.Equal(t, scopeRun, form.scope)
	require.Equal(t, 0, form.cursor, "the worker is under the cursor")

	view := plain(form.View(120))
	assert.Contains(t, view, "Worker")
	assert.Contains(t, view, "Reviewers")
	assert.Contains(t, view, "all 2 phases")
	assert.Contains(t, view, "w worker")
	assert.Contains(t, view, "r reviewer")
	assert.Contains(t, view, "c cadence")

	// Submitting the common setup unchanged keeps the saved roster.
	before := orchestrate.CloneLineups(form.roster)
	form.Update(press('s', "s"))
	require.True(t, form.finished)
	require.NotNil(t, form.result)
	assert.Equal(t, before, form.resultRoster)
	assert.Equal(t, roles.Worker, form.result.Worker)
	assert.Equal(t, roles.Reviewers, form.result.Reviewers)
}

func TestRoleFormRunEditUpdatesEveryPhaseAndInheritedFinal(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	form := runScopeForm(t, roles.Worker, roles.Reviewers)

	worker := orchestrate.Role{Harness: "opencode", Model: "fast-worker"}
	reviewer := orchestrate.Role{Harness: "claude", Model: "fast-reviewer"}
	form.setRole(0, worker)
	form.setRole(1, reviewer)

	for _, phase := range form.phases {
		lineup, ok := orchestrate.FindLineup(form.roster, phase.Number)
		require.True(t, ok)
		assert.Equal(t, worker, lineup.Worker, "the run worker reaches every phase")
		assert.Equal(t, []orchestrate.Role{reviewer}, lineup.Reviewers,
			"the run reviewers reach every phase")
		assert.Empty(t, lineup.Profile, "a confirmed bulk edit clears the profile marker")
	}
	first, _ := orchestrate.FindLineup(form.roster, 1)
	assert.Equal(t, config.CadencePhase, first.Cadence, "phase 1 keeps its cadence")
	second, _ := orchestrate.FindLineup(form.roster, 2)
	assert.Equal(t, config.CadenceChange, second.Cadence, "phase 2 keeps its cadence")

	require.NotNil(t, form.final)
	assert.Equal(t, worker, form.final.Worker,
		"the inherited final worker follows the last phase's new worker")
	assert.Equal(t, []orchestrate.Role{reviewer}, form.final.Reviewers,
		"the inherited final reviewers follow the new run reviewers")
	assert.Equal(t, orchestrate.FinalReviewersFromRun, form.final.ReviewersFrom)

	form.submit()
	require.True(t, form.finished)
	require.NotNil(t, form.result)
	assert.Equal(t, worker, form.result.Worker,
		"the current roles come from the phase about to run")
	assert.Equal(t, []orchestrate.Role{reviewer}, form.result.Reviewers)
	assert.Equal(t, config.CadencePhase, form.result.Cadence)
	require.NotNil(t, form.resultFinal)
	assert.Equal(t, worker, form.resultFinal.Worker)
	assert.Equal(t, []orchestrate.Role{reviewer}, form.resultFinal.Reviewers)
}

func TestRoleFormRunEditMarksPairEdited(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	roster := []orchestrate.PhaseLineup{
		{
			Phase:     1,
			PhaseName: "Phase 1: Storage",
			Worker:    roles.Worker,
			Reviewers: roles.Reviewers,
			Cadence:   config.CadencePhase,
		},
		{
			Phase:     2,
			PhaseName: "Phase 2: API",
			Worker:    roles.Worker,
			Reviewers: roles.Reviewers,
			Cadence:   config.CadenceChange,
		},
	}
	plan := testFinalStartPlan(t, roles, roster)
	plan.Choices[plan.Initial].Pair = &orchestrate.PairRecord{
		Name:      "deep",
		Worker:    roles.Worker,
		Reviewers: roles.Reviewers,
		Rating:    "high",
		Source:    orchestrate.PairSourceConfig,
	}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   plan,
		brief:   rosterBrief(),
	})

	// An unchanged submit keeps the config pair and its source.
	sel := submitSelection(t, form)
	require.NotNil(t, sel.Pair)
	assert.Equal(t, "deep", sel.Pair.Name)
	assert.Equal(t, orchestrate.PairSourceConfig, sel.Pair.Source)

	// A run-wide edit saves the edited lineup as the run's pair.
	form = newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   plan,
		brief:   rosterBrief(),
	})
	worker := orchestrate.Role{Harness: "opencode", Model: "edited-worker"}
	reviewer := orchestrate.Role{Harness: "claude", Model: "edited-reviewer"}
	form.setRole(0, worker)
	form.setRole(1, reviewer)
	sel = submitSelection(t, form)
	require.NotNil(t, sel.Pair)
	assert.Empty(t, sel.Pair.Name)
	assert.Equal(t, worker, sel.Pair.Worker)
	assert.Equal(t, []orchestrate.Role{reviewer}, sel.Pair.Reviewers)
	assert.Equal(t, orchestrate.PairSourceEdited, sel.Pair.Source)
}

func TestRoleFormPairStartsOnEnter(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	plan := testFinalStartPlan(t, roles, nil)
	idx := plan.Initial
	choice := plan.Choices[idx]
	choice.Label = "Pair · deep · used"
	choice.Pair = &orchestrate.PairRecord{
		Name:      "deep",
		Worker:    roles.Worker,
		Reviewers: roles.Reviewers,
		Rating:    "high",
		Source:    orchestrate.PairSourceHistory,
		Reason:    "cheapest worker over the high floor",
	}
	plan.Choices[idx] = choice

	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   plan,
		brief:   rosterBrief(),
	})

	require.Equal(t, scopeRun, form.scope, "the pair still opens on the run controls")
	header := plain(form.renderHeader(160))
	assert.Contains(t, header, "Pair: deep · used")
	assert.NotContains(t, header, "build claude · sonnet", "the Worker row already names the model")
	assert.NotContains(t, header, "review claude · opus", "the Reviewers row already names the model")
	assert.Contains(t, header, "cheapest worker over the high floor")
	view := plain(form.View(130))
	assert.Contains(t, view, "claude · sonnet", "the Worker row shows the pair's build model")
	assert.Contains(t, view, "claude · opus", "the Reviewers row shows the pair's review model")
	assert.Contains(t, plain(form.startHints(200)), "enter  Start")

	form.Update(enter())
	require.True(t, form.finished, "enter starts the run")
	require.NotNil(t, form.result)
	require.NotNil(t, form.resultPair)
	assert.Equal(t, "deep", form.resultPair.Name)
	assert.Equal(t, orchestrate.PairSourceHistory, form.resultPair.Source)
}

// pairGapRoster is a mixed roster a Pair preset can face before the pair is
// applied to every phase: phase 1 defers its review to the gate and carries no
// agents of its own, while phase 2 reviews per phase with the pair's lineup.
func pairGapRoster(roles orchestrate.Roles) []orchestrate.PhaseLineup {
	phases := rosterPhases()
	return []orchestrate.PhaseLineup{
		{Phase: 1, PhaseName: phases[0].Name, Cadence: config.CadenceChange},
		{
			Phase:     2,
			PhaseName: phases[1].Name,
			Worker:    roles.Worker,
			Reviewers: append([]orchestrate.Role(nil), roles.Reviewers...),
			Cadence:   config.CadencePhase,
		},
	}
}

// pairGapForm is a start screen whose selected pair fills a roster that left
// phase 1 without a worker or reviewers.
func pairGapForm(t *testing.T) (*roleForm, *orchestrate.PairRecord) {
	t.Helper()
	roles := testRoles()
	plan := testFinalStartPlan(t, roles, pairGapRoster(roles))
	idx := plan.Initial
	choice := plan.Choices[idx]
	choice.Pair = &orchestrate.PairRecord{
		Name:      "deep",
		Worker:    roles.Worker,
		Reviewers: append([]orchestrate.Role(nil), roles.Reviewers...),
		Rating:    "high",
		Source:    orchestrate.PairSourceConfig,
	}
	plan.Choices[idx] = choice
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   plan,
		brief:   rosterBrief(),
	})
	return form, choice.Pair
}

func TestRoleFormPairPresetShowsResolvedRoles(t *testing.T) {
	t.Parallel()
	form, pair := pairGapForm(t)
	require.Equal(t, scopeRun, form.scope)

	view := plain(form.View(120))
	assert.Contains(t, view, "claude · sonnet", "the pair's worker fills the phase the roster left empty")
	assert.Contains(t, view, "claude · opus", "the pair's reviewer fills the phase that defers to the gate")
	assert.NotEqual(t, "none", plain(form.launchpadWorkerValue(form.launchpadRoles())),
		"a Pair preset never displays an empty worker")
	assert.NotContains(t, plain(form.launchpadReviewerValue(form.launchpadRoles())), "no review",
		"a Pair preset never claims nothing reviews")
	assert.Equal(t, "custom", form.launchpadReviewerMeta())

	sel := submitSelection(t, form)
	require.Len(t, sel.Roster, 2)
	for _, lineup := range sel.Roster {
		assert.Equal(t, pair.Worker, lineup.Worker, "phase %d keeps the pair worker", lineup.Phase)
		assert.Equal(t, pair.Reviewers, lineup.Reviewers, "phase %d keeps the pair reviewers", lineup.Phase)
	}
	require.NotNil(t, sel.Pair)
	assert.Equal(t, "deep", sel.Pair.Name)
	assert.Equal(t, orchestrate.PairSourceConfig, sel.Pair.Source)
}

func TestRoleFormMixedCadenceNamesLaterPhaseReviewers(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	phases := rosterPhases()
	roster := []orchestrate.PhaseLineup{
		{Phase: 1, PhaseName: phases[0].Name, Worker: roles.Worker, Cadence: config.CadenceChange},
		{
			Phase:     2,
			PhaseName: phases[1].Name,
			Worker:    roles.Worker,
			Reviewers: []orchestrate.Role{{Harness: "opencode", Tier: "mid"}},
			Cadence:   config.CadencePhase,
		},
	}
	plan := testFinalStartPlan(t, roles, roster)

	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   plan,
		brief:   rosterBrief(),
	})
	require.Equal(t, scopeRun, form.scope)

	row := plain(form.launchpadReviewerValue(form.launchpadRoles()))
	assert.Contains(t, row, "opencode · gpt-5", "the row names the agent the reviewing phase uses")
	assert.NotContains(t, row, "no review", "a phase that defers does not hide the phases that review")
	assert.Equal(t, "custom", form.launchpadReviewerMeta())
	assert.Contains(t, plain(form.View(120)), "opencode · gpt-5")
}

func TestRoleFormPairPresetKeepsResolvedSelection(t *testing.T) {
	t.Parallel()
	form, pair := pairGapForm(t)

	// Round-trip through the customizer, then submit.
	openPhaseRow(form, 0)
	require.True(t, form.customizer)
	form.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	require.False(t, form.customizer)
	require.Equal(t, scopeRun, form.scope)

	sel := submitSelection(t, form)
	require.NotNil(t, sel.Pair)
	assert.Equal(t, pair, sel.Pair, "the customizer round-trip keeps the saved pair")
	require.Len(t, sel.Roster, 2)
	for _, lineup := range sel.Roster {
		assert.Equal(t, pair.Worker, lineup.Worker)
		assert.Equal(t, pair.Reviewers, lineup.Reviewers)
	}
	assert.Equal(t, pair.Worker, sel.Roles.Worker)
	assert.Equal(t, pair.Reviewers, sel.Roles.Reviewers)
	assert.Equal(t, config.CadenceChange, sel.Roles.Cadence, "the current phase keeps its own cadence")
}

func TestRoleFormResolveFallsBackToStyleWorker(t *testing.T) {
	t.Parallel()
	form := &roleForm{
		opts:  formOptions{catalog: testCatalog(), start: planStart(1)},
		style: 1,
	}

	resolved := form.resolveLineup(orchestrate.PhaseLineup{Phase: 1})
	assert.Equal(t, testRoles().Worker, resolved.Worker,
		"an empty phase worker falls back to the selected style")
	assert.Empty(t, resolved.Reviewers, "the style supplies no reviewers")

	runRoles := form.resolveRoles(orchestrate.Roles{})
	assert.Equal(t, testRoles().Worker, runRoles.Worker,
		"an empty run worker falls back to the selected style")
	assert.Empty(t, runRoles.Reviewers, "a run without a pair keeps its empty reviewer list")
}

func TestRoleFormFinalGateReviewersFillEmptyRunRow(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	phases := rosterPhases()
	roster := []orchestrate.PhaseLineup{
		{Phase: 1, PhaseName: phases[0].Name, Worker: roles.Worker, Cadence: config.CadenceChange},
		{Phase: 2, PhaseName: phases[1].Name, Worker: roles.Worker, Cadence: config.CadencePhase},
	}
	cfg := config.Config{
		DefaultHarness: roles.Worker.Harness,
		Implement: config.ImplementConfig{
			Style:         config.StyleOrchestrated,
			Worker:        roles.Worker.String(),
			ReviewCadence: config.CadencePhase,
			MaxRounds:     roles.MaxRounds,
			Final:         config.FinalConfig{Reviewers: []string{"opencode:mid"}},
		},
	}
	plan, err := orchestrate.PlanStart(orchestrate.StartInput{Config: cfg})
	require.NoError(t, err)
	idx := plan.Initial
	plan.Choices[idx].Roster = orchestrate.CloneLineups(roster)
	plan.Choices[idx].Final, err = plan.Choices[idx].PlanFinal(roster)
	require.NoError(t, err)
	require.NotNil(t, plan.Choices[idx].Final)
	require.Equal(t, orchestrate.FinalReviewersFromFinal, plan.Choices[idx].Final.ReviewersFrom)

	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   &plan,
		brief:   rosterBrief(),
	})
	require.Equal(t, scopeRun, form.scope)
	require.Equal(t, "custom", form.runCadence(), "one phase defers and one reviews inline")

	rolesShown := form.launchpadRoles()
	assert.Empty(t, rolesShown.Reviewers, "no phase carries its own reviewers")
	row := plain(form.launchpadReviewerValue(rolesShown))
	assert.Contains(t, row, "opencode · gpt-5", "the row names the final gate's reviewers")
	assert.NotContains(t, row, "no review", "the final gate still reviews the change")
	assert.Equal(t, "final gate only", form.launchpadReviewerMeta())

	sel := submitSelection(t, form)
	require.NotNil(t, sel.Final)
	assert.Equal(t, plan.Choices[idx].Final.Reviewers, sel.Final.Reviewers)
}

func TestRoleFormChangeStyleFillsPairGaps(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	plan := testFinalStartPlan(t, roles, pairGapRoster(roles))
	pair := &orchestrate.PairRecord{
		Name:      "deep",
		Worker:    roles.Worker,
		Reviewers: append([]orchestrate.Role(nil), roles.Reviewers...),
		Rating:    "high",
		Source:    orchestrate.PairSourceConfig,
	}
	idx := plan.Initial
	choice := plan.Choices[idx]
	choice.Pair = pair
	plan.Choices[idx] = choice
	plan.Initial = 0
	require.Equal(t, orchestrate.StyleSingle, plan.Choices[0].Style)

	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   plan,
		brief:   rosterBrief(),
	})
	require.False(t, form.planning, "the single-session choice has no phase roster")

	form.changeStyle(1)
	require.True(t, form.planning)
	require.NotNil(t, form.pairRecord())
	assert.Equal(t, "deep", form.pairRecord().Name)

	for _, lineup := range form.roster {
		assert.Equal(t, pair.Worker, lineup.Worker, "phase %d gains the pair worker", lineup.Phase)
		assert.Equal(t, pair.Reviewers, lineup.Reviewers, "phase %d gains the pair reviewers", lineup.Phase)
	}
	view := plain(form.View(120))
	assert.Contains(t, view, "claude · sonnet", "the Worker row names the pair worker")
	assert.Contains(t, view, "claude · opus", "the Reviewers row names the pair reviewers")

	sel := submitSelection(t, form)
	require.NotNil(t, sel.Pair)
	assert.Equal(t, pair, sel.Pair)
	require.Len(t, sel.Roster, 2)
	for _, lineup := range sel.Roster {
		assert.Equal(t, pair.Worker, lineup.Worker)
		assert.Equal(t, pair.Reviewers, lineup.Reviewers)
	}
}

func TestLaunchpadAddReviewerFromNoReviewUpdatesFinalGate(t *testing.T) {
	t.Parallel()
	cfg, err := config.Defaults()
	require.NoError(t, err)
	cfg.DefaultHarness = "opencode"
	cfg.Implement.Style = config.StyleOrchestrated
	cfg.Implement.Worker = "opencode@deepseek"
	cfg.Implement.Reviewers = nil
	cfg.Implement.ReviewCadence = config.CadenceChange
	cfg.Implement.Final.Verify = config.VerifyConfig{Checks: []config.CheckConfig{{Name: "test", Run: "go test ./..."}}}

	plan, err := orchestrate.PlanStart(orchestrate.StartInput{
		Config: cfg,
		Brief:  rosterBrief(),
	})
	require.NoError(t, err)

	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   &plan,
		brief:   rosterBrief(),
	})
	require.Equal(t, scopeRun, form.scope)
	require.Contains(t, plain(form.View(120)), "no review")

	// Simulate pressing 'r' on the Launchpad and selecting claude · sonnet.
	form.handleKey(press('r', "r"))
	require.NotNil(t, form.editor)
	form.setRole(form.editor.target, orchestrate.Role{Harness: "claude", Model: "sonnet"})
	form.editor = nil

	view := plain(form.View(120))
	assert.NotContains(t, view, "no review", "adding a reviewer should replace no review")
	assert.Contains(t, view, "claude · sonnet", "the Reviewers row should show the chosen reviewer")

	finalRow := plain(form.launchpadFinalReview())
	assert.Contains(t, finalRow, "sonnet", "the final gate row should show the chosen reviewer")

	sel := submitSelection(t, form)
	require.NotNil(t, sel.Final)
	assert.Equal(t, []orchestrate.Role{{Harness: "claude", Model: "sonnet"}}, sel.Final.Reviewers)
}

func TestRoleFormPairWarningsFollowTheReviewLine(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	roles.Reviewers = []orchestrate.Role{roles.Worker}
	plan := testFinalStartPlan(t, roles, nil)
	idx := plan.Initial
	choice := plan.Choices[idx]
	choice.Pair = &orchestrate.PairRecord{
		Name:      "twin",
		Worker:    roles.Worker,
		Reviewers: roles.Reviewers,
		Source:    orchestrate.PairSourceConfig,
	}
	plan.Choices[idx] = choice

	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   plan,
		brief:   rosterBrief(),
	})

	header := plain(form.renderHeader(160))
	require.Contains(t, header, "the worker reviews its own work; it shares the same blind spots")
	assert.Less(t, strings.Index(header, "Review:"), strings.Index(header, "⚠"),
		"warnings sit under the Review line")

	form.setRole(1, orchestrate.Role{Harness: "opencode", Tier: "mid"})
	header = plain(form.renderHeader(160))
	assert.NotContains(t, header, "the worker reviews its own work",
		"an edit redraws the warnings")
}

func TestRoleFormGateWarningFollowsTheReviewLine(t *testing.T) {
	t.Parallel()
	warning := &orchestrate.Warning{Text: "no project checks in implement.verify or implement.final.verify"}

	orchestrated := testFinalStartPlan(t, testRoles(), nil)
	orchestrated.Choices[orchestrated.Initial].Gate = warning
	orchestrated.Choices[orchestrated.Initial].ChecksFrom = "checks from local: good-vibes.local.toml"
	profile := planStart(1)
	profile.Choices[1].Gate = warning
	profile.Choices[1].ChecksFrom = "checks from local: good-vibes.local.toml"

	for _, tc := range []struct {
		name  string
		start *orchestrate.StartPlan
	}{
		{"orchestrated", orchestrated},
		{"profile", profile},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			form := newRoleForm(formOptions{
				catalog: testCatalog(),
				change:  "rate-limit-api",
				start:   tc.start,
				brief:   rosterBrief(),
			})

			header := plain(form.renderHeader(160))
			require.Contains(t, header, "⛔ "+warning.Text)
			require.Contains(t, header, "checks from local: good-vibes.local.toml")
			assert.Less(t, strings.Index(header, "Review:"), strings.Index(header, "⛔"),
				"the gate warning sits under the Review line")
		})
	}

	single := planStart(0)
	single.Choices[1].Gate = warning
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		start:   single,
		brief:   rosterBrief(),
	})
	header := plain(form.renderHeader(160))
	assert.NotContains(t, header, "⛔", "the single-session choice hides the gate warning")
}

func TestRoleFormChecksFromFollowsTheSelectedChoice(t *testing.T) {
	t.Parallel()
	plan := planStart(1)
	plan.Choices[1].ChecksFrom = "checks from local: good-vibes.local.toml"
	plan.Choices = append(plan.Choices, orchestrate.StartChoice{
		Style:      StyleOrchestrated,
		Label:      "project checks",
		Profile:    "project",
		Roles:      testRoles(),
		ChecksFrom: "checks from project: good-vibes.toml",
	})

	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		start:   plan,
		brief:   rosterBrief(),
	})
	require.Contains(t, plain(form.renderHeader(160)), "checks from local: good-vibes.local.toml")

	form.changeStyle(1)
	header := plain(form.renderHeader(160))
	assert.Contains(t, header, "checks from project: good-vibes.toml")
	assert.NotContains(t, header, "checks from local: good-vibes.local.toml",
		"the source line follows the selected choice")
}

func TestRoleFormGateWarningClearsOnAProfileWithChecks(t *testing.T) {
	t.Parallel()
	warning := &orchestrate.Warning{Text: "no project checks in implement.verify or implement.final.verify"}
	plan := planStart(1)
	plan.Choices[1].Gate = warning
	plan.Choices = append(plan.Choices, orchestrate.StartChoice{
		Style:   StyleOrchestrated,
		Label:   "checked",
		Profile: "checked",
		Roles:   testRoles(),
	})

	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		start:   plan,
		brief:   rosterBrief(),
	})
	require.Contains(t, plain(form.renderHeader(160)), "⛔ "+warning.Text)

	form.changeStyle(1)
	assert.NotContains(t, plain(form.renderHeader(160)), "⛔",
		"a profile that adds a check clears the gate warning")
}

func TestRoleFormPhaseEditLeavesOtherPhasesAlone(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	form := runScopeForm(t, roles.Worker, roles.Reviewers)

	openPhaseRow(form, 1)
	require.Equal(t, scopePhase, form.scope)
	worker := orchestrate.Role{Harness: "claude", Model: "phase-two-worker"}
	form.setRole(0, worker)

	first, _ := orchestrate.FindLineup(form.roster, 1)
	assert.Equal(t, roles.Worker, first.Worker, "editing phase 2 leaves phase 1 alone")
	assert.Equal(t, config.CadencePhase, first.Cadence)
	second, _ := orchestrate.FindLineup(form.roster, 2)
	assert.Equal(t, worker, second.Worker)
	assert.Equal(t, config.CadenceChange, second.Cadence, "the phase keeps its cadence")
}

func TestRoleFormExplicitFinalSurvivesRunEdit(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	configured := &orchestrate.FinalLineup{
		Worker:        orchestrate.Role{Harness: "claude", Tier: "top"},
		Reviewers:     []orchestrate.Role{{Harness: "opencode", Tier: "mid"}},
		MaxRounds:     2,
		ReviewersFrom: orchestrate.FinalReviewersFromFinal,
	}
	start := planStart(1)
	start.Choices[1].Roles = roles
	start.Choices[1].Final = configured
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   start,
		brief:   rosterBrief(),
	})

	finalWorker := orchestrate.Role{Harness: "opencode", Model: "final-worker"}
	finalReviewer := orchestrate.Role{Harness: "claude", Model: "final-reviewer"}
	openFinalRow(form)
	require.Equal(t, scopeFinal, form.scope)
	form.setRole(0, finalWorker)
	form.setRole(1, finalReviewer)

	form.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	require.Equal(t, scopeRun, form.scope, "esc returns to the Launchpad")
	form.setRole(0, orchestrate.Role{Harness: "opencode", Model: "run-worker"})
	form.setRole(1, orchestrate.Role{Harness: "claude", Model: "run-reviewer"})

	sel := submitSelection(t, form)
	require.NotNil(t, sel.Final)
	assert.Equal(t, finalWorker, sel.Final.Worker,
		"an explicitly edited final worker survives a later run-wide edit")
	assert.Equal(t, []orchestrate.Role{finalReviewer}, sel.Final.Reviewers,
		"an explicitly edited final reviewer list survives a later run-wide edit")
	assert.Equal(t, orchestrate.FinalReviewersFromFinal, sel.Final.ReviewersFrom)
}

func TestRoleFormRunScopeManagesMultipleReviewers(t *testing.T) {
	t.Parallel()
	worker := orchestrate.Role{Harness: "claude", Tier: "mid"}
	form := runScopeForm(t, worker, []orchestrate.Role{{Harness: "opencode", Tier: "mid"}})

	form.Update(press('a', "a"))
	require.Len(t, form.runRoles.Reviewers, 2)
	assert.Equal(t, 2, form.cursor, "the new reviewer is selected")
	for _, phase := range form.phases {
		lineup, _ := orchestrate.FindLineup(form.roster, phase.Number)
		assert.Len(t, lineup.Reviewers, 2, "phase %d gets both reviewers", phase.Number)
	}
	require.NotNil(t, form.final)
	assert.Len(t, form.final.Reviewers, 2)

	form.Update(press('d', "d"))
	require.Len(t, form.runRoles.Reviewers, 1)
	for _, phase := range form.phases {
		lineup, _ := orchestrate.FindLineup(form.roster, phase.Number)
		assert.Len(t, lineup.Reviewers, 1, "phase %d loses the removed reviewer", phase.Number)
	}

	form.Update(press('a', "a"))
	assert.Len(t, form.runRoles.Reviewers, 2, "a second start screen can still add a reviewer")
	form.submit()
	require.True(t, form.finished, "the common review setup validates")
}

func TestRoleFormRunScopeRejectsDuplicateReviewers(t *testing.T) {
	t.Parallel()
	worker := orchestrate.Role{Harness: "claude", Tier: "mid"}
	form := runScopeForm(t, worker, []orchestrate.Role{{Harness: "opencode", Tier: "mid"}})

	form.Update(press('a', "a"))
	form.setRole(2, orchestrate.Role{Harness: "opencode", Tier: "mid"})

	form.submit()
	require.False(t, form.finished, "a duplicate run-wide lineup does not start")
	assert.Contains(t, form.errMsg, "two reviewers")
}

func TestRoleFormLaunchpadCadenceCyclesEveryPhase(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	form := runScopeForm(t, roles.Worker, roles.Reviewers)

	first, _ := orchestrate.FindLineup(form.roster, 1)
	second, _ := orchestrate.FindLineup(form.roster, 2)
	require.Equal(t, config.CadencePhase, first.Cadence)
	require.Equal(t, config.CadenceChange, second.Cadence)

	footer := plain(form.startHints(200))
	assert.Contains(t, footer, "c cadence")

	// A custom run cycles back to the final-gate default and applies it to
	// every phase, clearing the prefilled profile markers.
	form.Update(press('c', "c"))
	first, _ = orchestrate.FindLineup(form.roster, 1)
	second, _ = orchestrate.FindLineup(form.roster, 2)
	assert.Equal(t, config.CadenceChange, first.Cadence)
	assert.Equal(t, config.CadenceChange, second.Cadence)
	assert.Empty(t, first.Profile)
	assert.Empty(t, second.Profile)

	form.Update(press('c', "c"))
	first, _ = orchestrate.FindLineup(form.roster, 1)
	second, _ = orchestrate.FindLineup(form.roster, 2)
	assert.Equal(t, config.CadencePhase, first.Cadence)
	assert.Equal(t, config.CadencePhase, second.Cadence)
}

func TestRoleFormOnePhaseKeepsRunControlsWithoutAllRow(t *testing.T) {
	t.Parallel()
	phases := rosterPhases()[:1]
	brief := &implement.Brief{
		Phase:  phases[0],
		Next:   phases[0].Tasks[0],
		Phases: phases,
		Total:  2,
	}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   planStart(1),
		brief:   brief,
	})
	require.False(t, form.planning)
	require.Equal(t, scopePhase, form.scope)
	view := plain(form.View(100))
	assert.NotContains(t, view, "All phases")
	assert.Contains(t, view, "Worker")
	assert.Contains(t, view, "current phase")
	assert.NotContains(t, view, "Next up", "fresh runs show no raw task excerpt")
}

func TestRoleFormRunScopeNarrowLayout(t *testing.T) {
	t.Parallel()
	worker := orchestrate.Role{
		Harness: "fireworks-ai",
		Model:   "accounts/fireworks/models/deepseek-v4p1-flash-1017",
	}
	reviewer := orchestrate.Role{
		Harness: "opencode",
		Model:   "accounts/opencode/models/a-very-long-reviewer-model-name",
	}
	form := runScopeForm(t, worker, []orchestrate.Role{reviewer})

	for _, width := range []int{70, 100} {
		view := plain(form.View(width))
		assert.Contains(t, view, "Worker", "at %d columns", width)
		assert.Contains(t, view, "Reviewers", "at %d columns", width)
		assert.Contains(t, view, "all 2 phases", "at %d columns", width)
		for line := range strings.SplitSeq(view, "\n") {
			assert.LessOrEqual(t, ansi.StringWidth(line), width,
				"no line may overflow %d columns: %q", width, line)
		}
	}
}

func TestRoleFormOnePhaseRosterHasNoAllRow(t *testing.T) {
	t.Parallel()
	phase := rosterPhases()[0]
	brief := &implement.Brief{
		Phase:  phase,
		Next:   phase.Tasks[0],
		Phases: []change.Phase{phase},
		Total:  2,
	}
	lineup := orchestrate.PhaseLineup{
		Phase:     1,
		PhaseName: phase.Name,
		Worker:    testRoles().Worker,
		Reviewers: testRoles().Reviewers,
	}
	plan := &orchestrate.ResumePlan{
		RunID:  "run-1",
		Roles:  lineup.Roles(3),
		Roster: []orchestrate.PhaseLineup{lineup},
		Teams:  1,
	}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start: &orchestrate.StartPlan{
			Choices: []orchestrate.StartChoice{{Style: StyleOrchestrated, Label: "careful", Roles: testRoles()}},
		},
		brief:  brief,
		resume: &ResumeInfo{ID: "run-1"},
		plan:   plan,
	})
	require.True(t, form.planning)
	require.False(t, form.hasRunScope(), "one phase needs no redundant scope row")
	require.Equal(t, scopePhase, form.scope)
	assert.NotContains(t, plain(form.View(100)), "All phases")
	assert.Contains(t, plain(form.View(100)), "Worker")
}

// mixedRoster is a by-rating or resumed lineup whose phases use different
// agents and cadences, so run scope has something it must not unify.
func mixedRoster() []orchestrate.PhaseLineup {
	return []orchestrate.PhaseLineup{
		{
			Phase:     1,
			PhaseName: "Phase 1: Storage",
			Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
			Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
			Cadence:   config.CadencePhase,
			Profile:   "quick",
		},
		{
			Phase:     2,
			PhaseName: "Phase 2: API",
			Worker:    orchestrate.Role{Harness: "opencode", Tier: "mid"},
			Reviewers: []orchestrate.Role{{Harness: "opencode", Tier: "mid"}},
			Cadence:   config.CadenceChange,
			Profile:   "careful",
		},
	}
}

// mixedRunScopeForm is a two-phase start screen over a mixed by-rating roster.
func mixedRunScopeForm(t *testing.T) *roleForm {
	t.Helper()
	roster := mixedRoster()
	roles := roster[0].Roles(3)
	return newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   testFinalStartPlan(t, roles, roster),
		brief:   rosterBrief(),
	})
}

// inheritedMixedFinal is the gate a resume plans from the mixed roster: the
// last phase's worker and reviewers, marked as falling back to the run.
func inheritedMixedFinal(roster []orchestrate.PhaseLineup) *orchestrate.FinalLineup {
	last := roster[len(roster)-1]
	return &orchestrate.FinalLineup{
		Worker:        last.Worker,
		Reviewers:     append([]orchestrate.Role(nil), last.Reviewers...),
		MaxRounds:     3,
		ReviewersFrom: orchestrate.FinalReviewersFromRun,
	}
}

// resumedMixedForm is a resume plan over the mixed roster with phase 1 next.
func resumedMixedForm(t *testing.T, final *orchestrate.FinalLineup, teams int) *roleForm {
	t.Helper()
	return resumedMixedFormAt(t, final, teams, 1)
}

// resumedMixedFormAt is a resume plan over the mixed roster with the given
// phase about to run.
func resumedMixedFormAt(
	t *testing.T,
	final *orchestrate.FinalLineup,
	teams, nextPhase int,
) *roleForm {
	t.Helper()
	roster := mixedRoster()
	phases := rosterPhases()
	brief := rosterBrief()
	brief.Phase = phases[nextPhase-1]
	brief.Next = brief.Phase.Tasks[0]
	plan := &orchestrate.ResumePlan{
		RunID:       "run-1",
		Roles:       roster[nextPhase-1].Roles(3),
		Roster:      roster,
		Final:       final,
		FinalVerify: config.VerifyConfig{Checks: []config.CheckConfig{{Name: "test", Run: "go test ./..."}}},
		Teams:       teams,
	}
	return newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start: &orchestrate.StartPlan{
			Choices: []orchestrate.StartChoice{{
				Style:   StyleOrchestrated,
				Label:   "careful",
				Profile: "careful",
				Roles:   plan.Roles,
			}},
		},
		brief:  brief,
		resume: &ResumeInfo{ID: "run-1"},
		plan:   plan,
	})
}

func TestRoleFormMixedRunScopePreservesSavedLineup(t *testing.T) {
	t.Parallel()
	form := mixedRunScopeForm(t)
	require.Equal(t, scopeRun, form.scope)
	require.True(t, form.runWorkerMixed)
	require.True(t, form.runReviewersMixed)

	before := orchestrate.CloneLineups(form.roster)
	require.NotNil(t, form.final)
	finalBefore := form.final.Clone()

	view := plain(form.View(120))
	assert.Contains(t, view, "Mixed across phases")
	assert.Contains(t, view, "applies the run lineup to every phase")
	assert.Contains(t, view, "+ 1 override", "the mixed worker and reviewer keep their override counts")

	// Moving between scopes and back leaves the saved phases alone.
	openPhaseRow(form, 0)
	require.Equal(t, scopePhase, form.scope)
	openPhaseRow(form, 1)
	require.Equal(t, 1, form.phase)
	form.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	require.Equal(t, scopeRun, form.scope)
	assert.Equal(t, before, form.roster)
	assert.Equal(t, finalBefore, *form.final)
	assert.True(t, form.runWorkerMixed)
	assert.True(t, form.runReviewersMixed)

	form.Update(press('s', "s"))
	require.True(t, form.finished)
	assert.Equal(t, before, form.resultRoster, "an unchanged run scope never unifies the roster")
	assert.Equal(t, before[0].Worker, form.result.Worker,
		"the current roles come from the phase about to run")
	assert.Equal(t, before[0].Reviewers, form.result.Reviewers)
}

func TestRoleFormMixedRunEditAppliesLineupAndClearsMixed(t *testing.T) {
	t.Parallel()
	form := mixedRunScopeForm(t)
	before := orchestrate.CloneLineups(form.roster)

	form.Update(press('w', "w"))
	require.NotNil(t, form.editor)
	assert.Contains(t, plain(form.editor.View(100)),
		"This run uses different agents by phase")
	form.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	require.Nil(t, form.editor)
	assert.Equal(t, before, form.roster, "backing out of the editor writes nothing")

	worker := orchestrate.Role{Harness: "opencode", Model: "run-worker"}
	reviewer := orchestrate.Role{Harness: "claude", Model: "run-reviewer"}
	form.setRole(0, worker)
	form.setRole(1, reviewer)

	for _, phase := range form.phases {
		lineup, ok := orchestrate.FindLineup(form.roster, phase.Number)
		require.True(t, ok)
		assert.Equal(t, worker, lineup.Worker)
		assert.Equal(t, []orchestrate.Role{reviewer}, lineup.Reviewers)
		assert.Empty(t, lineup.Profile, "a confirmed bulk edit clears the stale profile marker")
	}
	first, _ := orchestrate.FindLineup(form.roster, 1)
	second, _ := orchestrate.FindLineup(form.roster, 2)
	assert.Equal(t, config.CadencePhase, first.Cadence)
	assert.Equal(t, config.CadenceChange, second.Cadence)
	assert.False(t, form.runWorkerMixed)
	assert.False(t, form.runReviewersMixed)

	require.NotNil(t, form.final)
	assert.Equal(t, worker, form.final.Worker)
	assert.Equal(t, []orchestrate.Role{reviewer}, form.final.Reviewers)
	assert.NotContains(t, plain(form.View(120)), "mixed across phases")
}

func TestRoleFormMixedRunEditRejectsDuplicateReviewers(t *testing.T) {
	t.Parallel()
	form := mixedRunScopeForm(t)

	// The default reviewer for a claude worker duplicates the saved reviewer.
	form.Update(press('a', "a"))
	require.Len(t, form.runRoles.Reviewers, 2)
	form.submit()
	require.False(t, form.finished, "a duplicate run-wide lineup does not start")
	assert.Contains(t, form.errMsg, "two reviewers")

	form.Update(press('d', "d"))
	form.submit()
	require.True(t, form.finished, "removing the duplicate lets the run start")
}

func TestRoleFormMixedRunCancelReturnsNoSelection(t *testing.T) {
	t.Parallel()
	form := mixedRunScopeForm(t)
	before := orchestrate.CloneLineups(form.roster)

	form.Update(press('q', "q"))

	require.True(t, form.finished)
	assert.Nil(t, form.result)
	assert.Nil(t, form.resultPlan)
	assert.Equal(t, before, form.roster)
}

func TestRoleFormResumeMixedUnchangedKeepsPlan(t *testing.T) {
	t.Parallel()
	roster := mixedRoster()
	final := inheritedMixedFinal(roster)
	form := resumedMixedForm(t, final, 2)
	require.Equal(t, scopeRun, form.scope)
	require.True(t, form.runWorkerMixed)
	require.True(t, form.runReviewersMixed)

	before := orchestrate.CloneLineups(form.roster)
	require.NotNil(t, form.final)
	finalBefore := form.final.Clone()

	openPhaseRow(form, 0)
	openPhaseRow(form, 1)
	form.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	require.Equal(t, scopeRun, form.scope)
	assert.Equal(t, before, form.roster)
	assert.Equal(t, finalBefore, *form.final)

	form.Update(press('s', "s"))
	require.True(t, form.finished)
	require.NotNil(t, form.resultPlan)
	plan := form.resultPlan
	assert.Equal(t, "run-1", plan.RunID)
	assert.Equal(t, 2, plan.Teams)
	assert.False(t, plan.FinalVerify.Empty(), "the resume keeps its saved verify commands")
	assert.Equal(t, before, plan.Roster)
	require.NotNil(t, plan.Final)
	assert.Equal(t, finalBefore, *plan.Final)
	assert.Equal(t, before[0].Roles(3), plan.Roles)
}

func TestRoleFormResumeMixedSubmitsCurrentPhaseRoles(t *testing.T) {
	t.Parallel()
	roster := mixedRoster()
	form := resumedMixedFormAt(t, inheritedMixedFinal(roster), 1, 2)
	require.Equal(t, scopeRun, form.scope)
	require.Equal(t, 1, form.phase, "the form focuses the phase about to run")
	assert.Equal(t, roster[0].Worker, form.runRoles.Worker,
		"the run buffer still shows the first saved phase")

	form.Update(press('s', "s"))
	require.True(t, form.finished)
	require.NotNil(t, form.resultPlan)
	assert.Equal(t, roster[1].Roles(3), form.resultPlan.Roles,
		"the run buffer never replaces the next phase's current roles")
	assert.Equal(t, roster[1].Worker, form.result.Worker)
	assert.Equal(t, roster[1].Reviewers, form.result.Reviewers)
	assert.Equal(t, roster, form.resultPlan.Roster)
}

func TestRoleFormResumeRunEditReplansInheritedFinal(t *testing.T) {
	t.Parallel()
	roster := mixedRoster()
	form := resumedMixedForm(t, inheritedMixedFinal(roster), 2)

	worker := orchestrate.Role{Harness: "opencode", Model: "run-worker"}
	reviewer := orchestrate.Role{Harness: "claude", Model: "run-reviewer"}
	form.setRole(0, worker)
	form.setRole(1, reviewer)

	for _, phase := range form.phases {
		lineup, _ := orchestrate.FindLineup(form.roster, phase.Number)
		assert.Equal(t, worker, lineup.Worker)
		assert.Equal(t, []orchestrate.Role{reviewer}, lineup.Reviewers)
		assert.Empty(t, lineup.Profile)
	}
	require.NotNil(t, form.final)
	assert.Equal(t, worker, form.final.Worker,
		"an inherited final worker follows the run-wide edit")
	assert.Equal(t, []orchestrate.Role{reviewer}, form.final.Reviewers,
		"an inherited final reviewer list follows the run-wide edit")
	assert.Equal(t, orchestrate.FinalReviewersFromRun, form.final.ReviewersFrom)

	form.Update(press('s', "s"))
	require.True(t, form.finished)
	require.NotNil(t, form.resultPlan)
	plan := form.resultPlan
	assert.Equal(t, "run-1", plan.RunID)
	assert.Equal(t, 2, plan.Teams)
	assert.False(t, plan.FinalVerify.Empty())
	assert.Equal(t, form.roster, plan.Roster)
	require.NotNil(t, plan.Final)
	assert.Equal(t, worker, plan.Final.Worker)
	assert.Equal(t, []orchestrate.Role{reviewer}, plan.Final.Reviewers)
	assert.Equal(t, form.roster[0].Roles(3), plan.Roles,
		"the resume returns the current phase, not the run buffer")
}

func TestRoleFormResumeRunEditKeepsExplicitFinal(t *testing.T) {
	t.Parallel()
	explicit := &orchestrate.FinalLineup{
		Worker:        orchestrate.Role{Harness: "opencode", Model: "saved-final-worker"},
		Reviewers:     []orchestrate.Role{{Harness: "claude", Model: "saved-final-reviewer"}},
		MaxRounds:     4,
		ReviewersFrom: orchestrate.FinalReviewersFromFinal,
	}
	form := resumedMixedForm(t, explicit, 1)

	form.setRole(0, orchestrate.Role{Harness: "opencode", Model: "run-worker"})
	form.setRole(1, orchestrate.Role{Harness: "claude", Model: "run-reviewer"})

	require.NotNil(t, form.final)
	assert.Equal(t, explicit.Worker, form.final.Worker,
		"an explicitly edited or configured final worker survives a run-wide edit")
	assert.Equal(t, explicit.Reviewers, form.final.Reviewers,
		"an explicit final reviewer list survives a run-wide edit")
	assert.Equal(t, 4, form.final.MaxRounds)
}

func TestRoleFormDiscoveryRefreshKeepsMixedLineup(t *testing.T) {
	t.Parallel()
	form := mixedRunScopeForm(t)
	before := orchestrate.CloneLineups(form.roster)
	require.NotNil(t, form.final)
	finalBefore := form.final.Clone()
	runWorker := form.runRoles.Worker
	runReviewers := append([]orchestrate.Role(nil), form.runRoles.Reviewers...)

	// A refresh while the editor is open keeps the editor and its selection.
	form.Update(press('w', "w"))
	require.NotNil(t, form.editor)
	form.Update(catalogMsg{catalog: namedModelCatalog(t)})
	require.NotNil(t, form.editor, "a catalog refresh does not close the editor")
	assert.Equal(t, runWorker, form.editor.role)
	form.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	require.Nil(t, form.editor)

	assert.Equal(t, before, form.roster, "a catalog refresh changes labels, not roles")
	assert.Equal(t, finalBefore, *form.final, "a refresh does not change final ownership")
	assert.Equal(t, runWorker, form.runRoles.Worker)
	assert.Equal(t, runReviewers, form.runRoles.Reviewers)
	assert.True(t, form.runWorkerMixed)
	assert.True(t, form.runReviewersMixed)
	view := plain(form.View(120))
	assert.Contains(t, view, "Claude Sonnet 4.5", "the refreshed model name reaches the cards")
	assert.Contains(t, view, "Mixed across phases")
}

func TestRoleFormStyleChangeRebuildsMixedRun(t *testing.T) {
	t.Parallel()
	start := planStart(2)
	start.Choices = append(start.Choices, testFinalStartPlan(t, testRoles(), mixedRoster()).Choices[1])
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   start,
		brief:   rosterBrief(),
	})
	require.True(t, form.runWorkerMixed)
	require.True(t, form.runReviewersMixed)

	form.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	require.True(t, form.planning)
	require.Len(t, form.roster, 2)
	for _, lineup := range form.roster {
		assert.Equal(t, testRoles().Worker, lineup.Worker,
			"a style change rebuilds a uniform roster instead of keeping the mixed one")
	}
	require.Equal(t, scopeRun, form.scope)
	assert.False(t, form.runWorkerMixed)
	assert.False(t, form.runReviewersMixed)

	form.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	require.False(t, form.planning)
	assert.False(t, form.runWorkerMixed)
	assert.False(t, form.runReviewersMixed)
	assert.NotContains(t, plain(form.View(120)), "All phases")
}

func TestRoleFormSinglePhaseAndBoundaryHaveNoMixedRunState(t *testing.T) {
	t.Parallel()
	phase := rosterPhases()[0]
	single := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "careful",
		start:   planStart(1),
		brief: &implement.Brief{
			Phase:  phase,
			Next:   phase.Tasks[0],
			Phases: []change.Phase{phase},
			Total:  2,
		},
	})
	require.Equal(t, scopePhase, single.scope)
	assert.False(t, single.hasRunScope())
	assert.False(t, single.runWorkerMixed)
	assert.False(t, single.runReviewersMixed)
	assert.NotContains(t, plain(single.View(120)), "mixed across phases")

	boundary := newRoleForm(formOptions{
		catalog:   testCatalog(),
		initial:   testRoles(),
		change:    "rate-limit-api",
		mode:      "careful",
		maxRounds: 3,
	})
	require.False(t, boundary.planning)
	require.Equal(t, scopePhase, boundary.scope)
	assert.False(t, boundary.hasRunScope())
	assert.False(t, boundary.runWorkerMixed)
	assert.False(t, boundary.runReviewersMixed)
	assert.NotContains(t, plain(boundary.View(120)), "mixed across phases")
}

func TestDashboardActiveChecksSequentialLaneAndFinalGate(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 4, 2, 12, 0, 0, 0, time.UTC)
	model := newDashModel(DashboardOptions{
		Change:    "demo",
		Profile:   "careful",
		MaxRounds: 3,
		Roles:     testRoles(),
		Now:       func() time.Time { return now },
	})

	// Sequential checks from EventCheck (Lane 0).
	seqChecks := []orchestrate.CheckState{
		{Name: "lint", State: orchestrate.CheckPassed, DurationMS: 1200, Log: "verify-p1-t1.log"},
		{
			Name:      "test",
			State:     orchestrate.CheckRunning,
			StartedAt: now.Add(-5 * time.Second).Format(time.RFC3339),
			Log:       "verify-p1-t1.log",
		},
	}
	model.apply(orchestrate.Event{Kind: orchestrate.EventCheck, Lane: 0, Checks: seqChecks})
	assert.Equal(t, seqChecks, model.activeChecks())

	// Parallel lane checks: running lanes override sequential checks, and a
	// focused agent's worktree selects its matching lane.
	lane1Checks := []orchestrate.CheckState{
		{Name: "lint", State: orchestrate.CheckPassed, DurationMS: 800, Log: "verify-lane-1.log"},
	}
	lane2Checks := []orchestrate.CheckState{
		{
			Name:       "test",
			State:      orchestrate.CheckFailed,
			DurationMS: 2400,
			Tail:       "FAIL: TestLane2",
			Log:        "verify-lane-2.log",
		},
	}
	model.apply(orchestrate.Event{Kind: orchestrate.EventCheck, Lane: 1, Checks: lane1Checks})
	model.apply(orchestrate.Event{Kind: orchestrate.EventCheck, Lane: 2, Checks: lane2Checks})
	model.agents[0].dir = "/tmp/wt-lane-1"
	model.focusedAgent = 0
	model.autoFollow = false
	feedDashboardView(model, &runview.View{
		Lanes: []runview.Lane{
			{Number: 1, Status: orchestrate.LaneRunning, Worktree: "/tmp/wt-lane-1"},
			{Number: 2, Status: orchestrate.LaneRunning, Worktree: "/tmp/wt-lane-2"},
		},
	})
	assert.Equal(t, lane1Checks, model.activeChecks(), "focused agent worktree picks its lane's checks")

	// When no agent worktree matches, activeChecks prefers a running/failed lane.
	model.agents[0].dir = ""
	assert.Equal(t, lane2Checks, model.activeChecks(), "falls back to running/failed lane checks")

	// Final Gate takes precedence when its Stage is active.
	finalChecks := []orchestrate.CheckState{
		{
			Name:      "build",
			State:     orchestrate.CheckRunning,
			StartedAt: now.Add(-9 * time.Second).Format(time.RFC3339),
			Log:       "verify-final.log",
		},
	}
	feedDashboardView(model, &runview.View{
		Final: &runview.FinalGate{
			Stage:  "verify",
			Checks: finalChecks,
		},
	})
	assert.Equal(t, finalChecks, model.activeChecks(), "final gate checks take precedence when active")
}

func TestActiveChecksLiveRerunOverridesStaleFinalChecks(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 4, 2, 12, 0, 0, 0, time.UTC)
	model := newDashModel(DashboardOptions{
		Change:    "demo",
		Profile:   "careful",
		MaxRounds: 3,
		Roles:     testRoles(),
		Now:       func() time.Time { return now },
	})
	model.width = 120
	model.height = 36

	staleView := &runview.View{
		Final: &runview.FinalGate{
			Stage: orchestrate.GateStageResync,
			Checks: []orchestrate.CheckState{
				{Name: "gv-fix", State: orchestrate.CheckPassed, DurationMS: 4000, Log: "verify-resync-a3.log"},
				{Name: "race", State: orchestrate.CheckPassed, DurationMS: 119000, Log: "verify-resync-a3.log"},
			},
		},
	}
	feedDashboardView(model, staleView)

	// Starting a verify re-run clears stale checks in both strip and list views.
	model.apply(orchestrate.Event{Kind: orchestrate.EventVerifyStarted})
	assert.Empty(t, model.activeChecks())
	assert.Contains(t, plain(model.renderComponents(80)), "no checks yet")
	listBeforeChecks := plain(strings.Join(model.verifyGateBlock(80), "\n"))
	assert.Contains(t, listBeforeChecks, "● running")
	assert.NotContains(t, listBeforeChecks, "verify-resync-a3.log")

	// Live EventCheck rows win over stale Final.Checks even before runView reloads.
	liveChecks := []orchestrate.CheckState{
		{
			Name:      "gv-fix",
			State:     orchestrate.CheckRunning,
			StartedAt: now.Add(-2 * time.Second).Format(time.RFC3339),
			Log:       "verify-resync-a4.log",
		},
		{Name: "race", State: orchestrate.CheckQueued, Log: "verify-resync-a4.log"},
	}
	model.apply(orchestrate.Event{Kind: orchestrate.EventCheck, Checks: liveChecks})
	assert.Equal(t, liveChecks, model.activeChecks())

	// A stale view load arriving mid-verify must not clobber the live checks.
	feedDashboardView(model, staleView)
	assert.Equal(t, liveChecks, model.activeChecks())

	strip := plain(model.renderComponents(80))
	assert.Contains(t, strip, "running")
	assert.Contains(t, strip, "gv-fix ● 2s")
	assert.Contains(t, strip, "race ○")

	list := plain(strings.Join(model.verifyGateBlock(80), "\n"))
	assert.Contains(t, list, "● gv-fix")
	assert.Contains(t, list, "○ race")
	assert.Contains(t, list, "verify-resync-a4.log")
	assert.NotContains(t, list, "verify-resync-a3.log")
}

func TestLiveInspectorVerificationGateBlock(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 4, 2, 12, 0, 0, 0, time.UTC)
	model := newDashModel(DashboardOptions{
		Change:    "demo",
		Profile:   "careful",
		MaxRounds: 3,
		Roles:     testRoles(),
		Now:       func() time.Time { return now },
	})
	model.width = 120
	model.height = 36

	// Idle without verify stage or running/failed checks: no Verification Gate block.
	idle := plain(strings.Join(model.inspectorLines(0, 80, 20, false), "\n"))
	assert.NotContains(t, idle, "Verification Gate")

	// Running + failed checks render with status, timing, log name, and Tail output.
	model.apply(orchestrate.Event{Kind: orchestrate.EventVerifyStarted})
	model.apply(orchestrate.Event{
		Kind: orchestrate.EventCheck,
		Checks: []orchestrate.CheckState{
			{
				Name:      "lint",
				State:     orchestrate.CheckRunning,
				StartedAt: now.Add(-7 * time.Second).Format(time.RFC3339),
				Log:       "verify-p1-t1.log",
			},
			{
				Name:       "test",
				State:      orchestrate.CheckFailed,
				DurationMS: 4200,
				Log:        "verify-p1-t1.log",
				Tail:       "--- FAIL: TestGate\nexpected 200 got 500",
			},
		},
	})

	rendered := plain(strings.Join(model.inspectorLines(0, 80, 20, false), "\n"))
	assert.Contains(t, rendered, "Verification Gate")
	assert.Contains(t, rendered, "● lint")
	assert.Contains(t, rendered, "7s")
	assert.Contains(t, rendered, "verify-p1-t1.log")
	assert.Contains(t, rendered, "✗ test")
	assert.Contains(t, rendered, "4s")
	assert.Contains(t, rendered, "--- FAIL: TestGate")
	assert.Contains(t, rendered, "expected 200 got 500")

	// Passing all checks and leaving stageVerify hides the block again.
	model.apply(orchestrate.Event{
		Kind: orchestrate.EventCheck,
		Checks: []orchestrate.CheckState{
			{Name: "lint", State: orchestrate.CheckPassed, DurationMS: 1000, Log: "verify-p1-t1.log"},
			{Name: "test", State: orchestrate.CheckPassed, DurationMS: 3000, Log: "verify-p1-t1.log"},
		},
	})
	model.apply(orchestrate.Event{Kind: orchestrate.EventVerifyDone, Verify: "passed"})
	cleared := plain(strings.Join(model.inspectorLines(0, 80, 20, false), "\n"))
	assert.NotContains(t, cleared, "Verification Gate")

	// Absolute check.Log paths from runview render by basename so narrow columns keep the filename visible.
	model.runView = &runview.View{
		Final: &runview.FinalGate{
			Stage: orchestrate.GateStageVerify,
			Checks: []orchestrate.CheckState{
				{
					Name:       "test",
					State:      orchestrate.CheckFailed,
					DurationMS: 2100,
					Log:        "/Users/dev/project/.good-vibes/runs/run-1/verify-final-r1.log",
				},
			},
		},
	}
	narrow := plain(strings.Join(model.inspectorLines(0, 50, 20, false), "\n"))
	assert.Contains(t, narrow, "verify-final-r1.log")
	assert.NotContains(t, narrow, ".good-vibes/runs")
}

func TestDashboardPlanCollapsesDoneAndQueuedTasksWithInlineCode(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	longDone := "Implement `fitInline` in `internal/tui/inline.go` so long completed tasks stay on one truncated line"
	longActive := "Wrap `renderTaskLine` in `internal/tui/dashboard_render.go` across multiple lines when it is active"
	longQueued := "Update `renderFinalGate` in `internal/tui/dashboard_render.go` to align trailing metadata columns"
	view := viewOf(viewPhase(
		1, "Phase 1: Layout", runview.PhaseActive, orchestrate.Usage{HasCost: true, CostUSD: 0.79, DurationMS: 65_000},
		doneTask(longDone, 30*time.Second, 0.24, true),
		openTask(longActive),
		openTask(longQueued),
	))
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "tui-master-detail",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventTaskStarted,
		Phase: 1,
		Task:  2,
		Roles: roles,
	})
	feedDashboardView(model, view)

	// Completed and queued tasks fold away; only the active task keeps one
	// numbered, truncated line.
	raw := model.renderPlan(80)
	lines := strings.Split(plain(raw), "\n")
	var activeLines []string
	for _, line := range lines {
		if strings.Contains(line, "2. Wrap") {
			activeLines = append(activeLines, line)
		}
	}
	assert.Len(t, activeLines, 1, "the active task stays on one line")
	assert.Contains(t, activeLines[0], "…", "a long active task truncates cleanly")
	assert.Contains(t, raw, codeStyle.Render("renderTaskLine"))
	assert.Contains(t, plain(raw), "✓ 1 done", "completed tasks fold into one quiet line")
	assert.NotContains(t, plain(raw), "Implement `fitInline`", "completed task text is folded away")
	assert.NotContains(t, plain(raw), "3. Update", "queued tasks stay out of the body")
	assert.NotContains(t, plain(raw), "└─", "the Stage bar now owns the pipeline")
}

func TestDashboardPlanRemoves100ColumnCapAndAlignsColumns(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	now := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
	view := viewOf(
		viewPhase(
			1,
			"Phase 1: Foundation",
			runview.PhaseDone,
			orchestrate.Usage{HasCost: true, CostUSD: 0.28, DurationMS: 450_000},
			doneTask("Setup", 450*time.Second, 0.28, true),
		),
		viewPhase(
			2,
			"Phase 2: Rendering",
			runview.PhaseActive,
			orchestrate.Usage{HasCost: true, CostUSD: 12.34, DurationMS: 1_355_000},
			doneTask("Tiny cost", 7*time.Second, 0.0042, true),
			openTask("Active task"),
			openTask("Queued task"),
		),
	)
	view.Phases[1].Cadence = "change"
	view.Final = &runview.FinalGate{Stage: "review"}
	view.Lanes = []runview.Lane{{
		Number:     1,
		Phase:      2,
		PhaseName:  "Phase 2: Rendering",
		Task:       2,
		TasksTotal: 3,
		Round:      1,
		MaxRounds:  3,
		Status:     orchestrate.LaneRunning,
		TaskText:   "Active task",
	}}
	clock := now
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "tui-master-detail",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       func() time.Time { return clock },
	})
	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventTaskStarted,
		Phase: 2,
		Task:  2,
		Roles: roles,
	})
	clock = clock.Add(65 * time.Second)
	feedDashboardView(model, view)

	// Plan and lanes use the full 140-column width rather than capping at 100.
	plan140 := plain(model.renderPlan(140))
	assert.Equal(t, 140, ansi.StringWidth(dashboardLine(plan140, "P2  Rendering")))
	assert.Equal(t, 140, ansi.StringWidth(dashboardLine(plan140, "Final gate")))

	lanes140 := plain(model.renderLanes(140))
	assert.Equal(t, 140, ansi.StringWidth(dashboardLine(lanes140, "lane 1")))

	// Cost/duration · separator aligns vertically across phases, the active
	// task, and the Final Gate.
	dotCol := func(sub string) int {
		line := dashboardLine(plan140, sub)
		idx := strings.LastIndex(line, " · ")
		require.NotEqual(t, -1, idx, "expected · in line %q", line)
		return ansi.StringWidth(line[:idx])
	}
	p1Col := dotCol("P1  Foundation")
	p2Col := dotCol("P2  Rendering")
	t2Col := dotCol("2. Active task")
	gateCol := dotCol("Final gate")
	assert.Equal(t, p1Col, p2Col)
	assert.Equal(t, p1Col, t2Col)
	assert.Equal(t, p1Col, gateCol)
}

func TestDashboardUnifiesCostPrecisionAcrossHeaderPlanAndRoster(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	view := viewOf(viewPhase(
		1,
		"Phase 1: Precision",
		runview.PhaseActive,
		orchestrate.Usage{HasCost: true, CostUSD: 0.79, DurationMS: 30_000},
		doneTask("Done task", 30*time.Second, 0.79, true),
	))
	view.Usage = orchestrate.Usage{HasCost: true, CostUSD: 0.79}
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "tui-master-detail",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.width = 120
	model.apply(orchestrate.Event{Kind: orchestrate.EventTaskStarted, Phase: 1, Task: 1, Roles: roles})
	model.apply(orchestrate.Event{
		Kind:  orchestrate.EventUsage,
		Agent: 0,
		Usage: harness.Usage{HasCost: true, CostUSD: 0.79, InputTokens: 1000, OutputTokens: 500},
	})
	feedDashboardView(model, view)

	header := plain(model.renderHeader(120))
	plan := plain(model.renderPlan(120))
	roster := plain(model.renderComponents(120))

	assert.Contains(t, header, "$0.79")
	assert.Contains(t, plan, "$0.79")
	assert.Contains(t, roster, "$0.79")
	assert.NotContains(t, roster, "$0.790")
}

func TestDashboardFinalGateExpandsActiveStages(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	now := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)

	newModel := func(final *runview.FinalGate) *dashModel {
		clock := now
		view := viewOf(viewPhase(
			1,
			"Phase 1: Core",
			runview.PhaseDone,
			orchestrate.Usage{HasCost: true, CostUSD: 0.42, DurationMS: 30_000},
			doneTask("Done task", 30*time.Second, 0.42, true),
		))
		view.InFlight = orchestrate.Usage{HasCost: true, CostUSD: 0.15}
		view.Final = final
		model := newDashModel(DashboardOptions{
			Catalog:   testCatalog(),
			Change:    "tui-master-detail",
			Profile:   "careful",
			Roles:     roles,
			MaxRounds: 3,
			Now:       func() time.Time { return clock },
		})
		model.apply(orchestrate.Event{
			Kind:  orchestrate.EventTaskStarted,
			Phase: 1,
			Task:  1,
			Roles: roles,
		})
		clock = clock.Add(18 * time.Second)
		feedDashboardView(model, view)
		return model
	}

	t.Run("idle and approved stay single-line", func(t *testing.T) {
		t.Parallel()
		idle := plain(newModel(&runview.FinalGate{
			Reviewers: []orchestrate.Role{{Harness: "opencode", Tier: "top"}},
		}).renderFinalGate(120))
		assert.Equal(t, 1, strings.Count(idle, "\n")+1)
		assert.Contains(t, idle, "○ Final gate")
		assert.NotContains(t, idle, "(waiting)", "waiting is shown once in the status column")
		assert.Contains(t, idle, "○ waiting")
		assert.NotContains(t, idle, "└─")

		approved := plain(newModel(&runview.FinalGate{
			Stage:     orchestrate.GateStageApproved,
			Reviewers: []orchestrate.Role{{Harness: "opencode", Tier: "top"}},
			Review:    &runview.Review{Verdict: "approve", Approved: true},
		}).renderFinalGate(120))
		assert.Equal(t, 1, strings.Count(approved, "\n")+1)
		assert.Contains(t, approved, "✓ Final gate  (approved)")
		assert.Contains(t, approved, "✓ approved")
		assert.NotContains(t, approved, "└─")
	})

	t.Run("active verify expands with round, context, and live check badges", func(t *testing.T) {
		t.Parallel()
		model := newModel(&runview.FinalGate{
			Stage:     orchestrate.GateStageVerify,
			Round:     0,
			MaxRounds: 3,
			Reviewers: []orchestrate.Role{{Harness: "opencode", Tier: "top"}},
			Checks: []orchestrate.CheckState{
				{Name: "build", State: orchestrate.CheckPassed},
				{Name: "vet", State: orchestrate.CheckPassed, Reused: true},
				{Name: "lint", State: orchestrate.CheckFailed},
				{Name: "test", State: orchestrate.CheckRunning},
			},
		})
		rendered := plain(model.renderFinalGate(120))
		lines := strings.Split(rendered, "\n")
		require.Len(t, lines, 2)
		assert.Contains(t, lines[0], "▸ Final gate  (verify Round 1/3)")
		assert.Contains(t, lines[0], "$0.15 ·     18s")
		assert.Contains(t, lines[0], "verify")
		assert.Contains(t, lines[1], "└─")
		assert.Contains(t, lines[1], "worker · claude")
		assert.Contains(t, lines[1], "reviewer · opencode:top")
		assert.Contains(t, lines[1], "[✓ build]")
		assert.Contains(t, lines[1], "[↺ vet]")
		assert.Contains(t, lines[1], "[✗ lint]")
		assert.Contains(t, lines[1], "test]")
	})

	t.Run("active fix and review show round and worker/reviewer context", func(t *testing.T) {
		t.Parallel()
		fixModel := newModel(&runview.FinalGate{
			Stage:     orchestrate.GateStageFix,
			Round:     2,
			MaxRounds: 3,
			Reviewers: []orchestrate.Role{{Harness: "opencode", Tier: "top"}},
			Review:    &runview.Review{Verdict: "request_changes", Approved: false},
		})
		fixModel.agents[0].doing = "fixing lint"
		fixOut := plain(fixModel.renderFinalGate(120))
		assert.Contains(t, fixOut, "(fix Round 2/3)")
		assert.Contains(t, fixOut, "worker · fixing lint")
		assert.Contains(t, fixOut, "[↺ changes requested]")

		reviewModel := newModel(&runview.FinalGate{
			Stage:     orchestrate.GateStageReview,
			Round:     1,
			MaxRounds: 3,
			Reviewers: []orchestrate.Role{{Harness: "opencode", Tier: "top"}},
		})
		reviewOut := plain(reviewModel.renderFinalGate(120))
		assert.Contains(t, reviewOut, "(review Round 1/3)")
		assert.Contains(t, reviewOut, "[✓ worker · claude:mid]")
		assert.Contains(t, reviewOut, "reviewer · opencode:top]")
	})
}

func TestDashboardVerifyStripStatesAndCheckRows(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	newModel := func() *dashModel {
		return newDashModel(DashboardOptions{
			Catalog:   testCatalog(),
			Change:    "rate-limit-api",
			Profile:   "careful",
			Roles:     testRoles(),
			MaxRounds: 3,
			Now:       func() time.Time { return now },
		})
	}

	t.Run("waiting with no checks", func(t *testing.T) {
		t.Parallel()
		m := newModel()
		strip := plain(m.renderComponents(80))
		assert.Contains(t, strip, "verify")
		assert.Contains(t, strip, "○ waiting")
		assert.Contains(t, strip, "no checks yet")
	})

	t.Run("running lists every check and its timing", func(t *testing.T) {
		t.Parallel()
		m := newModel()
		m.stage = stageVerify
		m.verify = "running"
		m.checks = []orchestrate.CheckState{
			{Name: "lint", State: orchestrate.CheckPassed, DurationMS: 1000},
			{Name: "test", State: orchestrate.CheckRunning, StartedAt: now.Add(-3 * time.Second).Format(time.RFC3339)},
			{Name: "vet", State: orchestrate.CheckPassed, Reused: true},
			{Name: "build", State: orchestrate.CheckSkipped},
		}
		strip := plain(m.renderComponents(100))
		assert.Contains(t, strip, "running")
		assert.Contains(t, strip, "3/4 checks")
		assert.Contains(t, strip, "lint ✓ 1s")
		assert.Contains(t, strip, "test ● 3s")
		assert.Contains(t, strip, "vet ✓ reused")
		assert.Contains(t, strip, "build –")
	})

	t.Run("passed checks show their timings", func(t *testing.T) {
		t.Parallel()
		m := newModel()
		m.stage = stageReview
		m.verify = "passed"
		m.checks = []orchestrate.CheckState{
			{Name: "lint", State: orchestrate.CheckPassed, DurationMS: 1000},
			{Name: "vet", State: orchestrate.CheckPassed, Reused: true},
			{Name: "test", State: orchestrate.CheckPassed, DurationMS: 4000},
		}
		strip := plain(m.renderComponents(100))
		assert.Contains(t, strip, "pass")
		assert.Contains(t, strip, "3/3 checks")
		assert.Contains(t, strip, "lint ✓ 1s")
		assert.Contains(t, strip, "vet ✓ reused")
		assert.Contains(t, strip, "test ✓ 4s")
	})

	t.Run("failed shows failure budget and the tail", func(t *testing.T) {
		t.Parallel()
		m := newModel()
		m.verify = "failed"
		m.verifyFails = 2
		m.maxVerifyFails = 3
		m.checks = []orchestrate.CheckState{
			{Name: "test", State: orchestrate.CheckFailed, DurationMS: 2000, Tail: "--- FAIL: TestGate"},
		}
		strip := plain(m.renderComponents(100))
		assert.Contains(t, strip, "fail")
		assert.Contains(t, strip, "0/1 checks")
		assert.Contains(t, strip, "fails 2/3")
		assert.Contains(t, strip, "test ✗ 2s")
		assert.Contains(t, strip, "--- FAIL: TestGate")
	})
}

func TestDashboardRosterStripCarriesWorkerContext(t *testing.T) {
	t.Parallel()
	m := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       time.Now,
	})
	m.phase = 2
	m.task = 3
	m.round = 1
	m.agents[0].state = orchestrate.AgentWorking
	m.agents[0].detail = "implementing handler"
	m.agents[0].doing = "editing internal/api/rate.go"

	roster := plain(m.renderComponents(220))
	assert.Contains(t, roster, "Step: editing internal/api/rate.go")
	assert.Contains(t, roster, "P2 T3 · round 1/3")

	// Rework round marks fixing context; clearing doing falls back to detail.
	m.round = 2
	m.changesRequested = true
	m.agents[0].doing = ""
	roster = plain(m.renderComponents(220))
	assert.Contains(t, roster, "implementing handler")
	assert.Contains(t, roster, "P2 T3 · round 2/3 (fixing)")

	// Active Final Gate replaces task context on the row.
	m.runView = &runview.View{
		Final: &runview.FinalGate{
			Stage:     orchestrate.GateStageVerify,
			Round:     1,
			MaxRounds: 2,
		},
	}
	roster = plain(m.renderComponents(220))
	assert.Contains(t, roster, "Final gate · verify · round 1/2")
}

func TestDashboardRosterStripResponsiveWidths(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	m := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       time.Now,
	})

	assertWidthFits := func(t *testing.T, rendered string, maxWidth int) {
		t.Helper()
		for line := range strings.SplitSeq(rendered, "\n") {
			assert.LessOrEqual(t, ansi.StringWidth(line), maxWidth, "line %q exceeds width %d", plain(line), maxWidth)
		}
	}

	t.Run("narrow width keeps one row per agent", func(t *testing.T) {
		t.Parallel()
		strip := m.renderComponents(40)
		assertWidthFits(t, strip, 40)
		out := plain(strip)
		assert.Contains(t, out, "COMPONENTS")
		assert.Contains(t, out, "worker")
		assert.Contains(t, out, "reviewer 1")
		assert.Contains(t, out, "verify")
		assert.NotContains(t, out, "gate")
		// Header, two agents, and verify stay on their own rows.
		assert.Len(t, strings.Split(out, "\n"), 4)
	})

	t.Run("medium and wide widths align the same rows", func(t *testing.T) {
		t.Parallel()
		for _, w := range []int{80, 140} {
			strip := m.renderComponents(w)
			assertWidthFits(t, strip, w)
			out := plain(strip)
			assert.Len(t, strings.Split(out, "\n"), 4, "width %d keeps one row per agent", w)
			worker := dashboardLine(out, "worker")
			reviewer := dashboardLine(out, "reviewer 1")
			require.NotEmpty(t, worker)
			require.NotEmpty(t, reviewer)
			assert.Contains(t, worker, "▸ 1", "the focused agent carries the cursor")
			assert.Contains(t, reviewer, "2", "the reviewer keeps its hotkey column")
		}
	})

	t.Run("many agents stay in one column", func(t *testing.T) {
		t.Parallel()
		roles5 := testRoles()
		roles5.Reviewers = append(roles5.Reviewers, orchestrate.Role{Harness: "codex", Tier: "top"})
		m5 := newDashModel(DashboardOptions{
			Catalog:   testCatalog(),
			Change:    "rate-limit-api",
			Profile:   "careful",
			Roles:     roles5,
			MaxRounds: 3,
			Now:       time.Now,
		})
		strip := m5.renderComponents(140)
		assertWidthFits(t, strip, 140)
		out := plain(strip)
		assert.Len(t, strings.Split(out, "\n"), 5, "header, three agents, and verify")
		assert.NotContains(t, out, "gate")
	})
}

func TestDashboardComponentsRowsShowLiveStateAndDurations(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	clock := start
	roles := testRoles()
	roles.Reviewers = []orchestrate.Role{
		{Harness: "claude", Tier: "top"},
		{Harness: "claude", Tier: "mid"},
	}
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       func() time.Time { return clock },
	})
	model.width = 140
	model.height = 36
	model.apply(orchestrate.Event{Kind: orchestrate.EventTaskStarted, Phase: 1, Task: 1, Round: 1})
	model.apply(orchestrate.Event{Kind: orchestrate.EventWorkerStarted, Agent: 0, AgentRole: roles.Worker})
	clock = start.Add(17 * time.Second)
	model.apply(orchestrate.Event{Kind: orchestrate.EventReviewStarted, Agent: 1, AgentRole: roles.Reviewers[0]})
	model.apply(orchestrate.Event{
		Kind: orchestrate.EventReviewDone, Agent: 1, AgentRole: roles.Reviewers[0],
		State: orchestrate.AgentFailed, Issues: 5,
	})
	model.apply(orchestrate.Event{
		Kind: orchestrate.EventReviewDone, Agent: 2, AgentRole: roles.Reviewers[1],
		State: orchestrate.AgentPassed,
	})

	strip := plain(model.renderComponents(140))
	require.Contains(t, strip, "COMPONENTS", "the table names its section")
	worker := dashboardLine(strip, "worker")
	reviewer1 := dashboardLine(strip, "reviewer 1")
	reviewer2 := dashboardLine(strip, "reviewer 2")
	require.NotEmpty(t, worker)
	require.NotEmpty(t, reviewer1)
	require.NotEmpty(t, reviewer2)
	assert.Contains(t, worker, "working 17s", "the worker row carries its live turn duration")
	assert.Contains(t, reviewer1, "✗ changes · 5 issues", "the rejecting reviewer row carries its issue count")
	assert.Contains(t, reviewer2, "✓ approved", "an approving reviewer reads approved")
	assert.NotEmpty(t, verifyStripRow(strip), "the verify row stays in the table")
	assert.Empty(t, gateStripRow(strip), "the duplicate gate row is gone")
	assert.NotContains(t, strip, "Σ")
}

func TestDashboardVerifyRowShowsDurationAndFailureTail(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	clock := start
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       func() time.Time { return clock },
	})
	model.width = 140
	model.height = 36
	model.apply(orchestrate.Event{Kind: orchestrate.EventTaskStarted, Phase: 1, Task: 1, Round: 1})
	model.apply(orchestrate.Event{Kind: orchestrate.EventVerifyStarted})
	clock = start.Add(42 * time.Second)
	model.apply(orchestrate.Event{Kind: orchestrate.EventCheck, Checks: []orchestrate.CheckState{
		{Name: "lint", State: orchestrate.CheckRunning, StartedAt: start.Format(time.RFC3339)},
	}})

	running := plain(model.renderComponents(140))
	verify := verifyStripRow(running)
	require.NotEmpty(t, verify)
	assert.Contains(t, verify, "running 42s", "running verify shows its live elapsed time")
	assert.Contains(t, verify, "lint", "the check pill stays in the verify row")

	model.apply(orchestrate.Event{Kind: orchestrate.EventCheck, Checks: []orchestrate.CheckState{
		{Name: "test", State: orchestrate.CheckFailed, DurationMS: 4200, Tail: "--- FAIL: TestGate\nbad row"},
	}})
	model.apply(orchestrate.Event{Kind: orchestrate.EventVerifyDone, Verify: "failed: test"})
	failed := plain(model.renderComponents(140))
	verify = verifyStripRow(failed)
	require.NotEmpty(t, verify)
	assert.Contains(t, verify, "fail 42s", "a finished verify keeps its total duration")

	lines := strings.Split(failed, "\n")
	verifyIndex := -1
	for i, line := range lines {
		if stripRowHasRole(line, "verify") {
			verifyIndex = i
			break
		}
	}
	require.NotEqual(t, -1, verifyIndex)
	require.Greater(t, len(lines), verifyIndex+1)
	assert.Contains(t, lines[verifyIndex+1], "--- FAIL: TestGate", "the failure tail sits directly beneath verify")
}

func TestDashboardReviewIssuesRendersOpenFindings(t *testing.T) {
	t.Parallel()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     testRoles(),
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.width = 140
	model.height = 40
	view := viewOf(viewPhase(1, "Phase 1: Storage", runview.PhaseActive, orchestrate.Usage{},
		openTask("Add the rate_limits table")))
	view.OpenFindings = []runview.ReviewFinding{
		{Reviewer: "reviewer 1", Text: "[Correctness] Handle nil rows before indexing."},
		{Reviewer: "reviewer 2", Text: "[Docs] Update the run-state reference."},
	}
	feedDashboardView(model, view)
	model.changesRequested = true

	rendered := plain(model.render())
	assert.Contains(t, rendered, "REVIEW ISSUES (2)")
	assert.Contains(t, rendered, "[Correctness]", "the bracketed category stays visible")
	assert.Contains(t, rendered, "Handle nil rows before indexing.")
	assert.Contains(t, rendered, "[Docs] Update the run-state reference.")
	assert.Contains(t, rendered, "r1", "each finding names its reviewer")
	assert.Contains(t, rendered, "r2")
	assert.Empty(t, gateStripRow(rendered), "findings replace the old gate row")

	lines := strings.Split(rendered, "\n")
	componentIndex, issueIndex := -1, -1
	for i, line := range lines {
		switch {
		case strings.Contains(line, "── COMPONENTS"):
			componentIndex = i
		case strings.Contains(line, "── REVIEW ISSUES"):
			issueIndex = i
		}
	}
	require.NotEqual(t, -1, componentIndex)
	require.NotEqual(t, -1, issueIndex)
	assert.Less(t, componentIndex, issueIndex, "findings follow the components table")
	assert.NotContains(t, rendered, "── Event Log", "the Event Log waits behind the log key")

	capped := plain(model.renderReviewIssues(60, 1))
	assert.Contains(t, capped, "+1 more", "a tight budget folds the hidden findings")

	view.OpenFindings = nil
	model.changesRequested = false
	assert.NotContains(t, plain(model.render()), "REVIEW ISSUES", "the section disappears once the review approves")
}

func TestDashboardReviewIssuesFallsBackToLiveStream(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.width = 120
	model.height = 32
	model.apply(orchestrate.Event{Kind: orchestrate.EventTaskStarted, Phase: 1, Task: 1, Round: 1})
	model.apply(orchestrate.Event{Kind: orchestrate.EventReviewStarted, Agent: 1, AgentRole: roles.Reviewers[0]})
	model.apply(orchestrate.Event{
		Kind:       orchestrate.EventReviewDone,
		Agent:      1,
		AgentRole:  roles.Reviewers[0],
		State:      orchestrate.AgentFailed,
		Issues:     1,
		IssueItems: []string{"[Docs] Update the guide."},
	})

	rendered := plain(model.render())
	assert.Contains(t, rendered, "REVIEW ISSUES (1)", "the live verdict fills the section before the view reloads")
	assert.Contains(t, rendered, "[Docs] Update the guide.")
}

func TestDashboardReviewIssuesFitViewports(t *testing.T) {
	t.Parallel()
	findings := make([]runview.ReviewFinding, 0, 8)
	for i := range 8 {
		findings = append(findings, runview.ReviewFinding{
			Reviewer: fmt.Sprintf("reviewer %d", i%2+1),
			Text:     fmt.Sprintf("[Correctness] Finding %d explains a real defect.", i+1),
		})
	}
	for _, size := range []struct {
		width, height int
	}{
		{width: 140, height: 40},
		{width: 100, height: 30},
		{width: 72, height: 18},
	} {
		t.Run(fmt.Sprintf("%dx%d", size.width, size.height), func(t *testing.T) {
			t.Parallel()
			model := hostedTestModel(size.width, size.height)
			model.runView.OpenFindings = findings
			rendered := plain(model.render())
			assert.Contains(t, rendered, "REVIEW ISSUES", "open findings stay on the primary view")
			lines := strings.Split(rendered, "\n")
			assert.LessOrEqual(t, len(lines), size.height, "the frame fits the terminal height")
			for _, line := range lines {
				assert.LessOrEqual(t, ansi.StringWidth(line), size.width,
					"no line may run past the terminal width")
			}
		})
	}
}

func TestDashboardMasterDetailLayoutAndRowBudgeting(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	roles := testRoles()
	setup := func(width, height int) *dashModel {
		m := newDashModel(DashboardOptions{
			Catalog:   testCatalog(),
			Change:    "rate-limit-api",
			Profile:   "careful",
			Roles:     roles,
			MaxRounds: 3,
			Now:       func() time.Time { return start },
		})
		m.width = width
		m.height = height
		m.apply(orchestrate.Event{Kind: orchestrate.EventRunStarted, Phase: 1, Roles: roles})
		m.apply(orchestrate.Event{
			Kind:      orchestrate.EventTaskStarted,
			Phase:     1,
			PhaseName: "Storage",
			Task:      2,
			TaskText:  "Serve the row",
			Round:     1,
			MaxRounds: 3,
			Roles:     roles,
		})
		feedDashboardView(m, viewOf(viewPhase(
			1, "Phase 1: Storage", runview.PhaseActive, orchestrate.Usage{},
			doneTask("Add the rate_limits table", 2*time.Minute, 0.12, true),
			openTask("Serve the row"),
			openTask("Add the tests"),
		)))
		m.apply(orchestrate.Event{
			Kind:      orchestrate.EventWorkerStarted,
			At:        start,
			Agent:     0,
			AgentRole: roles.Worker,
			State:     orchestrate.AgentWorking,
			Detail:    "editing render",
		})
		m.apply(orchestrate.Event{
			Kind:      orchestrate.EventLog,
			At:        start,
			Agent:     0,
			AgentRole: roles.Worker,
			Note:      harness.NoteAction,
			Log:       "edit internal/tui/dashboard_render.go",
		})
		return m
	}

	for _, tc := range []struct {
		name   string
		width  int
		height int
	}{
		{name: "140x40", width: 140, height: 40},
		{name: "100x30", width: 100, height: 30},
		{name: "80x24", width: 80, height: 24},
		{name: "80x20", width: 80, height: 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := setup(tc.width, tc.height)
			require.False(t, m.compactViewport())

			view := plain(m.render())
			lines := strings.Split(strings.TrimRight(view, "\n"), "\n")
			assert.LessOrEqual(t, len(lines), tc.height, "frame must fit terminal height")
			for _, line := range lines {
				assert.LessOrEqual(t, ansi.StringWidth(line), tc.width, "line must fit terminal width")
			}

			// First body line (after 2-line header) has Plan on left and Live Inspector on right.
			require.Greater(t, len(lines), 3)
			assert.Contains(t, lines[2], "│")
			assert.Contains(t, lines[2], "Live Inspector")

			assert.Contains(t, view, "2. ", "active task must stay visible")
			assert.Contains(t, view, "Work ", "the Stage bar must stay visible")
			assert.Contains(t, view, "COMPONENTS", "the components table must stay visible")
			assert.NotEmpty(t, dashboardRow(view, func(line string) bool {
				return strings.Contains(line, " worker ")
			}), "worker row must stay visible")
			assert.NotEmpty(t, verifyStripRow(view), "verify row must stay visible")
			assert.Empty(t, gateStripRow(view), "the duplicate gate row is gone")
			assert.NotContains(t, view, "── Event Log", "the Event Log waits behind the log key")

			m.Update(press('l', "l"))
			logged := plain(m.render())
			logLines := strings.Split(strings.TrimRight(logged, "\n"), "\n")
			assert.LessOrEqual(t, len(logLines), tc.height, "the log frame still fits the terminal")
			assert.Contains(t, logged, "── Event Log")
			assert.Contains(t, logged, "edit")
			assert.Contains(t, logged, "internal/tui/")
			assert.Contains(t, logged, ".go")
		})
	}
}

func TestDashboardOverviewModeInteractions(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	roles := testRoles()
	m := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       func() time.Time { return start },
	})
	m.width = 120
	m.height = 28
	m.runView = &runview.View{Usage: usageBreakdown()}
	m.apply(orchestrate.Event{
		Kind:      orchestrate.EventWorkerStarted,
		At:        start,
		Agent:     0,
		AgentRole: roles.Worker,
		State:     orchestrate.AgentWorking,
	})
	for i := range 50 {
		m.inspector(0).addEntry(inspectorEntry{
			at:   start,
			kind: entryTool,
			verb: "read",
			arg:  fmt.Sprintf("file-%02d.go", i),
		})
	}

	// 1-9 pins in place without leaving Overview Mode.
	m.Update(press('2', "2"))
	assert.Equal(t, viewOverview, m.view)
	assert.False(t, m.autoFollow)
	assert.Equal(t, 1, m.focusedAgent)
	assert.Contains(t, plain(m.render()), "[PINNED]")

	// f resumes auto-follow in Overview Mode.
	m.Update(press('f', "f"))
	assert.Equal(t, viewOverview, m.view)
	assert.True(t, m.autoFollow)
	assert.Contains(t, plain(m.render()), "★ following")

	// j/k scroll the right-hand Live Inspector in Overview Mode.
	for range 3 {
		m.Update(press('k', "k"))
	}
	assert.Equal(t, 3, m.inspector(0).scrollOffset)
	assert.Contains(t, plain(m.render()), "↑3")
	m.Update(press('j', "j"))
	assert.Equal(t, 2, m.inspector(0).scrollOffset)

	// l swaps the status body for the Event Log in Overview Mode.
	m.Update(press('l', "l"))
	assert.True(t, m.logPane)
	assert.Contains(t, plain(m.render()), "── Event Log")
	m.Update(press('l', "l"))
	assert.False(t, m.logPane)
	assert.NotContains(t, plain(m.render()), "── Event Log")

	// esc in Overview Mode resumes follow and resets scroll.
	m.Update(press('2', "2"))
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Equal(t, viewOverview, m.view)
	assert.True(t, m.autoFollow)
	assert.Equal(t, 0, m.inspector(0).scrollOffset)

	// v toggles Focus Mode and back.
	m.Update(press('v', "v"))
	assert.Equal(t, viewFocus, m.view)
	m.Update(press('v', "v"))
	assert.Equal(t, viewOverview, m.view)

	// <80x20 degrades to compact single-column layout.
	m.width = 79
	m.height = 30
	assert.True(t, m.compactViewport())
	assert.NotContains(t, plain(m.render()), "╭")
	m.width = 120
	m.height = 19
	assert.True(t, m.compactViewport())
	assert.NotContains(t, plain(m.render()), "╭")
}

func TestDashboardSemanticColorHierarchy(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
	roles := testRoles()
	donePhase := viewPhase(
		1,
		"Setup",
		runview.PhaseDone,
		orchestrate.Usage{CostUSD: 0.25, DurationMS: 30000, HasCost: true},
		runview.Task{
			Text:  "Finished task 1",
			Done:  true,
			Usage: orchestrate.Usage{CostUSD: 0.12, DurationMS: 15000, HasCost: true},
		},
		runview.Task{
			Text:  "Finished task 2",
			Done:  true,
			Usage: orchestrate.Usage{CostUSD: 0.13, DurationMS: 15000, HasCost: true},
		},
	)
	activePhase := viewPhase(
		2,
		"Execution",
		runview.PhaseActive,
		orchestrate.Usage{CostUSD: 0.10, DurationMS: 12000, HasCost: true},
		runview.Task{
			Text:  "Update `styles.go` for pills",
			Done:  true,
			Usage: orchestrate.Usage{CostUSD: 0.10, DurationMS: 12000, HasCost: true},
		},
		runview.Task{Text: "Implement active styling"},
	)
	view := viewOf(donePhase, activePhase)
	view.Final = &runview.FinalGate{
		Stage:     orchestrate.GateStageVerify,
		Round:     1,
		MaxRounds: 3,
		Checks: []orchestrate.CheckState{
			{Name: "test", State: orchestrate.CheckRunning},
		},
	}

	m := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "tui-master-detail",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       func() time.Time { return now },
	})
	m.width = 120
	m.height = 40
	m.phase = 2
	m.task = 2
	m.runView = view

	donePhaseLine := m.renderPhaseRow(donePhase, false, 90)
	assert.Contains(t, donePhaseLine, okStyle.Render("✓ "))
	assert.Contains(t, donePhaseLine, doneTextStyle.Render("P1  Setup"))
	assert.NotContains(t, donePhaseLine, okStyle.Render("P1  Setup"))

	activePhaseLine := m.renderPhaseRow(activePhase, true, 90)
	assert.Contains(t, activePhaseLine, labelStyle.Render("▾ "))
	assert.Contains(t, activePhaseLine, activeTextStyle.Render("P2  Execution"))

	doneTaskLine := m.renderDoneTaskFold(activePhase, 2)
	assert.Contains(t, doneTaskLine, doneTextStyle.Render("✓ 1 done · $0.10 · 12s"))

	activeTaskLine := m.renderPlanTask(activePhase, 2, 90)
	assert.Contains(t, activeTaskLine, labelStyle.Render("  2. "))
	assert.Contains(t, activeTaskLine, labelStyle.Render("Implement"))
	assert.Contains(t, activeTaskLine, labelStyle.Render(spinnerFrame(m.frame)+" working"))

	finalVerify := m.renderFinalGate(90)
	assert.Contains(t, finalVerify, labelStyle.Render("▸ "))
	assert.Contains(t, finalVerify, activeTextStyle.Render("Final gate  (verify Round 1/3)"))
	assert.Contains(t, finalVerify, warnStyle.Render(spinnerFrame(m.frame)+" verify"))
	assert.Contains(t, finalVerify, warnStyle.Render("["+spinnerFrame(m.frame)+" test]"))

	view.Final.Stage = orchestrate.GateStageApproved
	view.Final.Checks = nil
	finalApproved := m.renderFinalGate(90)
	assert.Contains(t, finalApproved, okStyle.Render("✓"))
	assert.Contains(t, finalApproved, doneTextStyle.Render(" approved"))
	assert.NotContains(t, finalApproved, okStyle.Render("✓ approved"))
}

func TestDashboardFooterPlainHints(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	m := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "tui-master-detail",
		Profile:   "careful",
		Roles:     roles,
		MaxRounds: 3,
		Now:       time.Now,
	})
	m.width = 120
	m.height = 30

	footer := m.renderFooter(120)
	plainFooter := plain(footer)
	assert.Contains(t, plainFooter, "ctrl+c quit")
	assert.Contains(t, plainFooter, "1-9 pin")
	assert.Contains(t, plainFooter, "v focus")
	assert.Contains(t, plainFooter, "l log")
	assert.Contains(t, plainFooter, "j/k scroll")
	assert.Contains(t, plainFooter, "f follow")

	m.view = viewFocus
	focusFooter := plain(m.renderFooter(120))
	assert.Contains(t, focusFooter, "esc overview")

	m.view = viewOverview
	m.opts.Roster = []orchestrate.PhaseLineup{roles.ForPhase(1, "Storage")}
	rosterFooter := plain(m.renderFooter(120))
	assert.Contains(t, rosterFooter, "ctrl+c quit")
	assert.Contains(t, rosterFooter, "agents follow the saved phase roster")
}

func TestAgentDoingSanitizesNoiseAndWorktreePaths(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	worktree := "/Users/dev/repo/.good-vibes/worktrees/tui-master-detail"
	m := newDashModel(DashboardOptions{
		Catalog: testCatalog(),
		Change:  "tui-master-detail",
		Profile: "careful",
		Roles:   roles,
		Now:     time.Now,
	})
	m.worktree = worktree
	m.agents[0].state = orchestrate.AgentWorking

	// NoteAction records path; noise NoteText and blank tokens must not overwrite it.
	m.apply(orchestrate.Event{
		Kind:      orchestrate.EventLog,
		Agent:     0,
		AgentRole: roles.Worker,
		Note:      harness.NoteAction,
		Log:       "EDIT " + worktree + "/internal/tui/inline.go",
	})
	for _, noise := range []string{"...", "*", "-", "   ", ""} {
		m.apply(orchestrate.Event{
			Kind:      orchestrate.EventLog,
			Agent:     0,
			AgentRole: roles.Worker,
			Note:      harness.NoteText,
			Log:       noise,
		})
	}
	m.apply(orchestrate.Event{
		Kind:      orchestrate.EventLog,
		Agent:     0,
		AgentRole: roles.Worker,
		Note:      harness.NoteAction,
		Log:       "   ",
	})
	assert.Equal(t, "EDIT "+worktree+"/internal/tui/inline.go", m.agents[0].doing)

	// Rendering strips the worktree root in both workerStepLine and finalGateWorkerLabel.
	step := plain(m.workerStepLine(m.agents[0]))
	assert.Equal(t, "Step: EDIT ./internal/tui/inline.go", step)
	assert.NotContains(t, step, worktree)

	gateLabel := m.finalGateWorkerLabel(orchestrate.GateStageFix)
	assert.Equal(t, "worker · EDIT ./internal/tui/inline.go", gateLabel)
	assert.NotContains(t, gateLabel, worktree)

	// Meaningful NoteText updates doing with trimmed text.
	m.apply(orchestrate.Event{
		Kind:      orchestrate.EventLog,
		Agent:     0,
		AgentRole: roles.Worker,
		Note:      harness.NoteText,
		Log:       "  verifying test suite  ",
	})
	assert.Equal(t, "verifying test suite", m.agents[0].doing)
}

func TestRoleFormCyclesCadenceOnOnePhaseStartScreen(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	roles.Cadence = config.CadenceChange
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		start:   testFinalStartPlan(t, roles, nil),
		brief: &implement.Brief{
			Phase:  change.Phase{Number: 1, Name: "Core"},
			Phases: []change.Phase{{Number: 1, Name: "Core"}},
		},
	})

	require.NotNil(t, form.draft)
	require.False(t, form.planning, "one-phase start without roster does not plan per phase")
	require.NotNil(t, form.final, "the final gate gives the form more than one lineup")
	require.Equal(t, orchestrate.FinalReviewersFromRun, form.final.ReviewersFrom)

	// Cycle cadence off "change" from the Launchpad.
	form.Update(press('c', "c"))

	assert.Equal(t, config.CadencePhase, form.roles.Cadence)
	assert.Nil(t, form.final, "leaving change cadence drops inherited final reviewers and turns off an empty gate")

	sel := submitSelection(t, form)
	assert.Equal(t, config.CadencePhase, sel.Roles.Cadence)
	assert.Nil(t, sel.Final)
}

func TestRoleFormApplyCatalogSyncsDraftAndPreservesProfile(t *testing.T) {
	t.Parallel()
	initialCatalog := Catalog{
		Harnesses: []HarnessChoice{
			{
				Name:      "claude",
				Installed: true,
				Models:    []ModelChoice{{Model: "sonnet"}},
			},
		},
	}
	missingRole := orchestrate.Role{Harness: "opencode", Model: "gpt-5"}
	roles := orchestrate.Roles{
		Worker:    missingRole,
		Reviewers: []orchestrate.Role{{Harness: "claude", Model: "sonnet"}},
		Cadence:   config.CadencePhase,
		MaxRounds: 2,
	}
	phases := []change.Phase{
		{Number: 1, Name: "First"},
		{Number: 2, Name: "Second"},
	}
	start := &orchestrate.StartPlan{
		Initial: 0,
		Choices: []orchestrate.StartChoice{
			{
				Style: orchestrate.StyleOrchestrated,
				Label: "Orchestrated",
				Roles: roles,
				Roster: []orchestrate.PhaseLineup{
					{
						Phase:     1,
						PhaseName: "First",
						Profile:   "fast",
						Worker:    missingRole,
						Reviewers: []orchestrate.Role{{Harness: "claude", Model: "sonnet"}},
						Cadence:   config.CadencePhase,
					},
					{
						Phase:     2,
						PhaseName: "Second",
						Profile:   "deep",
						Worker:    orchestrate.Role{Harness: "claude", Model: "sonnet"},
						Reviewers: []orchestrate.Role{{Harness: "claude", Model: "sonnet"}},
						Cadence:   config.CadencePhase,
					},
				},
			},
		},
	}

	form := newRoleForm(formOptions{
		catalog: initialCatalog,
		change:  "rate-limit-api",
		start:   start,
		brief: &implement.Brief{
			Phase:  phases[0],
			Phases: phases,
		},
	})

	refreshedCatalog := Catalog{
		Harnesses: []HarnessChoice{
			{
				Name:      "codex",
				Installed: true,
				Models:    []ModelChoice{{Model: "o3"}},
			},
		},
	}
	form.Update(catalogMsg{catalog: refreshedCatalog})

	sel := submitSelection(t, form)
	require.Len(t, sel.Roster, 2)
	assert.Equal(t, orchestrate.Role{Harness: "codex"}, sel.Roster[0].Worker)
	assert.Equal(t, "fast", sel.Roster[0].Profile, "background discovery keeps prefilled phase profile")
}

func TestRoleFormLaunchpadEditsMaxRoundsOnImplement(t *testing.T) {
	t.Parallel()
	start := groupedStart(1)
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		start:   start,
		brief:   groupedBrief(),
	})
	view := plain(form.View(120))
	assert.Contains(t, view, "Rounds")
	assert.Contains(t, view, "m rounds")

	model := &pickerModel{form: form, width: 120}
	model.Update(press('m', "m"))
	model.Update(press('m', "m"))
	model.Update(press('M', "M"))
	assert.Contains(t, plain(form.View(120)), "max 4 rounds")

	model.Update(press('s', "s"))
	require.NotNil(t, model.result)
	assert.Equal(t, 4, model.result.Roles.MaxRounds)
}

func TestRoleFormLaunchpadEditsMaxRoundsOnResume(t *testing.T) {
	t.Parallel()
	start := &orchestrate.StartPlan{Choices: groupedStart(1).Choices[2:]}
	roles := testRoles()
	roles.MaxRounds = 3
	final := &orchestrate.FinalLineup{
		Worker:    roles.Worker,
		Reviewers: roles.Reviewers,
		MaxRounds: 3,
	}
	plan := &orchestrate.ResumePlan{
		RunID: "run-1",
		Roles: roles,
		Final: final,
		Teams: 1,
	}
	form := newRoleForm(formOptions{
		catalog: testCatalog(),
		change:  "rate-limit-api",
		mode:    "orchestrated",
		start:   start,
		brief:   groupedBrief(),
		resume:  &ResumeInfo{ID: "run-1", Stage: StageFinalGate},
		plan:    plan,
	})
	assert.Equal(t, scopeFinal, form.scope)
	view := plain(form.View(120))
	assert.Contains(t, view, "Rounds")
	assert.Contains(t, view, "final gate")

	model := &pickerModel{form: form, width: 120}
	model.Update(press('m', "m"))
	model.Update(press('m', "m"))
	model.Update(press('s', "s"))
	require.NotNil(t, model.result)
	require.NotNil(t, model.result.Plan)
	require.NotNil(t, model.result.Plan.Final)
	assert.Equal(t, 5, model.result.Plan.Final.MaxRounds, "resuming at the final gate updates its round budget")
}

func TestRoleEditorShowsOpencodeWarningForNonDefaultModel(t *testing.T) {
	t.Parallel()
	catalog := Catalog{
		Harnesses: []HarnessChoice{
			{
				Name:         "opencode",
				Installed:    true,
				DefaultModel: "fireworks-ai/default-model",
				Models: []ModelChoice{
					{Label: "default-model", Model: "fireworks-ai/default-model"},
					{Label: "other-model", Model: "anthropic/claude-sonnet-4.5"},
				},
			},
		},
	}

	// (harness default) has no warning.
	editor := newRoleEditor(catalog, orchestrate.Role{Harness: "opencode"}, 0, 100)
	editor.focus = 1
	viewDefault := plain(editor.View(100))
	assert.NotContains(t, viewDefault, "opencode interactive ignores model selection")

	// Selecting opencode's actual configured default has no warning.
	editor.move(1)
	viewConfiguredDefault := plain(editor.View(100))
	assert.NotContains(t, viewConfiguredDefault, "opencode interactive ignores model selection")

	// Selecting any other model shows the warning and upstream issue link.
	editor.move(1)
	viewOther := plain(editor.View(100))
	assert.Contains(t, viewOther, "opencode interactive ignores model selection")
	assert.Contains(t, viewOther, "https://github.com/anomalyco/opencode/issues/56218")
	assert.Contains(t, viewOther, "fireworks-ai/default-model")
}

func TestDashboardEventLogWrapsWarningNotes(t *testing.T) {
	t.Parallel()
	m := newDashModel(DashboardOptions{Change: "rate-limit-api", Profile: "fast", Now: time.Now})
	m.pushNote(
		"gv",
		harness.NoteWarn,
		"warning: worker: opencode interactive ignores model selection — https://github.com/anomalyco/opencode/issues/56218",
	)
	out := plain(m.renderActivityLimit(80, 10))
	assert.Contains(t, out, "⚠ warning: worker:")
	assert.Contains(t, out, "https://github.com/anomalyco/opencode/issues/56218")
}

func TestDashboardStageBarTracksPipelineRoundAndStageTimer(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	clock := start
	roles := testRoles()
	view := viewOf(
		viewPhase(1, "Phase 1: Storage", runview.PhaseDone, orchestrate.Usage{},
			doneTask("Add the table", time.Minute, 0.10, true),
		),
		viewPhase(2, "Phase 2: API", runview.PhaseActive, orchestrate.Usage{},
			doneTask("Serve the row", time.Minute, 0.10, true),
			openTask("Read the reader"),
			openTask("Add the tests"),
		),
		viewPhase(3, "Phase 3: CLI", runview.PhaseQueued, orchestrate.Usage{},
			openTask("Wire the command"),
		),
	)
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Roles:     roles,
		MaxRounds: 3,
		Now:       func() time.Time { return clock },
	})
	model.apply(orchestrate.Event{Kind: orchestrate.EventTaskStarted, Phase: 2, Task: 2, Round: 1})
	feedDashboardView(model, view)

	clock = clock.Add(5 * time.Second)
	model.apply(orchestrate.Event{Kind: orchestrate.EventVerifyStarted})
	clock = clock.Add(17 * time.Second)

	wide := plain(model.renderStageBar(140))
	assert.Contains(t, wide, "Phase 2/3")
	assert.Contains(t, wide, "Task 2/3")
	assert.Contains(t, wide, "Work ✓")
	assert.Contains(t, wide, "Verify ⠋")
	assert.Contains(t, wide, "Review ○")
	assert.Contains(t, wide, "Round 1/3")
	assert.Contains(t, wide, "17s")

	narrow := plain(model.renderStageBar(72))
	assert.Contains(t, narrow, "P2/3")
	assert.Contains(t, narrow, "Verify")
	assert.Contains(t, narrow, "17s")
	assert.Contains(t, narrow, "R1/3")
	assert.NotContains(t, narrow, "→", "the narrow Stage bar drops the pipeline")
}

func TestDashboardVerifyTimerFreezesOnDone(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	clock := start
	model := newDashModel(DashboardOptions{
		Catalog: testCatalog(),
		Change:  "rate-limit-api",
		Roles:   testRoles(),
		Now:     func() time.Time { return clock },
	})
	model.apply(orchestrate.Event{Kind: orchestrate.EventTaskStarted, Phase: 1, Task: 1})
	clock = clock.Add(4 * time.Second)
	model.apply(orchestrate.Event{Kind: orchestrate.EventVerifyStarted})
	clock = clock.Add(21 * time.Second)

	elapsed, ok := model.verifyStageElapsed()
	require.True(t, ok)
	assert.Equal(t, 21*time.Second, elapsed)

	model.apply(orchestrate.Event{Kind: orchestrate.EventVerifyDone, Verify: "passed"})
	clock = clock.Add(30 * time.Second)
	frozen, ok := model.verifyStageElapsed()
	require.True(t, ok)
	assert.Equal(t, 21*time.Second, frozen, "the verify timer stops when verification ends")
	assert.Equal(t, 30*time.Second, model.stageElapsed(),
		"the stage timer restarts for the next stage")
}

func TestDashboardPlanFoldsConsecutivePhasesAndTasks(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	phase := func(number int, state runview.PhaseState, tasks ...runview.Task) runview.Phase {
		return viewPhase(
			number,
			fmt.Sprintf("Phase %d: Work %d", number, number),
			state,
			orchestrate.Usage{HasCost: true, CostUSD: 0.20, DurationMS: 60_000},
			tasks...,
		)
	}
	view := viewOf(
		phase(1, runview.PhaseDone, doneTask("One", time.Minute, 0.10, true), doneTask("Two", time.Minute, 0.10, true)),
		phase(2, runview.PhaseDone, doneTask("One", time.Minute, 0.10, true), doneTask("Two", time.Minute, 0.10, true)),
		phase(3, runview.PhaseDone, doneTask("One", time.Minute, 0.10, true), doneTask("Two", time.Minute, 0.10, true)),
		phase(4, runview.PhaseActive,
			doneTask("One", time.Minute, 0.10, true),
			doneTask("Two", time.Minute, 0.10, true),
			openTask("Third task with a long description that stays on one truncated line"),
		),
		phase(5, runview.PhaseQueued, openTask("One")),
		phase(6, runview.PhaseQueued, openTask("One")),
		phase(7, runview.PhaseQueued, openTask("One")),
	)
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Roles:     roles,
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.apply(orchestrate.Event{Kind: orchestrate.EventTaskStarted, Phase: 4, Task: 3})
	feedDashboardView(model, view)

	rendered := plain(model.renderPlan(120))
	assert.Contains(t, rendered, "✓ P1–P3  (6 tasks)", "done phases fold into one row")
	assert.Contains(t, rendered, "▾ P4  Work 4")
	assert.Contains(t, rendered, "✓ 1–2 done", "done tasks fold into one quiet line")
	assert.Contains(t, rendered, "3. Third task", "only the active task keeps a numbered row")
	assert.Contains(t, rendered, "○ P5–P7", "queued phases fold into one row")
	assert.NotContains(t, rendered, "P1  Work 1", "folded phases hide their own rows")
	for line := range strings.SplitSeq(rendered, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 120)
	}
}

func TestDashboardAlertBannerSurvivesTheEventLogPane(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	model := newDashModel(DashboardOptions{
		Catalog:   testCatalog(),
		Change:    "rate-limit-api",
		Roles:     roles,
		MaxRounds: 3,
		Now:       time.Now,
	})
	model.apply(orchestrate.Event{Kind: orchestrate.EventTaskStarted, Phase: 1, Task: 1})
	model.apply(orchestrate.Event{
		Kind:   orchestrate.EventLog,
		Detail: "worker",
		Note:   harness.NoteWarn,
		Log:    "verify output is stale",
	})
	assert.Equal(t, "verify output is stale", model.alertBanner)
	bar := plain(model.renderStageBlock(100))
	assert.Contains(t, bar, "⚠ verify output is stale")

	model.apply(orchestrate.Event{Kind: orchestrate.EventApproved})
	assert.Empty(t, model.alertBanner, "approval clears the warning it resolved")

	model.applyView(viewMsg{view: &runview.View{
		Forecast: &runview.Forecast{BaseTip: "main", Conflicts: []string{"docs/a.md"}},
	}})
	assert.Contains(t, model.alertBanner, "conflicts with the base branch",
		"a conflict forecast reaches the primary view")
	assert.Contains(t, plain(model.renderStageBlock(100)), "⚠ conflicts with the base branch")

	model.logPane = true
	logged := plain(model.render())
	assert.Contains(t, logged, "── Event Log")
	assert.Contains(t, logged, "⚠ conflicts with the base branch",
		"the alert strip stays visible above the Event Log")
}

func TestDashboardFramesShowStageBarAndFoldedPlan(t *testing.T) {
	t.Parallel()
	roles := testRoles()
	setup := func(width, height int) *dashModel {
		model := newDashModel(DashboardOptions{
			Catalog:      testCatalog(),
			Change:       "rate-limit-api",
			Roles:        roles,
			MaxRounds:    3,
			HostedAgents: true,
			Now:          time.Now,
		})
		model.width = width
		model.height = height
		model.apply(orchestrate.Event{Kind: orchestrate.EventTaskStarted, Phase: 2, Task: 2, Round: 1})
		feedDashboardView(model, viewOf(
			viewPhase(1, "Phase 1: Storage", runview.PhaseDone, orchestrate.Usage{},
				doneTask("Add the table", time.Minute, 0.10, true),
			),
			viewPhase(2, "Phase 2: API", runview.PhaseActive, orchestrate.Usage{},
				doneTask("Serve the row", time.Minute, 0.10, true),
				openTask("Read the reader"),
			),
		))
		return model
	}

	hosted := setup(140, 40)
	view := plain(hosted.render())
	lines := strings.Split(strings.TrimRight(view, "\n"), "\n")
	require.Greater(t, len(lines), 3)
	assert.Contains(t, lines[2], "Phase 2/2", "the Stage bar sits directly under the header")
	assert.Contains(t, view, "Task 2/2")
	assert.Contains(t, view, "→ Verify", "a wide hosted Stage bar keeps the pipeline")
	assert.Contains(t, view, "Round 1/3")
	assert.Contains(t, view, "✓ 1 done")
	assert.Contains(t, view, "2. Read the reader")
	for _, line := range lines {
		assert.LessOrEqual(t, ansi.StringWidth(line), 140)
	}
	assert.LessOrEqual(t, len(lines), 40)

	compact := setup(72, 18)
	compactView := plain(compact.render())
	compactLines := strings.Split(strings.TrimRight(compactView, "\n"), "\n")
	assert.Contains(t, compactView, "P2/2")
	assert.Contains(t, compactView, "R1/3")
	assert.NotContains(t, compactView, "→", "a compact Stage bar drops the pipeline")
	for _, line := range compactLines {
		assert.LessOrEqual(t, ansi.StringWidth(line), 72)
	}
	assert.LessOrEqual(t, len(compactLines), 18, "the compact frame keeps its height budget")
}

// statsTestModel builds a hosted run at the given size with a full usage
// breakdown, so the Cost & Stats band has totals, roles, a time ledger, and
// models to draw.
func statsTestModel(width, height int) *dashModel {
	model := hostedTestModel(width, height)
	model.runView.Usage = usageWithLedger()
	return model
}

func TestDashboardStatsTotalsRolesStageAndModels(t *testing.T) {
	t.Parallel()
	model := statsTestModel(140, 40)

	stats := plain(model.renderStats(60, 40))
	assert.Contains(t, stats, "COST & STATS")
	assert.Contains(t, stats, "$0.42")
	assert.Contains(t, stats, "16m0s", "the totals carry the run's active duration")
	assert.Contains(t, stats, "Tokens & Cost")
	assert.Contains(t, stats, "55k")
	assert.Contains(t, stats, "945k")
	assert.Contains(t, stats, "12k")
	assert.Contains(t, stats, "cache hit 94%")

	assert.Contains(t, stats, "By Role")
	role := dashboardLine(stats, "worker")
	require.NotEmpty(t, role)
	assert.Contains(t, role, "10m0s")
	assert.Contains(t, role, "$0.30")
	assert.Contains(t, role, "71%", "the worker's share of spend")
	assert.Contains(t, role, "█", "the role row carries a cost bar")
	reviewer := dashboardLine(stats, "reviewer-1")
	require.NotEmpty(t, reviewer)
	assert.Contains(t, reviewer, "29%")
	assert.Less(t, strings.Index(stats, "worker"), strings.Index(stats, "reviewer-1"),
		"the worker leads the By Role table")

	assert.Contains(t, stats, "By Stage")
	assert.Contains(t, stats, "Worker model")
	assert.Contains(t, stats, "6m0s")
	assert.Contains(t, stats, "38%")
	assert.Contains(t, stats, "Verify checks")
	assert.Contains(t, stats, "Review")

	assert.Contains(t, stats, "By Model")
	assert.Less(t, strings.Index(stats, "claude-opus-4"), strings.Index(stats, "claude-sonnet-4-5"),
		"models stay in spend order")
	opus := dashboardLine(stats, "claude-opus-4")
	require.NotEmpty(t, opus)
	assert.Contains(t, opus, "910k")
	assert.Contains(t, opus, "$0.30")

	for line := range strings.SplitSeq(stats, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 60, "stats fit their column")
	}
}

func TestDashboardStatsShedsTablesUnderTightBudgets(t *testing.T) {
	t.Parallel()
	model := statsTestModel(140, 40)

	assert.Empty(t, model.renderStats(60, 0), "no budget draws nothing")
	assert.NotContains(t, plain(model.renderStats(60, 2)), "COST & STATS",
		"a tiny budget spends its rows on the totals instead of the header")
	assert.Contains(t, plain(model.renderStats(60, 2)), "$0.42")

	roles := plain(model.renderStats(60, 10))
	assert.Contains(t, roles, "Tokens & Cost")
	assert.Contains(t, roles, "By Role")
	assert.Contains(t, roles, "reviewer-1")
	assert.NotContains(t, roles, "By Stage", "the stage table waits for more room")

	stage := plain(model.renderStats(60, 17))
	assert.Contains(t, stage, "By Stage")
	assert.NotContains(t, stage, "By Model", "the model table sheds before the stage table")

	full := plain(model.renderStats(60, 21))
	assert.Contains(t, full, "By Stage")
	assert.Contains(t, full, "By Model")
}

func TestDashboardStatsHideWithoutUsage(t *testing.T) {
	t.Parallel()
	model := hostedTestModel(140, 40)
	assert.Empty(t, model.renderStats(60, 20), "a run with no usage has no stats band")
	assert.Empty(t, model.renderCompactStats(72))

	model.runView = nil
	assert.Empty(t, model.renderStats(60, 20))
}

func TestDashboardStatsModelNamesDropProviderPaths(t *testing.T) {
	t.Parallel()
	model := hostedTestModel(140, 40)
	model.runView.Usage = orchestrate.Usage{
		InputTokens: 10_000,
		CostUSD:     0.10,
		HasCost:     true,
		Models: map[string]orchestrate.Usage{
			"fireworks-ai/accounts/fireworks/models/glm-5p3": {
				InputTokens: 10_000, CostUSD: 0.10, HasCost: true,
			},
		},
	}

	stats := plain(model.renderStats(60, 20))
	assert.Contains(t, stats, "fireworks-ai/glm-5p3", "the provider and model stay, the router path noise goes")
	assert.NotContains(t, stats, "accounts/fireworks/models")
}

func TestDashboardResponsiveHostedLayouts(t *testing.T) {
	t.Parallel()

	t.Run("wide splits status and stats", func(t *testing.T) {
		t.Parallel()
		model := statsTestModel(140, 40)
		view := plain(model.render())

		statsLine := dashboardLine(view, "COST & STATS")
		require.NotEmpty(t, statsLine)
		assert.Equal(
			t,
			140,
			ansi.StringWidth(statsLine),
			"the wide layout fills the terminal past the old 96-column cap",
		)
		assert.Greater(t, strings.Index(statsLine, "COST & STATS"), 60, "stats take the right column")
		assert.Contains(t, statsLine, "│", "a rule separates status from stats")

		stageLine := dashboardLine(view, "Phase 1/2")
		require.NotEmpty(t, stageLine)
		assert.Equal(t, 140, ansi.StringWidth(stageLine), "the Stage bar spans the whole frame")
		assert.Contains(t, stageLine, "Approve", "the full-width Stage bar keeps the whole pipeline")

		components := dashboardLine(view, "COMPONENTS")
		require.NotEmpty(t, components)
		assert.Contains(t, components, "│", "status keeps the left column")

		assert.Contains(t, view, "Phase 1: Storage")
		assert.Contains(t, view, "By Role")
		assert.Contains(t, view, "By Stage")
		assert.Contains(t, view, "By Model")
		assert.NotContains(t, view, "Live Inspector")

		lines := strings.Split(view, "\n")
		assert.LessOrEqual(t, len(lines), 40)
		for _, line := range lines {
			assert.LessOrEqual(t, ansi.StringWidth(line), 140)
		}
	})

	t.Run("medium stacks full-width single column", func(t *testing.T) {
		t.Parallel()
		model := statsTestModel(100, 36)
		view := plain(model.render())

		statsLine := dashboardLine(view, "COST & STATS")
		require.NotEmpty(t, statsLine)
		assert.Equal(t, 100, ansi.StringWidth(statsLine), "the medium layout uses all 100 columns")
		assert.Equal(t, 0, strings.Index(statsLine, "──"), "stats sit in the single column, not a right pane")
		assert.NotContains(t, statsLine, "│", "no column divider in the medium layout")

		assert.Contains(t, view, "Phase 1: Storage")
		assert.Contains(t, view, "Tokens & Cost")
		assert.Contains(t, view, "By Role")
		assert.NotContains(t, view, "Live Inspector")

		lines := strings.Split(view, "\n")
		assert.LessOrEqual(t, len(lines), 36)
		for _, line := range lines {
			assert.LessOrEqual(t, ansi.StringWidth(line), 100)
		}
	})

	t.Run("compact keeps a one-line summary", func(t *testing.T) {
		t.Parallel()
		model := statsTestModel(72, 18)
		require.True(t, model.compactViewport())
		view := plain(model.render())

		statsLine := dashboardLine(view, "cached")
		require.NotEmpty(t, statsLine)
		assert.Contains(t, statsLine, "$0.42")
		assert.Contains(t, statsLine, "16m0s")
		assert.Contains(t, statsLine, "940k cached (94%)")
		assert.NotContains(t, view, "By Role", "the compact frame keeps only the summary")

		lines := strings.Split(view, "\n")
		assert.LessOrEqual(t, len(lines), 18)
		for _, line := range lines {
			assert.LessOrEqual(t, ansi.StringWidth(line), 72)
		}
	})

	t.Run("breakpoints switch at 120 columns", func(t *testing.T) {
		t.Parallel()
		wide := statsTestModel(120, 36)
		wideLine := dashboardLine(plain(wide.render()), "COST & STATS")
		require.NotEmpty(t, wideLine)
		assert.Greater(t, strings.Index(wideLine, "COST & STATS"), 60, "120 columns splits into two columns")

		medium := statsTestModel(119, 36)
		mediumLine := dashboardLine(plain(medium.render()), "COST & STATS")
		require.NotEmpty(t, mediumLine)
		assert.Equal(t, 0, strings.Index(mediumLine, "──"), "119 columns stacks one full-width column")
	})
}

func TestDashboardOverviewStatsBand(t *testing.T) {
	t.Parallel()
	model := statsTestModel(120, 36)
	model.opts.HostedAgents = false

	view := plain(model.render())
	statsLine := dashboardLine(view, "COST & STATS")
	require.NotEmpty(t, statsLine)
	assert.Contains(t, statsLine, "│", "headless Overview draws stats in the left pane beside the inspector")
	assert.NotContains(t, statsLine, "Live Inspector")
	assert.Contains(t, view, "Live Inspector", "the inspector keeps its full-height right pane")
	assert.Contains(t, view, "By Role")

	lines := strings.Split(view, "\n")
	assert.LessOrEqual(t, len(lines), 36)
	for _, line := range lines {
		assert.LessOrEqual(t, ansi.StringWidth(line), 120)
	}
}

func TestDashboardNowBlockShowsActionActivityTouchedAndVerify(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 7, 14, 0, 0, 0, time.UTC)
	clock := start
	roles := testRoles()
	model := newDashModel(DashboardOptions{
		Catalog:      testCatalog(),
		Change:       "human-led-planning",
		Profile:      "careful",
		Roles:        roles,
		MaxRounds:    3,
		HostedAgents: true,
		Now:          func() time.Time { return clock },
	})
	model.width = 120
	model.height = 40
	model.apply(orchestrate.Event{Kind: orchestrate.EventTaskStarted, Phase: 1, Task: 2, Roles: roles})
	model.apply(orchestrate.Event{Kind: orchestrate.EventWorkerStarted, Agent: 0, AgentRole: roles.Worker})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventLog,
		Agent:     0,
		AgentRole: roles.Worker,
		Note:      harness.NoteAction,
		Log:       "edit internal/docshape/sections.go",
		At:        clock,
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventLog,
		Agent:     0,
		AgentRole: roles.Worker,
		Note:      harness.NoteAction,
		Log:       "read internal/docshape/template.go",
		At:        clock,
	})
	model.apply(orchestrate.Event{
		Kind:      orchestrate.EventLog,
		Agent:     0,
		AgentRole: roles.Worker,
		Note:      harness.NoteAction,
		Log:       "run go test ./internal/docshape/...",
		At:        clock,
	})
	clock = clock.Add(14 * time.Second)

	nowBlock := plain(model.renderNow(70, 5))
	assert.Contains(t, nowBlock, "── NOW")
	assert.Contains(t, nowBlock, "Action")
	assert.Contains(t, nowBlock, "run go test ./internal/docshape/... (14s)")
	assert.Contains(t, nowBlock, "Activity")
	assert.Contains(t, nowBlock, "turn 1 · 3 tools (1 edit · 1 cmd · 1 read)")
	assert.Contains(t, nowBlock, "Touched")
	assert.Contains(t, nowBlock, "1 file edited")

	// Verify stage swaps NOW to the running check and pass count.
	model.apply(orchestrate.Event{Kind: orchestrate.EventVerifyStarted})
	model.apply(orchestrate.Event{
		Kind: orchestrate.EventCheck,
		Checks: []orchestrate.CheckState{
			{Name: "lint", State: orchestrate.CheckPassed},
			{
				Name:      "test",
				State:     orchestrate.CheckRunning,
				StartedAt: clock.Add(-5 * time.Second).Format(time.RFC3339),
			},
		},
	})
	verifyNow := plain(model.renderNow(70, 5))
	assert.Contains(t, verifyNow, "verify")
	assert.Contains(t, verifyNow, "running test")
	assert.Contains(t, verifyNow, "1/2 checks passed")
}

func TestDashboardStatsTokenCostBreakdownAndCacheSavings(t *testing.T) {
	t.Parallel()
	prices := pricing.New(map[string]map[string]pricing.Price{
		"anthropic": {
			"claude-sonnet-4-5": {Input: 3.0, Output: 15.0, CacheRead: 0.30, CacheWrite: 3.75},
		},
	})
	model := statsTestModel(140, 40)
	model.opts.Catalog = model.opts.Catalog.WithPrices(prices)
	model.runView.Usage = orchestrate.Usage{
		DurationMS:      int64((9*time.Minute + 42*time.Second) / time.Millisecond),
		InputTokens:     1_000_000,
		CacheReadTokens: 900_000,
		OutputTokens:    20_000,
		CostUSD:         0.87,
		HasCost:         true,
		Models: map[string]orchestrate.Usage{
			"anthropic/claude-sonnet-4-5": {
				InputTokens:     1_000_000,
				CacheReadTokens: 900_000,
				OutputTokens:    20_000,
				CostUSD:         0.87,
				HasCost:         true,
			},
		},
	}

	stats := plain(model.renderStats(60, 40))
	assert.Contains(t, stats, "Tokens & Cost")
	inputLine := dashboardLine(stats, "Input")
	cachedLine := dashboardLine(stats, "Cached")
	outputLine := dashboardLine(stats, "Output")
	assert.Contains(t, inputLine, "$0.30")
	assert.Contains(t, cachedLine, "$0.27")
	assert.Contains(t, outputLine, "$0.30")
	assert.Contains(t, stats, "cache hit 90% · est. saved ~$2.43")
}

func TestDashboardStatsByPhaseAndCostBars(t *testing.T) {
	t.Parallel()
	model := statsTestModel(140, 40)
	model.runView.Phases = []runview.Phase{
		viewPhase(1, "Phase 1: Storage", runview.PhaseDone, viewUsage(6*time.Minute, 0.30),
			doneTask("Table", 6*time.Minute, 0.30, true),
		),
		viewPhase(2, "Phase 2: API", runview.PhaseActive, viewUsage(2*time.Minute, 0.12),
			openTask("Handler"),
		),
		viewPhase(3, "Phase 3: Docs", runview.PhaseQueued, orchestrate.Usage{},
			openTask("Guide"),
		),
	}
	model.runView.Final = &runview.FinalGate{}

	stats := plain(model.renderStats(60, 40))
	assert.Contains(t, stats, "By Phase")
	p1 := dashboardLine(stats, "P1 Storage")
	p2 := dashboardLine(stats, "P2 API")
	assert.Contains(t, p1, "6m0s")
	assert.Contains(t, p1, "$0.30")
	assert.Contains(t, p1, "█")
	assert.Contains(t, p2, "2m0s")
	assert.Contains(t, p2, "$0.12")
	assert.Contains(t, stats, "P3 Docs")
	assert.Contains(t, stats, "Final gate")
}

func TestDashboardStatsToggleKeyInHostedAndCompact(t *testing.T) {
	t.Parallel()
	model := statsTestModel(72, 18)
	require.True(t, model.compactViewport())

	_, _ = model.handleKey("s")
	require.True(t, model.statsPane, "s opens the full stats view")
	view := plain(model.render())
	assert.Contains(t, view, "COST & STATS")
	assert.Contains(t, view, "s status", "footer flips to return to status")

	_, _ = model.handleKey("l")
	assert.True(t, model.logPane)
	assert.False(t, model.statsPane, "opening log clears statsPane")

	_, _ = model.handleKey("s")
	assert.True(t, model.statsPane)
	assert.False(t, model.logPane, "opening stats clears logPane")

	_, _ = model.handleKey("esc")
	assert.False(t, model.statsPane, "esc closes statsPane")
}

func TestDashboardVerifyMarksStaleChecksAndWrapsLongLine(t *testing.T) {
	t.Parallel()
	model := hostedTestModel(100, 30)
	model.stage = stageWorker
	model.verify = ""
	model.checksLive = false
	model.checks = []orchestrate.CheckState{
		{Name: "gv-fix", State: orchestrate.CheckPassed},
		{Name: "lint", State: orchestrate.CheckPassed, DurationMS: 1000},
		{Name: "markdown", State: orchestrate.CheckPassed},
		{Name: "test", State: orchestrate.CheckPassed, DurationMS: 111_000},
	}

	row, tail := model.renderVerifyComponent(60, 10)
	assert.Contains(t, plain(row), "last: 4/4 checks", "stale checks from an earlier task are labeled")
	require.NotEmpty(t, tail, "a long check list wraps onto a continuation line instead of truncating")
	assert.Contains(t, plain(tail[0]), "test")
}
