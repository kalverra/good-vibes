package orchestrate_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// runGitBudget is the most git processes one fixed two-task run may start.
// Each one costs a process spawn whatever it does, so the count is the suite's
// wall time. Lower it when a change removes calls; raise it only for a new read
// the run cannot avoid. Reading REVIEW.md files from the run base added one
// ls-tree per run. Recording each task review's judged tree adds a stage and a
// write-tree per review, four calls in this fixed run.
const runGitBudget = 70

// countGitCalls puts a git shim first on PATH that records one byte per git
// process and forwards to the real git. The returned func reports the count.
// The caller must not run in parallel, because the shim changes PATH.
func countGitCalls(t *testing.T) func() int {
	t.Helper()
	realGit, err := exec.LookPath("git")
	require.NoError(t, err)
	dir := t.TempDir()
	logPath := filepath.Join(dir, "calls.log")
	script := fmt.Sprintf(
		"#!/bin/sh\nprintf x >> %q\nexec %q \"$@\"\n",
		logPath,
		realGit,
	)
	require.NoError(t, os.WriteFile( //nolint:gosec // the shim must be executable
		filepath.Join(dir, "git"), []byte(script), 0o755,
	))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() int {
		data, err := os.ReadFile(logPath) //nolint:gosec // path comes from t.TempDir
		if os.IsNotExist(err) {
			return 0
		}
		require.NoError(t, err)
		return len(data)
	}
}

// TestRunGitBudget drives one fixed single-phase, two-task run and pins the
// number of git processes it starts. The shim counts every process the run
// starts, including the calls that bypass gitx, so a new call anywhere in the
// run loop shows up here.
func TestRunGitBudget(t *testing.T) { //nolint:paralleltest // puts a git shim on PATH
	if runtime.GOOS == "windows" {
		t.Skip("the git shim needs a POSIX shell")
	}
	dir, cfg := newRunProjectWithDesign(t, runTwoTaskPhaseDesign)
	cfg.Implement.Verify = gateConfig("true")
	calls := countGitCalls(t)

	run, output, err := startRun(t, dir, cfg, &fakeHarness{}, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	t.Logf("git calls: %d", calls())
	assert.LessOrEqual(t, calls(), runGitBudget,
		"a fixed two-task run starts more git processes than the budget")
}
