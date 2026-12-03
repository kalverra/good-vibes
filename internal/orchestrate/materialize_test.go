package orchestrate_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// recordingReplayer remembers the replay it was asked for.
type recordingReplayer struct {
	head   string
	err    error
	calls  int
	branch string
	base   string
	plans  []gitx.CommitPlan
	sign   bool
}

func (r *recordingReplayer) Replay(
	branch, base string,
	plans []gitx.CommitPlan,
	sign bool,
) (string, error) {
	r.calls++
	r.branch = branch
	r.base = base
	r.plans = plans
	r.sign = sign
	if r.err != nil {
		return "", r.err
	}
	return r.head, nil
}

// materializeFixture has two checkpoints in phase 1 and one in phase 2.
func materializeFixture() *orchestrate.Run {
	return &orchestrate.Run{
		ID:     "run-1",
		Slug:   "rate-limit-api",
		Branch: "gv/rate-limit-api",
		Base:   "base",
		Checkpoints: []orchestrate.Checkpoint{
			{Name: "task-1", Phase: 1, PhaseName: "Storage", Task: 1, Tree: "t1", Message: "Add one"},
			{Name: "task-2", Phase: 1, PhaseName: "Storage", Task: 2, Tree: "t2", Message: "Add two"},
			{Name: "task-3", Phase: 2, PhaseName: "API", Task: 3, Tree: "t3", Message: "Add three"},
		},
	}
}

func TestMaterializeGrouping(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		saved       string
		per         string
		wantPer     string
		wantCommits int
	}{
		{name: "empty falls back to task", wantPer: orchestrate.PerTask, wantCommits: 3},
		{
			name:        "empty keeps the saved grouping",
			saved:       orchestrate.PerPhase,
			wantPer:     orchestrate.PerPhase,
			wantCommits: 2,
		},
		{
			name:        "explicit per wins over the saved grouping",
			saved:       orchestrate.PerPhase,
			per:         orchestrate.PerSquash,
			wantPer:     orchestrate.PerSquash,
			wantCommits: 1,
		},
		{name: "per task", per: orchestrate.PerTask, wantPer: orchestrate.PerTask, wantCommits: 3},
		{name: "per phase", per: orchestrate.PerPhase, wantPer: orchestrate.PerPhase, wantCommits: 2},
		{name: "per squash", per: orchestrate.PerSquash, wantPer: orchestrate.PerSquash, wantCommits: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			run := materializeFixture()
			run.CommitPer = tt.saved
			repo := &recordingReplayer{head: "head-" + tt.name}

			result, err := orchestrate.Materialize(repo, run, orchestrate.MaterializeOptions{Per: tt.per})
			require.NoError(t, err)

			assert.Equal(t, "head-"+tt.name, result.Head)
			assert.Equal(t, tt.wantPer, result.Per)
			assert.Equal(t, tt.wantCommits, result.Commits)
			assert.Equal(t, "gv/rate-limit-api", repo.branch)
			assert.Equal(t, "base", repo.base)
			assert.Equal(t, result.Head, run.BranchHead)
			assert.Equal(t, tt.wantPer, run.CommitPer)
			assert.Len(t, repo.plans, tt.wantCommits)
		})
	}
}

// changeReplayer records the path diffs a replay asks for.
type changeReplayer struct {
	recordingReplayer
	changed func(from, to string) ([]string, error)
}

func (r *changeReplayer) ChangedPaths(from, to string) ([]string, error) {
	return r.changed(from, to)
}

func TestMaterializePassesChangedPaths(t *testing.T) {
	t.Parallel()
	run := materializeFixture()
	repo := &changeReplayer{
		changed: func(_, _ string) ([]string, error) {
			return []string{"docs/guide.md"}, nil
		},
	}
	repo.head = "typed-head"

	_, err := orchestrate.Materialize(repo, run, orchestrate.MaterializeOptions{Per: orchestrate.PerTask})
	require.NoError(t, err)
	require.Len(t, repo.plans, 3)
	for i, plan := range repo.plans {
		assert.Equal(t, "docs", strings.Split(plan.Message, ":")[0], "plan %d", i)
	}
}

func TestMaterializePassesSign(t *testing.T) {
	t.Parallel()
	run := materializeFixture()
	repo := &recordingReplayer{head: "signed-head"}

	_, err := orchestrate.Materialize(repo, run, orchestrate.MaterializeOptions{
		Per:  orchestrate.PerSquash,
		Sign: true,
	})
	require.NoError(t, err)

	assert.True(t, repo.sign)
	assert.Equal(t, "signed-head", run.BranchHead)
}

func TestMaterializeReplayErrorLeavesRunAlone(t *testing.T) {
	t.Parallel()
	run := materializeFixture()
	run.CommitPer = orchestrate.PerPhase
	run.BranchHead = "saved-head"
	repo := &recordingReplayer{err: errors.New("replay failed")}

	result, err := orchestrate.Materialize(repo, run, orchestrate.MaterializeOptions{
		Per: orchestrate.PerSquash,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "replay failed")

	assert.Equal(t, orchestrate.Materialized{}, result)
	assert.Equal(t, orchestrate.PerPhase, run.CommitPer)
	assert.Equal(t, "saved-head", run.BranchHead)
}

// newMaterializeProject creates a project with a stopped run, a worktree, and
// real checkpoints for two phases.
func newMaterializeProject(t *testing.T) (
	dir string,
	repo *gitx.Repo,
	store *orchestrate.Store,
	run *orchestrate.Run,
) {
	t.Helper()
	dir = t.TempDir()
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "base.txt"), []byte("base\n")))
	gitRun(t, dir, "init", "-q")
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "base")
	base := gitOutput(t, dir, "rev-parse", "HEAD")

	store = orchestrate.NewStore(dir)
	var err error
	run, err = store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	run.Branch = "gv/rate-limit-api"
	run.Base = base
	run.Status = orchestrate.Stopped
	worktreeDir := filepath.Join(dir, ".good-vibes", "worktrees", "rate-limit-api")
	worktree, err := gitx.New(dir).EnsureWorktree(worktreeDir, run.Branch, base)
	require.NoError(t, err)
	run.Worktree = worktreeDir

	files := []struct {
		name string
		body string
	}{
		{name: "one.txt", body: "one\n"},
		{name: "two.txt", body: "two\n"},
		{name: "three.txt", body: "three\n"},
	}
	for i, file := range files {
		require.NoError(t, fsx.WriteFile(filepath.Join(worktreeDir, file.name), []byte(file.body)))
		name := fmt.Sprintf("task-%d", i+1)
		snapshot, err := worktree.Snapshot(
			"refs/good-vibes/rate-limit-api/"+name,
			"Add "+file.name,
		)
		require.NoError(t, err)
		phase, phaseName := 1, "Storage"
		if i == 2 {
			phase, phaseName = 2, "API"
		}
		run.Checkpoints = append(run.Checkpoints, orchestrate.Checkpoint{
			Name:      name,
			Ref:       snapshot.Ref,
			Commit:    snapshot.Commit,
			Tree:      snapshot.Tree,
			Phase:     phase,
			PhaseName: phaseName,
			Task:      i + 1,
			Message:   "Add " + file.name,
			At:        fixedNow.Format(time.RFC3339),
		})
	}
	require.NoError(t, store.Save(run))
	return dir, gitx.New(dir), store, run
}

func TestStoreMaterializeSavesHead(t *testing.T) {
	t.Parallel()
	dir, repo, store, run := newMaterializeProject(t)
	run.CommitPer = orchestrate.PerPhase
	require.NoError(t, store.Save(run))

	result, err := store.Materialize(repo, run, orchestrate.MaterializeOptions{})
	require.NoError(t, err)

	assert.Equal(t, orchestrate.PerPhase, result.Per)
	assert.Equal(t, 2, result.Commits)
	tip := gitOutput(t, dir, "rev-parse", "refs/heads/"+run.Branch)
	assert.Equal(t, tip, result.Head)
	assert.DirExists(t, run.Worktree, "a stopped run keeps its worktree")

	stored, err := store.Load(run.ID)
	require.NoError(t, err)
	assert.Equal(t, tip, stored.BranchHead)
	assert.Equal(t, orchestrate.PerPhase, stored.CommitPer)

	// Repeating the replay keeps the same head.
	again, err := store.Materialize(repo, run, orchestrate.MaterializeOptions{})
	require.NoError(t, err)
	assert.Equal(t, result.Head, again.Head)
	assert.Equal(t, tip, gitOutput(t, dir, "rev-parse", "refs/heads/"+run.Branch))
}

func TestStoreMaterializeRefusesUncheckpointedEdits(t *testing.T) {
	t.Parallel()
	_, repo, store, run := newMaterializeProject(t)
	run.CommitPer = orchestrate.PerTask
	run.BranchHead = run.Base
	require.NoError(t, store.Save(run))
	require.NoError(t, fsx.WriteFile(filepath.Join(run.Worktree, "manual.txt"), []byte("manual\n")))

	_, err := store.Materialize(repo, run, orchestrate.MaterializeOptions{
		Per:            orchestrate.PerSquash,
		RemoveWorktree: true,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "did not checkpoint")
	assert.DirExists(t, run.Worktree, "manual work keeps the worktree alive")

	stored, err := store.Load(run.ID)
	require.NoError(t, err)
	assert.Equal(t, orchestrate.PerTask, stored.CommitPer)
	assert.Equal(t, run.Base, stored.BranchHead)
}

func TestStoreMaterializeWithoutWorktree(t *testing.T) {
	t.Parallel()
	dir, repo, store, run := newMaterializeProject(t)
	require.NoError(t, os.RemoveAll(run.Worktree))

	result, err := store.Materialize(repo, run, orchestrate.MaterializeOptions{
		Per:            orchestrate.PerSquash,
		RemoveWorktree: true,
	})
	require.NoError(t, err)

	assert.Equal(t, orchestrate.PerSquash, result.Per)
	assert.Equal(t, 1, result.Commits)
	assert.NoDirExists(t, run.Worktree)
	tip := gitOutput(t, dir, "rev-parse", "refs/heads/"+run.Branch)
	assert.Equal(t, tip, result.Head)

	stored, err := store.Load(run.ID)
	require.NoError(t, err)
	assert.Equal(t, tip, stored.BranchHead)
}

func TestStoreMaterializeReplayErrorDoesNotSave(t *testing.T) {
	t.Parallel()
	_, repo, store, run := newMaterializeProject(t)
	run.CommitPer = orchestrate.PerTask
	run.BranchHead = strings.Repeat("a", 40)
	run.Base = strings.Repeat("d", 40)
	require.NoError(t, store.Save(run))

	_, err := store.Materialize(repo, run, orchestrate.MaterializeOptions{
		Per: orchestrate.PerSquash,
	})
	require.Error(t, err)

	assert.Equal(t, orchestrate.PerTask, run.CommitPer)
	assert.Equal(t, strings.Repeat("a", 40), run.BranchHead)

	stored, err := store.Load(run.ID)
	require.NoError(t, err)
	assert.Equal(t, orchestrate.PerTask, stored.CommitPer)
	assert.Equal(t, strings.Repeat("a", 40), stored.BranchHead)
}
