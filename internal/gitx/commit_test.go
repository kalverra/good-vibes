package gitx_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/gitx"
)

func TestReplayBuildsCommitsFromTrees(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	worktree, err := gitx.New(root).EnsureWorktree(dir, "gv/x", "")
	require.NoError(t, err)
	base, ok, err := gitx.New(root).RefHash("HEAD")
	require.NoError(t, err)
	require.True(t, ok)

	write(t, filepath.Join(dir, "one.txt"), "one\n")
	first, err := worktree.Snapshot("refs/good-vibes/x/task-1", "Add one")
	require.NoError(t, err)
	write(t, filepath.Join(dir, "two.txt"), "two\n")
	second, err := worktree.Snapshot("refs/good-vibes/x/task-2", "Add two")
	require.NoError(t, err)

	head, err := gitx.New(root).Replay("gv/x", base, []gitx.CommitPlan{
		{Tree: first.Tree, Message: "Add one", Date: "2026-10-28T12:00:00Z"},
		{Tree: second.Tree, Message: "Add two", Date: "2026-10-28T12:00:00Z"},
	}, false)
	require.NoError(t, err)

	subjects := gitOutput(t, dir, "log", "--format=%s", base+"..HEAD")
	assert.Equal(t, "Add two\nAdd one", subjects)
	files := gitOutput(t, dir, "ls-tree", "-r", "--name-only", "HEAD")
	assert.ElementsMatch(t, []string{".gitignore", "base.txt", "one.txt", "two.txt"}, strings.Split(files, "\n"))

	again, err := worktree.Replay("gv/x", base, []gitx.CommitPlan{
		{Tree: first.Tree, Message: "Add one", Date: "2026-10-28T12:00:00Z"},
		{Tree: second.Tree, Message: "Add two", Date: "2026-10-28T12:00:00Z"},
	}, false)
	require.NoError(t, err)
	assert.Equal(t, head, again, "worktree.Replay is idempotent for the same plans and signing")
}

func TestReplayGroupsTrees(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	worktree, err := gitx.New(root).EnsureWorktree(dir, "gv/x", "")
	require.NoError(t, err)
	base, ok, err := gitx.New(root).RefHash("HEAD")
	require.NoError(t, err)
	require.True(t, ok)

	write(t, filepath.Join(dir, "one.txt"), "one\n")
	first, err := worktree.Snapshot("refs/good-vibes/x/task-1", "Add one")
	require.NoError(t, err)
	write(t, filepath.Join(dir, "two.txt"), "two\n")
	second, err := worktree.Snapshot("refs/good-vibes/x/task-2", "Add two")
	require.NoError(t, err)

	_, err = gitx.New(root).Replay("gv/x", base, []gitx.CommitPlan{
		{Tree: second.Tree, Message: "Squash"},
	}, false)
	require.NoError(t, err)

	subjects := gitOutput(t, dir, "log", "--format=%s", base+"..HEAD")
	assert.Equal(t, "Squash", subjects)
	assert.Equal(t, second.Tree, gitOutput(t, dir, "rev-parse", "HEAD^{tree}"))
	assert.NotEqual(t, first.Tree, second.Tree)
}

func TestReplayValidatesPlans(t *testing.T) {
	t.Parallel()
	root, _ := newWorktreeRepo(t)
	repo := gitx.New(root)

	_, err := repo.Replay("", "abc", []gitx.CommitPlan{{Tree: "t", Message: "m"}}, false)
	require.Error(t, err)
	_, err = repo.Replay("gv/x", "", []gitx.CommitPlan{{Tree: "t", Message: "m"}}, false)
	require.Error(t, err)
	_, err = repo.Replay("gv/x", "abc", nil, false)
	require.Error(t, err)
	_, err = repo.Replay("gv/x", "abc", []gitx.CommitPlan{{Message: "m"}}, false)
	require.Error(t, err)
	_, err = repo.Replay("gv/x", "abc", []gitx.CommitPlan{{Tree: "t"}}, false)
	require.Error(t, err)
}

func TestDeleteRefsWithPrefix(t *testing.T) {
	t.Parallel()
	root, _ := newWorktreeRepo(t)
	repo := gitx.New(root)
	git(t, root, "update-ref", "refs/good-vibes/x/task-1", "HEAD")
	git(t, root, "update-ref", "refs/good-vibes/x/task-2", "HEAD")
	git(t, root, "update-ref", "refs/good-vibes/other/task-1", "HEAD")

	deleted, err := repo.DeleteRefsWithPrefix("refs/good-vibes/x/")
	require.NoError(t, err)
	assert.Equal(t, 2, deleted)
	_, ok, err := repo.RefHash("refs/good-vibes/other/task-1")
	require.NoError(t, err)
	assert.True(t, ok, "refs outside the prefix are kept")

	deleted, err = repo.DeleteRefsWithPrefix("refs/good-vibes/x/")
	require.NoError(t, err)
	assert.Equal(t, 0, deleted, "an empty prefix is not an error")

	_, err = repo.DeleteRefsWithPrefix("")
	require.Error(t, err)
}

func TestMergeBranchFastForwards(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)
	_, err := repo.EnsureWorktree(dir, "feature", "")
	require.NoError(t, err)
	write(t, filepath.Join(dir, "feature.txt"), "one\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "feature")
	featureHead, ok, err := repo.RefHash("refs/heads/feature")
	require.NoError(t, err)
	require.True(t, ok)
	require.NoError(t, repo.RemoveWorktree(dir))

	conflicts, err := repo.MergeBranch("feature")
	require.NoError(t, err)
	assert.Empty(t, conflicts)

	head, err := repo.Head()
	require.NoError(t, err)
	assert.Equal(t, featureHead, head, "a fast-forward keeps the branch commit")
	assert.FileExists(t, filepath.Join(root, "feature.txt"))

	_, err = repo.MergeBranch("")
	require.Error(t, err)
}

func TestMergeBranchDivergedFallsBackToMergeCommit(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	configureRepo(t, root)
	repo := gitx.New(root)
	_, err := repo.EnsureWorktree(dir, "feature", "")
	require.NoError(t, err)
	write(t, filepath.Join(dir, "feature.txt"), "feature\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "feature")
	require.NoError(t, repo.RemoveWorktree(dir))

	write(t, filepath.Join(root, "main.txt"), "main\n")
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "-m", "main")

	conflicts, err := repo.MergeBranch("feature")
	require.NoError(t, err)
	assert.Empty(t, conflicts)

	assert.FileExists(t, filepath.Join(root, "feature.txt"))
	assert.FileExists(t, filepath.Join(root, "main.txt"))
	parents := strings.Fields(gitOutput(t, root, "log", "-1", "--format=%P"))
	assert.Len(t, parents, 2, "diverged histories get a merge commit")
}

func TestFastForwardMovesAndRefusesDivergedHistory(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	configureRepo(t, root)
	repo := gitx.New(root)
	_, err := repo.EnsureWorktree(dir, "feature", "")
	require.NoError(t, err)
	write(t, filepath.Join(dir, "feature.txt"), "feature\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "feature")
	featureHead, ok, err := repo.RefHash("refs/heads/feature")
	require.NoError(t, err)
	require.True(t, ok)
	require.NoError(t, repo.RemoveWorktree(dir))

	moved, err := repo.FastForward("feature")
	require.NoError(t, err)
	assert.True(t, moved)
	head, err := repo.Head()
	require.NoError(t, err)
	assert.Equal(t, featureHead, head)

	// Diverged histories are not fast-forwarded, and no merge commit appears.
	_, err = repo.EnsureWorktree(dir, "other", "")
	require.NoError(t, err)
	write(t, filepath.Join(dir, "other.txt"), "other\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "other")
	require.NoError(t, repo.RemoveWorktree(dir))
	write(t, filepath.Join(root, "main.txt"), "main\n")
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "-m", "main")
	before, err := repo.Head()
	require.NoError(t, err)

	moved, err = repo.FastForward("other")
	require.NoError(t, err)
	assert.False(t, moved)
	after, err := repo.Head()
	require.NoError(t, err)
	assert.Equal(t, before, after, "a refused fast-forward leaves HEAD alone")

	_, err = repo.FastForward("")
	require.Error(t, err)
}

func TestCheckout(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)
	_, err := repo.EnsureWorktree(dir, "feature", "")
	require.NoError(t, err)
	require.NoError(t, repo.RemoveWorktree(dir))

	require.NoError(t, repo.Checkout("feature"))
	current, err := repo.CurrentBranch()
	require.NoError(t, err)
	assert.Equal(t, "feature", current)

	require.Error(t, repo.Checkout("missing"))
	require.Error(t, repo.Checkout(""))
}

func TestDeleteMergedBranch(t *testing.T) {
	t.Parallel()
	root, _ := newWorktreeRepo(t)
	repo := gitx.New(root)
	initial, err := repo.CurrentBranch()
	require.NoError(t, err)

	git(t, root, "branch", "merged")
	deleted, err := repo.DeleteMergedBranch("merged")
	require.NoError(t, err)
	assert.True(t, deleted)
	_, ok, err := repo.RefHash("refs/heads/merged")
	require.NoError(t, err)
	assert.False(t, ok)

	git(t, root, "branch", "current")
	require.NoError(t, repo.Checkout("current"))
	deleted, err = repo.DeleteMergedBranch("current")
	require.NoError(t, err)
	assert.False(t, deleted, "the current branch is never deleted")

	git(t, root, "branch", "unmerged")
	require.NoError(t, repo.Checkout("unmerged"))
	write(t, filepath.Join(root, "unmerged.txt"), "unmerged\n")
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "-m", "unmerged")
	require.NoError(t, repo.Checkout(initial))
	deleted, err = repo.DeleteMergedBranch("unmerged")
	require.NoError(t, err)
	assert.False(t, deleted, "an unmerged branch is kept")

	deleted, err = repo.DeleteMergedBranch("missing")
	require.NoError(t, err)
	assert.False(t, deleted)

	deleted, err = repo.DeleteMergedBranch("")
	require.NoError(t, err)
	assert.False(t, deleted)
}

// configureRepo pins signing off, so merges that create commits work the same
// on every machine. TestMain supplies the fixed identity.
func configureRepo(t *testing.T, dir string) {
	t.Helper()
	git(t, dir, "config", "commit.gpgsign", "false")
}
