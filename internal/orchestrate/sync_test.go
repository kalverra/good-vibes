package orchestrate_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func TestRebaseCheckpointsMergesOntoNewBase(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	gitRun(t, dir, "init", "-q")
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "base.txt"), []byte("base\n")))
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "base")
	base := gitOutput(t, dir, "rev-parse", "HEAD")
	baseBranch := gitOutput(t, dir, "rev-parse", "--abbrev-ref", "HEAD")

	gitRun(t, dir, "checkout", "-q", "-b", "run")
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "one.txt"), []byte("one\n")))
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "one")
	oneTree := gitOutput(t, dir, "rev-parse", "HEAD^{tree}")
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "two.txt"), []byte("two\n")))
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "two")
	twoTree := gitOutput(t, dir, "rev-parse", "HEAD^{tree}")

	gitRun(t, dir, "checkout", "-q", baseBranch)
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "base-only.txt"), []byte("new base\n")))
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "advance base")
	target := gitOutput(t, dir, "rev-parse", "HEAD")

	run := &orchestrate.Run{Checkpoints: []orchestrate.Checkpoint{
		{Name: "task-1", Ref: "refs/good-vibes/x/task-1", Tree: oneTree, Message: "one"},
		{Name: "task-2", Ref: "refs/good-vibes/x/task-2", Tree: twoTree, Message: "two"},
	}}
	repo := gitx.New(dir)
	oldCommits := make(map[string]string, len(run.Checkpoints))
	for _, checkpoint := range run.Checkpoints {
		commit, err := repo.CommitTree(checkpoint.Tree, base, checkpoint.Message)
		require.NoError(t, err)
		require.NoError(t, repo.UpdateRef(checkpoint.Ref, commit))
		oldCommits[checkpoint.Ref] = commit
	}

	outcome, err := orchestrate.NewStore(dir).RebaseCheckpoints(repo, run, base, target)
	require.NoError(t, err)
	assert.Empty(t, outcome.Conflicts)
	assert.Empty(t, outcome.Folded)
	require.Len(t, outcome.Checkpoints, 2)

	first := outcome.Checkpoints[0]
	assert.NotEqual(t, oneTree, first.Tree, "the first checkpoint gains the base's file")
	assert.Equal(t, target, gitOutput(t, dir, "rev-parse", first.Commit+"^"))
	assert.Equal(t, "new base", gitOutput(t, dir, "show", first.Commit+":base-only.txt"))
	assert.Equal(t, "one", gitOutput(t, dir, "show", first.Commit+":one.txt"))

	second := outcome.Checkpoints[1]
	assert.Equal(t, first.Commit, gitOutput(t, dir, "rev-parse", second.Commit+"^"))
	assert.Equal(t, "two", gitOutput(t, dir, "show", second.Commit+":two.txt"))

	for _, checkpoint := range outcome.Checkpoints {
		ref, ok, err := repo.RefHash(checkpoint.Ref)
		require.NoError(t, err)
		require.True(t, ok)
		assert.Equal(t, checkpoint.Commit, ref)
		assert.NotEqual(t, "refs/good-vibes/x/"+checkpoint.Name, checkpoint.Ref,
			"a rebased checkpoint gets a new ref")
	}
	for ref, commit := range oldCommits {
		old, ok, err := repo.RefHash(ref)
		require.NoError(t, err)
		require.True(t, ok)
		assert.Equal(t, commit, old, "the old ref stays for inspection")
	}
}

func TestRebaseCheckpointsFoldsAfterTheFirstConflict(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	gitRun(t, dir, "init", "-q")
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "file.txt"), []byte("top\nmiddle\nbottom\n")))
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "base")
	base := gitOutput(t, dir, "rev-parse", "HEAD")
	baseTree := gitOutput(t, dir, "rev-parse", "HEAD^{tree}")
	baseBranch := gitOutput(t, dir, "rev-parse", "--abbrev-ref", "HEAD")

	gitRun(t, dir, "checkout", "-q", "-b", "run")
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "file.txt"), []byte("top\nrun\nbottom\n")))
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "run change")
	runTree := gitOutput(t, dir, "rev-parse", "HEAD^{tree}")

	gitRun(t, dir, "checkout", "-q", baseBranch)
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "file.txt"), []byte("top\nbase\nbottom\n")))
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "base change")
	target := gitOutput(t, dir, "rev-parse", "HEAD")

	run := &orchestrate.Run{Checkpoints: []orchestrate.Checkpoint{
		{Name: "task-1", Ref: "refs/good-vibes/x/task-1", Tree: baseTree, Message: "one"},
		{Name: "task-2", Ref: "refs/good-vibes/x/task-2", Tree: runTree, Message: "two"},
	}}
	repo := gitx.New(dir)
	outcome, err := orchestrate.NewStore(dir).RebaseCheckpoints(repo, run, base, target)
	require.NoError(t, err)
	assert.Equal(t, []string{"task-2"}, outcome.Folded)
	assert.Equal(t, []string{"file.txt"}, outcome.Conflicts)
	require.Len(t, outcome.Checkpoints, 1)
	assert.Equal(t, "task-1", outcome.Checkpoints[0].Name)

	_, ok, err := repo.RefHash("refs/good-vibes/x/task-1")
	require.NoError(t, err)
	assert.False(t, ok, "a conflicted rebase moves no ref")
}

func TestRunSyncsBaseBeforeFinalGate(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Commit = config.CommitUnsigned
	cfg.Implement.Final.Verify = gateConfig("test -f base-only.txt")
	moved := false
	fake := &fakeHarness{onWorker: func(_ *fakeHarness, req harness.Request) error {
		if moved || req.Step.Kind != orchestrate.StepTask {
			return nil
		}
		moved = true
		if err := fsx.WriteFile(filepath.Join(dir, "base-only.txt"), []byte("base\n")); err != nil {
			return err
		}
		gitRun(t, dir, "add", "base-only.txt")
		gitRun(t, dir, "commit", "-q", "-m", "advance base")
		return nil
	}}

	run, out, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, out)
	require.Equal(t, orchestrate.Done, run.Status)

	baseTip := gitOutput(t, dir, "rev-parse", run.BaseBranch)
	require.NotNil(t, run.Sync)
	assert.NotEqual(t, run.Sync.From, run.Sync.To)
	assert.Equal(t, run.Sync.To, run.Base)
	assert.Equal(t, baseTip, run.Base)
	assert.Empty(t, run.Sync.Folded)

	assert.Equal(t, "base", gitOutput(t, dir, "show", run.Branch+":base-only.txt"))
	assert.Equal(t, baseTip, gitOutput(t, dir, "rev-parse", run.Branch+"^"),
		"the replayed branch starts on the synced base")
	assert.Empty(t, gitOutput(t, dir, "rev-list", "--merges", run.Base+".."+run.Branch))
	require.NotNil(t, run.Gate)
	assert.Equal(t, orchestrate.GateStageApproved, run.Gate.Stage)
}

func TestRunSyncRegeneratesDerivedConflictWithoutRound(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Commit = config.CommitUnsigned
	cfg.Implement.Final.Verify = gateConfig("true")
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "docs", "base.md"), []byte(`---
id: base
title: Base
type: concept
summary: A doc the base already had.
---

# Base

Body.
`)))
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "docs", "llms.txt"),
		[]byte("# rate-limit-api\n\n- [Base](base.md)\n"),
	))
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "seed docs")

	moved := false
	fake := &fakeHarness{skipWorkWrite: true}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepTask {
			return nil
		}
		if err := fsx.WriteFile(filepath.Join(req.Dir, "docs", "run.md"), []byte(`---
id: run
title: Run
type: concept
summary: A doc the run added.
---

# Run

Body.
`)); err != nil {
			return err
		}
		if err := fsx.WriteFile(
			filepath.Join(req.Dir, "docs", "llms.txt"),
			[]byte("# rate-limit-api\n\n- [Run](run.md)\n"),
		); err != nil {
			return err
		}
		if moved {
			return nil
		}
		moved = true
		// The base adds its own doc and rewrites the same index, so the sync
		// conflicts only in the derived file.
		if err := fsx.WriteFile(filepath.Join(dir, "docs", "other.md"), []byte(`---
id: other
title: Other
type: concept
summary: A doc the base added.
---

# Other

Body.
`)); err != nil {
			return err
		}
		if err := fsx.WriteFile(
			filepath.Join(dir, "docs", "llms.txt"),
			[]byte("# rate-limit-api\n\n- [Other](other.md)\n"),
		); err != nil {
			return err
		}
		gitRun(t, dir, "add", "docs")
		gitRun(t, dir, "commit", "-q", "-m", "advance base with a doc")
		return nil
	}

	run, out, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, out)
	require.Equal(t, orchestrate.Done, run.Status)

	require.NotNil(t, run.Sync)
	assert.Nil(t, run.Sync.Problem, "a derived-only sync needs no integration round")
	assert.Equal(t, 1, fake.workerCount(), "only the task ran")
	assert.Equal(t, gitOutput(t, dir, "rev-parse", run.BaseBranch), run.Base)

	index := gitOutput(t, dir, "show", run.Branch+":docs/llms.txt")
	assert.Contains(t, index, "[Base](base.md)")
	assert.Contains(t, index, "[Run](run.md)")
	assert.Contains(t, index, "[Other](other.md)", "the regenerated map lists both sides")
	assert.NotContains(t, index, "<<<<<<<", "the derived file holds no marker")
}

func TestRunSyncRegeneratesDerivedAfterMixedConflict(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Commit = config.CommitUnsigned
	cfg.Implement.Final.Verify = gateConfig("true")
	cfg.Implement.Verify.Checks = append(cfg.Implement.Verify.Checks, projectFixCheck(t))
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "docs", "base.md"), []byte(`---
id: base
title: Base
type: concept
summary: A doc the base already had.
---

# Base

Body.
`)))
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "docs", "llms.txt"),
		[]byte("# rate-limit-api\n\n- [Base](base.md)\n"),
	))
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "seed docs")

	moved := false
	var savedProblem orchestrate.IntegrationProblem
	fake := &fakeHarness{skipWorkWrite: true}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		switch req.Step.Kind {
		case orchestrate.StepTask:
			if err := fsx.WriteFile(filepath.Join(req.Dir, "docs", "run.md"), []byte(`---
id: run
title: Run
type: concept
summary: A doc the run added.
---

# Run

Body.
`)); err != nil {
				return err
			}
			if err := fsx.WriteFile(
				filepath.Join(req.Dir, "docs", "llms.txt"),
				[]byte("# rate-limit-api\n\n- [Run](run.md)\n"),
			); err != nil {
				return err
			}
			if err := fsx.WriteFile(filepath.Join(req.Dir, "work.txt"), []byte("run\n")); err != nil {
				return err
			}
			if moved {
				return nil
			}
			moved = true
			// The base changes the same file the run does and adds its own doc,
			// so the sync conflicts in a hand-written file and the index.
			if err := fsx.WriteFile(filepath.Join(dir, "docs", "other.md"), []byte(`---
id: other
title: Other
type: concept
summary: A doc the base added.
---

# Other

Body.
`)); err != nil {
				return err
			}
			if err := fsx.WriteFile(
				filepath.Join(dir, "docs", "llms.txt"),
				[]byte("# rate-limit-api\n\n- [Other](other.md)\n"),
			); err != nil {
				return err
			}
			if err := fsx.WriteFile(filepath.Join(dir, "work.txt"), []byte("base\n")); err != nil {
				return err
			}
			gitRun(t, dir, "add", "-A")
			gitRun(t, dir, "commit", "-q", "-m", "advance base")
			return nil
		case orchestrate.StepIntegrate:
			if saved, err := orchestrate.NewStore(dir).Latest(runSlug); err == nil &&
				saved.Sync != nil && saved.Sync.Problem != nil {
				savedProblem = *saved.Sync.Problem
			}
			return fsx.WriteFile(filepath.Join(req.Dir, "work.txt"), []byte("resolved\n"))
		default:
			return nil
		}
	}

	run, out, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, out)
	require.Equal(t, orchestrate.Done, run.Status)

	require.NotNil(t, run.Sync)
	assert.Nil(t, run.Sync.Problem, "the resolved sync clears its problem")
	assert.Equal(t, []string{"work.txt"}, savedProblem.Conflicts,
		"the saved problem names only the file a worker must resolve")
	assert.Equal(t, []string{"docs/llms.txt"}, savedProblem.Derived)

	index := gitOutput(t, dir, "show", run.Branch+":docs/llms.txt")
	assert.Contains(t, index, "[Base](base.md)")
	assert.Contains(t, index, "[Run](run.md)",
		"the gate's fix step regenerates the index after the worker resolves the rest")
	assert.Contains(t, index, "[Other](other.md)")
	assert.NotContains(t, index, "<<<<<<<", "the regenerated file holds no marker")
}

func TestRunSkipsSyncWhenBaseDidNotMove(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	run, out, err := startRun(t, dir, cfg, &fakeHarness{}, false)
	require.NoError(t, err, out)
	require.Equal(t, orchestrate.Done, run.Status)
	assert.Nil(t, run.Sync)
	assert.Equal(t, gitOutput(t, dir, "rev-parse", run.BaseBranch), run.Base)
}

func TestRunSyncConflictResolvesThroughIntegration(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Commit = config.CommitUnsigned
	cfg.Implement.Final.Verify = gateConfig("grep -q resolved work.txt")
	cfg.Implement.Final.Reviewers = []string{"fake"}
	moved := false
	var integrationPrompt string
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
			// The base branch changes the same file the run does, so the sync
			// cannot merge them.
			if err := fsx.WriteFile(filepath.Join(dir, "work.txt"), []byte("base\n")); err != nil {
				return err
			}
			gitRun(t, dir, "add", "work.txt")
			gitRun(t, dir, "commit", "-q", "-m", "advance base")
			return nil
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

	require.NotNil(t, run.Sync)
	assert.Nil(t, run.Sync.Problem, "the resolved sync clears its problem")
	assert.Equal(t, []string{"task-1"}, run.Sync.Folded)
	assert.Equal(t, []string{"work.txt"}, run.Sync.Resolved)
	assert.Equal(t, gitOutput(t, dir, "rev-parse", run.BaseBranch), run.Base)
	assert.Equal(t, "resolved", gitOutput(t, dir, "show", run.Branch+":work.txt"))

	last := run.Checkpoints[len(run.Checkpoints)-1]
	assert.Equal(t, "sync", last.Name, "the conflicting checkpoints fold into one sync checkpoint")
	assert.Equal(t, 1, last.Phase)
	assert.Empty(t, gitOutput(t, dir, "rev-list", "--merges", run.Base+".."+run.Branch),
		"a rebased branch stays linear")

	require.NotEmpty(t, integrationPrompt)
	assert.Contains(t, integrationPrompt, "Sync the run with")
	assert.Contains(t, integrationPrompt, "work.txt")
	assert.Contains(t, integrationPrompt, "base's changes are already reviewed")

	fake.mu.Lock()
	defer fake.mu.Unlock()
	var finalPrompt string
	for _, request := range fake.reviewerRequests {
		if request.Step.Kind == orchestrate.StepFinalReview {
			finalPrompt = request.Prompt
		}
	}
	require.NotEmpty(t, finalPrompt)
	assert.Contains(t, finalPrompt, "base sync resolved: work.txt")
}

func TestRunSyncConflictResumesIntegration(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.MaxRounds = 1
	cfg.Implement.Verify = gateConfig(`! grep -q '<<<<<<<' work.txt`)
	cfg.Implement.Verify.MaxFails = 1
	cfg.Implement.Final.Verify = gateConfig("true")
	moved := false
	stuck := &fakeHarness{skipWorkWrite: true}
	stuck.onWorker = func(_ *fakeHarness, req harness.Request) error {
		switch req.Step.Kind {
		case orchestrate.StepTask:
			if err := fsx.WriteFile(filepath.Join(req.Dir, "work.txt"), []byte("run\n")); err != nil {
				return err
			}
			if moved {
				return nil
			}
			moved = true
			if err := fsx.WriteFile(filepath.Join(dir, "work.txt"), []byte("base\n")); err != nil {
				return err
			}
			gitRun(t, dir, "add", "work.txt")
			gitRun(t, dir, "commit", "-q", "-m", "advance base")
			return nil
		case orchestrate.StepIntegrate:
			// Leave the markers in place so the integration verify fails.
			return nil
		default:
			return nil
		}
	}

	stopped, out, err := startRun(t, dir, cfg, stuck, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, out)
	require.NotNil(t, stopped.Sync)
	require.NotNil(t, stopped.Sync.Problem)
	assert.Contains(t, stopped.Sync.Problem.Conflicts, "work.txt")

	fixing := &fakeHarness{skipWorkWrite: true}
	fixing.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind == orchestrate.StepIntegrate {
			return fsx.WriteFile(filepath.Join(req.Dir, "work.txt"), []byte("resolved\n"))
		}
		return nil
	}
	resumed, out, err := startRun(t, dir, cfg, fixing, true)
	require.NoError(t, err, out)
	require.Equal(t, orchestrate.Done, resumed.Status)
	assert.Nil(t, resumed.Sync.Problem)
	assert.Equal(t, []string{"work.txt"}, resumed.Sync.Resolved)
	assert.Equal(t, "resolved\n", readDesign(t, filepath.Join(runWorktree(t, dir), "work.txt")))
	assert.Equal(t, 1, fixing.workerCount(), "the resume runs only the integration turn")
}
