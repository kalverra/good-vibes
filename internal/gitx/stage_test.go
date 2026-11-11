package gitx_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/gitx"
)

// TestStageAllStagesAroundRunFolder covers both probe outcomes. A run file
// stays out of the index whether or not the project ignores the folder, and
// only the unignored folder keeps the reset.
func TestStageAllStagesAroundRunFolder(t *testing.T) {
	t.Parallel()
	for _, ignored := range []bool{true, false} {
		name := "unignored"
		if ignored {
			name = "ignored"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := newRepo(t)
			if ignored {
				write(t, filepath.Join(dir, ".gitignore"), ".good-vibes/\n")
			}
			write(t, filepath.Join(dir, "a.txt"), "a\n")
			commitAll(t, dir, "2026-10-01T12:00:00Z", "base")

			write(t, filepath.Join(dir, ".good-vibes", "runs", "run.json"), "{}\n")
			write(t, filepath.Join(dir, "a.txt"), "b\n")

			repo := gitx.New(dir)
			require.NoError(t, repo.StageAll())

			assert.Empty(t, gitOutput(t, dir, "ls-files", "--", ".good-vibes"), "run state stays out")
			assert.Equal(t, "a.txt", gitOutput(t, dir, "diff", "--cached", "--name-only"),
				"real changes are still staged")

			// The probe answer is reused, so a settled stage costs one add
			// when the folder is ignored and keeps the reset when it is not.
			repo.ResetGitCalls()
			require.NoError(t, repo.StageAll())
			want := int64(1)
			if !ignored {
				want = 2
			}
			assert.Equal(t, want, repo.GitCalls())
		})
	}
}

// TestStageAllKeepsResetWhenRunFolderIsTracked covers the other probe outcome:
// a run folder whose files a commit tracks must keep the reset.
func TestStageAllKeepsResetWhenRunFolderIsTracked(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, ".good-vibes", "runs", "run.json"), "{}\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "run state is tracked")
	write(t, filepath.Join(dir, ".gitignore"), ".good-vibes/\n")
	commitAll(t, dir, "2026-10-02T12:00:00Z", "ignore the run folder from now on")

	repo := gitx.New(dir)
	require.NoError(t, repo.StageAll())

	repo.ResetGitCalls()
	require.NoError(t, repo.StageAll())
	assert.Equal(t, int64(2), repo.GitCalls(), "a tracked run folder keeps the reset")
}

// TestStageAllUnstagesHandStagedRunFile checks the unignored probe outcome with
// a run file a person staged by hand: the reset keeps it out of the tree.
func TestStageAllUnstagesHandStagedRunFile(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "a.txt"), "a\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "base")

	write(t, filepath.Join(dir, ".good-vibes", "runs", "run.json"), "{}\n")
	git(t, dir, "add", ".good-vibes/runs/run.json")
	require.NotEmpty(t, gitOutput(t, dir, "ls-files", "--", ".good-vibes"))

	require.NoError(t, gitx.New(dir).StageAll())

	assert.Empty(t, gitOutput(t, dir, "ls-files", "--", ".good-vibes"),
		"a hand-staged run file leaves the index")
}

// TestTreeMatchesSnapshotTree pins the rule commit replay depends on: the tree
// a worktree reports is the tree its next checkpoint saves, ignored run folder
// or not.
func TestTreeMatchesSnapshotTree(t *testing.T) {
	t.Parallel()
	for _, ignored := range []bool{true, false} {
		name := "unignored"
		if ignored {
			name = "ignored"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := newRepo(t)
			if ignored {
				write(t, filepath.Join(root, ".gitignore"), ".good-vibes/\n")
			}
			write(t, filepath.Join(root, "base.txt"), "base\n")
			commitAll(t, root, "2026-10-01T12:00:00Z", "base")
			dir := filepath.Join(t.TempDir(), "run")

			worktree, err := gitx.New(root).EnsureWorktree(dir, "gv/tree", "")
			require.NoError(t, err)
			write(t, filepath.Join(dir, "new.txt"), "new\n")
			write(t, filepath.Join(dir, ".good-vibes", "runs", "run.json"), "{}\n")
			if !ignored {
				// A hand-staged run file is what the reset has to undo.
				git(t, dir, "add", ".good-vibes/runs/run.json")
			}

			tree, err := worktree.Tree()
			require.NoError(t, err)
			snapshot, err := worktree.Snapshot("refs/good-vibes/tree/task-1", "tree matches")
			require.NoError(t, err)
			assert.Equal(t, tree, snapshot.Tree, "a snapshot saves the tree Tree reported")
		})
	}
}
