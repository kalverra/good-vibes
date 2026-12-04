package gitx_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/gitx"
)

func TestReadFilesWalksNestedFolders(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "docs", "decisions", "docs", "one.md"), "one\n")
	write(t, filepath.Join(dir, "docs", "decisions", "docs", "replaced", "two.md"), "two\n")
	write(t, filepath.Join(dir, "docs", "decisions", "llms.txt"), "index\n")
	write(t, filepath.Join(dir, "outside.md"), "outside\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "first")
	rev, err := gitx.New(dir).Head()
	require.NoError(t, err)

	// Content after the revision proves the read uses the revision, not disk.
	write(t, filepath.Join(dir, "docs", "decisions", "docs", "one.md"), "changed\n")

	files, err := gitx.New(dir).FilesAt(rev).ReadFiles("docs/decisions")
	require.NoError(t, err)
	assert.Equal(t, map[string][]byte{
		"docs/decisions/docs/one.md":          []byte("one\n"),
		"docs/decisions/docs/replaced/two.md": []byte("two\n"),
		"docs/decisions/llms.txt":             []byte("index\n"),
	}, files)

	empty, err := gitx.New(dir).FilesAt(rev).ReadFiles("docs/missing")
	require.NoError(t, err)
	assert.Empty(t, empty)
}

func TestReadFilesInProjectSubfolder(t *testing.T) {
	t.Parallel()
	root := newRepo(t)
	project := filepath.Join(root, "proj")
	write(t, filepath.Join(project, "docs", "decisions", "a", "one.md"), "one\n")
	write(t, filepath.Join(root, "outside.md"), "outside\n")
	commitAll(t, root, "2026-10-01T12:00:00Z", "first")
	rev, err := gitx.New(project).Head()
	require.NoError(t, err)

	files, err := gitx.New(project).FilesAt(rev).ReadFiles("docs/decisions")
	require.NoError(t, err)
	assert.Equal(t, map[string][]byte{"docs/decisions/a/one.md": []byte("one\n")}, files)
}

func TestPreviousTag(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "a.txt"), "a\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "first")
	git(t, dir, "tag", "v0.1.0")
	write(t, filepath.Join(dir, "a.txt"), "b\n")
	commitAll(t, dir, "2026-10-02T12:00:00Z", "second")
	git(t, dir, "tag", "-a", "v0.2.0", "-m", "release")
	write(t, filepath.Join(dir, "a.txt"), "c\n")
	commitAll(t, dir, "2026-10-03T12:00:00Z", "third")
	repo := gitx.New(dir)

	tag, ok, err := repo.PreviousTag("v0.2.0")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "v0.1.0", tag, "the tagged commit's own tag is skipped")

	tag, ok, err = repo.PreviousTag("HEAD")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "v0.2.0", tag)

	_, ok, err = repo.PreviousTag("v0.1.0")
	require.NoError(t, err)
	assert.False(t, ok, "the root commit has no previous tag")

	_, _, err = repo.PreviousTag("no-such-ref")
	require.Error(t, err)
}

func TestPreviousTagOnOneCommit(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "a.txt"), "a\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "only")

	_, ok, err := gitx.New(dir).PreviousTag("HEAD")
	require.NoError(t, err)
	assert.False(t, ok)
}
