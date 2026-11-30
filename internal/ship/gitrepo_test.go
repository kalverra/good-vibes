package ship_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/closing"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/ship"
)

// landingRepo starts a git checkout on main with one committed file, so a test
// can build a branch and a dirty main tree over it.
func landingRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	dir := t.TempDir()
	landingGit(t, dir, "init", "-q", "-b", "main")
	landingWrite(t, dir, ".gitignore", ".good-vibes/\n")
	landingWrite(t, dir, "base.txt", "base\n")
	landingCommit(t, dir, "base")
	return dir
}

// landingGit runs one git command in dir, failing the test on error.
func landingGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	//nolint:gosec // test helper with fixed arguments
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %s: %s", strings.Join(args, " "), out)
	return strings.TrimSpace(string(out))
}

// landingWrite writes a file under dir, making its folders first.
func landingWrite(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

// landingRead reads a file under dir.
func landingRead(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name))) //nolint:gosec // test path under TempDir
	require.NoError(t, err)
	return string(data)
}

// landingCommit stages everything and commits.
func landingCommit(t *testing.T, dir, message string) {
	t.Helper()
	landingGit(t, dir, "add", "-A")
	landingGit(t, dir, "commit", "-q", "-m", message)
}

func TestGitRepoBackUpMovesAndRestoresTrackedFiles(t *testing.T) {
	t.Parallel()
	dir := landingRepo(t)
	landingGit(t, dir, "checkout", "-q", "-b", "feature")
	landingWrite(t, dir, "base.txt", "branch\n")
	landingCommit(t, dir, "feature")
	landingGit(t, dir, "checkout", "-q", "main")
	// The main copy matches the branch, so the landing may move it aside.
	landingWrite(t, dir, "base.txt", "branch\n")

	run := &orchestrate.Run{ID: "run-1", Slug: "x", Branch: "feature", BaseBranch: "main"}
	repo := ship.NewGitRepo(dir, run)
	preflight, err := repo.Inspect(gitx.LandMerge)
	require.NoError(t, err)
	require.Len(t, preflight.SafeBackups, 1)
	assert.Equal(t, "base.txt", preflight.SafeBackups[0].Path)

	backupDir, err := repo.BackUp(preflight.SafeBackups)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, ".good-vibes", "runs", "run-1", "main-backup"), backupDir)
	assert.Equal(t, "branch\n", landingRead(t, backupDir, "base.txt"),
		"the backup keeps the file the landing moved aside")
	assert.Equal(t, "base\n", landingRead(t, dir, "base.txt"),
		"the tracked file goes back to HEAD so the landing sees a clean path")
	assert.Empty(t, landingGit(t, dir, "status", "--porcelain"))
}

func TestGitRepoStashesAndRestoresOverlappingEdits(t *testing.T) {
	t.Parallel()
	dir := landingRepo(t)
	landingWrite(t, dir, "base.txt", "local\n")

	repo := ship.NewGitRepo(dir, &orchestrate.Run{ID: "run-1", Slug: "x", Branch: "feature"})
	require.NoError(t, repo.Stash("good-vibes land feature", []string{"base.txt"}))
	assert.Equal(t, "base\n", landingRead(t, dir, "base.txt"),
		"a stash puts the tracked file back to HEAD")
	assert.Empty(t, landingGit(t, dir, "status", "--porcelain"))

	require.NoError(t, repo.Unstash())
	assert.Equal(t, "local\n", landingRead(t, dir, "base.txt"))
	assert.NotEmpty(t, landingGit(t, dir, "status", "--porcelain"))
	assert.Empty(t, landingGit(t, dir, "stash", "list"))
}

func TestGitRepoFastForwardMovesAnAheadBranch(t *testing.T) {
	t.Parallel()
	dir := landingRepo(t)
	landingGit(t, dir, "checkout", "-q", "-b", "feature")
	landingWrite(t, dir, "feature.txt", "feature\n")
	landingCommit(t, dir, "feature")
	head := landingGit(t, dir, "rev-parse", "HEAD")
	landingGit(t, dir, "checkout", "-q", "main")

	repo := ship.NewGitRepo(dir, &orchestrate.Run{ID: "run-1", Slug: "x", Branch: "feature"})
	moved, err := repo.FastForward("feature")
	require.NoError(t, err)
	assert.True(t, moved)
	assert.Equal(t, head, landingGit(t, dir, "rev-parse", "HEAD"))
	assert.Equal(t, "feature\n", landingRead(t, dir, "feature.txt"))
}

func TestGitRepoFastForwardRefusesADivergedBase(t *testing.T) {
	t.Parallel()
	dir := landingRepo(t)
	landingGit(t, dir, "checkout", "-q", "-b", "feature")
	landingWrite(t, dir, "feature.txt", "feature\n")
	landingCommit(t, dir, "feature")
	landingGit(t, dir, "checkout", "-q", "main")
	landingWrite(t, dir, "main.txt", "main\n")
	landingCommit(t, dir, "main moves on")
	head := landingGit(t, dir, "rev-parse", "HEAD")

	repo := ship.NewGitRepo(dir, &orchestrate.Run{ID: "run-1", Slug: "x", Branch: "feature"})
	moved, err := repo.FastForward("feature")
	require.NoError(t, err)
	assert.False(t, moved, "a diverged base needs a person, not a merge commit")
	assert.Equal(t, head, landingGit(t, dir, "rev-parse", "HEAD"))
	assert.NoFileExists(t, filepath.Join(dir, "feature.txt"))
}

func TestGitRepoMergeConflictAbortsCleanly(t *testing.T) {
	t.Parallel()
	dir := landingRepo(t)
	landingGit(t, dir, "checkout", "-q", "-b", "feature")
	landingWrite(t, dir, "base.txt", "feature\n")
	landingCommit(t, dir, "feature")
	landingGit(t, dir, "checkout", "-q", "main")
	landingWrite(t, dir, "base.txt", "main\n")
	landingCommit(t, dir, "main moves on")
	head := landingGit(t, dir, "rev-parse", "HEAD")

	repo := ship.NewGitRepo(dir, &orchestrate.Run{ID: "run-1", Slug: "x", Branch: "feature"})
	conflicts, err := repo.Merge("feature")
	require.Error(t, err)
	assert.Equal(t, []string{"base.txt"}, conflicts)
	assert.Equal(t, head, landingGit(t, dir, "rev-parse", "HEAD"), "the merge never landed")
	assert.Equal(t, "main\n", landingRead(t, dir, "base.txt"))
	assert.Empty(t, landingGit(t, dir, "status", "--porcelain"),
		"the conflicted merge was aborted, not left half merged")
}

func TestGitRepoBackUpPrunesAClosedChangeFolder(t *testing.T) {
	t.Parallel()
	dir := landingRepo(t)
	landingGit(t, dir, "checkout", "-q", "-b", "feature")
	landingWrite(t, dir, "feature.txt", "feature\n")
	landingCommit(t, dir, "feature")
	landingGit(t, dir, "checkout", "-q", "main")
	landingWrite(t, dir, "changes/x/design.md", "design\n")

	run := &orchestrate.Run{
		ID:     "run-1",
		Slug:   "x",
		Branch: "feature",
		Close:  &closing.State{Status: closing.CloseDone},
	}
	repo := ship.NewGitRepo(dir, run)
	preflight, err := repo.Inspect(gitx.LandMerge)
	require.NoError(t, err)
	require.Len(t, preflight.StaleChange, 1)
	assert.Equal(t, "changes/x/design.md", preflight.StaleChange[0].Path)

	_, err = repo.BackUp(preflight.StaleChange)
	require.NoError(t, err)
	assert.NoFileExists(t, filepath.Join(dir, "changes", "x"), "the closed change folder is gone")
	assert.FileExists(t,
		filepath.Join(dir, ".good-vibes", "runs", "run-1", "main-backup", "changes", "x", "design.md"))
}
