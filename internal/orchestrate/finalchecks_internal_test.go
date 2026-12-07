package orchestrate

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gate"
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
