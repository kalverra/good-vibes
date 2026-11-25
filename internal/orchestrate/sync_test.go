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

func TestRunSkipsSyncWhenBaseDidNotMove(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	run, out, err := startRun(t, dir, cfg, &fakeHarness{}, false)
	require.NoError(t, err, out)
	require.Equal(t, orchestrate.Done, run.Status)
	assert.Nil(t, run.Sync)
	assert.Equal(t, gitOutput(t, dir, "rev-parse", run.BaseBranch), run.Base)
}
