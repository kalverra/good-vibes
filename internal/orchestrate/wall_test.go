package orchestrate

import (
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
			opts: Options{Config: cfg},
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
			opts: Options{Config: cfg},
			run: &Run{
				Roster: []PhaseLineup{
					{Phase: 1, Worker: worker, Reviewers: []Role{reviewer, reviewer}},
				},
			},
		}
		assert.Equal(t, 3, r.wallSlotCount(todo))
	})
}
