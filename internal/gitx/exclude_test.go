package gitx_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/gitx"
)

// TestEnsureExcludedAddsEntries hides run state in a repo that never ran
// init, and a repeat call adds nothing.
func TestEnsureExcludedAddsEntries(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "README.md"), "readme\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "first")

	repo := gitx.New(dir)
	added, err := repo.EnsureExcluded("/.good-vibes/", "/good-vibes.local.toml")
	require.NoError(t, err)
	assert.Equal(t, []string{"/.good-vibes/", "/good-vibes.local.toml"}, added)

	exclude := readFile(t, filepath.Join(dir, ".git", "info", "exclude"))
	assert.Contains(t, exclude, "/.good-vibes/")
	assert.Contains(t, exclude, "/good-vibes.local.toml")

	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".good-vibes"), 0o750))
	write(t, filepath.Join(dir, ".good-vibes", "state.json"), "{}\n")
	write(t, filepath.Join(dir, "good-vibes.local.toml"), "[implement]\n")
	assert.Empty(t,
		gitOutput(t, dir, "status", "--porcelain", "--", ".good-vibes", "good-vibes.local.toml"),
		"the exclude keeps run state and the local file out of git status",
	)

	added, err = repo.EnsureExcluded("/.good-vibes/", "/good-vibes.local.toml")
	require.NoError(t, err)
	assert.Empty(t, added, "a repeat call adds nothing")
	assert.Equal(t, exclude,
		readFile(t, filepath.Join(dir, ".git", "info", "exclude")),
		"the file is not rewritten")
}

// TestEnsureExcludedSkipsIgnored leaves the entries alone when .gitignore
// already hides them, as an adopted repo's file does.
func TestEnsureExcludedSkipsIgnored(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, ".gitignore"), ".good-vibes/\ngood-vibes.local.toml\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "first")

	added, err := gitx.New(dir).EnsureExcluded("/.good-vibes/", "/good-vibes.local.toml")
	require.NoError(t, err)
	assert.Empty(t, added)
	exclude := readFile(t, filepath.Join(dir, ".git", "info", "exclude"))
	assert.NotContains(t, exclude, "/.good-vibes/")
	assert.NotContains(t, exclude, "/good-vibes.local.toml")
}

// TestEnsureExcludedSkipsTracked leaves a committed local config visible, so
// an exclude entry cannot hide a file a person chose to commit.
func TestEnsureExcludedSkipsTracked(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "good-vibes.local.toml"), "[implement]\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "first")

	added, err := gitx.New(dir).EnsureExcluded("/.good-vibes/", "/good-vibes.local.toml")
	require.NoError(t, err)
	assert.Equal(t, []string{"/.good-vibes/"}, added)
	exclude := readFile(t, filepath.Join(dir, ".git", "info", "exclude"))
	assert.NotContains(t, exclude, "good-vibes.local.toml")
}

// TestEnsureExcludedSubdirectory anchors prefixed entries to the repo root, so
// a project in a subfolder hides its own files and leaves the root's alone.
func TestEnsureExcludedSubdirectory(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	sub := filepath.Join(dir, "service")
	require.NoError(t, os.MkdirAll(sub, 0o750))
	write(t, filepath.Join(sub, "main.go"), "package main\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "first")

	repo := gitx.New(sub)
	added, err := repo.EnsureExcluded("/service/.good-vibes/", "/service/good-vibes.local.toml")
	require.NoError(t, err)
	assert.Equal(t, []string{"/service/.good-vibes/", "/service/good-vibes.local.toml"}, added)

	require.NoError(t, os.MkdirAll(filepath.Join(sub, ".good-vibes"), 0o750))
	write(t, filepath.Join(sub, ".good-vibes", "state.json"), "{}\n")
	write(t, filepath.Join(sub, "good-vibes.local.toml"), "[implement]\n")
	assert.Empty(t, gitOutput(t, dir, "status", "--porcelain"),
		"the prefixed entries hide the subdirectory project's files")

	write(t, filepath.Join(dir, ".good-vibes"), "{}\n")
	write(t, filepath.Join(dir, "good-vibes.local.toml"), "[implement]\n")
	assert.Contains(t, gitOutput(t, dir, "status", "--porcelain"), ".good-vibes",
		"the prefix leaves the root project's files visible")
}
