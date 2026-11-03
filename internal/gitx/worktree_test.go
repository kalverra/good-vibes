package gitx_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/gitx"
)

// newWorktreeRepo returns a repo with one commit and the path for a linked
// worktree outside the repo folder.
func newWorktreeRepo(t *testing.T) (root, worktree string) {
	t.Helper()
	root = newRepo(t)
	write(t, filepath.Join(root, ".gitignore"), ".good-vibes/\n")
	write(t, filepath.Join(root, "base.txt"), "base\n")
	commitAll(t, root, "2026-10-01T12:00:00Z", "base")
	worktree = filepath.Join(t.TempDir(), "run")
	return root, worktree
}

func TestEnsureWorktreeCreates(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)
	base, ok, err := repo.RefHash("HEAD")
	require.NoError(t, err)
	require.True(t, ok)

	worktree, err := repo.EnsureWorktree(dir, "gv/rate-limit-api", base)
	require.NoError(t, err)
	assert.Equal(t, dir, worktree.Dir)
	assert.Equal(t, "gv/rate-limit-api", worktree.Branch)
	assert.FileExists(t, filepath.Join(dir, "base.txt"))

	branch, err := gitx.New(dir).CurrentBranch()
	require.NoError(t, err)
	assert.Equal(t, "gv/rate-limit-api", branch)

	head, err := worktree.Head()
	require.NoError(t, err)
	assert.Equal(t, base, head)
}

func TestEnsureWorktreeReuses(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)

	first, err := repo.EnsureWorktree(dir, "gv/rate-limit-api", "")
	require.NoError(t, err)
	second, err := repo.EnsureWorktree(dir, "gv/rate-limit-api", "")
	require.NoError(t, err)
	assert.Equal(t, first.Dir, second.Dir)
	assert.Equal(t, first.Branch, second.Branch)
}

func TestEnsureWorktreeRejectsWrongBranch(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)
	_, err := repo.EnsureWorktree(dir, "gv/one", "")
	require.NoError(t, err)

	_, err = repo.EnsureWorktree(dir, "gv/two", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `is on branch "gv/one"`)
}

func TestEnsureWorktreeRejectsCheckedOutBranch(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)
	_, err := repo.EnsureWorktree(dir, "gv/one", "")
	require.NoError(t, err)

	other := filepath.Join(t.TempDir(), "other")
	_, err = repo.EnsureWorktree(other, "gv/one", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already checked out")
}

func TestEnsureWorktreeNeedsCommit(t *testing.T) {
	t.Parallel()
	root := newRepo(t)

	_, err := gitx.New(root).EnsureWorktree(filepath.Join(t.TempDir(), "run"), "gv/x", "")
	require.ErrorIs(t, err, gitx.ErrNoCommits)
}

func TestSnapshotWritesRefWithoutMovingBranch(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)
	worktree, err := repo.EnsureWorktree(dir, "gv/rate-limit-api", "")
	require.NoError(t, err)
	base, err := worktree.Head()
	require.NoError(t, err)

	write(t, filepath.Join(dir, "tracked.txt"), "one\n")
	write(t, filepath.Join(dir, "nested", "deep.txt"), "deep\n")
	write(t, filepath.Join(dir, ".good-vibes", "runs", "state.json"), "{}\n")

	snapshot, err := worktree.Snapshot("refs/good-vibes/rate-limit-api/task-1", "Add tracked.txt")
	require.NoError(t, err)
	assert.Equal(t, "refs/good-vibes/rate-limit-api/task-1", snapshot.Ref)
	assert.NotEmpty(t, snapshot.Commit)
	assert.NotEmpty(t, snapshot.Tree)

	head, err := worktree.Head()
	require.NoError(t, err)
	assert.Equal(t, base, head, "a checkpoint must not move the branch")

	hash, ok, err := repo.RefHash(snapshot.Ref)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, snapshot.Commit, hash)

	branchHead, ok, err := gitx.New(dir).RefHash("refs/heads/gv/rate-limit-api")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, base, branchHead)

	// The snapshot tree holds the new files but not the run folder.
	git(t, dir, "cat-file", "-e", snapshot.Commit+":tracked.txt")
	git(t, dir, "cat-file", "-e", snapshot.Commit+":nested/deep.txt")
	if _, err := os.Stat(filepath.Join(dir, ".good-vibes")); err == nil {
		assert.NotContains(t, treePaths(t, dir, snapshot.Commit), ".good-vibes")
	}
}

func TestSnapshotRejectsForeignRef(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	worktree, err := gitx.New(root).EnsureWorktree(dir, "gv/x", "")
	require.NoError(t, err)

	_, err = worktree.Snapshot("refs/heads/main", "nope")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "refs/good-vibes/")
}

func TestDiffAndChangedSince(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	worktree, err := gitx.New(root).EnsureWorktree(dir, "gv/x", "")
	require.NoError(t, err)
	base, err := worktree.Head()
	require.NoError(t, err)

	write(t, filepath.Join(dir, "base.txt"), "changed\n")
	write(t, filepath.Join(dir, "new.txt"), "new\n")

	diff, err := worktree.DiffSince(base)
	require.NoError(t, err)
	assert.Contains(t, diff, "-base")
	assert.Contains(t, diff, "+changed")
	assert.Contains(t, diff, "+new")

	changed, err := worktree.ChangedSince(base)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"base.txt", "new.txt"}, changed)

	snapshot, err := worktree.Snapshot("refs/good-vibes/x/task-1", "first task")
	require.NoError(t, err)
	diff, err = worktree.DiffSince(snapshot.Commit)
	require.NoError(t, err)
	assert.Empty(t, diff, "a checkpoint is the review base for the next task")

	write(t, filepath.Join(dir, "base.txt"), "again\n")
	diff, err = worktree.DiffSince(snapshot.Commit)
	require.NoError(t, err)
	assert.Contains(t, diff, "+again")
	assert.NotContains(t, diff, "+new")
}

func TestRemoveWorktree(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)
	worktree, err := repo.EnsureWorktree(dir, "gv/x", "")
	require.NoError(t, err)

	require.NoError(t, worktree.Remove(true))
	assert.NoDirExists(t, dir)
	_, ok, err := repo.RefHash("refs/heads/gv/x")
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestRemoveWorktreeRemovesDirAndKeepsBranch(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)
	_, err := repo.EnsureWorktree(dir, "feature", "")
	require.NoError(t, err)
	require.Len(t, worktreeLines(t, root), 2)

	require.NoError(t, repo.RemoveWorktree(dir))

	assert.NoDirExists(t, dir)
	assert.Len(t, worktreeLines(t, root), 1, "the worktree registration is pruned")
	_, ok, err := repo.RefHash("refs/heads/feature")
	require.NoError(t, err)
	assert.True(t, ok, "RemoveWorktree leaves the branch alone")
}

func TestRemoveWorktreeMissingDirIsNotAnError(t *testing.T) {
	t.Parallel()
	root, _ := newWorktreeRepo(t)

	require.NoError(t, gitx.New(root).RemoveWorktree(filepath.Join(t.TempDir(), "gone")))
}

func TestRemoveWorktreeMissingDirPrunesMetadata(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)
	_, err := repo.EnsureWorktree(dir, "feature", "")
	require.NoError(t, err)
	require.NoError(t, os.RemoveAll(dir))
	require.Len(t, worktreeLines(t, root), 2)

	require.NoError(t, repo.RemoveWorktree(dir))

	assert.Len(t, worktreeLines(t, root), 1, "stale worktree metadata is pruned")
}

func TestRemoveWorktreeAcceptsRelativePath(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	rel, err := filepath.Rel(root, dir)
	require.NoError(t, err)
	repo := gitx.New(root)
	_, err = repo.EnsureWorktree(dir, "feature", "")
	require.NoError(t, err)

	require.NoError(t, repo.RemoveWorktree(rel))

	assert.NoDirExists(t, dir)
}

// worktreeLines returns the connected worktree entries git reports.
func worktreeLines(t *testing.T, dir string) []string {
	t.Helper()
	return strings.Split(gitOutput(t, dir, "worktree", "list", "--porcelain"), "\n\n")
}

// treePaths lists the paths in a commit.
func treePaths(t *testing.T, dir, commit string) string {
	t.Helper()
	return gitOutput(t, dir, "ls-tree", "-r", "--name-only", commit)
}

// gitOutput runs git and returns stdout.
func gitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	//nolint:gosec // test helper with fixed arguments
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	require.NoError(t, err, "git %s", strings.Join(args, " "))
	return strings.TrimSpace(string(out))
}

func TestProjectNameUsesMainWorktree(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	_, err := gitx.New(root).EnsureWorktree(dir, "gv/name", "")
	require.NoError(t, err)

	assert.Equal(t, filepath.Base(root), gitx.New(root).ProjectName())
	assert.Equal(t, filepath.Base(root), gitx.New(dir).ProjectName())
}

func TestProjectNameFallsBackOutsideGit(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "plain")
	require.NoError(t, os.MkdirAll(dir, 0o750))
	assert.Equal(t, "plain", gitx.New(dir).ProjectName())
}
