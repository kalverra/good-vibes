package harness

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// runGit runs one git command in dir, failing the test on error.
func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...) //nolint:gosec // test helper with fixed arguments
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %s: %s", strings.Join(args, " "), out)
}

// newWorktreeRepo returns a main tree with one commit and a linked worktree
// inside it, where a run worktree lives.
func newWorktreeRepo(t *testing.T) (main, worktree string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	main = t.TempDir()
	runGit(t, main, "init", "-q")
	require.NoError(t, os.WriteFile(filepath.Join(main, "base.txt"), []byte("base\n"), 0o600))
	runGit(t, main, "add", "-A")
	runGit(
		t,
		main,
		"-c",
		"user.name=Test",
		"-c",
		"user.email=test@example.com",
		"-c",
		"commit.gpgsign=false",
		"commit",
		"-q",
		"-m",
		"base",
	)
	worktree = filepath.Join(main, ".good-vibes", "worktrees", "run")
	runGit(t, main, "worktree", "add", "-q", "-b", "gv/run", worktree)
	return main, worktree
}

// TestMainTreeLinkedWorktree pins the real git layout: a linked worktree's
// .git file names a git dir whose commondir points back at the main .git.
func TestMainTreeLinkedWorktree(t *testing.T) {
	t.Parallel()
	main, worktree := newWorktreeRepo(t)

	paths := mainTree(worktree)
	assertMainTreePaths(t, main, paths)
	for _, path := range paths {
		assert.True(t, filepath.IsAbs(path), "%s should be absolute", path)
	}
}

// assertMainTreePaths checks that every path grants the main tree and that
// the resolved form is among them.
func assertMainTreePaths(t *testing.T, main string, paths []string) {
	t.Helper()
	realMain := realDir(t, main)
	require.NotEmpty(t, paths)
	for _, path := range paths {
		assert.Equal(t, realMain, realDir(t, path))
	}
	assert.Contains(t, paths, realMain)
}

func TestMainTreeHasNoGrantForMainTreeOrPlainFolder(t *testing.T) {
	t.Parallel()
	main, _ := newWorktreeRepo(t)
	assert.Nil(t, mainTree(main), "a main tree has a .git directory")
	assert.Nil(t, mainTree(t.TempDir()), "a folder without .git is not a worktree")
	assert.Nil(t, mainTree(""), "an empty dir has nothing to read")
}

// TestMainTreeBareRepository pins that a bare repository is not a main tree,
// even though its worktrees have the same .git file shape.
func TestMainTreeBareRepository(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	bare := filepath.Join(root, "repo.git")
	wtGitDir := filepath.Join(bare, "worktrees", "wt")
	require.NoError(t, os.MkdirAll(wtGitDir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(wtGitDir, "commondir"), []byte("../..\n"), 0o600))

	worktree := filepath.Join(root, "wt")
	require.NoError(t, os.MkdirAll(worktree, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(worktree, ".git"), []byte("gitdir: "+wtGitDir+"\n"), 0o600))

	assert.Nil(t, mainTree(worktree))
}

// TestMainTreeRelativeGitdir pins that a relative gitdir resolves against the
// worktree and a relative commondir resolves against the git dir.
func TestMainTreeRelativeGitdir(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	wtGitDir := filepath.Join(root, "main", ".git", "worktrees", "wt")
	require.NoError(t, os.MkdirAll(wtGitDir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(wtGitDir, "commondir"), []byte("../..\n"), 0o600))

	worktree := filepath.Join(root, "wt")
	require.NoError(t, os.MkdirAll(worktree, 0o750))
	require.NoError(
		t,
		os.WriteFile(filepath.Join(worktree, ".git"), []byte("gitdir: ../main/.git/worktrees/wt\n"), 0o600),
	)

	main := filepath.Join(root, "main")
	assertMainTreePaths(t, main, mainTree(worktree))
}

// TestMainTreeResolvesSymlinkedMain pins that both spellings of the main tree
// come back when a symlink stands between them, as /var does on macOS.
func TestMainTreeResolvesSymlinkedMain(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	link := filepath.Join(t.TempDir(), "main-link")
	require.NoError(t, os.Symlink(root, link))

	wtGitDir := filepath.Join(link, ".git", "worktrees", "wt")
	require.NoError(t, os.MkdirAll(wtGitDir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(wtGitDir, "commondir"), []byte("../..\n"), 0o600))

	worktree := filepath.Join(root, "wt")
	require.NoError(t, os.MkdirAll(worktree, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(worktree, ".git"), []byte("gitdir: "+wtGitDir+"\n"), 0o600))

	assert.Equal(t, []string{link, realDir(t, root)}, mainTree(worktree))
}

// realDir resolves dir the way the helper does, so a temp path behind /var
// compares equal to its /private form.
func realDir(t *testing.T, dir string) string {
	t.Helper()
	realPath, err := filepath.EvalSymlinks(dir)
	require.NoError(t, err)
	return realPath
}

func TestMainTreeRejectsUnreadableCommonDir(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	worktree := filepath.Join(root, "wt")
	require.NoError(t, os.MkdirAll(worktree, 0o750))
	require.NoError(
		t,
		os.WriteFile(filepath.Join(worktree, ".git"), []byte("gitdir: "+filepath.Join(root, "gone")+"\n"), 0o600),
	)

	assert.Nil(t, mainTree(worktree))
}
