package gitx_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/gitx"
)

func TestBlameLine(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	repo := gitx.New(dir)
	write(t, filepath.Join(dir, "pkg", "a.go"), "package pkg\n\nconst Value = 1\n")
	commitAll(t, dir, "2026-01-01T00:00:00Z", "Add the value")
	first, err := repo.Head()
	require.NoError(t, err)

	write(t, filepath.Join(dir, "pkg", "a.go"), "package pkg\n\nconst Value = 2\n")
	commitAll(t, dir, "2026-01-02T00:00:00Z", "Change the value")
	second, err := repo.Head()
	require.NoError(t, err)

	hit, err := repo.BlameLine("HEAD", "pkg/a.go", 3)
	require.NoError(t, err)
	assert.Equal(t, second, hit.Commit)
	assert.Equal(t, "pkg/a.go", hit.Path)
	assert.Equal(t, 3, hit.Line)
	assert.Equal(t, "const Value = 2", hit.Text)

	// A line the later commit did not touch still names the first commit.
	hit, err = repo.BlameLine("HEAD", "pkg/a.go", 1)
	require.NoError(t, err)
	assert.Equal(t, first, hit.Commit)
	assert.Equal(t, 1, hit.Line)
	assert.Equal(t, "package pkg", hit.Text)

	// A rename keeps the original path from the blamed commit.
	git(t, dir, "mv", "pkg/a.go", "pkg/b.go")
	commitAll(t, dir, "2026-01-03T00:00:00Z", "Move the value")
	hit, err = repo.BlameLine("HEAD", "pkg/b.go", 3)
	require.NoError(t, err)
	assert.Equal(t, second, hit.Commit)
	assert.Equal(t, "pkg/a.go", hit.Path)

	_, err = repo.BlameLine("HEAD", "pkg/a.go", 0)
	require.Error(t, err)
	_, err = repo.BlameLine("HEAD", "../outside.go", 1)
	require.Error(t, err)
}

func TestCommitMessage(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	repo := gitx.New(dir)
	write(t, filepath.Join(dir, "a.go"), "package a\n")
	commitAll(t, dir, "2026-01-01T00:00:00Z",
		"Add the parser\n\nDecisionSlugs read subjects only.\n\n"+
			"Change: parser-change\nTask: 4 (Add the parser)\n")
	hash, err := repo.Head()
	require.NoError(t, err)

	subject, body, err := repo.CommitMessage(hash)
	require.NoError(t, err)
	assert.Equal(t, "Add the parser", subject)
	assert.Equal(t, "DecisionSlugs read subjects only.\n\nChange: parser-change\nTask: 4 (Add the parser)", body)

	subject, body, err = repo.CommitMessage("HEAD")
	require.NoError(t, err)
	assert.Equal(t, "Add the parser", subject)
	assert.Contains(t, body, "Change: parser-change")
}
