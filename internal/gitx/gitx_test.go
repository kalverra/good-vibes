package gitx_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
)

// git runs one command in dir, failing the test on error.
func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	//nolint:gosec // test helper with fixed arguments
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %s: %s", strings.Join(args, " "), out)
}

// newRepo returns a git repo root.
func newRepo(t *testing.T) string {
	t.Helper()
	_, err := exec.LookPath("git")
	require.NoError(t, err)
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	return dir
}

// commitAll stages everything and commits with a fixed author and committer
// date, so git log output is deterministic.
func commitAll(t *testing.T, dir, date, message string) {
	t.Helper()
	git(t, dir, "add", "-A")
	//nolint:gosec // test helper with fixed arguments
	cmd := exec.CommandContext(t.Context(), "git", "commit", "-q", "-m", message)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git commit: %s", out)
}

func write(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, fsx.WriteFile(path, []byte(content)))
}

func TestIsRepo(t *testing.T) {
	t.Parallel()
	assert.False(t, gitx.New(t.TempDir()).IsRepo())
	assert.True(t, gitx.New(newRepo(t)).IsRepo())
}

// TestIsRepoRetriesUntilSuccess pins the memo rule: a failed lookup is not
// remembered, so a Repo built before git init still notices the repo.
func TestIsRepoRetriesUntilSuccess(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	repo := gitx.New(dir)
	require.False(t, repo.IsRepo())

	git(t, dir, "init", "-q")
	assert.True(t, repo.IsRepo())
}

func TestFileAt(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "docs", "note.md"), "one\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "first")
	write(t, filepath.Join(dir, "docs", "note.md"), "two\n")

	content, err := gitx.New(dir).FileAt("HEAD", "docs/note.md")
	require.NoError(t, err)
	assert.Equal(t, "one\n", string(content), "reads the revision, not the worktree")

	_, err = gitx.New(dir).FileAt("HEAD", "docs/missing.md")
	require.Error(t, err)
}

func TestShowHead(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "ARCHITECTURE.md"), "one\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "first")
	write(t, filepath.Join(dir, "ARCHITECTURE.md"), "two\n")
	write(t, filepath.Join(dir, "GLOSSARY.md"), "new\n")

	repo := gitx.New(dir)
	content, err := repo.ShowHead("ARCHITECTURE.md")
	require.NoError(t, err)
	assert.Equal(t, "one\n", string(content), "reads HEAD, not the worktree")

	content, err = repo.ShowHead("GLOSSARY.md")
	require.NoError(t, err)
	assert.Nil(t, content, "a path new at HEAD has no before copy")
}

func TestShowAt(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "ARCHITECTURE.md"), "one\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "first")
	base, err := gitx.New(dir).Head()
	require.NoError(t, err)
	write(t, filepath.Join(dir, "ARCHITECTURE.md"), "two\n")
	write(t, filepath.Join(dir, "GLOSSARY.md"), "new\n")
	commitAll(t, dir, "2026-10-02T12:00:00Z", "second")

	content, err := gitx.New(dir).ShowAt(base, "ARCHITECTURE.md")
	require.NoError(t, err)
	assert.Equal(t, "one\n", string(content), "reads the requested revision, not HEAD")

	content, err = gitx.New(dir).ShowAt(base, "GLOSSARY.md")
	require.NoError(t, err)
	assert.Nil(t, content, "a path new at that revision has no before copy")
}

func TestChangedFiles(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "tracked.txt"), "one\n")
	write(t, filepath.Join(dir, "old.txt"), "old\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "first")

	write(t, filepath.Join(dir, "tracked.txt"), "two\n")
	write(t, filepath.Join(dir, "new.txt"), "new\n")
	write(t, filepath.Join(dir, "nested", "deep.txt"), "deep\n")
	git(t, dir, "mv", "old.txt", "renamed.txt")

	changed, err := gitx.New(dir).ChangedFiles()
	require.NoError(t, err)

	assert.True(t, changed["tracked.txt"])
	assert.True(t, changed["new.txt"])
	assert.True(t, changed["nested/deep.txt"])
	assert.True(t, changed["renamed.txt"])
	assert.True(t, changed["old.txt"], "both sides of a rename are reported")
}

func TestChangedFilesSkipsOutsideProject(t *testing.T) {
	t.Parallel()
	root := newRepo(t)
	project := filepath.Join(root, "proj")
	write(t, filepath.Join(root, "outside.txt"), "one\n")
	write(t, filepath.Join(project, "inside.txt"), "one\n")
	commitAll(t, root, "2026-10-01T12:00:00Z", "first")

	write(t, filepath.Join(root, "outside.txt"), "two\n")
	write(t, filepath.Join(project, "inside.txt"), "two\n")

	changed, err := gitx.New(project).ChangedFiles()
	require.NoError(t, err)

	assert.Equal(t, map[string]bool{"inside.txt": true}, changed)
}

func TestLastChangeDate(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "a.txt"), "one\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "first")
	write(t, filepath.Join(dir, "b.txt"), "one\n")
	commitAll(t, dir, "2026-10-05T12:00:00Z", "second")

	repo := gitx.New(dir)
	date, ok, err := repo.LastChangeDate([]string{"a.txt"})
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), date)

	date, ok, err = repo.LastChangeDate([]string{"a.txt", "b.txt"})
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC), date)

	_, ok, err = repo.LastChangeDate(nil)
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestLastChangeDateUncommitted(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "a.txt"), "one\n")

	_, ok, err := gitx.New(dir).LastChangeDate([]string{"a.txt"})
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestNotARepo(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	_, err := gitx.New(dir).ChangedFiles()
	require.Error(t, err)

	_, _, err = gitx.New(dir).LastChangeDate([]string{"a.txt"})
	require.Error(t, err)
}
