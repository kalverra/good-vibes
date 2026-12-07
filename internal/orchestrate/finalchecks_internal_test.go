package orchestrate

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gate"
	"github.com/kalverra/good-vibes/internal/gitx"
)

// finalChecksRepo creates a git worktree with one committed Go file.
func finalChecksRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q"},
		{"add", "-A"},
		{"commit", "-q", "-m", "base"},
	} {
		if args[0] == "add" {
			require.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o600))
		}
		cmd := exec.CommandContext(t.Context(), "git", args...) //nolint:gosec // fixed test commands
		cmd.Dir = dir
		output, err := cmd.CombinedOutput()
		require.NoError(t, err, "git %s: %s", strings.Join(args, " "), output)
	}
	return dir
}

// freshPassed is the gate result an opted-in check leaves when its fresh
// command passed.
func freshPassed(name string) gate.Result {
	return gate.Result{Checks: []gate.CheckResult{{
		Name:   name,
		Status: gate.Passed,
		Mode:   gate.ModeFresh,
	}}}
}

// TestFinalVerifyRunsFreshOnceThenReusesAndResumeStartsFresh drives the wiring
// finalGate uses: attempt 1 runs fresh, attempt 2 reuses that pass, and a new
// runner with an empty process cache runs fresh again.
func TestFinalVerifyRunsFreshOnceThenReusesAndResumeStartsFresh(t *testing.T) {
	t.Parallel()
	dir := finalChecksRepo(t)
	counter := filepath.Join(t.TempDir(), "count")
	commands := config.VerifyConfig{MaxFails: 5, Checks: []config.CheckConfig{{
		Name:  "race",
		Run:   "printf run >> '" + counter + "'",
		Fresh: "printf fresh >> '" + counter + "'",
	}}}

	runs := NewStore(t.TempDir())
	run, err := runs.New("rate-limit-api", "careful", time.Now())
	require.NoError(t, err)
	opts := Options{
		Slug:       "rate-limit-api",
		ProjectDir: dir,
		Now:        time.Now,
		Stdout:     io.Discard,
		Stderr:     io.Discard,
	}
	r := &runner{opts: opts, run: run, runs: runs}
	r.display = newDisplay(opts)
	r.seq = newRunLane(r, &gitx.Worktree{Dir: dir}, nil)
	state := &GateState{Budgets: newBudgets()}

	first := r.finalVerify(t.Context(), r.seq, commands, state)
	require.True(t, first.Passed(), first.Log())
	assert.Equal(t, gate.ModeFresh, first.Checks[0].Mode)
	assert.Equal(t, "fresh", readCounter(t, counter))

	state.Attempt = 1
	second := r.finalVerify(t.Context(), r.seq, commands, state)
	require.True(t, second.Passed(), second.Log())
	require.NotNil(t, second.Checks[0].Reused, "attempt 2 reuses the fresh pass")
	assert.Equal(t, "fresh", readCounter(t, counter), "the plain command did not run")

	resumed := &runner{opts: opts, run: run, runs: runs}
	resumed.display = newDisplay(opts)
	resumed.seq = newRunLane(resumed, &gitx.Worktree{Dir: dir}, nil)
	resumedState := &GateState{Budgets: newBudgets()}
	again := resumed.finalVerify(t.Context(), resumed.seq, commands, resumedState)
	require.True(t, again.Passed(), again.Log())
	assert.Equal(t, gate.ModeFresh, again.Checks[0].Mode, "a new runner proves the check fresh again")
	assert.Equal(t, "freshfresh", readCounter(t, counter))
}

// readCounter returns the counter file the fake checks append to.
func readCounter(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path) //nolint:gosec // path is a test fixture
	require.NoError(t, err)
	return string(content)
}

func TestFinalChecksPlanRunsFreshFirstThenTrusts(t *testing.T) {
	t.Parallel()
	dir := finalChecksRepo(t)
	cache := newFinalChecks()
	checks := []config.CheckConfig{{Name: "race", Run: "run-race", Fresh: "fresh-race"}}

	freshRun, store := cache.plan(context.Background(), dir, checks)
	require.NotNil(t, store)
	assert.Equal(t, map[string]bool{"race": true}, freshRun, "the first attempt in a process runs fresh")

	cache.observe(context.Background(), dir, checks, freshPassed("race"))
	freshRun, store = cache.plan(context.Background(), dir, checks)
	require.NotNil(t, store)
	assert.Empty(t, freshRun, "an unchanged tree trusts the pass the fresh run stored")
}

func TestFinalChecksPlanRunsFreshWhenFreshPathsMove(t *testing.T) {
	t.Parallel()
	dir := finalChecksRepo(t)
	cache := newFinalChecks()
	checks := []config.CheckConfig{{
		Name:       "race",
		Run:        "run-race",
		Fresh:      "fresh-race",
		FreshPaths: []string{"**/*.go"},
	}}

	freshRun, _ := cache.plan(context.Background(), dir, checks)
	assert.Equal(t, map[string]bool{"race": true}, freshRun)

	cache.observe(context.Background(), dir, checks, freshPassed("race"))
	freshRun, _ = cache.plan(context.Background(), dir, checks)
	assert.Empty(t, freshRun)

	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nvar x = 1\n"), 0o600))
	freshRun, _ = cache.plan(context.Background(), dir, checks)
	assert.Equal(t, map[string]bool{"race": true}, freshRun, "an input the tool cache cannot see runs fresh again")
}

func TestFinalChecksPlanRunsFreshAfterFailure(t *testing.T) {
	t.Parallel()
	dir := finalChecksRepo(t)
	cache := newFinalChecks()
	checks := []config.CheckConfig{{Name: "race", Run: "run-race", Fresh: "fresh-race"}}

	cache.observe(context.Background(), dir, checks, freshPassed("race"))
	freshRun, _ := cache.plan(context.Background(), dir, checks)
	assert.Empty(t, freshRun)

	cache.observe(context.Background(), dir, checks, gate.Result{Checks: []gate.CheckResult{{
		Name:   "race",
		Status: gate.Failed,
		Mode:   gate.ModeCached,
	}}})
	freshRun, _ = cache.plan(context.Background(), dir, checks)
	assert.Equal(t, map[string]bool{"race": true}, freshRun, "the attempt after a failure proves the fix fresh")
}

func TestFinalChecksPlanWithoutOptInGetsNoStore(t *testing.T) {
	t.Parallel()
	dir := finalChecksRepo(t)
	cache := newFinalChecks()

	freshRun, store := cache.plan(context.Background(), dir, []config.CheckConfig{{Name: "plain", Run: "plain"}})
	assert.Nil(t, store, "a gate with no opted-in check runs as it always has")
	assert.Nil(t, freshRun)
}

func TestFinalChecksPlanIgnoresUnreadableFreshPaths(t *testing.T) {
	t.Parallel()
	cache := newFinalChecks()
	checks := []config.CheckConfig{{
		Name:       "race",
		Run:        "run-race",
		Fresh:      "fresh-race",
		FreshPaths: []string{"**/*.go"},
	}}

	freshRun, store := cache.plan(context.Background(), filepath.Join(t.TempDir(), "missing"), checks)
	require.NotNil(t, store)
	assert.Equal(t, map[string]bool{"race": true}, freshRun, "a digest it cannot read must not buy trust")
}
