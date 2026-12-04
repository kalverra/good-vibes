package gitx_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/gitx"
)

func TestLandBlockersListsDirtyFilesTheBranchTouches(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)
	_, err := repo.EnsureWorktree(dir, "feature", "")
	require.NoError(t, err)

	write(t, filepath.Join(dir, "changes", "x", "proposal.md"), "proposal\n")
	write(t, filepath.Join(dir, "changes", "x", "design.md"), "design\n")
	write(t, filepath.Join(dir, "base.txt"), "branch\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "feature")
	require.NoError(t, repo.RemoveWorktree(dir))

	// The main tree keeps an untracked copy of the change folder and a
	// modified tracked file the branch also changes.
	write(t, filepath.Join(root, "changes", "x", "proposal.md"), "proposal\n")
	write(t, filepath.Join(root, "changes", "x", "design.md"), "design\n")
	write(t, filepath.Join(root, "base.txt"), "branch\n")
	// A dirty file the branch does not touch must not block the merge.
	write(t, filepath.Join(root, "unrelated.txt"), "local\n")

	blockers, err := repo.LandBlockers("feature", gitx.LandMerge)
	require.NoError(t, err)
	require.Len(t, blockers, 3)

	byPath := map[string]gitx.LandBlocker{}
	for _, blocker := range blockers {
		byPath[blocker.Path] = blocker
	}
	assert.True(t, byPath["changes/x/proposal.md"].Untracked)
	assert.True(t, byPath["changes/x/design.md"].Untracked)
	assert.False(t, byPath["base.txt"].Untracked)
	assert.Equal(
		t,
		gitOutput(t, root, "hash-object", "changes/x/proposal.md"),
		byPath["changes/x/proposal.md"].Hash,
	)
	assert.Equal(
		t,
		gitOutput(t, root, "hash-object", "base.txt"),
		byPath["base.txt"].Hash,
	)

	_, err = repo.LandBlockers("", gitx.LandMerge)
	require.Error(t, err)
}

func TestHashObjectsHashesEveryPathInOneCall(t *testing.T) {
	t.Parallel()
	root, _ := newWorktreeRepo(t)
	write(t, filepath.Join(root, "a b.txt"), "spaced\n")
	repo := gitx.New(root)

	repo.ResetGitCalls()
	hashes, err := repo.HashObjects([]string{"base.txt", "a b.txt"})
	require.NoError(t, err)
	assert.Equal(t, []string{
		gitOutput(t, root, "hash-object", "base.txt"),
		gitOutput(t, root, "hash-object", "a b.txt"),
	}, hashes)
	assert.Equal(t, int64(1), repo.GitCalls(), "every path hashes in one git call")

	repo.ResetGitCalls()
	empty, err := repo.HashObjects(nil)
	require.NoError(t, err)
	assert.Empty(t, empty)
	assert.Zero(t, repo.GitCalls(), "an empty list starts no git process")
}

func TestLandBlockersIgnoresFilesOnlyMainChanged(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)
	_, err := repo.EnsureWorktree(dir, "feature", "")
	require.NoError(t, err)
	write(t, filepath.Join(dir, "feature.txt"), "feature\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "feature")
	require.NoError(t, repo.RemoveWorktree(dir))

	// Main moves on, changing a file the branch never touched.
	write(t, filepath.Join(root, "base.txt"), "main\n")
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "-m", "main")
	write(t, filepath.Join(root, "base.txt"), "local\n")

	blockers, err := repo.LandBlockers("feature", gitx.LandMerge)
	require.NoError(t, err)
	assert.Empty(t, blockers, "a file only main changed is not a merge blocker")
}

func TestRestorePathUnstagesStagedAdd(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "tracked.txt"), "base\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "base")
	write(t, filepath.Join(dir, "new.txt"), "new\n")
	git(t, dir, "add", "new.txt")
	require.Equal(t, "A  new.txt", gitOutput(t, dir, "status", "--porcelain"))

	// Landing moves the file aside before restoring the path, so the worktree
	// copy is already gone.
	require.NoError(t, os.Remove(filepath.Join(dir, "new.txt")))
	require.NoError(t, gitx.New(dir).RestorePath("new.txt"))

	assert.Empty(t, gitOutput(t, dir, "status", "--porcelain"))
}

func TestLandBlockersCleanTree(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)
	_, err := repo.EnsureWorktree(dir, "feature", "")
	require.NoError(t, err)
	write(t, filepath.Join(dir, "feature.txt"), "feature\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "feature")
	require.NoError(t, repo.RemoveWorktree(dir))

	blockers, err := repo.LandBlockers("feature", gitx.LandMerge)
	require.NoError(t, err)
	assert.Empty(t, blockers)
}

func TestInspectLandingClassifiesDirtyFiles(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)
	_, err := repo.EnsureWorktree(dir, "feature", "")
	require.NoError(t, err)

	write(t, filepath.Join(dir, "changes", "x", "proposal.md"), "proposal\n")
	write(t, filepath.Join(dir, "changes", "x", "design.md"), "design\n")
	write(t, filepath.Join(dir, "base.txt"), "branch\n")
	write(t, filepath.Join(dir, "code.txt"), "branch\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "feature")
	require.NoError(t, repo.RemoveWorktree(dir))

	// The main tree keeps the run's start copy of proposal.md, edits design.md,
	// matches the branch on base.txt, and has its own code.txt and extra file.
	write(t, filepath.Join(root, "changes", "x", "proposal.md"), "proposal\n")
	write(t, filepath.Join(root, "changes", "x", "design.md"), "edited\n")
	write(t, filepath.Join(root, "base.txt"), "branch\n")
	write(t, filepath.Join(root, "code.txt"), "local\n")
	write(t, filepath.Join(root, "unrelated.txt"), "local\n")

	startCopy := map[string]string{
		"changes/x/proposal.md": gitOutput(t, root, "hash-object", "changes/x/proposal.md"),
	}
	pre, err := repo.InspectLanding("feature", "changes/x", startCopy, gitx.LandMerge, false)
	require.NoError(t, err)

	current, err := repo.CurrentBranch()
	require.NoError(t, err)
	assert.Equal(t, current, pre.CurrentBranch)
	assert.Equal(t, "feature", pre.Branch)
	assert.True(t, pre.FastForward)
	assert.Equal(t, []string{"base.txt", "changes/x/proposal.md"}, blockerPaths(pre.SafeBackups))
	assert.Equal(t, []string{"changes/x/design.md"}, blockerPaths(pre.StaleChange))
	assert.Equal(t, []string{"code.txt"}, blockerPaths(pre.DirtyConflicts))
	assert.Equal(t, 1, pre.UnrelatedDirty)
	assert.Equal(t, gitx.BlockerSafe, pre.SafeBackups[0].Kind)
	assert.Equal(t, gitx.BlockerStaleChange, pre.StaleChange[0].Kind)
	assert.Equal(t, gitx.BlockerDirtyFile, pre.DirtyConflicts[0].Kind)

	_, err = repo.InspectLanding("", "changes/x", nil, gitx.LandMerge, false)
	require.Error(t, err)
}

func TestInspectLandingCheckoutCountsFilesMainChangedAfterBranchPoint(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)
	_, err := repo.EnsureWorktree(dir, "feature", "")
	require.NoError(t, err)
	write(t, filepath.Join(dir, "feature.txt"), "feature\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "feature")
	require.NoError(t, repo.RemoveWorktree(dir))

	// Main moves on after the branch point, then the working tree dirties the
	// same file. A merge leaves it alone, but a checkout would replace it.
	write(t, filepath.Join(root, "base.txt"), "main\n")
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "-m", "main")
	write(t, filepath.Join(root, "base.txt"), "local\n")

	merge, err := repo.InspectLanding("feature", "changes/x", nil, gitx.LandMerge, false)
	require.NoError(t, err)
	assert.Empty(t, merge.DirtyConflicts, "a merge does not touch a file only main changed")
	assert.Equal(t, 1, merge.UnrelatedDirty)

	checkout, err := repo.InspectLanding("feature", "changes/x", nil, gitx.LandCheckout, false)
	require.NoError(t, err)
	assert.Equal(t, []string{"base.txt"}, blockerPaths(checkout.DirtyConflicts))
	assert.Zero(t, checkout.UnrelatedDirty)
}

func TestInspectLandingCleanChangeClassifiesUntrackedChangeFiles(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)
	_, err := repo.EnsureWorktree(dir, "feature", "")
	require.NoError(t, err)

	// The branch wrote the ADR and removed changes/x/, so neither HEAD nor the
	// branch contains changes/x/.
	write(t, filepath.Join(dir, "docs", "decisions", "x.md"), "adr\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "close x")
	require.NoError(t, repo.RemoveWorktree(dir))

	// The main tree still holds untracked files under changes/x/: proposal.md
	// matches startCopy, design.md was edited, extra.md is new, plus an
	// unrelated dirty file outside changes/x/.
	write(t, filepath.Join(root, "changes", "x", "proposal.md"), "proposal\n")
	write(t, filepath.Join(root, "changes", "x", "design.md"), "edited\n")
	write(t, filepath.Join(root, "changes", "x", "extra.md"), "extra\n")
	write(t, filepath.Join(root, "unrelated.txt"), "local\n")

	startCopy := map[string]string{
		"changes/x/proposal.md": gitOutput(t, root, "hash-object", "changes/x/proposal.md"),
	}

	withoutClean, err := repo.InspectLanding("feature", "changes/x", startCopy, gitx.LandMerge, false)
	require.NoError(t, err)
	assert.Empty(t, withoutClean.SafeBackups)
	assert.Empty(t, withoutClean.StaleChange)
	assert.Equal(t, 4, withoutClean.UnrelatedDirty)

	for _, mode := range []gitx.LandMode{gitx.LandMerge, gitx.LandCheckout} {
		pre, err := repo.InspectLanding("feature", "changes/x", startCopy, mode, true)
		require.NoError(t, err)
		assert.Equal(t, []string{"changes/x/proposal.md"}, blockerPaths(pre.SafeBackups))
		assert.Equal(t, []string{"changes/x/design.md", "changes/x/extra.md"}, blockerPaths(pre.StaleChange))
		assert.Empty(t, pre.DirtyConflicts)
		assert.Equal(t, 1, pre.UnrelatedDirty)
		assert.Equal(t, gitx.BlockerSafe, pre.SafeBackups[0].Kind)
		assert.Equal(t, gitx.BlockerStaleChange, pre.StaleChange[0].Kind)
		assert.Equal(t, gitx.BlockerStaleChange, pre.StaleChange[1].Kind)
	}
}

func TestStashPathsAndPop(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "tracked.txt"), "base\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "base")
	write(t, filepath.Join(dir, "tracked.txt"), "local\n")
	write(t, filepath.Join(dir, "new.txt"), "untracked\n")
	write(t, filepath.Join(dir, "keep.txt"), "keep local\n")
	repo := gitx.New(dir)

	require.NoError(t, repo.StashPaths("land test", []string{"tracked.txt", "new.txt"}))

	assert.Equal(t, "base\n", readFile(t, filepath.Join(dir, "tracked.txt")))
	assert.NoFileExists(t, filepath.Join(dir, "new.txt"))
	assert.Equal(t, "keep local\n", readFile(t, filepath.Join(dir, "keep.txt")),
		"paths outside the list stay in the working tree")

	require.NoError(t, repo.StashPop())

	assert.Equal(t, "local\n", readFile(t, filepath.Join(dir, "tracked.txt")))
	assert.Equal(t, "untracked\n", readFile(t, filepath.Join(dir, "new.txt")))

	require.NoError(t, repo.StashPaths("no paths", nil))
}

// blockerPaths lists the paths in blockers, in order.
func blockerPaths(blockers []gitx.LandBlocker) []string {
	paths := make([]string, 0, len(blockers))
	for _, blocker := range blockers {
		paths = append(paths, blocker.Path)
	}
	return paths
}

func TestMergeBranchConflictAborts(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	configureRepo(t, root)
	repo := gitx.New(root)
	_, err := repo.EnsureWorktree(dir, "feature", "")
	require.NoError(t, err)
	write(t, filepath.Join(dir, "base.txt"), "feature\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "feature")
	require.NoError(t, repo.RemoveWorktree(dir))

	write(t, filepath.Join(root, "base.txt"), "main\n")
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "-m", "main")
	mainHead := gitOutput(t, root, "rev-parse", "HEAD")

	conflicts, err := repo.MergeBranch("feature")
	require.Error(t, err)
	assert.Equal(t, []string{"base.txt"}, conflicts)

	assert.Equal(t, "main\n", readFile(t, filepath.Join(root, "base.txt")))
	assert.Equal(t, mainHead, gitOutput(t, root, "rev-parse", "HEAD"), "the merge did not land")
	assert.Empty(t, gitOutput(t, root, "status", "--porcelain"), "the aborted merge left the tree clean")
}
