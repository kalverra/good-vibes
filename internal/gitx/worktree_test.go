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

// newWorktreeRepo returns a repo with one commit and the path for a linked
// worktree outside the repo folder.
func newWorktreeRepo(t *testing.T) (root, worktree string) {
	t.Helper()
	root = newRepo(t)
	write(t, filepath.Join(root, ".gitignore"), ".good-vibes/\n")
	write(t, filepath.Join(root, "base.txt"), "base\n")
	commitAll(t, root, "2026-10-01T12:00:00Z", "base")
	worktree = filepath.Join(t.TempDir(), "run")
	return root, worktree
}

func TestEnsureWorktreeCreates(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)
	base, ok, err := repo.RefHash("HEAD")
	require.NoError(t, err)
	require.True(t, ok)

	worktree, err := repo.EnsureWorktree(dir, "gv/rate-limit-api", base)
	require.NoError(t, err)
	assert.Equal(t, dir, worktree.Dir)
	assert.Equal(t, "gv/rate-limit-api", worktree.Branch)
	assert.FileExists(t, filepath.Join(dir, "base.txt"))

	branch, err := gitx.New(dir).CurrentBranch()
	require.NoError(t, err)
	assert.Equal(t, "gv/rate-limit-api", branch)

	head, err := worktree.Head()
	require.NoError(t, err)
	assert.Equal(t, base, head)
}

func TestEnsureWorktreeCreatesBranchAtBase(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	write(t, filepath.Join(root, "base.txt"), "second\n")
	commitAll(t, root, "2026-10-02T12:00:00Z", "second")
	second := gitOutput(t, root, "rev-parse", "HEAD")
	base := gitOutput(t, root, "rev-parse", "HEAD~1")
	require.NotEqual(t, second, base)

	worktree, err := gitx.New(root).EnsureWorktree(dir, "gv/rate-limit-api-p3", base)
	require.NoError(t, err)

	head, err := worktree.Head()
	require.NoError(t, err)
	assert.Equal(t, base, head, "a lane branch starts at the base commit, not HEAD")
	assert.Equal(t, "base\n", readFile(t, filepath.Join(dir, "base.txt")))
	assert.Equal(t, base, gitOutput(t, root, "rev-parse", "refs/heads/gv/rate-limit-api-p3"))
}

func TestEnsureWorktreeReuses(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)

	first, err := repo.EnsureWorktree(dir, "gv/rate-limit-api", "")
	require.NoError(t, err)
	second, err := repo.EnsureWorktree(dir, "gv/rate-limit-api", "")
	require.NoError(t, err)
	assert.Equal(t, first.Dir, second.Dir)
	assert.Equal(t, first.Branch, second.Branch)
}

func TestEnsureWorktreeRejectsWrongBranch(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)
	_, err := repo.EnsureWorktree(dir, "gv/one", "")
	require.NoError(t, err)

	_, err = repo.EnsureWorktree(dir, "gv/two", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `is on branch "gv/one"`)
}

func TestEnsureWorktreeRejectsCheckedOutBranch(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)
	_, err := repo.EnsureWorktree(dir, "gv/one", "")
	require.NoError(t, err)

	other := filepath.Join(t.TempDir(), "other")
	_, err = repo.EnsureWorktree(other, "gv/one", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already checked out")
}

func TestEnsureWorktreeNeedsCommit(t *testing.T) {
	t.Parallel()
	root := newRepo(t)

	_, err := gitx.New(root).EnsureWorktree(filepath.Join(t.TempDir(), "run"), "gv/x", "")
	require.ErrorIs(t, err, gitx.ErrNoCommits)
}

func TestSnapshotWritesRefWithoutMovingBranch(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)
	worktree, err := repo.EnsureWorktree(dir, "gv/rate-limit-api", "")
	require.NoError(t, err)
	base, err := worktree.Head()
	require.NoError(t, err)

	write(t, filepath.Join(dir, "tracked.txt"), "one\n")
	write(t, filepath.Join(dir, "nested", "deep.txt"), "deep\n")
	write(t, filepath.Join(dir, ".good-vibes", "runs", "state.json"), "{}\n")

	snapshot, err := worktree.Snapshot("refs/good-vibes/rate-limit-api/task-1", "Add tracked.txt")
	require.NoError(t, err)
	assert.Equal(t, "refs/good-vibes/rate-limit-api/task-1", snapshot.Ref)
	assert.NotEmpty(t, snapshot.Commit)
	assert.NotEmpty(t, snapshot.Tree)

	head, err := worktree.Head()
	require.NoError(t, err)
	assert.Equal(t, base, head, "a checkpoint must not move the branch")

	hash, ok, err := repo.RefHash(snapshot.Ref)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, snapshot.Commit, hash)

	branchHead, ok, err := gitx.New(dir).RefHash("refs/heads/gv/rate-limit-api")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, base, branchHead)

	// The snapshot tree holds the new files but not the run folder.
	git(t, dir, "cat-file", "-e", snapshot.Commit+":tracked.txt")
	git(t, dir, "cat-file", "-e", snapshot.Commit+":nested/deep.txt")
	if _, err := os.Stat(filepath.Join(dir, ".good-vibes")); err == nil {
		assert.NotContains(t, treePaths(t, dir, snapshot.Commit), ".good-vibes")
	}
}

func TestSnapshotRejectsForeignRef(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	worktree, err := gitx.New(root).EnsureWorktree(dir, "gv/x", "")
	require.NoError(t, err)

	_, err = worktree.Snapshot("refs/heads/main", "nope")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "refs/good-vibes/")
}

func TestDiffAndChangedSince(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	worktree, err := gitx.New(root).EnsureWorktree(dir, "gv/x", "")
	require.NoError(t, err)
	base, err := worktree.Head()
	require.NoError(t, err)

	write(t, filepath.Join(dir, "base.txt"), "changed\n")
	write(t, filepath.Join(dir, "new.txt"), "new\n")

	diff, err := worktree.DiffSince(base)
	require.NoError(t, err)
	assert.Contains(t, diff, "-base")
	assert.Contains(t, diff, "+changed")
	assert.Contains(t, diff, "+new")

	changed, err := worktree.ChangedSince(base)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"base.txt", "new.txt"}, changed)

	snapshot, err := worktree.Snapshot("refs/good-vibes/x/task-1", "first task")
	require.NoError(t, err)
	diff, err = worktree.DiffSince(snapshot.Commit)
	require.NoError(t, err)
	assert.Empty(t, diff, "a checkpoint is the review base for the next task")

	write(t, filepath.Join(dir, "base.txt"), "again\n")
	diff, err = worktree.DiffSince(snapshot.Commit)
	require.NoError(t, err)
	assert.Contains(t, diff, "+again")
	assert.NotContains(t, diff, "+new")
}

func TestDiffStatBetweenTrees(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	worktree, err := gitx.New(root).EnsureWorktree(dir, "gv/x", "")
	require.NoError(t, err)
	base, err := worktree.Head()
	require.NoError(t, err)

	write(t, filepath.Join(dir, "new.txt"), "new\n")
	write(t, filepath.Join(dir, "café.txt"), "unicode\n")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "blob.bin"), []byte{0, 1, 2}, 0o600))
	// A rename must report its new path, not `base.txt => renamed.txt`, and a
	// non-ASCII path must stay raw instead of coming back quoted.
	require.NoError(t, os.Rename(
		filepath.Join(dir, "base.txt"),
		filepath.Join(dir, "renamed.txt"),
	))
	commitAll(t, dir, "2026-10-02T12:00:00Z", "second")

	// A dirty worktree and a staged file must survive the read.
	write(t, filepath.Join(dir, "dirty.txt"), "dirty\n")
	write(t, filepath.Join(dir, "staged.txt"), "staged\n")
	git(t, dir, "add", "staged.txt")
	status := gitOutput(t, dir, "status", "--porcelain")
	staged := gitOutput(t, dir, "diff", "--cached", "--name-only")

	stats, err := worktree.DiffStatBetweenTrees(base, "HEAD")
	require.NoError(t, err)
	assert.ElementsMatch(t, []gitx.FileStat{
		{Path: "blob.bin", Binary: true},
		{Path: "café.txt", Added: 1},
		{Path: "new.txt", Added: 1},
		{Path: "renamed.txt"},
	}, stats)
	changed, err := worktree.ChangedBetweenTrees(base, "HEAD")
	require.NoError(t, err)
	assert.ElementsMatch(t,
		[]string{"base.txt", "blob.bin", "café.txt", "new.txt", "renamed.txt"}, changed,
		"paths stay raw, so quoted names match; a rename keeps both of its paths")
	assert.Equal(t, status, gitOutput(t, dir, "status", "--porcelain"),
		"reading two trees leaves the worktree alone")
	assert.Equal(t, staged, gitOutput(t, dir, "diff", "--cached", "--name-only"),
		"reading two trees leaves the index alone")

	empty, err := worktree.DiffStatBetweenTrees("HEAD", "HEAD")
	require.NoError(t, err)
	assert.Empty(t, empty)
}

func TestChangedPathsBetweenTrees(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)
	worktree, err := repo.EnsureWorktree(dir, "gv/x", "")
	require.NoError(t, err)
	base, err := worktree.Head()
	require.NoError(t, err)

	write(t, filepath.Join(dir, "new.txt"), "new\n")
	write(t, filepath.Join(dir, "café.txt"), "unicode\n")
	require.NoError(t, os.Rename(
		filepath.Join(dir, "base.txt"),
		filepath.Join(dir, "renamed.txt"),
	))
	commitAll(t, dir, "2026-10-02T12:00:00Z", "second")
	head := gitOutput(t, dir, "rev-parse", "HEAD")

	want := []string{"base.txt", "café.txt", "new.txt", "renamed.txt"}
	fromRepo, err := repo.ChangedPaths(base, head)
	require.NoError(t, err)
	assert.ElementsMatch(t, want, fromRepo, "a rename reports both names and unicode stays raw")

	fromWorktree, err := worktree.ChangedPaths(base, head)
	require.NoError(t, err)
	assert.ElementsMatch(t, want, fromWorktree)

	empty, err := repo.ChangedPaths(head, head)
	require.NoError(t, err)
	assert.Empty(t, empty)
}

func TestAttributesReadsGitAttributeSources(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	worktree, err := gitx.New(root).EnsureWorktree(dir, "gv/x", "")
	require.NoError(t, err)

	write(t, filepath.Join(dir, ".gitattributes"), strings.Join([]string{
		"gen/** linguist-generated",
		"vendor/** -linguist-vendored",
		"off.txt linguist-generated=false",
		"",
	}, "\n"))
	write(t, filepath.Join(root, ".git", "info", "attributes"), "info.txt gitlab-generated\n")
	coreAttributes := filepath.Join(t.TempDir(), "attributes")
	write(t, coreAttributes, "core.txt linguist-generated\n")
	git(t, dir, "config", "core.attributesFile", coreAttributes)

	attrs, err := worktree.Attributes(
		[]string{"gen/a.go", "vendor/keep.go", "off.txt", "info.txt", "core.txt", "plain.txt"},
		gitx.GeneratedAttributes,
	)
	require.NoError(t, err)

	assert.Equal(t, "set", attrs["gen/a.go"]["linguist-generated"])
	assert.Equal(t, "unset", attrs["vendor/keep.go"]["linguist-vendored"])
	assert.Equal(t, "false", attrs["off.txt"]["linguist-generated"])
	assert.Equal(t, "set", attrs["info.txt"]["gitlab-generated"])
	assert.Equal(t, "set", attrs["core.txt"]["linguist-generated"])
	assert.Equal(t, "unspecified", attrs["plain.txt"]["linguist-generated"])
}

func TestAttributesFailsOutsideRepo(t *testing.T) {
	t.Parallel()
	worktree := &gitx.Worktree{Dir: t.TempDir()}
	_, err := worktree.Attributes([]string{"a.txt"}, gitx.GeneratedAttributes)
	require.Error(t, err)
}

func TestRemoveWorktree(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)
	worktree, err := repo.EnsureWorktree(dir, "gv/x", "")
	require.NoError(t, err)

	require.NoError(t, worktree.Remove(true))
	assert.NoDirExists(t, dir)
	_, ok, err := repo.RefHash("refs/heads/gv/x")
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestRemoveWorktreeRemovesDirAndKeepsBranch(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)
	_, err := repo.EnsureWorktree(dir, "feature", "")
	require.NoError(t, err)
	require.Len(t, worktreeLines(t, root), 2)

	require.NoError(t, repo.RemoveWorktree(dir))

	assert.NoDirExists(t, dir)
	assert.Len(t, worktreeLines(t, root), 1, "the worktree registration is pruned")
	_, ok, err := repo.RefHash("refs/heads/feature")
	require.NoError(t, err)
	assert.True(t, ok, "RemoveWorktree leaves the branch alone")
}

func TestRemoveWorktreeRemovesTempFolder(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)
	_, err := repo.EnsureWorktree(dir, "feature", "")
	require.NoError(t, err)
	temp := gitx.WorktreeTemp(dir)
	write(t, filepath.Join(temp, "go-build", "cache.txt"), "temp\n")
	neighbour := filepath.Join(filepath.Dir(dir), "other.tmp")
	write(t, filepath.Join(neighbour, "keep.txt"), "keep\n")

	require.NoError(t, repo.RemoveWorktree(dir))

	assert.NoDirExists(t, temp)
	assert.DirExists(t, neighbour, "only the worktree's own temp folder is removed")
}

func TestRemoveWorktreeMissingTempFolderIsNotAnError(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)
	_, err := repo.EnsureWorktree(dir, "feature", "")
	require.NoError(t, err)
	require.NoDirExists(t, gitx.WorktreeTemp(dir))

	require.NoError(t, repo.RemoveWorktree(dir))

	assert.NoDirExists(t, dir)
}

func TestRemoveWorktreeMissingDirIsNotAnError(t *testing.T) {
	t.Parallel()
	root, _ := newWorktreeRepo(t)

	require.NoError(t, gitx.New(root).RemoveWorktree(filepath.Join(t.TempDir(), "gone")))
}

func TestRemoveWorktreeMissingDirPrunesMetadata(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	repo := gitx.New(root)
	_, err := repo.EnsureWorktree(dir, "feature", "")
	require.NoError(t, err)
	write(t, filepath.Join(gitx.WorktreeTemp(dir), "leftover.txt"), "temp\n")
	require.NoError(t, os.RemoveAll(dir))
	require.Len(t, worktreeLines(t, root), 2)

	require.NoError(t, repo.RemoveWorktree(dir))

	assert.Len(t, worktreeLines(t, root), 1, "stale worktree metadata is pruned")
	assert.NoDirExists(t, gitx.WorktreeTemp(dir), "a hand-deleted worktree still loses its temp folder")
}

func TestRemoveWorktreeAcceptsRelativePath(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	rel, err := filepath.Rel(root, dir)
	require.NoError(t, err)
	repo := gitx.New(root)
	_, err = repo.EnsureWorktree(dir, "feature", "")
	require.NoError(t, err)
	temp := gitx.WorktreeTemp(dir)
	write(t, filepath.Join(temp, "temp.txt"), "temp\n")

	require.NoError(t, repo.RemoveWorktree(rel))

	assert.NoDirExists(t, dir)
	assert.NoDirExists(t, temp, "a relative dir resolves to the same temp folder")
}

// worktreeLines returns the connected worktree entries git reports.
func worktreeLines(t *testing.T, dir string) []string {
	t.Helper()
	return strings.Split(gitOutput(t, dir, "worktree", "list", "--porcelain"), "\n\n")
}

// treePaths lists the paths in a commit.
func treePaths(t *testing.T, dir, commit string) string {
	t.Helper()
	return gitOutput(t, dir, "ls-tree", "-r", "--name-only", commit)
}

// gitOutput runs git and returns stdout.
func gitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	//nolint:gosec // test helper with fixed arguments
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	require.NoError(t, err, "git %s", strings.Join(args, " "))
	return strings.TrimSpace(string(out))
}

func TestRemoveLaneWorktrees(t *testing.T) {
	t.Parallel()
	root, _ := newWorktreeRepo(t)
	repo := gitx.New(root)
	base, ok, err := repo.RefHash("HEAD")
	require.NoError(t, err)
	require.True(t, ok)

	parent := t.TempDir()
	runDir := filepath.Join(parent, "my-change")
	lane1 := filepath.Join(parent, "my-change-p1")
	lane3 := filepath.Join(parent, "my-change-p3")
	preview := filepath.Join(parent, "my-change-preview")
	_, err = repo.EnsureWorktree(runDir, "gv/my-change", base)
	require.NoError(t, err)
	_, err = repo.EnsureWorktree(lane1, "gv/my-change-p1", base)
	require.NoError(t, err)
	_, err = repo.EnsureWorktree(lane3, "gv/my-change-p3", base)
	require.NoError(t, err)
	_, err = repo.EnsureWorktree(preview, "gv/my-change-preview", base)
	require.NoError(t, err)
	for _, dir := range []string{runDir, lane1, lane3, preview} {
		require.NoError(t, fsx.MkdirAll(gitx.WorktreeTemp(dir)))
		write(t, filepath.Join(gitx.WorktreeTemp(dir), "temp.txt"), "temp\n")
	}
	neighbour := filepath.Join(parent, "other.tmp")
	require.NoError(t, fsx.MkdirAll(neighbour))
	// A lane branch can outlive its worktree.
	git(t, root, "branch", "gv/my-change-p4", base)

	require.NoError(t, repo.RemoveLaneWorktrees(runDir, "gv/my-change"))

	assert.DirExists(t, runDir)
	assert.DirExists(t, preview)
	assert.NoDirExists(t, lane1)
	assert.NoDirExists(t, lane3)
	for _, dir := range []string{lane1, lane3} {
		assert.NoDirExists(t, gitx.WorktreeTemp(dir), "lane %s removes its own temp folder", filepath.Base(dir))
	}
	for _, dir := range []string{runDir, preview} {
		assert.DirExists(t, gitx.WorktreeTemp(dir), "lane cleanup leaves %s's temp folder", filepath.Base(dir))
	}
	assert.DirExists(t, neighbour, "a neighbouring temp folder is left alone")
	for _, branch := range []string{"gv/my-change-p1", "gv/my-change-p3", "gv/my-change-p4"} {
		_, ok, err := repo.RefHash("refs/heads/" + branch)
		require.NoError(t, err)
		assert.False(t, ok, "lane branch %s is removed", branch)
	}
	for _, branch := range []string{"gv/my-change", "gv/my-change-preview"} {
		_, ok, err := repo.RefHash("refs/heads/" + branch)
		require.NoError(t, err)
		assert.True(t, ok, "non-lane branch %s stays", branch)
	}

	// Running again finds nothing left to remove.
	require.NoError(t, repo.RemoveLaneWorktrees(runDir, "gv/my-change"))
}

func TestRemoveLaneWorktreesNeedsNames(t *testing.T) {
	t.Parallel()
	root, _ := newWorktreeRepo(t)
	repo := gitx.New(root)

	require.Error(t, repo.RemoveLaneWorktrees("", "gv/my-change"))
	require.Error(t, repo.RemoveLaneWorktrees(filepath.Join(t.TempDir(), "my-change"), ""))
}

func TestRemoveLaneWorktreesNotARepo(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	err := gitx.New(dir).RemoveLaneWorktrees(filepath.Join(dir, "my-change"), "gv/my-change")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a git repository")
}

func TestProjectNameUsesMainWorktree(t *testing.T) {
	t.Parallel()
	root, dir := newWorktreeRepo(t)
	_, err := gitx.New(root).EnsureWorktree(dir, "gv/name", "")
	require.NoError(t, err)

	assert.Equal(t, filepath.Base(root), gitx.New(root).ProjectName())
	assert.Equal(t, filepath.Base(root), gitx.New(dir).ProjectName())
}

func TestProjectNameFallsBackOutsideGit(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "plain")
	require.NoError(t, os.MkdirAll(dir, 0o750))
	assert.Equal(t, "plain", gitx.New(dir).ProjectName())
}
