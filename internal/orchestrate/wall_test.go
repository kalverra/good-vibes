package orchestrate

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
)

func TestEnsureWallWarnsAndLeavesNoGridWhenTheAppIsUnavailable(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // no herdr-app, so the wall cannot open
	var stdout strings.Builder
	r := &runner{
		opts: Options{
			Slug:    "herdr-native-inspector",
			Config:  config.Config{Implement: config.ImplementConfig{Runner: config.RunnerHerdr}},
			Environ: []string{"HC_TERMINAL_ID=t16"},
			Stdout:  &stdout,
		},
		run: &Run{ID: "run-1", Worktree: "/tmp/run-worktree"},
	}

	r.ensureWall(context.Background())

	assert.Nil(t, r.run.Wall, "a failed wall leaves no record")
	assert.Nil(t, r.wallGrid, "agents fall back to sub-agents")
	assert.Contains(t, stdout.String(), "warning: open the run wall")
	assert.Contains(t, stdout.String(), "herdr-app")
}

func TestCloseWallClosesEveryOpenPane(t *testing.T) {
	t.Parallel()
	grid := newTestGrid(t)
	ctx := context.Background()
	require.NoError(t, grid.Show(ctx, "worker", "t-w"))
	require.NoError(t, grid.Show(ctx, "reviewer-1", "t-r1"))
	require.Len(t, grid.Wall().Slots, 2)

	r := &runner{wallGrid: grid}
	r.closeWall(ctx)

	assert.Empty(t, grid.Wall().Slots, "a clean finish closes every pane")

	// A run with no wall closes nothing and does not panic.
	(&runner{}).closeWall(ctx)
}

func TestEnsureWallStaysQuietOutsideTheDesktopApp(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		runner  string
		environ []string
	}{
		{name: "headless runner", runner: config.RunnerHeadless, environ: []string{"HC_TERMINAL_ID=t16"}},
		{name: "legacy multiplexer", runner: config.RunnerHerdr, environ: []string{"HERDR_ENV=1", "HERDR_PANE_ID=p1"}},
		{name: "plain terminal", runner: config.RunnerHerdr, environ: []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var stdout strings.Builder
			r := &runner{
				opts: Options{
					Config:  config.Config{Implement: config.ImplementConfig{Runner: tc.runner}},
					Environ: tc.environ,
					Stdout:  &stdout,
				},
				run: &Run{ID: "run-1", Worktree: "/tmp/run-worktree"},
			}
			r.ensureWall(context.Background())
			assert.Nil(t, r.run.Wall)
			assert.Nil(t, r.wallGrid)
			assert.Empty(t, stdout.String(), "no wall attempt means no warning")
			assert.False(t, r.wallTried)
		})
	}
}
