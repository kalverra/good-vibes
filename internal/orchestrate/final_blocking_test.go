package orchestrate_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// finalVerdictRound answers final review rounds with the findings a test names,
// and approves every later round. The docs pass approves when it runs.
func finalVerdictRound(findings map[int]string) func(*fakeHarness, string) error {
	return func(_ *fakeHarness, path string) error {
		switch {
		case strings.Contains(path, "final-docs-r"):
			return writeDocsPassVerdict(path)
		case strings.Contains(path, "final-review-r"):
			if finding, ok := findings[finalReviewRound(path)]; ok {
				return writeVerdict(path, "changes", finding)
			}
			return writeVerdict(path, "approve", "")
		}
		return nil
	}
}

// TestRunFinalLateFindingsBecomeFollowUps checks that a round past
// blocking_after defers every finding outside late_blocking, approves the gate,
// and carries the deferred findings to the close-out and summary.
func TestRunFinalLateFindingsBecomeFollowUps(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	cfg.Implement.Final.Reviewers = []string{"fake"}
	cfg.Implement.Final.DocsPass = false
	cfg.Implement.Final.MaxRounds = 5
	cfg.Implement.Final.BlockingAfter = 2
	cfg.Implement.Final.LateBlocking = []string{"Correctness", "Docs"}
	fake := &fakeHarness{onReviewer: finalVerdictRound(map[int]string{
		1: "- [Correctness] work.txt:1 — the fix is incomplete. Fix: write it again.",
		2: "- [Correctness] work.txt:1 — still incomplete. Fix: write it again.",
		3: "- [Naming/Comments] work.txt:1 — name the constant. Fix: rename it.\n" +
			"- [Architecture/Design] work.txt:2 — split the seam. Fix: move it.",
	})}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Gate)
	assert.Equal(t, orchestrate.GateStageApproved, run.Gate.Stage)
	assert.Empty(t, run.Gate.Findings, "deferred findings do not keep the next round open")

	require.Len(t, run.Gate.FollowUps, 2)
	assert.Equal(t, "Naming/Comments", run.Gate.FollowUps[0].Category)
	assert.Equal(t, "Architecture/Design", run.Gate.FollowUps[1].Category)

	turns := closeoutRequests(fake)
	require.Len(t, turns, 1)
	assert.Contains(t, turns[0].Prompt, "Follow-ups the final gate deferred")
	assert.Contains(t, turns[0].Prompt, "name the constant")
	assert.Contains(t, turns[0].Prompt, "split the seam")

	summary := readDesign(t, filepath.Join(dir, ".good-vibes", "runs", run.ID, change.SummaryFile))
	assert.Contains(t, summary, "- Follow-ups:")
	assert.Contains(t, summary, "name the constant")
	assert.Contains(t, summary, "split the seam")
	assert.NotContains(t, summary, "- Open issues: none")
}

// TestRunFinalLateCorrectnessStillBlocks checks that a correctness finding in a
// round past blocking_after still starts a fix round.
func TestRunFinalLateCorrectnessStillBlocks(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Final.Reviewers = []string{"fake"}
	cfg.Implement.Final.DocsPass = false
	cfg.Implement.Final.MaxRounds = 4
	cfg.Implement.Final.BlockingAfter = 2
	cfg.Implement.Final.LateBlocking = []string{"Correctness", "Docs"}
	fake := &fakeHarness{onReviewer: finalVerdictRound(map[int]string{
		1: "- [Correctness] work.txt:1 — the fix is incomplete. Fix: write it again.",
		2: "- [Correctness] work.txt:1 — still incomplete. Fix: write it again.",
		3: "- [Correctness] work.txt:1 — a late correctness bug. Fix: guard it.",
	})}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)
	assert.NotEmpty(t, finalPrompt(fake, "final-review-r4-1.md").Prompt,
		"a late Correctness finding spends another round")
}

// TestRunFinalUncategorizedFindingBlocks checks that a finding without a
// readable category blocks even after blocking_after.
func TestRunFinalUncategorizedFindingBlocks(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Final.Reviewers = []string{"fake"}
	cfg.Implement.Final.DocsPass = false
	cfg.Implement.Final.MaxRounds = 4
	cfg.Implement.Final.BlockingAfter = 2
	cfg.Implement.Final.LateBlocking = []string{"Correctness", "Docs"}
	fake := &fakeHarness{onReviewer: finalVerdictRound(map[int]string{
		1: "- [Correctness] work.txt:1 — the fix is incomplete. Fix: write it again.",
		2: "- [Correctness] work.txt:1 — still incomplete. Fix: write it again.",
		3: "- a finding with no category label",
	})}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)
	assert.NotEmpty(t, finalPrompt(fake, "final-review-r4-1.md").Prompt,
		"an unreadable category blocks rather than deferring")
}

// TestRunAcceptFindingsApprovesWithoutReview checks the spent-budget remedy: the
// stop names the command, and resuming with the flag moves the open findings to
// follow-ups and approves without another reviewer turn.
func TestRunAcceptFindingsApprovesWithoutReview(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Final.Reviewers = []string{"fake"}
	cfg.Implement.Final.DocsPass = false
	cfg.Implement.Final.MaxRounds = 1
	fake := &fakeHarness{onReviewer: finalVerdictRound(map[int]string{
		1: "- [Naming/Comments] work.txt:1 — name the constant. Fix: rename it.\n" +
			"- [Architecture/Design] work.txt:2 — split the seam. Fix: move it.",
		2: "- [Naming/Comments] work.txt:1 — name the constant. Fix: rename it.\n" +
			"- [Architecture/Design] work.txt:2 — split the seam. Fix: move it.",
	})}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.NotNil(t, run.Gate)
	require.Len(t, run.Gate.Findings, 2)
	assert.True(t, run.Gate.BudgetSpent, "the spent stop is saved for the accept predicate")
	assert.Contains(t, run.StopReason, "--accept-findings")
	assert.Contains(t, run.StopReason, "name the constant")
	assert.Contains(t, run.StopReason, "split the seam")

	resume, err := orchestrate.LoadResume(dir, cfg, runSlug, run.ID, 0, 0)
	require.NoError(t, err)
	plan := resume.Plan
	plan.AcceptFindings = true
	resuming := &fakeHarness{}
	var resumedOut strings.Builder
	resumed, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Plan:       &plan,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return resuming, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: &resumedOut,
		Stderr: &resumedOut,
	})
	require.NoError(t, err, resumedOut.String())
	require.Equal(t, orchestrate.Done, resumed.Status)
	require.NotNil(t, resumed.Gate)
	assert.Equal(t, orchestrate.GateStageApproved, resumed.Gate.Stage)
	assert.Empty(t, resumed.Gate.Findings)
	require.Len(t, resumed.Gate.FollowUps, 2)
	assert.Zero(t, countFinalReviews(resuming), "accepting findings runs no reviewer turn")

	summary := readDesign(t, filepath.Join(dir, ".good-vibes", "runs", run.ID, change.SummaryFile))
	assert.Contains(t, summary, "- Follow-ups:")
	assert.Contains(t, summary, "name the constant")
	assert.Contains(t, summary, "split the seam")
}

// TestRunAcceptFindingsRefusesAVerifyFailure checks that the accept remedy
// belongs only to a spent review budget. A run stopped on a failed final verify
// still holds the last review's findings, but accepting them would approve
// unverified code, so the flag is refused.
func TestRunAcceptFindingsRefusesAVerifyFailure(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Final.Reviewers = []string{"fake"}
	cfg.Implement.Final.DocsPass = false
	cfg.Implement.Final.MaxRounds = 5
	cfg.Implement.Final.Verify = gateConfig("test ! -f fail-now")
	cfg.Implement.Final.Verify.MaxFails = 0
	fake := &fakeHarness{
		onReviewer: finalVerdictRound(map[int]string{
			1: "- [Correctness] work.txt:1 — the fix is incomplete. Fix: write it again.",
		}),
		onWorker: func(_ *fakeHarness, req harness.Request) error {
			if req.Step.Kind == orchestrate.StepFinalFix {
				return fsx.WriteFile(filepath.Join(req.Dir, "fail-now"), []byte("fail\n"))
			}
			return nil
		},
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.NotNil(t, run.Gate)
	require.NotEmpty(t, run.Gate.Findings, "the last review's findings are still saved")
	assert.False(t, run.Gate.BudgetSpent, "a failed verify is not a spent review budget")
	assert.NotEqual(t, orchestrate.GateStageApproved, run.Gate.Stage)

	resume, err := orchestrate.LoadResume(dir, cfg, runSlug, run.ID, 0, 0)
	require.NoError(t, err)
	plan := resume.Plan
	plan.AcceptFindings = true
	resuming := &fakeHarness{}
	var resumedOut strings.Builder
	resumed, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Plan:       &plan,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return resuming, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: &resumedOut,
		Stderr: &resumedOut,
	})
	require.ErrorIs(t, err, orchestrate.ErrStopped, resumedOut.String())
	require.Contains(t, resumedOut.String(), "--accept-findings", "the stop names the refused flag")
	require.NotNil(t, resumed)
	require.NotNil(t, resumed.Gate)
	assert.NotEqual(t, orchestrate.GateStageApproved, resumed.Gate.Stage, "the gate stays open")
	assert.NotEmpty(t, resumed.Gate.Findings, "the findings stay open")
	assert.Empty(t, resumed.Gate.FollowUps, "a refused accept moves nothing to follow-ups")
	assert.Zero(t, countFinalReviews(resuming), "the refused flag still runs no reviewer turn")
}

// TestRunFinalLateBlockingUsesSavedSetting checks that a resume keeps the
// blocking rule the run saved even after config changes.
func TestRunFinalLateBlockingUsesSavedSetting(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Final.Reviewers = []string{"fake"}
	cfg.Implement.Final.DocsPass = false
	cfg.Implement.Final.MaxRounds = 1
	cfg.Implement.Final.BlockingAfter = 2
	cfg.Implement.Final.LateBlocking = []string{"Correctness"}
	fake := &fakeHarness{onReviewer: finalVerdictRound(map[int]string{
		1: "- [Naming/Comments] work.txt:1 — name the constant. Fix: rename it.",
		2: "- [Naming/Comments] work.txt:1 — name the constant. Fix: rename it.",
	})}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)

	loaded, err := orchestrate.NewStore(dir).Load(run.ID)
	require.NoError(t, err)
	require.NotNil(t, loaded.Settings.FinalBlockingAfter)
	assert.Equal(t, 2, *loaded.Settings.FinalBlockingAfter)
	assert.Equal(t, []string{"Correctness"}, loaded.Settings.FinalLateBlocking)
	assert.Equal(t, config.CadenceTask, loaded.Settings.ReviewCadence)
}
