package gitx_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/gitx"
)

// branchCommit checks out branch at base, writes files, commits them, and
// returns the new commit.
func branchCommit(t *testing.T, dir, base, branch, message string, files map[string]string) string {
	t.Helper()
	git(t, dir, "checkout", "-q", "-B", branch, base)
	for path, content := range files {
		write(t, filepath.Join(dir, path), content)
	}
	commitAll(t, dir, "2026-10-02T12:00:00Z", message)
	return gitOutput(t, dir, "rev-parse", "HEAD")
}

func TestMergeTreesClean(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "a.txt"), "base\n")
	write(t, filepath.Join(dir, "b.txt"), "base\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "base")
	base := gitOutput(t, dir, "rev-parse", "HEAD")

	ours := branchCommit(t, dir, base, "ours", "ours", map[string]string{"a.txt": "ours\n"})
	theirs := branchCommit(t, dir, base, "theirs", "theirs", map[string]string{
		"b.txt":   "theirs\n",
		"new.txt": "new\n",
	})
	git(t, dir, "checkout", "-q", base)

	result, err := gitx.New(dir).MergeTrees(base, ours, theirs)
	require.NoError(t, err)
	assert.NotEmpty(t, result.Tree)
	assert.Empty(t, result.Conflicts)

	assert.Equal(t, "ours", gitOutput(t, dir, "cat-file", "-p", result.Tree+":a.txt"))
	assert.Equal(t, "theirs", gitOutput(t, dir, "cat-file", "-p", result.Tree+":b.txt"))
	assert.Equal(t, "new", gitOutput(t, dir, "cat-file", "-p", result.Tree+":new.txt"))

	head := gitOutput(t, dir, "rev-parse", "HEAD")
	assert.Equal(t, base, head, "merge-tree must not move the branch")
	assert.Equal(t, "base\n", readFile(t, filepath.Join(dir, "a.txt")), "merge-tree must not touch the worktree")
	assert.Empty(t, gitOutput(t, dir, "status", "--porcelain"))
}

func TestMergeTreesReportsConflicts(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "one.txt"), "top\nmiddle\nbottom\n")
	write(t, filepath.Join(dir, "two words.txt"), "alpha\nbeta\ngamma\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "base")
	base := gitOutput(t, dir, "rev-parse", "HEAD")

	ours := branchCommit(t, dir, base, "ours", "ours", map[string]string{
		"one.txt":       "top\nours\nbottom\n",
		"two words.txt": "alpha\nours\ngamma\n",
	})
	theirs := branchCommit(t, dir, base, "theirs", "theirs", map[string]string{
		"one.txt":       "top\ntheirs\nbottom\n",
		"two words.txt": "alpha\ntheirs\ngamma\n",
	})
	git(t, dir, "checkout", "-q", base)

	result, err := gitx.New(dir).MergeTrees(base, ours, theirs)
	require.NoError(t, err, "a conflict is a result, not a failure")
	assert.NotEmpty(t, result.Tree)
	assert.ElementsMatch(t, []string{"one.txt", "two words.txt"}, result.Conflicts)

	content := gitOutput(t, dir, "cat-file", "-p", result.Tree+":one.txt")
	assert.Contains(t, content, "<<<<<<<")
	assert.Contains(t, content, "|||||||", "zdiff3 markers carry the common ancestor")
	assert.Contains(t, content, "=======")
	assert.Contains(t, content, ">>>>>>>")

	assert.Equal(t, base, gitOutput(t, dir, "rev-parse", "HEAD"))
	assert.Equal(t, "top\nmiddle\nbottom\n", readFile(t, filepath.Join(dir, "one.txt")))
}

func TestMergeTreesAcceptsTrees(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "a.txt"), "base\n")
	write(t, filepath.Join(dir, "b.txt"), "base\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "base")
	base := gitOutput(t, dir, "rev-parse", "HEAD")

	ours := branchCommit(t, dir, base, "ours", "ours", map[string]string{"a.txt": "ours\n"})
	theirs := branchCommit(t, dir, base, "theirs", "theirs", map[string]string{"b.txt": "theirs\n"})
	git(t, dir, "checkout", "-q", base)

	result, err := gitx.New(dir).MergeTrees(
		gitOutput(t, dir, "rev-parse", base+"^{tree}"),
		gitOutput(t, dir, "rev-parse", ours+"^{tree}"),
		gitOutput(t, dir, "rev-parse", theirs+"^{tree}"),
	)
	require.NoError(t, err)
	assert.Empty(t, result.Conflicts)
	assert.Equal(t, "ours", gitOutput(t, dir, "cat-file", "-p", result.Tree+":a.txt"))
	assert.Equal(t, "theirs", gitOutput(t, dir, "cat-file", "-p", result.Tree+":b.txt"))
}

func TestMergeTreesNeedsRevisions(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "a.txt"), "base\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "base")
	head := gitOutput(t, dir, "rev-parse", "HEAD")

	tests := []struct {
		name               string
		base, ours, theirs string
	}{
		{name: "missing base", ours: head, theirs: head},
		{name: "missing ours", base: head, theirs: head},
		{name: "missing theirs", base: head, ours: head},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := gitx.New(dir).MergeTrees(tt.base, tt.ours, tt.theirs)
			require.Error(t, err)
		})
	}
}

func TestMergeTreesNotARepo(t *testing.T) {
	t.Parallel()
	_, err := gitx.New(t.TempDir()).MergeTrees("base", "ours", "theirs")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a git repository")
}

// readFile returns a file's contents for worktree assertions.
func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path) //nolint:gosec // test helper reads a path the test built
	require.NoError(t, err)
	return string(content)
}
