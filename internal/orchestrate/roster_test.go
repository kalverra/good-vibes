package orchestrate_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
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
	assert.Equal(t, "worker claude:mid; reviewers opencode:top", orchestrate.LineupSummary(lineup, false))

	lineup.Reviewers[0] = orchestrate.Role{Harness: "claude"}
	assert.Equal(t, "opencode", roles.Reviewers[0].Harness, "the copy owns its reviewers")

	empty := orchestrate.PhaseLineup{
		Phase:  1,
		Worker: orchestrate.Role{Harness: "claude"},
	}
	assert.Equal(t, "worker claude; reviewers none", orchestrate.LineupSummary(empty, false))
}

func TestLineupSummaryChangeCadence(t *testing.T) {
	t.Parallel()
	lineup := rosterRoles().ForPhase(1, "Storage")
	lineup.Cadence = "change"

	assert.Equal(t, "worker claude:mid; review at end", orchestrate.LineupSummary(lineup, true),
		"a final gate with reviewers covers the phase")
	assert.Equal(t, "worker claude:mid; review none", orchestrate.LineupSummary(lineup, false),
		"the phase's own reviewers do not run without a final gate")
	lineup.Reviewers = nil
	assert.Equal(t, "worker claude:mid; review none", orchestrate.LineupSummary(lineup, false),
		"with no reviewers and no final gate, nothing reviews the phase")
}

func TestCadenceLabels(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "review at end", orchestrate.CadenceLabel(""))
	assert.Equal(t, "review at end", orchestrate.CadenceLabel("change"))
	assert.Equal(t, "review per phase", orchestrate.CadenceLabel("phase"))
	assert.Equal(t, "review per task", orchestrate.CadenceLabel("task"))

	assert.Equal(t, "review none", orchestrate.ReviewLabel("change", false))
	assert.Equal(t, "review at end", orchestrate.ReviewLabel("change", true))
	assert.Equal(t, "review per phase", orchestrate.ReviewLabel("phase", false))
}

func TestLineupCarriesCadence(t *testing.T) {
	t.Parallel()
	roles := rosterRoles()
	roles.Cadence = "phase"

	lineup := roles.ForPhase(2, "API")
	assert.Equal(t, "phase", lineup.Cadence)
	assert.Equal(t, roles, lineup.Roles(3))

	clone := orchestrate.CloneLineups([]orchestrate.PhaseLineup{lineup})
	require.Len(t, clone, 1)
	assert.Equal(t, "phase", clone[0].Cadence)
}

func TestNeedsFinalReview(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		cadence string
		roster  []orchestrate.PhaseLineup
		want    bool
	}{
		{name: "change default", cadence: "change", want: true},
		{name: "phase default", cadence: "phase", want: false},
		{name: "one change phase", cadence: "phase", roster: []orchestrate.PhaseLineup{
			{Phase: 1, Cadence: "phase"},
			{Phase: 2, Cadence: "change"},
		}, want: true},
		{name: "empty phase cadence uses default", cadence: "change", roster: []orchestrate.PhaseLineup{
			{Phase: 1},
			{Phase: 2, Cadence: "phase"},
		}, want: true},
		{name: "every phase reviews early", cadence: "change", roster: []orchestrate.PhaseLineup{
			{Phase: 1, Cadence: "phase"},
			{Phase: 2, Cadence: "task"},
		}, want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, test.want, orchestrate.NeedsFinalReview(test.cadence, test.roster))
		})
	}
}

func TestFinalFallback(t *testing.T) {
	t.Parallel()
	cfg := baseConfig(t)
	cfg.Implement.ReviewCadence = config.CadencePhase
	cfg.Implement.Reviewers = []string{"claude:top"}

	fallback, err := orchestrate.FinalFallback(cfg, nil)
	require.NoError(t, err)
	assert.Empty(t, fallback, "phase cadence needs no fallback")

	cfg.Implement.ReviewCadence = config.CadenceChange
	fallback, err = orchestrate.FinalFallback(cfg, nil)
	require.NoError(t, err)
	require.Len(t, fallback, 1)
	assert.Equal(t, "claude", fallback[0].Harness)
	assert.Equal(t, "top", fallback[0].Tier)

	roster := []orchestrate.PhaseLineup{{Phase: 1, Cadence: config.CadencePhase}}
	fallback, err = orchestrate.FinalFallback(cfg, roster)
	require.NoError(t, err)
	assert.Empty(t, fallback, "a roster that reviews every phase needs no fallback")
}

func TestFinalFallbackUsesRosterReviewers(t *testing.T) {
	t.Parallel()
	cfg := baseConfig(t)
	cfg.Implement.ReviewCadence = config.CadenceChange
	cfg.Implement.Reviewers = []string{"claude:top"}

	first := []orchestrate.Role{{Harness: "opencode", Tier: "mid"}}
	last := []orchestrate.Role{{Harness: "agy", Tier: "fast"}}
	worker := orchestrate.Role{Harness: "claude", Tier: "mid"}
	roster := []orchestrate.PhaseLineup{
		{Phase: 1, Worker: worker, Reviewers: first, Cadence: config.CadenceChange},
		{Phase: 2, Worker: worker, Reviewers: last, Cadence: config.CadenceChange},
	}

	fallback, err := orchestrate.FinalFallback(cfg, roster)
	require.NoError(t, err)
	assert.Equal(t, last, fallback, "the last change phase's reviewers win over config")

	final, err := orchestrate.PlanFinal(cfg, roster, roster[1].Roles(3))
	require.NoError(t, err)
	require.NotNil(t, final)
	assert.Equal(t, orchestrate.FinalReviewersFromRun, final.ReviewersFrom)
	assert.Equal(t, last, final.Reviewers)

	roster[0].Reviewers = nil
	roster[1].Reviewers = nil
	empty, err := orchestrate.PlanFinal(cfg, roster, roster[1].Roles(3))
	require.NoError(t, err)
	assert.Nil(t, empty, "no phase or final reviewer means no gate")
}

func TestPlanFinalKeepsConfiguredReviewers(t *testing.T) {
	t.Parallel()
	cfg := baseConfig(t)
	cfg.Implement.ReviewCadence = config.CadenceChange
	cfg.Implement.Final.Reviewers = []string{"claude:top"}
	roster := []orchestrate.PhaseLineup{{
		Phase:     1,
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		Reviewers: []orchestrate.Role{{Harness: "opencode", Tier: "mid"}},
		Cadence:   config.CadenceChange,
	}}

	final, err := orchestrate.PlanFinal(cfg, roster, roster[0].Roles(3))
	require.NoError(t, err)
	require.NotNil(t, final)
	assert.Equal(t, orchestrate.FinalReviewersFromFinal, final.ReviewersFrom)
	assert.Equal(t, []orchestrate.Role{{Harness: "claude", Tier: "top"}}, final.Reviewers)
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
	require.NoError(t, orchestrate.ValidateLineups(3, valid))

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
			text:   "has no harness",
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
			name: "bad cadence",
			roster: []orchestrate.PhaseLineup{{
				Phase:   1,
				Worker:  orchestrate.Role{Harness: "claude"},
				Cadence: "sometimes",
			}},
			text: "cadence must be change, phase, or task",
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
			err := orchestrate.ValidateLineups(3, test.roster)
			require.Error(t, err)
			assert.Contains(t, err.Error(), test.text)
		})
	}
}
