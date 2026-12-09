package gitx_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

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

// TestTreeAndSnapshotIgnoreAnotherProcessIndexLock pins the fix for a run that
// stopped with "Unable to create .../index.lock: File exists". Staging happens
// in a private index, so a git process another person or agent started can hold
// the worktree's index lock without failing the snapshot, and the real index
// keeps what that person staged.
func TestTreeAndSnapshotIgnoreAnotherProcessIndexLock(t *testing.T) {
	t.Parallel()
	root := newRepo(t)
	write(t, filepath.Join(root, "a.txt"), "a\n")
	commitAll(t, root, "2026-10-01T12:00:00Z", "base")

	write(t, filepath.Join(root, "a.txt"), "staged\n")
	git(t, root, "add", "a.txt")
	write(t, filepath.Join(root, "a.txt"), "worktree\n")

	lock := filepath.Join(root, ".git", "index.lock")
	require.NoError(t, os.WriteFile(lock, []byte("another process\n"), 0o600))

	worktree := &gitx.Worktree{Dir: root}
	tree, err := worktree.Tree()
	require.NoError(t, err)
	assert.Equal(t, "worktree", gitOutput(t, root, "show", tree+":a.txt"),
		"the tree holds the worktree content, not the staged content")

	snapshot, err := worktree.Snapshot("refs/good-vibes/lock/task-1", "snapshot while locked")
	require.NoError(t, err)
	assert.Equal(t, tree, snapshot.Tree, "a snapshot saves the same tree Tree reported")

	require.NoError(t, os.Remove(lock))
	assert.Equal(t, "staged", gitOutput(t, root, "show", ":a.txt"),
		"the real index keeps its staged content")
	assert.Equal(t, "a.txt", gitOutput(t, root, "diff", "--cached", "--name-only"),
		"the private stage does not change what the worktree shows as staged")
}

// TestTreeStagesAFileRewrittenInTheIndexSecond pins the racy-timestamp rule the
// private index copy must keep. A file rewritten at the same size within the
// second the index was written looks clean by stat, so git has to treat it as
// racy and re-hash it. A copy with a fresh mtime would trust the stat and
// snapshot the old content.
func TestTreeStagesAFileRewrittenInTheIndexSecond(t *testing.T) {
	t.Parallel()
	root := newRepo(t)
	path := filepath.Join(root, "a.txt")
	write(t, path, "aaa\n")
	commitAll(t, root, "2026-10-01T12:00:00Z", "base")

	stamp := time.Now().Add(-time.Hour).Truncate(time.Second)
	require.NoError(t, os.Chtimes(path, stamp, stamp))
	git(t, root, "add", "a.txt")
	require.NoError(t, os.Chtimes(filepath.Join(root, ".git", "index"), stamp, stamp))
	require.NoError(t, os.WriteFile(path, []byte("bbb\n"), 0o600))
	require.NoError(t, os.Chtimes(path, stamp, stamp))

	tree, err := (&gitx.Worktree{Dir: root}).Tree()
	require.NoError(t, err)
	assert.Equal(t, "bbb", gitOutput(t, root, "show", tree+":a.txt"))
}

// TestStageAllWaitsOutAnotherProcessIndexLock pins the retry for the commands
// that still write the worktree's own index. A short lock is waited out, so a
// person or agent staging in the same worktree does not stop the command.
func TestStageAllWaitsOutAnotherProcessIndexLock(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "a.txt"), "a\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "base")
	write(t, filepath.Join(dir, "a.txt"), "b\n")

	lock := filepath.Join(dir, ".git", "index.lock")
	require.NoError(t, os.WriteFile(lock, []byte("another process\n"), 0o600))
	go func() {
		time.Sleep(200 * time.Millisecond)
		_ = os.Remove(lock)
	}()

	require.NoError(t, gitx.New(dir).StageAll())
	assert.Equal(t, "a.txt", gitOutput(t, dir, "diff", "--cached", "--name-only"))
}
