package orchestrate_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// resyncHarness returns the fake for a resync. A clean sync and verify need no
// agent, so the call is lazy and the same fake serves the run and the resync.
func resyncHarness(fake *fakeHarness) func(string, harness.Options) (harness.Adapter, error) {
	return func(string, harness.Options) (harness.Adapter, error) {
		return fake, nil
	}
}

// setSavedFinalVerify changes the verify a finished run will run at ship time.
// The run saved its final verify at start, so the resync reads it from the
// store rather than from the current config.
func setSavedFinalVerify(t *testing.T, dir string, run *orchestrate.Run, verify config.VerifyConfig) *orchestrate.Run {
	t.Helper()
	store := orchestrate.NewStore(dir)
	stored, err := store.Load(run.ID)
	require.NoError(t, err)
	stored.Settings.FinalVerify = verify
	require.NoError(t, store.Save(stored))
	return stored
}

func TestResyncSyncsFinishedRunOntoMovedBase(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Commit = config.CommitCheckpoint
	cfg.Implement.Final.Verify = gateConfig("true")
	run, out, err := startRun(t, dir, cfg, &fakeHarness{}, false)
	require.NoError(t, err, out)
	oldBase := run.Base

	// The resync must verify the synced tree, not the old one.
	run = setSavedFinalVerify(t, dir, run, gateConfig("test -f base-only.txt"))
	tip := commitFile(t, dir, "base-only.txt", "base\n", "advance base")

	fake := &fakeHarness{}
	next, synced, err := orchestrate.Resync(context.Background(), orchestrate.ResyncOptions{
		ProjectDir: dir,
		Config:     cfg,
		Run:        run,
		Harness:    resyncHarness(fake),
		Now:        func() time.Time { return fixedNow },
	})
	require.NoError(t, err)
	require.True(t, synced)
	require.Equal(t, orchestrate.Done, next.Status)
	require.NotNil(t, next.Sync)
	assert.Equal(t, oldBase, next.Sync.From)
	assert.Equal(t, tip, next.Sync.To)
	assert.Equal(t, tip, next.Base)
	assert.Equal(t, "base", gitOutput(t, dir, "show", next.Branch+":base-only.txt"))
	assert.Equal(t, tip, gitOutput(t, dir, "rev-parse", next.Branch+"^"),
		"the replayed branch starts on the moved tip")
	assert.Empty(t, gitOutput(t, dir, "rev-list", "--merges", next.Base+".."+next.Branch))
	assert.NoDirExists(t, next.Worktree, "the resync materializes and removes the worktree")

	require.NotNil(t, next.Gate)
	assert.Equal(t, orchestrate.GateStageApproved, next.Gate.Stage)
	require.NotEmpty(t, next.Gate.Checks)
	assert.Equal(t, orchestrate.CheckPassed, next.Gate.Checks[0].State)
	assert.Equal(t, "verify-resync-a1.log", next.Gate.Checks[0].Log)
}

func TestResyncVerifyRunsFreshForOptedInChecks(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Commit = config.CommitCheckpoint
	cfg.Implement.Final.Verify = gateConfig("true")
	run, out, err := startRun(t, dir, cfg, &fakeHarness{}, false)
	require.NoError(t, err, out)

	// The plain command fails, so only the fresh command can pass. Without the
	// fresh set, the resync would run `false` and stop.
	run = setSavedFinalVerify(t, dir, run, config.VerifyConfig{
		MaxFails: 5,
		Checks: []config.CheckConfig{{
			Name:  "check-1",
			Run:   "false",
			Fresh: "true",
		}},
	})
	commitFile(t, dir, "base-only.txt", "base\n", "advance base")

	next, synced, err := orchestrate.Resync(context.Background(), orchestrate.ResyncOptions{
		ProjectDir: dir,
		Config:     cfg,
		Run:        run,
		Harness:    resyncHarness(&fakeHarness{}),
		Now:        func() time.Time { return fixedNow },
	})
	require.NoError(t, err)
	require.True(t, synced)
	require.Equal(t, orchestrate.Done, next.Status)
	require.NotNil(t, next.Gate)
	require.NotEmpty(t, next.Gate.Checks)
	assert.Equal(t, orchestrate.CheckPassed, next.Gate.Checks[0].State)
	logPath := filepath.Join(dir, ".good-vibes", "runs", next.ID, "verify-resync-a1.log")
	log, err := os.ReadFile(logPath) //nolint:gosec // path is a test fixture
	require.NoError(t, err)
	assert.Contains(t, string(log), "check-1 (passed, fresh")
}

func TestResyncSkipsWhenBaseDidNotMove(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Commit = config.CommitCheckpoint
	cfg.Implement.Final.Verify = gateConfig("true")
	run, out, err := startRun(t, dir, cfg, &fakeHarness{}, false)
	require.NoError(t, err, out)
	base := run.Base
	stage := run.Gate.Stage

	next, synced, err := orchestrate.Resync(context.Background(), orchestrate.ResyncOptions{
		ProjectDir: dir,
		Config:     cfg,
		Run:        run,
		Harness:    resyncHarness(&fakeHarness{}),
		Now:        func() time.Time { return fixedNow },
	})
	require.NoError(t, err)
	assert.False(t, synced)
	assert.Equal(t, base, next.Base)
	assert.Equal(t, stage, next.Gate.Stage)
	assert.Nil(t, next.Sync)
	assert.DirExists(t, next.Worktree, "a run with nothing to sync keeps its worktree")
}

func TestResyncConflictRunsIntegration(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Commit = config.CommitCheckpoint
	cfg.Implement.Final.Verify = gateConfig("test -f work.txt")
	var integrationPrompt string
	fake := &fakeHarness{skipWorkWrite: true}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		switch req.Step.Kind {
		case orchestrate.StepTask:
			return fsx.WriteFile(filepath.Join(req.Dir, "work.txt"), []byte("run\n"))
		case orchestrate.StepIntegrate:
			integrationPrompt = req.Prompt
			return fsx.WriteFile(filepath.Join(req.Dir, "work.txt"), []byte("resolved\n"))
		default:
			return nil
		}
	}
	run, out, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, out)
	require.Equal(t, orchestrate.Done, run.Status)

	// The base changes the same file the run changed, so the resync conflicts.
	tip := commitFile(t, dir, "work.txt", "base\n", "advance base")

	next, synced, err := orchestrate.Resync(context.Background(), orchestrate.ResyncOptions{
		ProjectDir: dir,
		Config:     cfg,
		Run:        run,
		Harness:    resyncHarness(fake),
		Now:        func() time.Time { return fixedNow },
	})
	require.NoError(t, err)
	require.True(t, synced)
	require.Equal(t, orchestrate.Done, next.Status)
	require.NotNil(t, next.Sync)
	assert.Nil(t, next.Sync.Problem)
	assert.Contains(t, next.Sync.Folded, "task-1")
	assert.Equal(t, []string{"work.txt"}, next.Sync.Resolved)
	assert.Equal(t, tip, next.Base)
	assert.Equal(t, "resolved", gitOutput(t, dir, "show", next.Branch+":work.txt"))
	assert.Empty(t, gitOutput(t, dir, "rev-list", "--merges", next.Base+".."+next.Branch))

	last := next.Checkpoints[len(next.Checkpoints)-1]
	assert.Equal(t, "sync", last.Name, "conflicting checkpoints fold into one sync checkpoint")
	require.NotEmpty(t, integrationPrompt)
	assert.Contains(t, integrationPrompt, "Sync the run with")
	assert.Contains(t, integrationPrompt, "work.txt")
	assert.Contains(t, integrationPrompt, "base's changes are already reviewed")
}

func TestResyncConflictAfterAutoCloseKeepsChangeFolderOut(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Commit = config.CommitCheckpoint
	cfg.Implement.Final.Verify = gateConfig("test -f work.txt")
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

	fake := &fakeHarness{skipWorkWrite: true}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		switch req.Step.Kind {
		case orchestrate.StepTask:
			return fsx.WriteFile(filepath.Join(req.Dir, "work.txt"), []byte("run\n"))
		case orchestrate.StepIntegrate:
			return fsx.WriteFile(filepath.Join(req.Dir, "work.txt"), []byte("resolved\n"))
		default:
			return nil
		}
	}
	run, out, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, out)
	require.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Close)
	require.True(t, run.Close.Closed())

	tip := commitFile(t, dir, "work.txt", "base\n", "advance base")
	next, synced, err := orchestrate.Resync(context.Background(), orchestrate.ResyncOptions{
		ProjectDir: dir,
		Config:     cfg,
		Run:        run,
		Harness:    resyncHarness(fake),
		Now:        func() time.Time { return fixedNow },
	})
	require.NoError(t, err)
	require.True(t, synced)
	require.Equal(t, orchestrate.Done, next.Status)
	require.NotNil(t, next.Sync)
	assert.Equal(t, []string{"work.txt"}, next.Sync.Resolved)

	files := gitOutput(t, dir, "ls-tree", "-r", "--name-only", next.Branch)
	assert.Contains(t, files, "work.txt")
	assert.Contains(t, files, "docs/decisions/rate-limit-api.md")
	assert.NotContains(t, files, "changes/rate-limit-api/",
		"the resync snapshot does not re-add a closed change folder")
	assert.Equal(t, "resolved", gitOutput(t, dir, "show", next.Branch+":work.txt"))
	assert.Equal(t, tip, next.Base)
}

func TestResyncVerifyFailureLeavesRunResumable(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Commit = config.CommitCheckpoint
	cfg.Implement.Final.Verify = gateConfig("true")
	run, out, err := startRun(t, dir, cfg, &fakeHarness{}, false)
	require.NoError(t, err, out)
	run = setSavedFinalVerify(t, dir, run, gateConfig("test -f missing-at-ship.txt"))
	tip := commitFile(t, dir, "base-only.txt", "base\n", "advance base")

	fake := &fakeHarness{}
	stopped, synced, err := orchestrate.Resync(context.Background(), orchestrate.ResyncOptions{
		ProjectDir: dir,
		Config:     cfg,
		Run:        run,
		Harness:    resyncHarness(fake),
		Now:        func() time.Time { return fixedNow },
	})
	require.ErrorIs(t, err, orchestrate.ErrStopped)
	require.True(t, synced)
	require.Equal(t, orchestrate.Stopped, stopped.Status)
	require.NotNil(t, stopped.Gate)
	assert.Equal(t, orchestrate.GateStageResync, stopped.Gate.Stage,
		"a stopped resync keeps the stage so a resume continues it")
	assert.Equal(t, tip, stopped.Base, "the base moved even though verify failed")
	assert.DirExists(t, stopped.Worktree)
	assert.Equal(t, tip, gitOutput(t, dir, "rev-parse", "refs/heads/"+stopped.BaseBranch),
		"the base branch is untouched")

	// Make the verify pass and resume through the normal run flow.
	store := orchestrate.NewStore(dir)
	resumedRun, loadErr := store.Load(stopped.ID)
	require.NoError(t, loadErr)
	resumedRun.Settings.FinalVerify = gateConfig("true")
	require.NoError(t, store.Save(resumedRun))

	resumed, out, err := startRun(t, dir, cfg, &fakeHarness{}, true)
	require.NoError(t, err, out)
	require.Equal(t, orchestrate.Done, resumed.Status)
	assert.Equal(t, tip, resumed.Base)
	require.NotNil(t, resumed.Gate)
	assert.Equal(t, orchestrate.GateStageApproved, resumed.Gate.Stage)
	assert.NoDirExists(t, resumed.Worktree)
	assert.Equal(t, "base", gitOutput(t, dir, "show", resumed.Branch+":base-only.txt"))
}

// TestResyncConflictKeepsEarlierSyncRef covers a gate sync that resolved a
// conflict, then a ship-time resync that conflicts again. Each sync keeps its
// own hidden ref so the earlier resolution stays inspectable.
func TestResyncConflictKeepsEarlierSyncRef(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Commit = config.CommitCheckpoint
	cfg.Implement.Final.Verify = gateConfig("true")
	moved := false
	fake := &fakeHarness{skipWorkWrite: true}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		switch req.Step.Kind {
		case orchestrate.StepTask:
			if err := fsx.WriteFile(filepath.Join(req.Dir, "work.txt"), []byte("run\n")); err != nil {
				return err
			}
			if moved {
				return nil
			}
			moved = true
			// The base changes the same file, so the gate sync conflicts.
			if err := fsx.WriteFile(filepath.Join(dir, "work.txt"), []byte("base\n")); err != nil {
				return err
			}
			gitRun(t, dir, "add", "work.txt")
			gitRun(t, dir, "commit", "-q", "-m", "advance base")
			return nil
		case orchestrate.StepIntegrate:
			return fsx.WriteFile(filepath.Join(req.Dir, "work.txt"), []byte("resolved\n"))
		default:
			return nil
		}
	}

	run, out, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, out)
	require.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Sync)
	firstTip := run.Sync.To
	firstRef := run.Checkpoints[len(run.Checkpoints)-1].Ref
	assert.Equal(t, "refs/good-vibes/rate-limit-api/sync-"+firstTip[:7], firstRef)

	// The base moves again after the gate, and the resync conflicts on the
	// same file.
	tip := commitFile(t, dir, "work.txt", "base again\n", "advance base again")
	next, synced, err := orchestrate.Resync(context.Background(), orchestrate.ResyncOptions{
		ProjectDir: dir,
		Config:     cfg,
		Run:        run,
		Harness:    resyncHarness(fake),
		Now:        func() time.Time { return fixedNow },
	})
	require.NoError(t, err)
	require.True(t, synced)
	require.Equal(t, orchestrate.Done, next.Status)
	require.NotNil(t, next.Sync)
	assert.Equal(t, tip, next.Sync.To)

	secondRef := next.Checkpoints[len(next.Checkpoints)-1].Ref
	assert.Equal(t, "refs/good-vibes/rate-limit-api/sync-"+tip[:7], secondRef)
	assert.NotEqual(t, firstRef, secondRef, "a second sync uses its own ref")

	repo := gitx.New(dir)
	for _, ref := range []string{firstRef, secondRef} {
		_, ok, refErr := repo.RefHash(ref)
		require.NoError(t, refErr)
		assert.True(t, ok, "sync ref %s is kept", ref)
	}
}

func TestResyncVerifyCheckpointsFixerEdits(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Commit = config.CommitCheckpoint
	cfg.Implement.Final.Verify = gateConfig("true")
	run, out, err := startRun(t, dir, cfg, &fakeHarness{}, false)
	require.NoError(t, err, out)

	// A resync verify fixer that writes files must be folded into the last
	// checkpoint so Materialize can remove the worktree and replay cleanly.
	run = setSavedFinalVerify(t, dir, run, gateConfig("printf 'fixed\\n' > fixer.txt"))
	tip := commitFile(t, dir, "base-only.txt", "base\n", "advance base")

	next, synced, err := orchestrate.Resync(context.Background(), orchestrate.ResyncOptions{
		ProjectDir: dir,
		Config:     cfg,
		Run:        run,
		Harness:    resyncHarness(&fakeHarness{}),
		Now:        func() time.Time { return fixedNow },
	})
	require.NoError(t, err)
	require.True(t, synced)
	require.Equal(t, orchestrate.Done, next.Status)
	assert.Equal(t, tip, next.Base)
	assert.NoDirExists(t, next.Worktree)
	assert.Equal(t, "fixed", gitOutput(t, dir, "show", next.Branch+":fixer.txt"))
}
