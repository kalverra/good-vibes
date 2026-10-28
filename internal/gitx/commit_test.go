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

	again, err := gitx.New(root).Replay("gv/x", base, []gitx.CommitPlan{
		{Tree: first.Tree, Message: "Add one", Date: "2026-10-28T12:00:00Z"},
		{Tree: second.Tree, Message: "Add two", Date: "2026-10-28T12:00:00Z"},
	}, false)
	require.NoError(t, err)
	assert.Equal(t, head, again, "replay is idempotent for the same plans and signing")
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
