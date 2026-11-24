package orchestrate

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
)

func TestWallSlotCountFromRoster(t *testing.T) {
	t.Parallel()

	worker := Role{Harness: "claude", Model: "sonnet"}
	reviewer := Role{Harness: "codex", Model: "gpt"}

	t.Run("defaults to zero when no roles are set", func(t *testing.T) {
		t.Parallel()
		r := &runner{run: &Run{}}
		assert.Equal(t, 0, r.wallSlotCount(nil))
	})

	t.Run("uses widest lineup across seq, roster, and final", func(t *testing.T) {
		t.Parallel()
		r := &runner{
			run: &Run{
				Roster: []PhaseLineup{
					{Phase: 1, Worker: worker, Reviewers: []Role{reviewer}},
					{Phase: 2, Worker: worker, Reviewers: []Role{reviewer, reviewer, reviewer}},
				},
				Final: &FinalLineup{Worker: worker, Reviewers: []Role{reviewer}},
			},
			seq: &lane{roles: Roles{Worker: worker}},
		}
		assert.Equal(t, 4, r.wallSlotCount(nil))
	})

	t.Run("multiplies widest lineup by active parallel lanes", func(t *testing.T) {
		t.Parallel()
		var cfg config.Config
		cfg.Implement.Teams = 2
		todo := &change.Todo{
			Phases: []change.Phase{
				{Number: 1, Group: "g1"},
				{Number: 2, Group: "g1"},
				{Number: 3, Group: "g1"},
			},
		}
		r := &runner{
			opts:   Options{Config: cfg},
			policy: PolicyFor(nil, cfg),
			run: &Run{
				Roster: []PhaseLineup{
					{Phase: 1, Worker: worker, Reviewers: []Role{reviewer}},
				},
			},
		}
		// 2 roles * min(3 phases, 2 teams) = 4 slots.
		assert.Equal(t, 4, r.wallSlotCount(todo))
	})

	t.Run("teams=1 keeps parallel multiplier at 1", func(t *testing.T) {
		t.Parallel()
		var cfg config.Config
		cfg.Implement.Teams = 1
		todo := &change.Todo{
			Phases: []change.Phase{
				{Number: 1, Group: "g1"},
				{Number: 2, Group: "g1"},
			},
		}
		r := &runner{
			opts:   Options{Config: cfg},
			policy: PolicyFor(nil, cfg),
			run: &Run{
				Roster: []PhaseLineup{
					{Phase: 1, Worker: worker, Reviewers: []Role{reviewer, reviewer}},
				},
			},
		}
		assert.Equal(t, 3, r.wallSlotCount(todo))
	})
}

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

	r.ensureWall(context.Background(), nil)

	assert.Nil(t, r.run.Wall, "a failed wall leaves no record")
	assert.Nil(t, r.wallGrid, "agents fall back to sub-agents")
	assert.Contains(t, stdout.String(), "warning: open the run wall")
	assert.Contains(t, stdout.String(), "herdr-app")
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
			r.ensureWall(context.Background(), nil)
			assert.Nil(t, r.run.Wall)
			assert.Nil(t, r.wallGrid)
			assert.Empty(t, stdout.String(), "no wall attempt means no warning")
			assert.False(t, r.wallTried)
		})
	}
}
