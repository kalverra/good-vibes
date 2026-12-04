package gitx_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/gitx"
)

// revParse answers one ref the way git does, so the reader can be checked
// against the real thing.
func revParse(t *testing.T, dir, rev string) (string, bool) {
	t.Helper()
	//nolint:gosec // test helper with fixed arguments
	cmd := exec.CommandContext(t.Context(), "git", "rev-parse", "--verify", "--quiet", rev)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(out)), true
}

// assertRefRead checks the reader's answer against git and that it started no
// git process. Warm the dirs memo first, with CommonDir.
func assertRefRead(t *testing.T, repo *gitx.Repo, dir, ref string) {
	t.Helper()
	want, wantOK := revParse(t, dir, ref)
	repo.ResetGitCalls()
	got, ok, err := repo.RefHash(ref)
	require.NoError(t, err)
	assert.Equal(t, wantOK, ok, "%s exists", ref)
	assert.Equal(t, want, got, "%s hash", ref)
	assert.Zero(t, repo.GitCalls(), "reading %s starts no git process", ref)
}

// assertRefMatchesGit checks the reader's answer against git, leaving the
// process count alone. It is for shapes that have to fall back to git.
func assertRefMatchesGit(t *testing.T, repo *gitx.Repo, dir, ref string) {
	t.Helper()
	want, wantOK := revParse(t, dir, ref)
	got, ok, err := repo.RefHash(ref)
	require.NoError(t, err)
	assert.Equal(t, wantOK, ok, "%s exists", ref)
	assert.Equal(t, want, got, "%s hash", ref)
}

// currentBranch returns the checked-out branch git reports, or "" when
// detached.
func currentBranch(t *testing.T, dir string) string {
	t.Helper()
	out := gitOutput(t, dir, "rev-parse", "--abbrev-ref", "HEAD")
	if out == "HEAD" {
		return ""
	}
	return out
}

// warmRepo returns a Repo with the git dirs memo already filled, so a test can
// prove the ref reads below start no process.
func warmRepo(t *testing.T, dir string) *gitx.Repo {
	t.Helper()
	repo := gitx.New(dir)
	_, err := repo.CommonDir()
	require.NoError(t, err)
	return repo
}

func TestRefHashMatchesGitForLooseRefs(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "a.txt"), "a\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "first")
	write(t, filepath.Join(dir, "a.txt"), "b\n")
	commitAll(t, dir, "2026-10-02T12:00:00Z", "second")
	git(t, dir, "branch", "feature")
	git(t, dir, "update-ref", "refs/good-vibes/fast/task-1", "HEAD")
	branch := currentBranch(t, dir)
	repo := warmRepo(t, dir)

	for _, ref := range []string{
		"HEAD",
		"refs/heads/" + branch,
		"refs/heads/feature",
		"refs/good-vibes/fast/task-1",
		"refs/heads/missing",
	} {
		assertRefRead(t, repo, dir, ref)
	}

	// A revision expression is not a ref name, so it goes to git.
	assertRefMatchesGit(t, repo, dir, "HEAD~1")
	_, _, err := repo.RefHash("HEAD~1")
	require.NoError(t, err)
	assert.Positive(t, repo.GitCalls(), "a revision expression asks git")

	// The branch name comes from the same HEAD file.
	repo.ResetGitCalls()
	got, err := repo.CurrentBranch()
	require.NoError(t, err)
	assert.Equal(t, branch, got)
	assert.Zero(t, repo.GitCalls(), "CurrentBranch reads HEAD without git")
}

func TestRefHashMatchesGitForPackedRefs(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "a.txt"), "a\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "first")
	git(t, dir, "branch", "feature")
	git(t, dir, "tag", "first")
	git(t, dir, "pack-refs", "--all")
	branch := currentBranch(t, dir)

	// The refs are packed, so no loose ref file remains to read.
	for _, name := range []string{"heads/" + branch, "heads/feature", "tags/first"} {
		_, err := os.Stat(filepath.Join(dir, ".git", "refs", filepath.FromSlash(name)))
		require.ErrorIs(t, err, os.ErrNotExist, "%s is packed", name)
	}

	repo := warmRepo(t, dir)
	for _, ref := range []string{
		"HEAD",
		"refs/heads/" + branch,
		"refs/heads/feature",
		"refs/tags/first",
		"refs/heads/missing",
	} {
		assertRefRead(t, repo, dir, ref)
	}

	repo.ResetGitCalls()
	got, err := repo.CurrentBranch()
	require.NoError(t, err)
	assert.Equal(t, branch, got)
	assert.Zero(t, repo.GitCalls(), "CurrentBranch follows a packed branch without git")
}

func TestRefHashPrefersLooseOverPacked(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "a.txt"), "a\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "first")
	branch := currentBranch(t, dir)
	git(t, dir, "pack-refs", "--all")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "second")

	packed, err := os.ReadFile( //nolint:gosec // the test's own repository
		filepath.Join(dir, ".git", "packed-refs"),
	)
	require.NoError(t, err)
	newTip, ok := revParse(t, dir, "refs/heads/"+branch)
	require.True(t, ok)
	assert.NotContains(t, string(packed), newTip, "the packed ref holds the old tip")

	repo := warmRepo(t, dir)
	assertRefRead(t, repo, dir, "refs/heads/"+branch)
	assertRefRead(t, repo, dir, "HEAD")
}

func TestRefHashMatchesGitForDetachedHead(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "a.txt"), "a\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "first")
	git(t, dir, "checkout", "-q", "--detach", "HEAD")
	require.Empty(t, currentBranch(t, dir))

	repo := warmRepo(t, dir)
	assertRefRead(t, repo, dir, "HEAD")

	repo.ResetGitCalls()
	branch, err := repo.CurrentBranch()
	require.NoError(t, err)
	assert.Empty(t, branch)
	assert.Zero(t, repo.GitCalls(), "a detached HEAD reads without git")
}

func TestRefHashMatchesGitForUnbornHead(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	repo := warmRepo(t, dir)

	// HEAD names a branch that has no commit yet, so there is no hash.
	assertRefMatchesGit(t, repo, dir, "HEAD")
	_, ok, err := repo.RefHash("HEAD")
	require.NoError(t, err)
	assert.False(t, ok)

	// git's rev-parse fails for an unborn HEAD, and so does CurrentBranch.
	_, err = repo.CurrentBranch()
	require.Error(t, err)
}

func TestRefHashMatchesGitForLinkedWorktreeHead(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "a.txt"), "a\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "first")
	worktree := filepath.Join(t.TempDir(), "linked")
	git(t, dir, "worktree", "add", "-q", worktree, "-b", "feature")

	linked := warmRepo(t, worktree)
	assertRefRead(t, linked, worktree, "HEAD")
	assertRefRead(t, linked, worktree, "refs/heads/feature")

	linked.ResetGitCalls()
	branch, err := linked.CurrentBranch()
	require.NoError(t, err)
	assert.Equal(t, "feature", branch)
	assert.Zero(t, linked.GitCalls(), "a linked worktree reads its own HEAD without git")

	// The main worktree still names its own branch through its own HEAD file.
	main := warmRepo(t, dir)
	assertRefRead(t, main, dir, "HEAD")
	mainBranch, err := main.CurrentBranch()
	require.NoError(t, err)
	assert.NotEqual(t, "feature", mainBranch)
}

func TestRefHashSeesRefMovedByAnotherProcess(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "a.txt"), "a\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "first")
	branch := "refs/heads/" + currentBranch(t, dir)
	repo := warmRepo(t, dir)

	first, ok, err := repo.RefHash(branch)
	require.NoError(t, err)
	require.True(t, ok)

	git(t, dir, "commit", "-q", "--allow-empty", "-m", "second")
	want, ok := revParse(t, dir, branch)
	require.True(t, ok)

	second, ok, err := repo.RefHash(branch)
	require.NoError(t, err)
	require.True(t, ok)
	assert.NotEqual(t, first, second, "a moved ref is read again")
	assert.Equal(t, want, second)
}

func TestRefHashMatchesGitForDeletedPackedRef(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "a.txt"), "a\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "first")
	git(t, dir, "branch", "feature")
	git(t, dir, "pack-refs", "--all")
	git(t, dir, "update-ref", "-d", "refs/heads/feature")

	repo := warmRepo(t, dir)
	assertRefRead(t, repo, dir, "refs/heads/feature")
	assertRefRead(t, repo, dir, "refs/heads/missing")
}

func TestRefHashFallsBackForPerWorktreeRef(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "a.txt"), "a\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "first")
	git(t, dir, "update-ref", "refs/bisect/bad", "HEAD")

	repo := warmRepo(t, dir)
	assertRefMatchesGit(t, repo, dir, "refs/bisect/bad")
	_, _, err := repo.RefHash("refs/bisect/bad")
	require.NoError(t, err)
	assert.Positive(t, repo.GitCalls(), "a per-worktree ref asks git")
}

func TestRefHashFallsBackForReftable(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	//nolint:gosec // test helper with fixed arguments
	cmd := exec.CommandContext(t.Context(), "git", "init", "-q", "--ref-format=reftable", dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("git does not support reftable: %s", out)
	}
	write(t, filepath.Join(dir, "a.txt"), "a\n")
	commitAll(t, dir, "2026-10-01T12:00:00Z", "first")

	repo := warmRepo(t, dir)
	for _, ref := range []string{"HEAD", "refs/heads/" + currentBranch(t, dir), "refs/heads/missing"} {
		assertRefMatchesGit(t, repo, dir, ref)
	}

	repo.ResetGitCalls()
	_, _, err := repo.RefHash("refs/heads/" + currentBranch(t, dir))
	require.NoError(t, err)
	assert.Positive(t, repo.GitCalls(), "a reftable repo asks git")
}
