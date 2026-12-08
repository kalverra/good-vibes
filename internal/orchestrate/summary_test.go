package orchestrate_test

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/closing"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/provenance"
)

// updateSummaryGolden rewrites the summary goldens instead of comparing them.
var updateSummaryGolden = flag.Bool("update", false, "update summary golden files")

// summaryTodo is the two-phase design the summary fixtures share.
func summaryTodo() *change.Todo {
	return &change.Todo{Phases: []change.Phase{
		{
			Name:   "Storage",
			Number: 1,
			Tasks: []change.Task{
				{Text: "Add the table", Done: true},
				{Text: "Docs: none (test)", Done: true},
			},
		},
		{
			Name:   "API",
			Number: 2,
			Tasks: []change.Task{
				{Text: "Add the middleware", Done: true},
				{Text: "Docs: none (test)", Done: true},
			},
		},
	}}
}

// summaryDoneRun is a finished run with a fix checkpoint, an integration check,
// spend, tokens, and an approving final review.
func summaryDoneRun() *orchestrate.Run {
	return &orchestrate.Run{
		ID:      "20261028-120000-rate-limit-api",
		Slug:    "rate-limit-api",
		Status:  orchestrate.Done,
		Branch:  "rate-limit-api",
		Started: "2026-10-28T12:00:00Z",
		Updated: "2026-10-28T12:34:56Z",
		Settings: orchestrate.RunSettings{
			FinalVerify: gateConfig("go test ./..."),
		},
		Checkpoints: []orchestrate.Checkpoint{
			{
				Name: "task-1", Phase: 1, Task: 1,
				Usage: orchestrate.Usage{
					DurationMS: 60000, CostUSD: 0.10, HasCost: true,
					InputTokens: 1000, OutputTokens: 200, CacheReadTokens: 300, CacheWriteTokens: 100,
					Models: map[string]orchestrate.Usage{
						"claude-sonnet-4-5": {
							CostUSD: 0.10, HasCost: true,
							InputTokens: 1000, OutputTokens: 200, CacheReadTokens: 300, CacheWriteTokens: 100,
						},
					},
				},
			},
			{
				Name: "task-2", Phase: 1, Task: 2,
				Usage: orchestrate.Usage{
					DurationMS: 90000, CostUSD: 0.20, HasCost: true,
					InputTokens: 1500, OutputTokens: 300, CacheReadTokens: 400, CacheWriteTokens: 150,
					Models: map[string]orchestrate.Usage{
						"claude-sonnet-4-5": {
							CostUSD: 0.10, HasCost: true,
							InputTokens: 1000, OutputTokens: 200, CacheReadTokens: 300, CacheWriteTokens: 100,
						},
						"gpt-5": {
							CostUSD: 0.10, HasCost: true,
							InputTokens: 500, OutputTokens: 100, CacheReadTokens: 100, CacheWriteTokens: 50,
						},
					},
				},
			},
			{
				Name: "phase-1-review-1", Phase: 1,
				Usage: orchestrate.Usage{
					DurationMS: 30000, CostUSD: 0.05, HasCost: true,
					InputTokens: 500, OutputTokens: 100, CacheReadTokens: 100, CacheWriteTokens: 50,
					Models: map[string]orchestrate.Usage{
						"gpt-5": {
							CostUSD: 0.05, HasCost: true,
							InputTokens: 500, OutputTokens: 100, CacheReadTokens: 100, CacheWriteTokens: 50,
						},
					},
				},
			},
			{
				Name: "integrate-surfaces", Phase: 1,
				Usage: orchestrate.Usage{
					DurationMS: 20000, CostUSD: 0.02, HasCost: true,
					InputTokens: 200, OutputTokens: 50, CacheReadTokens: 20,
					Models: map[string]orchestrate.Usage{
						"gpt-5": {
							CostUSD: 0.02, HasCost: true,
							InputTokens: 200, OutputTokens: 50, CacheReadTokens: 20,
						},
					},
				},
			},
			{
				Name: "task-3", Phase: 2, Task: 3,
				Usage: orchestrate.Usage{
					DurationMS: 120000, CostUSD: 0.30, HasCost: true,
					InputTokens: 2000, OutputTokens: 400, CacheReadTokens: 600, CacheWriteTokens: 200,
					Models: map[string]orchestrate.Usage{
						"claude-sonnet-4-5": {
							CostUSD: 0.20, HasCost: true,
							InputTokens: 1000, OutputTokens: 200, CacheReadTokens: 300, CacheWriteTokens: 100,
						},
						"gpt-5": {
							CostUSD: 0.10, HasCost: true,
							InputTokens: 1000, OutputTokens: 200, CacheReadTokens: 300, CacheWriteTokens: 100,
						},
					},
				},
			},
			{
				Name: "final", Phase: 2, Final: true,
				Usage: orchestrate.Usage{
					DurationMS: 40000, CostUSD: 0.08, HasCost: true,
					InputTokens: 800, OutputTokens: 150, CacheReadTokens: 200, CacheWriteTokens: 80,
					Models: map[string]orchestrate.Usage{
						"gpt-5": {
							CostUSD: 0.08, HasCost: true,
							InputTokens: 800, OutputTokens: 150, CacheReadTokens: 200, CacheWriteTokens: 80,
						},
					},
				},
			},
		},
		Gate: &orchestrate.GateState{
			Stage: orchestrate.GateStageApproved,
			Round: 1,
			Verdicts: []orchestrate.GateVerdict{
				{Reviewer: "top", Approved: true},
			},
		},
	}
}

// summaryStoppedRun is a gate stop with lanes, review and integration
// checkpoints, missing handoffs, and no reported cost.
func summaryStoppedRun() *orchestrate.Run {
	return &orchestrate.Run{
		ID:         "20261028-130000-rate-limit-api",
		Slug:       "rate-limit-api",
		Status:     orchestrate.Stopped,
		StopReason: "max rounds (2) reached in the final gate",
		Branch:     "rate-limit-api",
		Started:    "2026-10-28T12:00:00Z",
		Updated:    "2026-10-28T13:00:00Z",
		Settings: orchestrate.RunSettings{
			FinalVerify: gateConfig("go test -race ./..."),
		},
		Checkpoints: []orchestrate.Checkpoint{
			{
				Name: "phase-1", Phase: 1, Task: 2,
				Usage: orchestrate.Usage{
					DurationMS: 180000, CostUSD: 0.50, HasCost: false,
					InputTokens: 2000, OutputTokens: 400, CacheReadTokens: 100,
				},
			},
			{
				Name: "phase-2-review-1", Phase: 2,
				Usage: orchestrate.Usage{
					DurationMS: 60000, CostUSD: 0.25, HasCost: false,
					InputTokens: 800, OutputTokens: 200, CacheReadTokens: 50,
				},
			},
			{
				Name: "integrate-surfaces", Phase: 2,
				Usage: orchestrate.Usage{
					DurationMS: 30000, CostUSD: 0.10, HasCost: false,
					InputTokens: 300, OutputTokens: 100, CacheReadTokens: 20,
				},
			},
		},
		Group: &orchestrate.GroupState{
			Name: "surfaces",
			Lanes: []orchestrate.LaneState{
				{Phase: 1, Task: 2, Checkpoints: []orchestrate.Checkpoint{
					{Name: "task-1", Phase: 1, Task: 1},
					{Name: "task-2", Phase: 1, Task: 2},
				}},
			},
		},
		Gate: &orchestrate.GateState{
			Stage:  orchestrate.GateStageFix,
			Round:  2,
			Verify: "FAIL: TestRateLimit",
			Issues: []string{
				"phase 2 bypasses the seam",
				"docs contradict each other",
			},
		},
	}
}

// summaryDoneHandoffs is the handoff set for the finished run.
func summaryDoneHandoffs() map[int]string {
	return map[int]string{
		1: "# Phase 1: Storage\n\n## Done\n\nAdded the table.\n\n## Open issues\n\nNone.\n",
		2: "# Phase 2: API\n\n## Done\n\nAdded the middleware.\n",
	}
}

// summaryStoppedHandoffs leaves phase 2 out, so the summary reports it missing.
func summaryStoppedHandoffs() map[int]string {
	return map[int]string{
		1: "# Phase 1: Storage\n\n## Done\n\nAdded the table.\n",
	}
}

func TestBuildSummaryGolden(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		run      *orchestrate.Run
		todo     *change.Todo
		handoffs map[int]string
	}{
		{name: "done", run: summaryDoneRun(), todo: summaryTodo(), handoffs: summaryDoneHandoffs()},
		{name: "stopped", run: summaryStoppedRun(), todo: summaryTodo(), handoffs: summaryStoppedHandoffs()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := orchestrate.BuildSummary(tc.run, tc.todo, tc.handoffs)
			assert.Equal(t, got, orchestrate.BuildSummary(tc.run, tc.todo, tc.handoffs),
				"the same run always renders the same summary")

			path := filepath.Join("testdata", "summary", tc.name+".md")
			if *updateSummaryGolden {
				require.NoError(t, fsx.WriteFile(path, []byte(got)))
				return
			}
			want, err := os.ReadFile(path) //nolint:gosec // fixed golden path
			require.NoError(t, err)
			assert.Equal(t, string(want), got)
		})
	}
}

func TestBuildSummaryRoundTripsThroughPRBody(t *testing.T) {
	t.Parallel()
	summary := orchestrate.BuildSummary(summaryDoneRun(), summaryTodo(), summaryDoneHandoffs())
	rec, err := change.ReadRecord(change.MemSource{
		"changes/rate-limit-api/proposal.md": "---\nslug: rate-limit-api\nstatus: proposed\n---\n\n" +
			"## Context\n\nThe API needs a limit.\n\n## Decision\n\nAdd one.\n",
		"changes/rate-limit-api/summary.md": summary,
	}, change.Layout{ChangesDir: "changes"}, "rate-limit-api")
	require.NoError(t, err)

	body := change.RenderPRBody(rec, change.PRBodyLinks{}, provenance.Trailers{})
	assert.Contains(t, body,
		"<summary>Phase 1: Storage</summary>\n\n- Added the table.\n\n</details>",
		"the PR renderer reads the phases the summary writes")
	assert.Contains(t, body,
		"<summary>Phase 2: API</summary>\n\n- Added the middleware.\n\n</details>",
		"the PR renderer reads every phase's Done text")
}

func TestRunStoppedGateWritesSummaryOnlyToRunFolder(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Verify = gateConfig("false")
	cfg.Implement.Final.Verify.MaxFails = 1
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.NotNil(t, run)

	summary := readDesign(t, filepath.Join(dir, ".good-vibes", "runs", run.ID, change.SummaryFile))
	assert.Contains(t, summary, "outcome: stopped")
	assert.Contains(t, summary, "verify failed 2 times in a row for the final gate")
	assert.Contains(t, summary, "- Final verify: failed")

	_, err = os.Stat(filepath.Join(runWorktree(t, dir), "changes", runSlug, change.SummaryFile))
	assert.ErrorIs(t, err, os.ErrNotExist,
		"a stopped run keeps the summary in the run folder, not the change folder")
}

func TestBuildSummaryListsTaskAndPhaseFollowUps(t *testing.T) {
	t.Parallel()
	run := summaryDoneRun()
	run.FollowUps = []orchestrate.GateFinding{
		{Category: "Tests", Text: "[Tests] cover the cache path"},
		{Category: "Naming/Comments", Text: "[Naming/Comments] name the limit"},
	}

	summary := orchestrate.BuildSummary(run, summaryTodo(), summaryDoneHandoffs())

	assert.Contains(t, summary,
		"- Follow-ups:\n  - [Tests] cover the cache path\n  - [Naming/Comments] name the limit\n",
		"a task or phase follow-up shows even when the final gate deferred none")
	assert.NotContains(t, summary, "- Open issues: none")
}

func TestBuildSummaryMergesTaskPhaseAndFinalFollowUps(t *testing.T) {
	t.Parallel()
	run := summaryDoneRun()
	run.FollowUps = []orchestrate.GateFinding{
		{Category: "Tests", Text: "[Tests] cover the cache path"},
	}
	run.Gate.FollowUps = []orchestrate.GateFinding{
		{Category: "Tests", Text: "[Tests] cover the cache path"},
		{Category: "Architecture/Design", Text: "[Architecture/Design] split the seam"},
	}

	summary := orchestrate.BuildSummary(run, summaryTodo(), summaryDoneHandoffs())

	assert.Contains(t, summary, "  - [Tests] cover the cache path\n")
	assert.Contains(t, summary, "  - [Architecture/Design] split the seam\n")
	assert.Equal(t, 1, strings.Count(summary, "[Tests] cover the cache path"),
		"a finding both scopes deferred is listed once")
}

func TestBuildSummaryListsFollowUpsWithoutFinalGate(t *testing.T) {
	t.Parallel()
	run := summaryDoneRun()
	run.Gate = nil
	run.FollowUps = []orchestrate.GateFinding{
		{Category: "Tests", Text: "[Tests] cover the cache path"},
	}

	summary := orchestrate.BuildSummary(run, summaryTodo(), summaryDoneHandoffs())

	assert.Contains(t, summary, "The final gate did not run.")
	assert.Contains(t, summary, "- Follow-ups:\n  - [Tests] cover the cache path\n")
}

func TestBuildSummaryDocsChecked(t *testing.T) {
	t.Parallel()
	run := summaryDoneRun()
	run.Gate.Checked = []orchestrate.DocCheck{
		{Path: "docs/concepts/living-docs.md", Updated: true},
		{Path: "docs/reference/config.md", Reasons: []string{"no key changed (top)"}},
		{Path: "docs/reference/commands.md"},
	}

	summary := orchestrate.BuildSummary(run, summaryTodo(), summaryDoneHandoffs())

	assert.Contains(t, summary, "## Docs checked\n\n"+
		"- docs/concepts/living-docs.md — updated\n"+
		"- docs/reference/config.md — still true: no key changed (top)\n"+
		"- docs/reference/commands.md — not judged\n")
	assert.Greater(t, strings.Index(summary, "## Docs checked"), strings.Index(summary, "## Final gate"),
		"the docs section follows the final gate")
}

func TestBuildSummaryOmitsDocsCheckedWhenNothingWasJudged(t *testing.T) {
	t.Parallel()
	summary := orchestrate.BuildSummary(summaryDoneRun(), summaryTodo(), summaryDoneHandoffs())
	assert.NotContains(t, summary, "## Docs checked")
}

func TestBuildSummaryCountsUnlandedLanesAndInFlight(t *testing.T) {
	t.Parallel()
	todo := &change.Todo{Phases: []change.Phase{
		{
			Name:   "Storage",
			Number: 1,
			Tasks:  []change.Task{{Text: "Add the table", Done: true}},
		},
		{
			Name:   "API",
			Number: 2,
			Tasks:  []change.Task{{Text: "Add the middleware", Done: true}},
		},
	}}

	run := &orchestrate.Run{
		ID:      "20261104-120000-usage-rollup",
		Slug:    "usage-rollup",
		Status:  orchestrate.Stopped,
		Branch:  "usage-rollup",
		Started: "2026-11-04T12:00:00Z",
		Updated: "2026-11-04T12:30:00Z",
		Phase:   2,
		InFlight: &orchestrate.Usage{
			DurationMS:      15000,
			CostUSD:         0.05,
			HasCost:         true,
			InputTokens:     200,
			OutputTokens:    50,
			CacheReadTokens: 20,
		},
		Checkpoints: []orchestrate.Checkpoint{
			{
				Name:  "phase-1",
				Phase: 1,
				Usage: orchestrate.Usage{
					DurationMS:      60000,
					CostUSD:         0.10,
					HasCost:         true,
					InputTokens:     500,
					OutputTokens:    100,
					CacheReadTokens: 50,
				},
			},
		},
		Group: &orchestrate.GroupState{
			Name:   "surfaces",
			Landed: 1,
			Lanes: []orchestrate.LaneState{
				{
					Phase: 1,
					Checkpoints: []orchestrate.Checkpoint{
						{
							Name:  "task-1",
							Phase: 1,
							Usage: orchestrate.Usage{
								DurationMS:      999999,
								CostUSD:         99.00,
								HasCost:         true,
								InputTokens:     99999,
								OutputTokens:    99999,
								CacheReadTokens: 99999,
							},
						},
					},
					InFlight: &orchestrate.Usage{
						DurationMS: 999999,
						CostUSD:    99.00,
						HasCost:    true,
					},
				},
				{
					Phase: 2,
					Checkpoints: []orchestrate.Checkpoint{
						{
							Name:  "task-2",
							Phase: 2,
							Usage: orchestrate.Usage{
								DurationMS:      30000,
								CostUSD:         0.20,
								HasCost:         true,
								InputTokens:     1000,
								OutputTokens:    200,
								CacheReadTokens: 100,
							},
						},
					},
					InFlight: &orchestrate.Usage{
						DurationMS:      10000,
						CostUSD:         0.15,
						HasCost:         true,
						InputTokens:     300,
						OutputTokens:    60,
						CacheReadTokens: 30,
					},
				},
			},
		},
	}

	handoffs := map[int]string{
		1: "# Phase 1\n\n## Done\n\nPhase 1 done.\n",
		2: "# Phase 2\n\n## Done\n\nPhase 2 done.\n",
	}

	summary := orchestrate.BuildSummary(run, todo, handoffs)

	// Totals should aggregate run checkpoints + unlanded lane 1 + unlanded in-flight + run in-flight,
	// ignoring landed lane 0.
	assert.Contains(t, summary, "- Checkpoints: 1\n", "checkpoints count reflects recorded run checkpoints")
	assert.Contains(t, summary, "- Duration: 1m55s\n")
	assert.Contains(t, summary, "- Cost: $0.50\n")
	assert.Contains(t, summary, "- Fresh input tokens: 1800\n")
	assert.Contains(t, summary, "- Cache read tokens: 200\n")
	assert.Contains(t, summary, "- Cache write tokens: 0\n")
	assert.Contains(t, summary, "- Output tokens: 410\n")

	// Phase 1 totals should only count phase 1's landed checkpoint.
	assert.Contains(t, summary,
		"Phase totals: 1 checkpoints, 1m0s, $0.10, 500 input / 100 output / 50 cache read / 0 cache write tokens")

	// Phase 2 totals should count unlanded lane 1 checkpoints + lane 1 in-flight + run in-flight.
	assert.Contains(t, summary,
		"Phase totals: 0 checkpoints, 55s, $0.40, 1500 input / 310 output / 150 cache read / 0 cache write tokens")
}

func TestBuildSummaryExcludesCloseCheckpointFromPhaseCounts(t *testing.T) {
	t.Parallel()
	run := summaryDoneRun()
	run.Close = &closing.State{
		Status:  closing.CloseDone,
		ADRPath: "docs/decisions/rate-limit-api.md",
	}
	run.Checkpoints = append(run.Checkpoints, orchestrate.Checkpoint{
		Name:  "close",
		Phase: 2,
		Close: true,
	})

	summary := orchestrate.BuildSummary(run, summaryTodo(), summaryDoneHandoffs())
	assert.Contains(t, summary, "- Close: closed (docs/decisions/rate-limit-api.md)\n")
	assert.Contains(t, summary, "- Checkpoints: 7\n")
	assert.Contains(t, summary,
		"Phase totals: 2 checkpoints, 2m40s, $0.38, 2800 input / 550 output / 800 cache read / 280 cache write tokens")
	assert.Contains(t, summary, "Checkpoints: task-3, final Review fixes: 0 Integration checks: 0")
}

func TestBuildSummaryWritesThePlannedShip(t *testing.T) {
	t.Parallel()
	run := summaryDoneRun()
	run.Settings.Ship = []string{"sign", "merge"}
	run.Sync = &orchestrate.SyncState{From: "aaaaaaa", To: "bbbbbbb", Resolved: []string{"a.go"}}

	summary := orchestrate.BuildSummary(run, summaryTodo(), summaryDoneHandoffs())

	assert.Contains(t, summary, "## Ship\n\n")
	assert.Contains(t, summary, "- Sync: base aaaaaaa → bbbbbbb; resolved a.go\n")
	assert.Contains(t, summary, "- Recipe: sign, merge\n")
	assert.NotContains(t, summary, "- Commits:")
	assert.NotContains(t, summary, "- Result:")
}

func TestBuildSummaryWritesTheShipResult(t *testing.T) {
	t.Parallel()
	run := summaryDoneRun()
	run.Settings.Ship = []string{"sign", "merge"}
	run.BaseBranch = "main"
	run.Sync = &orchestrate.SyncState{From: "aaaaaaa", To: "bbbbbbb"}
	run.Ship = &orchestrate.ShipState{
		Commits:      3,
		Signed:       true,
		Merged:       "bbbbbbb",
		MergedBranch: "main",
		Pushed:       true,
	}

	summary := orchestrate.BuildSummary(run, summaryTodo(), summaryDoneHandoffs())

	assert.Contains(t, summary, "- Sync: main aaaaaaa → bbbbbbb\n")
	assert.Contains(t, summary, "- Commits: 3 commits, signed\n")
	assert.Contains(t, summary, "- Result: merged into main at bbbbbbb, pushed\n")
	assert.NotContains(t, summary, "- Recipe:")
}

func TestRefreshRunSummaryReplacesOnlyTheShipSection(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	run := summaryDoneRun()
	run.Settings.Ship = []string{"merge"}
	run.BaseBranch = "main"
	store := orchestrate.NewStore(dir)
	path := filepath.Join(store.Dir(run.ID), change.SummaryFile)
	seed := "---\nslug: rate-limit-api\n---\n\n# Run summary: rate-limit-api\n\n" +
		"## Ship\n\n- Sync: none\n- Recipe: merge\n\n## Docs checked\n\n- docs/a.md — updated\n"
	require.NoError(t, fsx.WriteFile(path, []byte(seed)))

	run.Ship = &orchestrate.ShipState{
		Commits:      2,
		Merged:       "bbbbbbb",
		MergedBranch: "main",
	}
	require.NoError(t, orchestrate.RefreshRunSummary(dir, run))

	updated := readFile(t, path)
	assert.Contains(t, updated, "- Commits: 2 commits, unsigned\n")
	assert.Contains(t, updated, "- Result: merged into main at bbbbbbb\n")
	assert.NotContains(t, updated, "- Recipe:")
	assert.Contains(t, updated, "## Docs checked\n\n- docs/a.md — updated\n",
		"the rest of the summary stays as written")
}
