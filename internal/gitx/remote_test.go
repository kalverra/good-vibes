package gitx_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/gitx"
)

func newCommittedRepo(t *testing.T, branch string) string {
	t.Helper()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "README.md"), "init\n")
	commitAll(t, dir, "2026-01-01T00:00:00Z", "init")
	git(t, dir, "branch", "-M", branch)
	return dir
}

func newBareRemote(t *testing.T) (bareDir, workDir string) {
	t.Helper()
	bareDir = filepath.Join(t.TempDir(), "remote.git")
	git(t, filepath.Dir(bareDir), "init", "--bare", "--initial-branch=main", bareDir)

	workDir = newCommittedRepo(t, "main")
	git(t, workDir, "remote", "add", "origin", bareDir)
	git(t, workDir, "push", "-u", "origin", "main")
	return bareDir, workDir
}

func TestRemoteURL(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	git(t, dir, "remote", "add", "origin", "https://github.com/kalverra/good-vibes.git")
	git(t, dir, "remote", "add", "upstream", "git@github.com:kalverra/upstream.git")
	repo := gitx.New(dir)

	// The default remote is origin.
	got, ok := repo.RemoteURL("")
	assert.True(t, ok)
	assert.Equal(t, "https://github.com/kalverra/good-vibes.git", got)

	// A named remote returns its own URL.
	got, ok = repo.RemoteURL("upstream")
	assert.True(t, ok)
	assert.Equal(t, "git@github.com:kalverra/upstream.git", got)

	// A missing remote returns "", false.
	got, ok = repo.RemoteURL("does-not-exist")
	assert.False(t, ok)
	assert.Empty(t, got)

	// A non-repo dir returns "", false.
	nonRepo := gitx.New(t.TempDir())
	got, ok = nonRepo.RemoteURL("origin")
	assert.False(t, ok)
	assert.Empty(t, got)
}

func TestFetchRefWritesOnlyFetchHead(t *testing.T) {
	t.Parallel()

	_, workDir := newBareRemote(t)
	write(t, filepath.Join(workDir, "pr.txt"), "pull request\n")
	commitAll(t, workDir, "2026-01-02T00:00:00Z", "Open the pull request")
	repo := gitx.New(workDir)
	prHash, err := repo.Head()
	require.NoError(t, err)
	git(t, workDir, "push", "-q", "origin", "HEAD:refs/pull/7/head")

	commit, err := repo.FetchRef("origin", "refs/pull/7/head")
	require.NoError(t, err)
	assert.Equal(t, prHash, commit)

	fetched, ok, err := repo.RefHash("FETCH_HEAD")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, prHash, fetched)

	// The fetch writes no local branch or remote-tracking ref.
	_, ok, err = repo.RefHash("refs/pull/7/head")
	require.NoError(t, err)
	assert.False(t, ok)
	_, ok, err = repo.RefHash("refs/remotes/origin/pull/7/head")
	require.NoError(t, err)
	assert.False(t, ok)

	_, err = repo.FetchRef("origin", "refs/pull/99/head")
	require.Error(t, err)
}

func TestRemoteBranchSHA(t *testing.T) {
	t.Parallel()
	_, workDir := newBareRemote(t)
	repo := gitx.New(workDir)

	head, err := repo.Head()
	require.NoError(t, err)

	sha, ok, err := repo.RemoteBranchSHA("origin", "main")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, head, sha)

	// Empty remote defaults to origin.
	sha, ok, err = repo.RemoteBranchSHA("", "main")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, head, sha)

	// Missing branch returns "", false, nil.
	sha, ok, err = repo.RemoteBranchSHA("origin", "does-not-exist")
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Empty(t, sha)

	// Missing remote returns an error.
	_, ok, err = repo.RemoteBranchSHA("upstream", "main")
	require.Error(t, err)
	assert.False(t, ok)
}

func TestDefaultBranch(t *testing.T) {
	t.Parallel()

	t.Run("from remote symref when refs/remotes/origin/HEAD is unset", func(t *testing.T) {
		t.Parallel()
		bareDir := filepath.Join(t.TempDir(), "remote.git")
		git(t, filepath.Dir(bareDir), "init", "--bare", "--initial-branch=trunk", bareDir)

		workDir := newCommittedRepo(t, "trunk")
		git(t, workDir, "remote", "add", "origin", bareDir)
		git(t, workDir, "push", "-u", "origin", "trunk")

		repo := gitx.New(workDir)
		branch, err := repo.DefaultBranch("origin")
		require.NoError(t, err)
		assert.Equal(t, "trunk", branch)
	})

	t.Run("from refs/remotes/origin/HEAD", func(t *testing.T) {
		t.Parallel()
		_, workDir := newBareRemote(t)
		git(t, workDir, "remote", "set-head", "origin", "main")

		repo := gitx.New(workDir)
		branch, err := repo.DefaultBranch("")
		require.NoError(t, err)
		assert.Equal(t, "main", branch)
	})

	t.Run("falls back to main when remote does not exist", func(t *testing.T) {
		t.Parallel()
		workDir := newRepo(t)
		repo := gitx.New(workDir)
		branch, err := repo.DefaultBranch("origin")
		require.NoError(t, err)
		assert.Equal(t, "main", branch)
	})
}

func TestFetchUpdatesRemoteTrackingBranch(t *testing.T) {
	t.Parallel()
	bareDir, workDir := newBareRemote(t)
	otherDir := filepath.Join(t.TempDir(), "other")
	git(t, filepath.Dir(otherDir), "clone", "-q", "--branch", "main", bareDir, otherDir)
	write(t, filepath.Join(otherDir, "remote.txt"), "remote\n")
	commitAll(t, otherDir, "2026-01-02T00:00:00Z", "remote change")
	git(t, otherDir, "push", "-q", "origin", "main")
	foreign := gitOutput(t, otherDir, "rev-parse", "HEAD")

	repo := gitx.New(workDir)
	before, ok, err := repo.RefHash("refs/remotes/origin/main")
	require.NoError(t, err)
	require.True(t, ok)
	require.NotEqual(t, foreign, before, "the local clone is behind the remote")

	ref, err := repo.Fetch("origin", "main")
	require.NoError(t, err)
	assert.Equal(t, "refs/remotes/origin/main", ref)

	after, ok, err := repo.RefHash(ref)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, foreign, after)
}

func TestFetchReportsMissingBranch(t *testing.T) {
	t.Parallel()
	_, workDir := newBareRemote(t)
	_, err := gitx.New(workDir).Fetch("origin", "does-not-exist")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "fetch origin/does-not-exist")
}

func TestFetchNeedsBranch(t *testing.T) {
	t.Parallel()
	_, workDir := newBareRemote(t)
	_, err := gitx.New(workDir).Fetch("origin", "")
	require.Error(t, err)
}

func TestPushBranch(t *testing.T) {
	t.Parallel()
	bareDir, workDir := newBareRemote(t)
	repo := gitx.New(workDir)

	// Create and push a feature branch (fast-forward / initial push).
	git(t, workDir, "checkout", "-b", "gv/feat")
	require.NoError(t, os.WriteFile(filepath.Join(workDir, "feat.txt"), []byte("v1\n"), 0o600))
	git(t, workDir, "add", "feat.txt")
	git(t, workDir, "commit", "-m", "feat v1")

	require.NoError(t, repo.PushBranch("origin", "gv/feat", ""))
	firstTip, err := repo.Head()
	require.NoError(t, err)

	remoteSHA, ok, err := repo.RemoteBranchSHA("origin", "gv/feat")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, firstTip, remoteSHA)

	// Amend locally so branch diverges from remote, then force-push with matching lease.
	require.NoError(t, os.WriteFile(filepath.Join(workDir, "feat.txt"), []byte("v2\n"), 0o600))
	git(t, workDir, "add", "feat.txt")
	git(t, workDir, "commit", "--amend", "-m", "feat v2")
	secondTip, err := repo.Head()
	require.NoError(t, err)
	require.NotEqual(t, firstTip, secondTip)

	require.NoError(t, repo.PushBranch("origin", "gv/feat", firstTip))
	remoteSHA, ok, err = repo.RemoteBranchSHA("origin", "gv/feat")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, secondTip, remoteSHA)

	// Simulate another clone pushing a commit to gv/feat on the remote.
	otherDir := filepath.Join(t.TempDir(), "other")
	git(t, filepath.Dir(otherDir), "clone", "--branch", "gv/feat", bareDir, otherDir)
	git(t, otherDir, "config", "user.email", "other@example.com")
	git(t, otherDir, "config", "user.name", "Other")
	require.NoError(t, os.WriteFile(filepath.Join(otherDir, "other.txt"), []byte("foreign\n"), 0o600))
	git(t, otherDir, "add", "other.txt")
	git(t, otherDir, "commit", "-m", "foreign commit")
	git(t, otherDir, "push", "origin", "gv/feat")
	foreignTip, err := gitx.New(otherDir).Head()
	require.NoError(t, err)

	// Force-with-lease using stale secondTip must fail and leave foreignTip intact.
	require.NoError(t, os.WriteFile(filepath.Join(workDir, "feat.txt"), []byte("v3\n"), 0o600))
	git(t, workDir, "add", "feat.txt")
	git(t, workDir, "commit", "--amend", "-m", "feat v3")

	err = repo.PushBranch("origin", "gv/feat", secondTip)
	require.Error(t, err)

	remoteSHA, ok, err = repo.RemoteBranchSHA("origin", "gv/feat")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, foreignTip, remoteSHA)
}
