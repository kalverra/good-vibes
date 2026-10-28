package cli_test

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
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// checkpointedRun creates a git project with a run that has two checkpoints.
func checkpointedRun(t *testing.T, h *harness) (base string, run *orchestrate.Run) {
	t.Helper()
	h.mustRun("init")
	require.NoError(t, fsx.WriteFile(h.path("base.txt"), []byte("base\n")))
	h.git("init", "-q")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")
	base = gitIn(t, h.dir, "rev-parse", "HEAD")

	store := orchestrate.NewStore(h.dir)
	store.Now = func() time.Time { return fixedNow }
	run, err := store.New("rate-limit-api", "balanced", fixedNow)
	require.NoError(t, err)
	run.Branch = "gv/rate-limit-api"
	run.Base = base
	run.Status = orchestrate.Stopped
	worktreeDir := h.path(".good-vibes", "worktrees", "rate-limit-api")
	worktree, err := gitx.New(h.dir).EnsureWorktree(worktreeDir, run.Branch, base)
	require.NoError(t, err)
	run.Worktree = worktreeDir

	require.NoError(t, fsx.WriteFile(filepath.Join(worktreeDir, "one.txt"), []byte("one\n")))
	first, err := worktree.Snapshot("refs/good-vibes/rate-limit-api/task-1", "Add one")
	require.NoError(t, err)
	require.NoError(t, fsx.WriteFile(filepath.Join(worktreeDir, "two.txt"), []byte("two\n")))
	second, err := worktree.Snapshot("refs/good-vibes/rate-limit-api/task-2", "Add two")
	require.NoError(t, err)

	run.Checkpoints = []orchestrate.Checkpoint{
		{
			Name: "task-1", Ref: first.Ref, Commit: first.Commit, Tree: first.Tree,
			Phase: 1, PhaseName: "Storage", Task: 1, Message: "Add one", At: fixedNow.Format(time.RFC3339),
		},
		{
			Name: "task-2", Ref: second.Ref, Commit: second.Commit, Tree: second.Tree,
			Phase: 2, PhaseName: "API", Task: 2, Message: "Add two", At: fixedNow.Format(time.RFC3339),
		},
	}
	require.NoError(t, store.Save(run))
	return base, run
}

func TestCommitPerTask(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	base, run := checkpointedRun(t, h)

	out := h.mustRun("commit", "rate-limit-api")

	assert.Contains(t, out, "committed gv/rate-limit-api")
	assert.Contains(t, out, "2 task commit(s), unsigned")
	assert.Equal(t, "Add two\nAdd one", gitIn(t, run.Worktree, "log", "--format=%s", base+"..HEAD"))

	// Repeating the same replay keeps the history and the head.
	head := gitIn(t, run.Worktree, "rev-parse", "HEAD")
	out = h.mustRun("commit", "rate-limit-api")
	assert.Contains(t, out, "committed gv/rate-limit-api")
	assert.Equal(t, head, gitIn(t, run.Worktree, "rev-parse", "HEAD"))

	stored, err := orchestrate.NewStore(h.dir).Latest("rate-limit-api")
	require.NoError(t, err)
	assert.Equal(t, orchestrate.PerTask, stored.CommitPer)
}

func TestCommitPerPhaseAndSquash(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	base, run := checkpointedRun(t, h)

	h.mustRun("commit", "rate-limit-api", "--per", "phase")
	assert.Equal(t, "Phase 2: API\nPhase 1: Storage", gitIn(t, run.Worktree, "log", "--format=%s", base+"..HEAD"))

	h.mustRun("commit", "rate-limit-api", "--per", "squash")
	assert.Equal(t, "Complete rate-limit-api", gitIn(t, run.Worktree, "log", "--format=%s", base+"..HEAD"))
	files := strings.Split(gitIn(t, run.Worktree, "show", "--name-only", "--format=", "HEAD"), "\n")
	assert.ElementsMatch(t, []string{"one.txt", "two.txt"}, files)
}

func TestCommitRefusesRunningRun(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_, run := checkpointedRun(t, h)
	store := orchestrate.NewStore(h.dir)
	run.Status = orchestrate.Running
	require.NoError(t, store.Save(run))

	err := h.run("commit", "rate-limit-api")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "still running")
}

func TestCommitNeedsCheckpoints(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	err := h.run("commit", "rate-limit-api")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "has no run")

	require.NoError(t, fsx.WriteFile(h.path("base.txt"), []byte("base\n")))
	h.git("init", "-q")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")
	store := orchestrate.NewStore(h.dir)
	run, err := store.New("rate-limit-api", "simple", fixedNow)
	require.NoError(t, err)
	run.Status = orchestrate.Stopped
	require.NoError(t, store.Save(run))

	err = h.run("commit", "rate-limit-api")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no checkpoints")
}

func TestCommitWithoutWorktree(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	base, run := checkpointedRun(t, h)
	require.NoError(t, os.RemoveAll(run.Worktree))

	out := h.mustRun("commit", "rate-limit-api")

	assert.Contains(t, out, "committed gv/rate-limit-api")
	assert.Equal(t, "Add two\nAdd one", gitIn(t, h.dir, "log", "--format=%s", base+"..gv/rate-limit-api"))
}

// gitIn runs git in dir and returns trimmed stdout.
func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	base := []string{"-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}
	//nolint:gosec // test helper with fixed arguments
	cmd := exec.CommandContext(t.Context(), "git", append(base, args...)...)
	cmd.Dir = dir
	out, err := cmd.Output()
	require.NoError(t, err, "git %s", strings.Join(args, " "))
	return strings.TrimSpace(string(out))
}
