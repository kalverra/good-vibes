package gitx_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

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

func TestFilesAt(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "docs", "note.md"), "one\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "first")
	rev, err := gitx.New(dir).Head()
	require.NoError(t, err)
	write(t, filepath.Join(dir, "docs", "note.md"), "two\n")

	files := gitx.New(dir).FilesAt(rev)
	content, ok, err := files.ReadFile("docs/note.md")
	require.NoError(t, err)
	assert.True(t, ok, "a committed file is found")
	assert.Equal(t, "one\n", string(content), "reads the revision, not the worktree")

	content, ok, err = files.ReadFile("docs/missing.md")
	require.NoError(t, err)
	assert.False(t, ok, "a missing file is not an error")
	assert.Nil(t, content)
}

func TestFilesAtInProjectSubfolder(t *testing.T) {
	t.Parallel()
	root := newRepo(t)
	project := filepath.Join(root, "proj")
	write(t, filepath.Join(project, "changes", "feat", "proposal.md"), "proposal\n")
	write(t, filepath.Join(root, "outside.md"), "outside\n")
	commitAll(t, root, "2026-10-01T12:00:00Z", "first")
	rev, err := gitx.New(project).Head()
	require.NoError(t, err)

	content, ok, err := gitx.New(project).FilesAt(rev).ReadFile("changes/feat/proposal.md")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "proposal\n", string(content), "project-relative paths reach files under the project subfolder")
}

func TestFilesAtList(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "docs", "decisions", "api", "rate-limit-api.md"), "adr\n")
	write(t, filepath.Join(dir, "docs", "decisions", "llms.txt"), "index\n")
	write(t, filepath.Join(dir, "other.md"), "other\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "first")
	rev, err := gitx.New(dir).Head()
	require.NoError(t, err)
	write(t, filepath.Join(dir, "docs", "decisions", "api", "new.md"), "new\n")

	files := gitx.New(dir).FilesAt(rev)
	listed, err := files.List("docs/decisions")
	require.NoError(t, err)
	assert.Equal(t, []string{
		"docs/decisions/api/rate-limit-api.md",
		"docs/decisions/llms.txt",
	}, listed, "lists the revision, not the worktree")

	listed, err = files.List("docs/missing")
	require.NoError(t, err)
	assert.Empty(t, listed)
}

func TestFilesAtListInProjectSubfolder(t *testing.T) {
	t.Parallel()
	root := newRepo(t)
	project := filepath.Join(root, "proj")
	write(t, filepath.Join(project, "docs", "decisions", "ann.md"), "adr\n")
	write(t, filepath.Join(root, "outside.md"), "outside\n")
	commitAll(t, root, "2026-10-01T12:00:00Z", "first")
	rev, err := gitx.New(project).Head()
	require.NoError(t, err)

	listed, err := gitx.New(project).FilesAt(rev).List("docs/decisions")
	require.NoError(t, err)
	assert.Equal(t, []string{"docs/decisions/ann.md"}, listed,
		"paths stay project-relative inside a project subfolder")
}

// TestFilesAtListRootInProjectSubfolder pins the whole-project list from a
// subfolder: paths stay project-relative, a sibling folder with the same prefix
// stays out, and a file above the project stays out. List relies on git resolving
// paths against the project directory instead of trimming a repo-root prefix.
func TestFilesAtListRootInProjectSubfolder(t *testing.T) {
	t.Parallel()
	root := newRepo(t)
	project := filepath.Join(root, "proj")
	write(t, filepath.Join(project, "a.md"), "a\n")
	write(t, filepath.Join(project, "docs", "b.md"), "b\n")
	write(t, filepath.Join(root, "proj-other", "c.md"), "c\n")
	write(t, filepath.Join(root, "outside.md"), "outside\n")
	commitAll(t, root, "2026-10-01T12:00:00Z", "first")
	rev, err := gitx.New(project).Head()
	require.NoError(t, err)

	listed, err := gitx.New(project).FilesAt(rev).List("")
	require.NoError(t, err)
	assert.Equal(t, []string{"a.md", "docs/b.md"}, listed,
		"the project subfolder lists its own files, project-relative")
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

func TestChangedFrom(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "tracked.txt"), "one\n")
	write(t, filepath.Join(dir, "later.txt"), "one\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "first")
	base, err := gitx.New(dir).Head()
	require.NoError(t, err)

	// A committed edit after base only shows up when the command compares
	// against an older ref.
	write(t, filepath.Join(dir, "later.txt"), "two\n")
	commitAll(t, dir, "2026-10-02T12:00:00Z", "second")

	write(t, filepath.Join(dir, "tracked.txt"), "two\n")
	write(t, filepath.Join(dir, "staged.txt"), "staged\n")
	git(t, dir, "add", "staged.txt")
	write(t, filepath.Join(dir, "untracked.txt"), "untracked\n")
	write(t, filepath.Join(dir, "nested", "deep.txt"), "deep\n")

	//nolint:gosec // the test's own repository
	before, err := os.ReadFile(filepath.Join(dir, ".git", "index"))
	require.NoError(t, err)

	repo := gitx.New(dir)
	working, err := repo.ChangedFrom("")
	require.NoError(t, err)
	assert.Equal(t,
		[]string{"nested/deep.txt", "staged.txt", "tracked.txt", "untracked.txt"},
		working, "staged, unstaged, and untracked paths all count")

	fromBase, err := repo.ChangedFrom(base)
	require.NoError(t, err)
	assert.Equal(t,
		[]string{"later.txt", "nested/deep.txt", "staged.txt", "tracked.txt", "untracked.txt"},
		fromBase, "an older base adds committed edits")

	//nolint:gosec // the test's own repository
	after, err := os.ReadFile(filepath.Join(dir, ".git", "index"))
	require.NoError(t, err)
	assert.Equal(t, before, after, "a diff query leaves the index untouched")
}

func TestTrackedFiles(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "b.txt"), "b\n")
	write(t, filepath.Join(dir, "a", "a.txt"), "a\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "first")
	write(t, filepath.Join(dir, "untracked.txt"), "u\n")

	files, err := gitx.New(dir).TrackedFiles()
	require.NoError(t, err)
	assert.Equal(t, []string{"a/a.txt", "b.txt"}, files, "sorted, and untracked files stay out")
}

func TestTrackedFilesSkipsOutsideProject(t *testing.T) {
	t.Parallel()
	root := newRepo(t)
	project := filepath.Join(root, "proj")
	write(t, filepath.Join(root, "outside.txt"), "one\n")
	write(t, filepath.Join(project, "inside.txt"), "one\n")
	commitAll(t, root, "2026-10-01T12:00:00Z", "first")

	files, err := gitx.New(project).TrackedFiles()
	require.NoError(t, err)
	assert.Equal(t, []string{"inside.txt"}, files)
}

func TestChangedFromSkipsOutsideProject(t *testing.T) {
	t.Parallel()
	root := newRepo(t)
	project := filepath.Join(root, "proj")
	write(t, filepath.Join(root, "outside.txt"), "one\n")
	write(t, filepath.Join(project, "inside.txt"), "one\n")
	commitAll(t, root, "2026-10-01T12:00:00Z", "first")

	write(t, filepath.Join(root, "outside.txt"), "two\n")
	write(t, filepath.Join(project, "inside.txt"), "two\n")
	write(t, filepath.Join(project, "new.txt"), "new\n")

	changed, err := gitx.New(project).ChangedFrom("")
	require.NoError(t, err)

	assert.Equal(t, []string{"inside.txt", "new.txt"}, changed)
}

func TestChangedFromNotARepo(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	_, err := gitx.New(dir).ChangedFrom("")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a git repository")
}

func TestChangedBetween(t *testing.T) {
	t.Parallel()
	root := newRepo(t)
	project := filepath.Join(root, "proj")
	write(t, filepath.Join(root, "outside.txt"), "one\n")
	write(t, filepath.Join(project, "a.txt"), "one\n")
	commitAll(t, root, "2026-10-01T12:00:00Z", "first")
	base, err := gitx.New(project).Head()
	require.NoError(t, err)

	write(t, filepath.Join(root, "outside.txt"), "two\n")
	write(t, filepath.Join(project, "a.txt"), "two\n")
	write(t, filepath.Join(project, "nested", "b.txt"), "b\n")
	commitAll(t, root, "2026-10-02T12:00:00Z", "second")
	head, err := gitx.New(project).Head()
	require.NoError(t, err)

	changed, err := gitx.New(project).ChangedBetween(base, head)
	require.NoError(t, err)
	assert.Equal(t, []string{"a.txt", "nested/b.txt"}, changed)
}

func TestNotARepo(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	_, err := gitx.New(dir).ChangedFiles()
	require.Error(t, err)
}
