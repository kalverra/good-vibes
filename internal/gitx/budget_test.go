package gitx_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/gitx"
)

// TestGitProcessBudgets pins the git processes each operation starts. Another
// call per operation raises the cost of every run, so a change here has to be
// deliberate.
func TestGitProcessBudgets(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	worktree, err := gitx.New(root).EnsureWorktree(dir, "gv/budget", "")
	require.NoError(t, err)
	write(t, filepath.Join(dir, "a.txt"), "a\n")

	// A fresh repo asks git twice whether the run folder can be staged, once.
	cold := gitx.New(dir)
	cold.ResetGitCalls()
	require.NoError(t, cold.StageAll())
	assert.LessOrEqual(t, cold.GitCalls(), int64(3), "first stage probes the run folder and adds")

	repo := worktree.StageRepo()
	// Warm the probe so the budgets below measure the steady state.
	_, err = worktree.Tree()
	require.NoError(t, err)

	repo.ResetGitCalls()
	require.NoError(t, repo.StageAll())
	assert.Equal(t, int64(1), repo.GitCalls(), "a safe run folder needs one add")

	repo.ResetGitCalls()
	_, err = worktree.Tree()
	require.NoError(t, err)
	assert.LessOrEqual(t, repo.GitCalls(), int64(2), "Tree stages and writes a tree")

	repo.ResetGitCalls()
	_, err = worktree.ChangedSince("")
	require.NoError(t, err)
	assert.LessOrEqual(t, repo.GitCalls(), int64(2), "ChangedSince stages and lists a diff")

	repo.ResetGitCalls()
	_, err = worktree.Attributes([]string{"a.txt"}, gitx.GeneratedAttributes)
	require.NoError(t, err)
	assert.Equal(t, int64(1), repo.GitCalls(), "Attributes asks git once for every path")

	repo.ResetGitCalls()
	_, err = worktree.Attributes(nil, gitx.GeneratedAttributes)
	require.NoError(t, err)
	assert.Zero(t, repo.GitCalls(), "an empty diff asks git nothing")

	repo.ResetGitCalls()
	_, err = worktree.Snapshot("refs/good-vibes/budget/task-1", "first task")
	require.NoError(t, err)
	assert.LessOrEqual(t, repo.GitCalls(), int64(4),
		"Snapshot stages, writes a tree, commits the tree, and moves the ref")

	// The work tree's shape is fixed, so repeating a lookup reuses the answer.
	repo.ResetGitCalls()
	assert.True(t, repo.IsRepo())
	assert.True(t, repo.IsRepo())
	assert.Equal(t, int64(1), repo.GitCalls(), "IsRepo asks git once")

	repo.ResetGitCalls()
	top, err := repo.Root()
	require.NoError(t, err)
	again, err := repo.Root()
	require.NoError(t, err)
	assert.Equal(t, top, again)
	assert.Equal(t, int64(1), repo.GitCalls(), "Root asks git once")

	repo.ResetGitCalls()
	_, err = repo.ChangedFiles()
	require.NoError(t, err)
	_, err = repo.ChangedFiles()
	require.NoError(t, err)
	assert.LessOrEqual(t, repo.GitCalls(), int64(3),
		"ChangedFiles asks for the project prefix once")

	// One call supplies both git dirs, so a later ref read starts nothing.
	repo.ResetGitCalls()
	_, err = repo.CommonDir()
	require.NoError(t, err)
	_, err = repo.CommonDir()
	require.NoError(t, err)
	assert.Equal(t, int64(1), repo.GitCalls(), "CommonDir resolves both git dirs once")

	repo.ResetGitCalls()
	_, _, err = repo.RefHash("refs/heads/gv/budget")
	require.NoError(t, err)
	assert.Zero(t, repo.GitCalls(), "a warm ref read starts no git process")
}
