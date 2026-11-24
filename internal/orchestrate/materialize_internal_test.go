package orchestrate

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
)

// TestRunnerMaterializeReplayErrorLeavesRunAlone checks the run loop's own
// gate: a failed replay must not move the head or grouping a resume trusts.
func TestRunnerMaterializeReplayErrorLeavesRunAlone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "base.txt"), []byte("base\n")))
	materializeGit(t, dir, "init", "-q")
	materializeGit(t, dir, "add", "-A")
	materializeGit(t, dir, "commit", "-q", "-m", "base")
	tree := materializeGitOutput(t, dir, "rev-parse", "HEAD^{tree}")

	savedHead := strings.Repeat("a", 40)
	run := &Run{
		ID:     "run-1",
		Slug:   "rate-limit-api",
		Branch: "gv/rate-limit-api",
		// No such commit, so the replay fails after the plans are built.
		Base:       strings.Repeat("d", 40),
		CommitPer:  PerPhase,
		BranchHead: savedHead,
		Checkpoints: []Checkpoint{{
			Name:      "task-1",
			Phase:     1,
			PhaseName: "Storage",
			Task:      1,
			Tree:      tree,
			Message:   "Add one",
		}},
	}
	r := &runner{
		run: run,
		opts: Options{Config: config.Config{
			Implement: config.ImplementConfig{Commit: config.CommitUnsigned},
		}},
		worktree: &gitx.Worktree{Dir: dir},
	}

	err := r.materialize()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "write commit:")
	assert.Equal(t, PerPhase, run.CommitPer, "a failed replay keeps the saved grouping")
	assert.Equal(t, savedHead, run.BranchHead, "a failed replay keeps the saved head")
	assert.Empty(
		t,
		materializeGitOutput(t, dir, "for-each-ref", "--format=%(refname)", "refs/heads/gv/rate-limit-api"),
		"a failed replay does not create the branch",
	)
}

func materializeGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	//nolint:gosec // test helper with fixed arguments
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %s: %s", strings.Join(args, " "), out)
}

func materializeGitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	//nolint:gosec // test helper with fixed arguments
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	require.NoError(t, err, "git %s", strings.Join(args, " "))
	return strings.TrimSpace(string(out))
}
