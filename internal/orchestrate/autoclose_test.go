package orchestrate_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/closing"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func TestRunAutoCloseHappyPath(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	cfg.Implement.Closeout.AutoClose = true
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "docs", "arch.md"), []byte(`---
id: arch-overview
type: architecture
title: Architecture
---
# Architecture
`)))
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "add doc")

	fake := &fakeHarness{
		onWorker: func(_ *fakeHarness, req harness.Request) error {
			if req.Step.Kind == orchestrate.StepTask {
				return fsx.WriteFile(filepath.Join(req.Dir, "internal", "api", "limit.go"), []byte("package api\n"))
			}
			return nil
		},
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Contains(t, output, "1/1 tasks", "task counts are captured before removing changes/<slug>/")
	require.NotNil(t, run.Close)
	assert.Equal(t, closing.CloseDone, run.Close.Status)
	assert.Equal(t, "docs/decisions/rate-limit-api.md", run.Close.ADRPath)
	assert.Equal(t, "docs/decisions/rate-limit-api.md", run.ADRPath,
		"the run keeps the path the close wrote")

	wt := runWorktree(t, dir)
	_, err = os.Stat(filepath.Join(wt, "changes", runSlug))
	require.ErrorIs(t, err, os.ErrNotExist, "changes/<slug>/ is deleted from the worktree")

	adr := readFile(t, filepath.Join(wt, "docs", "decisions", "rate-limit-api.md"))
	assert.Contains(t, adr, "touched:")
	assert.Contains(t, adr, "internal/api")

	// When the project does not use docs/llms.txt or docs.nav, auto-close does not create them.
	_, err = os.Stat(filepath.Join(wt, "docs", "llms.txt"))
	require.ErrorIs(t, err, os.ErrNotExist)
	_, err = os.Stat(filepath.Join(wt, "docs", "decisions", "llms.txt"))
	require.ErrorIs(t, err, os.ErrNotExist)

	require.NotEmpty(t, run.Checkpoints)
	last := run.Checkpoints[len(run.Checkpoints)-1]
	assert.True(t, last.Close)
	assert.Equal(t, "close", last.Name)
	tree := gitOutput(t, wt, "ls-tree", "-r", "--name-only", last.Tree)
	assert.Contains(t, tree, "docs/decisions/rate-limit-api.md")
	assert.NotContains(t, tree, "changes/rate-limit-api/")

	runSummary := readFile(t, filepath.Join(dir, ".good-vibes", "runs", run.ID, change.SummaryFile))
	assert.Contains(t, runSummary, "- Close: closed (docs/decisions/rate-limit-api.md)")
}

func TestRunAutoCloseRefreshesDocsIndexWithProjectName(t *testing.T) {
	t.Parallel()
	parent := t.TempDir()
	dir := filepath.Join(parent, "my-cool-repo")
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "changes", runSlug, "proposal.md"), []byte(`---
slug: rate-limit-api
status: designed
created: "2026-10-28"
---
# Rate limit the API

## Context

Clients hammer the API.

## Goals and non-goals

Add per-key limits.

## Decision

Add per-key limits.
`)))
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "changes", runSlug, "design.md"), []byte(runOnePhaseDesign)))
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "docs", "llms.txt"), []byte("# my-cool-repo\n")))
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, ".gitignore"), []byte(".good-vibes/\n")))
	gitRun(t, dir, "init", "-q")
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "base")

	loaded, err := config.Load(config.Options{
		Dir:            dir,
		UserConfigPath: filepath.Join(dir, "absent.toml"),
		Environ:        []string{},
	})
	require.NoError(t, err)
	cfg := loaded.Config
	cfg.DefaultHarness = "fake"
	cfg.Implement.Runner = config.RunnerHeadless
	cfg.Implement.CallTimeout = "10s"
	cfg.Implement.RequireChecks = false
	cfg.Implement.ReviewCadence = "task"
	cfg.Implement.Closeout.Enabled = true
	cfg.Implement.Closeout.AutoClose = true
	cfg.Implement.Verify.AutoFix = false

	run, output, err := startRun(t, dir, cfg, &fakeHarness{}, false)
	require.NoError(t, err, output)
	require.NotNil(t, run.Close)
	assert.Equal(t, closing.CloseDone, run.Close.Status)

	wt := runWorktree(t, dir)
	mainIdx := readFile(t, filepath.Join(wt, "docs", "llms.txt"))
	assert.True(t, strings.HasPrefix(mainIdx, "# my-cool-repo\n"), "got:\n%s", mainIdx)
	decisionsIdx := readFile(t, filepath.Join(wt, "docs", "decisions", "llms.txt"))
	assert.True(t, strings.HasPrefix(decisionsIdx, "# my-cool-repo\n"), "got:\n%s", decisionsIdx)
	assert.Contains(t, decisionsIdx, "rate-limit-api.md")
}

func TestRunAutoCloseSkipsWhenCloseoutFailed(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	cfg.Implement.Closeout.AutoClose = true
	fake := &fakeHarness{
		onWorker: func(_ *fakeHarness, req harness.Request) error {
			if req.Step.Kind == orchestrate.StepCloseout {
				return errors.New("boom")
			}
			return nil
		},
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Close)
	assert.Equal(t, closing.CloseSkipped, run.Close.Status)
	assert.Equal(t, "close-out not written", run.Close.Reason)

	wt := runWorktree(t, dir)
	_, err = os.Stat(filepath.Join(wt, "changes", runSlug, change.DesignFile))
	require.NoError(t, err, "skipped auto-close keeps changes/<slug>/")

	runSummary := readFile(t, filepath.Join(dir, ".good-vibes", "runs", run.ID, change.SummaryFile))
	assert.Contains(t, runSummary, "- Close: skipped (close-out not written)")
}

func TestRunAutoCloseSkipsWhenNoDecisionType(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	cfg.Implement.Closeout.AutoClose = true
	delete(cfg.Docs.Types, "decision")

	run, output, err := startRun(t, dir, cfg, &fakeHarness{}, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Close)
	assert.Equal(t, closing.CloseSkipped, run.Close.Status)
	assert.Equal(t, "no decision doc type configured", run.Close.Reason)

	runSummary := readFile(t, filepath.Join(dir, ".good-vibes", "runs", run.ID, change.SummaryFile))
	assert.Contains(t, runSummary, "- Close: skipped (no decision doc type configured)")
}

func TestRunAutoCloseFailsOnDocIDClash(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	cfg.Implement.Closeout.AutoClose = true
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "docs", "clash.md"), []byte(`---
id: adr-rate-limit-api
type: architecture
title: Clash
---
# Clash
`)))
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "add clashing doc")

	run, output, err := startRun(t, dir, cfg, &fakeHarness{}, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Close)
	assert.Equal(t, closing.CloseFailed, run.Close.Status)
	assert.Contains(t, run.Close.Reason, "already used")

	wt := runWorktree(t, dir)
	_, err = os.Stat(filepath.Join(wt, "changes", runSlug, change.DesignFile))
	require.NoError(t, err, "failed PlanDone leaves changes/<slug>/ intact")
	_, err = os.Stat(filepath.Join(wt, "docs", "decisions", "rate-limit-api.md"))
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestRunAutoCloseRollsBackOnIndexError(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	cfg.Implement.Closeout.AutoClose = true
	cfg.Docs.Nav = "docs/nav.json"
	// Creating a non-empty directory at docs/nav.json makes WriteIndex fail after
	// plan.Apply() has already written the ADR and deleted changes/<slug>/.
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "docs", "nav.json", "keep"), []byte("block\n")))
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "block nav.json")

	run, output, err := startRun(t, dir, cfg, &fakeHarness{}, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Close)
	assert.Equal(t, closing.CloseFailed, run.Close.Status)
	assert.NotEmpty(t, run.Close.Reason)

	wt := runWorktree(t, dir)
	_, err = os.Stat(filepath.Join(wt, "changes", runSlug, change.DesignFile))
	require.NoError(t, err, "rollback restores changes/<slug>/")
	_, err = os.Stat(filepath.Join(wt, "changes", runSlug, change.CloseoutFile))
	require.NoError(t, err, "rollback restores closeout.md")
	_, err = os.Stat(filepath.Join(wt, "docs", "decisions", "rate-limit-api.md"))
	require.ErrorIs(t, err, os.ErrNotExist, "rollback removes the partial ADR")

	runSummary := readFile(t, filepath.Join(dir, ".good-vibes", "runs", run.ID, change.SummaryFile))
	assert.Contains(t, runSummary, "- Close: failed (")
}

func TestRunAutoCloseRollsBackOnRecordError(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	cfg.Implement.Closeout.AutoClose = true
	// An existing lock file makes the close checkpoint's update-ref fail, so the
	// Record errors after Apply wrote the ADR and removed the change folder.
	lock := filepath.Join(dir, ".git", "refs", "good-vibes", runSlug, "close.lock")
	require.NoError(t, fsx.MkdirAll(filepath.Dir(lock)))
	require.NoError(t, fsx.WriteFile(lock, []byte("locked\n")))

	run, output, err := startRun(t, dir, cfg, &fakeHarness{}, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Close)
	assert.Equal(t, closing.CloseFailed, run.Close.Status)
	assert.Contains(t, run.Close.Reason, "checkpoint close")

	wt := runWorktree(t, dir)
	_, err = os.Stat(filepath.Join(wt, "changes", runSlug, change.DesignFile))
	require.NoError(t, err, "rollback restores changes/<slug>/")
	_, err = os.Stat(filepath.Join(wt, "changes", runSlug, change.CloseoutFile))
	require.NoError(t, err, "rollback restores closeout.md")
	_, err = os.Stat(filepath.Join(wt, "docs", "decisions", "rate-limit-api.md"))
	require.ErrorIs(t, err, os.ErrNotExist, "rollback removes the partial ADR")

	runSummary := readFile(t, filepath.Join(dir, ".good-vibes", "runs", run.ID, change.SummaryFile))
	assert.Contains(t, runSummary, "- Close: failed (")
}

func TestRunAutoCloseRealCommitMode(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	cfg.Implement.Closeout.AutoClose = true
	cfg.Implement.Commit = config.CommitUnsigned

	run, output, err := startRun(t, dir, cfg, &fakeHarness{}, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Close)
	assert.Equal(t, closing.CloseDone, run.Close.Status)
	assert.NotEmpty(t, run.BranchHead)

	logOut := gitOutput(t, dir, "log", "-1", "--stat", run.Branch)
	assert.Contains(t, logOut, "docs: close rate-limit-api into ADR")
	assert.Contains(t, logOut, "docs/decisions/rate-limit-api.md")
}

func TestRunAutoCloseResumeReportsTaskCounts(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	cfg.Implement.Closeout.AutoClose = true
	cfg.Implement.Verify.AutoFix = false

	run, output, err := startRun(t, dir, cfg, &fakeHarness{}, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Close)
	require.Equal(t, closing.CloseDone, run.Close.Status)
	require.Equal(t, 1, run.Close.TasksDone, "the close saves the task counts")
	require.Equal(t, 1, run.Close.TasksTotal)

	// A crash between the saved auto-close and finish leaves the run running
	// with changes/<slug>/ already gone, so the resume can only finish it.
	run.Status = orchestrate.Running
	require.NoError(t, orchestrate.NewStore(dir).Save(run))

	observer := &recordingObserver{}
	resumed, resumedOutput, err := resumeRunWithObserver(t, dir, cfg, &fakeHarness{}, observer)
	require.NoError(t, err, resumedOutput)
	require.Equal(t, orchestrate.Done, resumed.Status)

	var doneLine, doneDetail string
	for _, event := range observer.snapshot() {
		switch event.Kind {
		case orchestrate.EventLog:
			if strings.Contains(event.Log, "done:") {
				doneLine = event.Log
			}
		case orchestrate.EventDone:
			doneDetail = event.Detail
		}
	}
	assert.Contains(t, doneLine, "1/1 tasks",
		"a resumed auto-close reports the counts saved before the folder was deleted")
	assert.Equal(t, "1/1 tasks", doneDetail, "the Done event reports the saved counts")
}

func TestRunAutoCloseResumeIdempotency(t *testing.T) {
	t.Parallel()

	t.Run("disabled stays nil on resume", func(t *testing.T) {
		t.Parallel()
		dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
		cfg.Implement.Closeout.Enabled = true
		cfg.Implement.Closeout.AutoClose = false

		run, output, err := startRun(t, dir, cfg, &fakeHarness{}, false)
		require.NoError(t, err, output)
		assert.Nil(t, run.Close)
		stopAfterCloseout(t, dir, run)

		cfg.Implement.Closeout.AutoClose = true
		resumed, output, err := startRun(t, dir, cfg, &fakeHarness{}, true)
		require.NoError(t, err, output)
		assert.Nil(t, resumed.Close)
	})

	t.Run("closed run does not re-run auto-close", func(t *testing.T) {
		t.Parallel()
		dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
		cfg.Implement.Closeout.Enabled = true
		cfg.Implement.Closeout.AutoClose = true

		run, output, err := startRun(t, dir, cfg, &fakeHarness{}, false)
		require.NoError(t, err, output)
		require.NotNil(t, run.Close)
		require.Equal(t, closing.CloseDone, run.Close.Status)
		checkpointCount := len(run.Checkpoints)
		stopAfterCloseout(t, dir, run)

		resumed, output, err := startRun(t, dir, cfg, &fakeHarness{}, true)
		require.NoError(t, err, output)
		assert.Equal(t, orchestrate.Done, resumed.Status)
		require.NotNil(t, resumed.Close)
		assert.Equal(t, closing.CloseDone, resumed.Close.Status)
		assert.Len(t, resumed.Checkpoints, checkpointCount)
	})
}
