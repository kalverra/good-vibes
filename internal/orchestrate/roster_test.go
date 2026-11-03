package orchestrate_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// rosterRoles is a small valid lineup for roster tests.
func rosterRoles() orchestrate.Roles {
	return orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		Reviewers: []orchestrate.Role{{Harness: "opencode", Tier: "top"}},
		MaxRounds: 3,
	}
}

func TestPhaseLineupConvertsAndSummarizes(t *testing.T) {
	t.Parallel()
	roles := rosterRoles()

	lineup := roles.ForPhase(2, "API")
	assert.Equal(t, 2, lineup.Phase)
	assert.Equal(t, "API", lineup.PhaseName)
	assert.Equal(t, roles.Worker, lineup.Worker)
	assert.Equal(t, roles.Reviewers, lineup.Reviewers)
	assert.Equal(t, roles, lineup.Roles(3))
	assert.Equal(t, "worker claude:mid; reviewers opencode:top", orchestrate.LineupSummary(lineup))

	lineup.Reviewers[0] = orchestrate.Role{Harness: "claude"}
	assert.Equal(t, "opencode", roles.Reviewers[0].Harness, "the copy owns its reviewers")

	empty := orchestrate.PhaseLineup{
		Phase:  1,
		Worker: orchestrate.Role{Harness: "claude"},
	}
	assert.Equal(t, "worker claude; reviewers none", orchestrate.LineupSummary(empty))
}

func TestRosterFindSetAndClone(t *testing.T) {
	t.Parallel()
	roles := rosterRoles()
	roster := []orchestrate.PhaseLineup{
		roles.ForPhase(1, "Storage"),
		roles.ForPhase(2, "API"),
	}

	found, ok := orchestrate.FindLineup(roster, 2)
	require.True(t, ok)
	assert.Equal(t, "API", found.PhaseName)

	_, ok = orchestrate.FindLineup(roster, 3)
	assert.False(t, ok)

	changed := roles
	changed.Worker = orchestrate.Role{Harness: "claude", Model: "new-worker"}
	roster = orchestrate.SetLineup(roster, changed.ForPhase(2, ""))
	assert.Len(t, roster, 2)
	assert.Equal(t, "API", roster[1].PhaseName, "an empty name keeps the old one")
	assert.Equal(t, "new-worker", roster[1].Worker.Model)

	roster = orchestrate.SetLineup(roster, changed.ForPhase(3, "Docs"))
	assert.Len(t, roster, 3)
	assert.Equal(t, 3, roster[2].Phase)

	clone := orchestrate.CloneLineups(roster)
	require.Len(t, clone, 3)
	clone[0].Reviewers[0] = orchestrate.Role{Harness: "claude"}
	assert.Equal(t, "opencode", roster[0].Reviewers[0].Harness, "the clone owns its reviewers")

	assert.Nil(t, orchestrate.CloneLineups(nil))
}

func TestValidateLineups(t *testing.T) {
	t.Parallel()
	valid := []orchestrate.PhaseLineup{
		rosterRoles().ForPhase(1, "Storage"),
		rosterRoles().ForPhase(2, "API"),
	}
	require.NoError(t, orchestrate.ValidateLineups("balanced", 3, valid))

	tests := []struct {
		name   string
		roster []orchestrate.PhaseLineup
		text   string
	}{
		{
			name: "duplicate phase",
			roster: []orchestrate.PhaseLineup{
				rosterRoles().ForPhase(1, "One"),
				rosterRoles().ForPhase(1, "Again"),
			},
			text: "appears twice",
		},
		{
			name:   "missing worker",
			roster: []orchestrate.PhaseLineup{{Phase: 1, PhaseName: "One"}},
			text:   "needs a worker harness",
		},
		{
			name: "zero phase",
			roster: []orchestrate.PhaseLineup{{
				Phase:  0,
				Worker: orchestrate.Role{Harness: "claude"},
			}},
			text: "numbered from 1",
		},
		{
			name: "duplicate reviewers",
			roster: []orchestrate.PhaseLineup{{
				Phase:  1,
				Worker: orchestrate.Role{Harness: "claude"},
				Reviewers: []orchestrate.Role{
					{Harness: "claude", Tier: "top"},
					{Harness: "claude", Tier: "top"},
				},
			}},
			text: "two reviewers",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			err := orchestrate.ValidateLineups("balanced", 3, test.roster)
			require.Error(t, err)
			assert.Contains(t, err.Error(), test.text)
		})
	}
}
