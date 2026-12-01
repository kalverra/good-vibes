package implement_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/implement"
)

const designText = `# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count requests per key.

## Verification

Run integration tests against Redis and simulate key contention.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Storage

- [x] Add the rate_limits table
- [x] Docs: update docs/reference/schema.md

### Phase 2: API

- [ ] Add the limit middleware
- [ ] Test the limit middleware
- [ ] Docs: none (internal only)
`

func proposalText(status change.Status) string {
	return fmt.Sprintf(`---
slug: rate-limit-api
status: %s
created: 2026-10-28
---
# Rate limit the API

## Context

Clients hammer the API. One client can starve everyone else.

## Goals and non-goals

Prevent starvation and set per-key limits. Non-goal: cross-region replication.

## Decision

Add per-key limits.
`, status)
}

// fixture creates one change with an optional design.
func fixture(t *testing.T, status change.Status, design string) (*change.Store, *change.Change) {
	t.Helper()
	store := change.NewStore(t.TempDir())
	c, err := store.Create("rate-limit-api", []byte(proposalText(status)))
	require.NoError(t, err)
	if design != "" {
		require.NoError(t, fsx.WriteFile(c.DesignPath(), []byte(design)))
	}
	return store, c
}

func defaultConfig() config.Config {
	return config.Config{DefaultHarness: "claude"}
}

func TestPrepareBuildsPromptForNextPhase(t *testing.T) {
	t.Parallel()
	store, c := fixture(t, change.StatusDesigned, designText)
	handoffPath := filepath.Join(c.HandoffsDir(), "phase-1.md")
	require.NoError(t, fsx.WriteFile(handoffPath, []byte("# Phase 1 handoff\n\nStorage landed.\n")))

	plan, err := implement.Prepare(store, defaultConfig(), "rate-limit-api", "")
	require.NoError(t, err)

	assert.Equal(t, "Phase 2: API", plan.Phase.Name)
	assert.Equal(t, 2, plan.Phase.Number)
	assert.Equal(t, "claude", plan.Harness)
	assert.Contains(t, plan.Prompt, "Implement phase 2 of the change")
	assert.Contains(t, plan.Prompt, "Add the limit middleware")
	assert.Contains(t, plan.Prompt, "- [x] Add the rate_limits table")
	assert.Contains(t, plan.Prompt, "changes/rate-limit-api/handoffs/phase-2.md")
	assert.Contains(t, plan.Prompt, "good-vibes check rate-limit-api")
	assert.Contains(t, plan.Prompt, "## Proposal")
	assert.Contains(t, plan.Prompt, "Clients hammer the API.")
	assert.Contains(t, plan.Prompt, "Traffic is uneven.")
	assert.Contains(t, plan.Prompt, "Storage landed.")
	assert.Contains(t, plan.Prompt, "phase-1.md")
}

func TestPrepareFirstPhaseWithoutHandoff(t *testing.T) {
	t.Parallel()
	openDesign := strings.Replace(designText, "- [x] Add the rate_limits table", "- [ ] Add the rate_limits table", 1)
	store, _ := fixture(t, change.StatusDesigned, openDesign)

	plan, err := implement.Prepare(store, defaultConfig(), "rate-limit-api", "")
	require.NoError(t, err)

	assert.Equal(t, "Phase 1: Storage", plan.Phase.Name)
	assert.Contains(t, plan.Prompt, "None. This is the first session for this change.")
	assert.Contains(t, plan.Prompt, "changes/rate-limit-api/handoffs/phase-1.md")
	assert.NotContains(t, plan.Prompt, "Latest handoff\n\nFrom")
}

func TestInspectReturnsNextPhase(t *testing.T) {
	t.Parallel()
	store, c := fixture(t, change.StatusDesigned, designText)
	handoffPath := filepath.Join(c.HandoffsDir(), "phase-1.md")
	require.NoError(t, fsx.WriteFile(handoffPath, []byte("# Phase 1 handoff\n\nStorage landed.\n")))

	brief, err := implement.Inspect(store, defaultConfig(), "rate-limit-api")
	require.NoError(t, err)

	assert.Equal(t, "rate-limit-api", brief.Change.Slug)
	assert.Equal(t, "Phase 2: API", brief.Phase.Name)
	assert.Equal(t, 2, brief.Phase.Number)
	require.NotNil(t, brief.Todo(), "the brief keeps the TODO it parsed")
	require.Len(t, brief.Todo().Phases, 2)
	assert.Equal(t, "Add the rate_limits table", brief.Todo().Phases[0].Tasks[0].Text)
	assert.Equal(t, change.Ratings{}, brief.Ratings)
	require.Len(t, brief.Phase.Tasks, 3)
	assert.Equal(t, "Add the limit middleware", brief.Next.Text)
	assert.False(t, brief.Next.Done)
	assert.Equal(t, 2, brief.Done)
	assert.Equal(t, 5, brief.Total)
	require.NotNil(t, brief.Handoff)
	assert.Equal(t, "phase-1.md", brief.Handoff.Name)
	assert.Contains(t, brief.Handoff.Body, "Storage landed.")
	require.Len(t, brief.Phases, 1, "the done phase is not part of the run")
	assert.Equal(t, 2, brief.Phases[0].Number)

	brief.Focus(1, 2)
	assert.Equal(t, "Phase 1: Storage", brief.Phase.Name)
	assert.Equal(t, "Docs: update docs/reference/schema.md", brief.Next.Text)
	require.Len(t, brief.Phases, 2, "a focus on an earlier phase restores it")
	assert.Equal(t, 1, brief.Phases[0].Number)
	assert.Equal(t, 2, brief.Phases[1].Number)

	brief.Focus(99, 1)
	assert.Equal(t, "Phase 1: Storage", brief.Phase.Name, "a missing phase leaves the brief alone")
	require.Len(t, brief.Phases, 2, "a missing phase leaves the phases alone")
}

func TestInspectRefusesDone(t *testing.T) {
	t.Parallel()
	design := "# Design\n\n## TODO\n\n### Phase 1: One\n- [x] task\n- [x] Docs: none (n/a)\n"
	store, _ := fixture(t, change.StatusDesigned, design)

	brief, err := implement.Inspect(store, defaultConfig(), "rate-limit-api")
	require.Error(t, err)
	assert.Nil(t, brief)
	assert.Contains(t, err.Error(), "all tasks in")
	assert.Contains(t, err.Error(), "good-vibes done")
}

func TestInspectRefusesOpenReviews(t *testing.T) {
	t.Parallel()
	design := "# Design\n\n## TODO\n\n### Phase 1: One\n- [x] task\n- [x] Docs: none (n/a)\n\n" +
		"## Reviews\n\n- [x] Phase 1 review: codex\n- [ ] Final review: claude@sonnet\n"
	store, _ := fixture(t, change.StatusImplementing, design)

	brief, err := implement.Inspect(store, defaultConfig(), "rate-limit-api")
	require.Error(t, err)
	assert.Nil(t, brief)
	assert.Contains(t, err.Error(), "1 of 2 reviews remain open")
	assert.Contains(t, err.Error(), "Final review: claude@sonnet")
	assert.Contains(t, err.Error(), "--resume")
	assert.NotContains(t, err.Error(), "good-vibes done")

	plan, err := implement.Prepare(store, defaultConfig(), "rate-limit-api", "")
	require.Error(t, err)
	assert.Nil(t, plan)
	assert.NotContains(t, err.Error(), "good-vibes done")

	passedDesign := "# Design\n\n## TODO\n\n### Phase 1: One\n- [x] task\n- [x] Docs: none (n/a)\n\n" +
		"## Reviews\n\n- [x] Phase 1 review: codex\n- [x] Final review: claude@sonnet\n"
	passedStore, _ := fixture(t, change.StatusImplementing, passedDesign)
	_, err = implement.Inspect(passedStore, defaultConfig(), "rate-limit-api")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "good-vibes done rate-limit-api")
}

func TestInspectRefusesInvalidDesign(t *testing.T) {
	t.Parallel()
	store, _ := fixture(t, change.StatusProposed, designText)

	brief, err := implement.Inspect(store, defaultConfig(), "rate-limit-api")
	require.Error(t, err)
	assert.Nil(t, brief)
	assert.Contains(t, err.Error(), "run `good-vibes design rate-limit-api`")
}

func TestInspectResumeAllTasksDone(t *testing.T) {
	t.Parallel()
	doneDesign := strings.ReplaceAll(designText, "- [ ] ", "- [x] ")
	store, c := fixture(t, change.StatusImplementing, doneDesign)
	handoffPath := filepath.Join(c.HandoffsDir(), "phase-2.md")
	require.NoError(t, fsx.WriteFile(handoffPath, []byte("# Phase 2 handoff\n\nAPI landed.\n")))

	// Strict Inspect still refuses when every task is ticked.
	_, err := implement.Inspect(store, defaultConfig(), "rate-limit-api")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "all tasks in")

	brief, err := implement.InspectResume(store, defaultConfig(), "rate-limit-api")
	require.NoError(t, err)
	assert.Equal(t, 5, brief.Done)
	assert.Equal(t, 5, brief.Total)
	assert.Equal(t, brief.Total, brief.Done)
	assert.Equal(t, change.Task{}, brief.Next)
	assert.Equal(t, 2, brief.Phase.Number)
	assert.Equal(t, "Phase 2: API", brief.Phase.Name)
	require.Len(t, brief.Phases, 2)
	assert.Equal(t, 1, brief.Phases[0].Number)
	assert.Equal(t, 2, brief.Phases[1].Number)
	require.NotNil(t, brief.Handoff)
	assert.Equal(t, "phase-2.md", brief.Handoff.Name)

	// Focusing past the last phase keeps the last phase and non-empty Phases.
	brief.Focus(99, 1)
	assert.Equal(t, 2, brief.Phase.Number)
	assert.Equal(t, change.Task{}, brief.Next)
	require.Len(t, brief.Phases, 2)

	// Focusing on an earlier phase/task works, and an out-of-range task clears Next.
	brief.Focus(1, 2)
	assert.Equal(t, 1, brief.Phase.Number)
	assert.Equal(t, "Docs: update docs/reference/schema.md", brief.Next.Text)
	require.Len(t, brief.Phases, 2)

	brief.Focus(2, 99)
	assert.Equal(t, 2, brief.Phase.Number)
	assert.Equal(t, change.Task{}, brief.Next)
	require.Len(t, brief.Phases, 1)
}

func TestInspectResumeOpenTasksAndInvalid(t *testing.T) {
	t.Parallel()
	store, _ := fixture(t, change.StatusImplementing, designText)
	brief, err := implement.InspectResume(store, defaultConfig(), "rate-limit-api")
	require.NoError(t, err)
	assert.Equal(t, 2, brief.Phase.Number)
	assert.Equal(t, "Add the limit middleware", brief.Next.Text)
	assert.Equal(t, 2, brief.Done)
	assert.Equal(t, 5, brief.Total)

	proposedStore, _ := fixture(t, change.StatusProposed, designText)
	_, err = implement.InspectResume(proposedStore, defaultConfig(), "rate-limit-api")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "run `good-vibes design rate-limit-api`")
}

func TestPrepareHarnessName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		flag    string
		config  string
		want    string
		wantErr string
	}{
		{name: "flag wins", flag: "codex", config: "claude", want: "codex"},
		{name: "config default", config: "claude", want: "claude"},
		{name: "nothing selected", wantErr: "no harness selected"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store, _ := fixture(t, change.StatusDesigned, designText)
			cfg := config.Config{DefaultHarness: tt.config}

			plan, err := implement.Prepare(store, cfg, "rate-limit-api", tt.flag)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, plan.Harness)
		})
	}
}

func TestPrepareRefusals(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		status  change.Status
		design  string
		cfg     config.Config
		wantErr string
	}{
		{
			name:    "missing design",
			status:  change.StatusDesigned,
			wantErr: "has no design",
		},
		{
			name:    "proposed",
			status:  change.StatusProposed,
			design:  designText,
			wantErr: "run `good-vibes design rate-limit-api`",
		},
		{
			name:    "rejected",
			status:  change.StatusRejected,
			design:  designText,
			wantErr: "is rejected",
		},
		{
			name:    "done",
			status:  change.StatusDone,
			design:  designText,
			wantErr: "is done",
		},
		{
			name:    "no open tasks",
			status:  change.StatusDesigned,
			design:  "# Design\n\n## TODO\n\n### Phase 1: One\n- [x] task\n- [x] Docs: none (n/a)\n",
			wantErr: "all tasks in",
		},
		{
			name:    "todo grammar",
			status:  change.StatusDesigned,
			design:  "# Design\n\n## TODO\n\n### Phase 1: Empty\n",
			wantErr: "TODO grammar",
		},
		{
			name:    "missing TODO section",
			status:  change.StatusDesigned,
			design:  "# Design\n\n## Context\n\nText.\n",
			wantErr: "TODO",
		},
		{
			name:    "unaccepted with gate on",
			status:  change.StatusAccepted,
			design:  designText,
			cfg:     config.Config{DefaultHarness: "claude", Flow: config.FlowConfig{RequireAccept: true}},
			wantErr: "incomplete acceptance",
		},
		{
			name:    "done with gate on",
			status:  change.StatusDone,
			design:  designText,
			cfg:     config.Config{DefaultHarness: "claude", Flow: config.FlowConfig{RequireAccept: true}},
			wantErr: "is done",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store, _ := fixture(t, tt.status, tt.design)
			cfg := tt.cfg
			if cfg.DefaultHarness == "" {
				cfg = defaultConfig()
			}

			plan, err := implement.Prepare(store, cfg, "rate-limit-api", "")
			require.Error(t, err)
			assert.Nil(t, plan)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestMarkStarted(t *testing.T) {
	t.Parallel()
	store, c := fixture(t, change.StatusDesigned, designText)
	plan, err := implement.Prepare(store, defaultConfig(), "rate-limit-api", "")
	require.NoError(t, err)

	require.NoError(t, plan.MarkStarted())
	require.NoError(t, plan.MarkStarted())

	proposal, err := c.LoadProposal()
	require.NoError(t, err)
	assert.Equal(t, change.StatusImplementing, proposal.Meta.Status)

	// A second run starts from the same phase and accepts the new status.
	again, err := implement.Prepare(store, defaultConfig(), "rate-limit-api", "")
	require.NoError(t, err)
	assert.Equal(t, plan.Phase.Name, again.Phase.Name)
}
