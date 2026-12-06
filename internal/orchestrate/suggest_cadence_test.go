package orchestrate

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/implement"
)

func cadenceSuggestRule() config.SuggestConfig {
	return config.SuggestConfig{
		Cadence: map[string]string{
			string(change.LevelLow):    config.CadenceChange,
			string(change.LevelMedium): config.CadencePhase,
			string(change.LevelHigh):   config.CadencePhase,
		},
		DeferLimit: 2,
	}
}

func TestSuggestCadenceRule(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		ratings    change.Ratings
		phases     []change.Phase
		want       []string
		wantReason string
	}{
		{
			name:    "high risk and high complexity reviews per task",
			ratings: change.Ratings{Complexity: change.LevelHigh, Risk: change.LevelHigh},
			phases: []change.Phase{{
				Number:     1,
				Complexity: change.LevelHigh,
				Risk:       change.LevelHigh,
			}},
			want:       []string{config.CadenceTask},
			wantReason: "risk high, complexity high",
		},
		{
			name:    "medium risk and medium complexity reviews per phase",
			ratings: change.Ratings{Complexity: change.LevelMedium, Risk: change.LevelMedium},
			phases: []change.Phase{{
				Number:     1,
				Complexity: change.LevelMedium,
				Risk:       change.LevelMedium,
			}},
			want:       []string{config.CadencePhase},
			wantReason: "risk medium, complexity medium",
		},
		{
			name:    "low risk and low complexity defers to the final gate",
			ratings: change.Ratings{Complexity: change.LevelLow, Risk: change.LevelLow},
			phases: []change.Phase{{
				Number:     1,
				Complexity: change.LevelLow,
				Risk:       change.LevelLow,
			}},
			want:       []string{config.CadenceChange},
			wantReason: "risk low, complexity low",
		},
		{
			name:       "an unrated phase uses the change ratings",
			ratings:    change.Ratings{Complexity: change.LevelHigh, Risk: change.LevelHigh},
			phases:     []change.Phase{{Number: 1}},
			want:       []string{config.CadenceTask},
			wantReason: "risk high, complexity high",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got := SuggestCadence(cadenceSuggestRule(), test.ratings, test.phases)
			require.Len(t, got, len(test.want))
			for i, cadence := range test.want {
				assert.Equal(t, cadence, got[i].Cadence)
				assert.Equal(t, test.wantReason, got[i].Reason)
			}
		})
	}
}

func TestSuggestCadenceDefersTheHighestRatedPhases(t *testing.T) {
	t.Parallel()
	phases := []change.Phase{
		{Number: 1, Complexity: change.LevelLow, Risk: change.LevelLow},
		{Number: 2, Complexity: change.LevelLow, Risk: change.LevelLow},
		{Number: 3, Complexity: change.LevelLow, Risk: change.LevelLow},
		{Number: 4, Complexity: change.LevelLow, Risk: change.LevelLow},
	}

	got := SuggestCadence(
		cadenceSuggestRule(),
		change.Ratings{Complexity: change.LevelLow, Risk: change.LevelLow},
		phases,
	)
	require.Len(t, got, 4)
	assert.Equal(t, []string{
		config.CadencePhase,
		config.CadencePhase,
		config.CadenceChange,
		config.CadenceChange,
	}, cadenceStrings(got))
	assert.Contains(t, got[0].Reason, "2 phases would defer to the final gate")
	assert.NotContains(t, got[2].Reason, "defer")
}

func cadenceStrings(suggestions []CadenceSuggestion) []string {
	out := make([]string, len(suggestions))
	for i, suggestion := range suggestions {
		out[i] = suggestion.Cadence
	}
	return out
}

func TestPlanStartSuggestsHoldBlockedTurnsCadence(t *testing.T) {
	t.Parallel()
	brief := &implement.Brief{
		Ratings: change.Ratings{Complexity: change.LevelHigh, Risk: change.LevelHigh},
		Phases: []change.Phase{
			{Number: 1, Name: "Phase 1", Complexity: change.LevelHigh, Risk: change.LevelHigh},
			{Number: 2, Name: "Phase 2", Complexity: change.LevelHigh, Risk: change.LevelHigh},
			{Number: 3, Name: "Phase 3", Complexity: change.LevelMedium, Risk: change.LevelMedium},
			{Number: 4, Name: "Phase 4", Complexity: change.LevelMedium, Risk: change.LevelMedium},
		},
	}
	cfg := config.Config{
		DefaultHarness: "claude",
		Implement: config.ImplementConfig{
			Style:     config.StyleOrchestrated,
			Worker:    "mid",
			Reviewers: []string{"top"},
			MaxRounds: 2,
		},
	}

	plan, err := PlanStart(StartInput{Config: cfg, Brief: brief})
	require.NoError(t, err)
	roster := plan.Default().FillRoster(brief.Phases)
	require.Len(t, roster, 4)
	assert.Equal(t, []string{
		config.CadenceTask,
		config.CadenceTask,
		config.CadencePhase,
		config.CadencePhase,
	}, rosterCadences(roster))
	for _, lineup := range roster {
		assert.Equal(t, "suggested", lineup.CadenceSource)
	}
}

func rosterCadences(roster []PhaseLineup) []string {
	out := make([]string, len(roster))
	for i, lineup := range roster {
		out[i] = lineup.Cadence
	}
	return out
}

func TestCadencePlanPrecedence(t *testing.T) {
	t.Parallel()
	brief := &implement.Brief{
		Ratings: change.Ratings{Complexity: change.LevelHigh, Risk: change.LevelHigh},
		Phases: []change.Phase{{
			Number:     1,
			Complexity: change.LevelHigh,
			Risk:       change.LevelHigh,
		}},
	}
	base := config.Config{
		DefaultHarness: "claude",
		Implement: config.ImplementConfig{
			Suggest: cadenceSuggestRule(),
		},
	}

	t.Run("a risk entry beats the suggestion", func(t *testing.T) {
		t.Parallel()
		cfg := base
		cfg.Implement.Risk = map[string]config.RiskConfig{
			string(change.LevelHigh): {ReviewCadence: config.CadenceChange},
		}
		plan := cadencePlanFor(cfg, nil, brief)
		assert.Equal(t, cadenceChoice{Cadence: config.CadenceChange, Source: "risk"}, plan[1])
	})

	t.Run("an explicit review_cadence beats the suggestion", func(t *testing.T) {
		t.Parallel()
		cfg := base
		cfg.Implement.ReviewCadence = config.CadencePhase
		origins := map[string]config.Origin{
			"implement.review_cadence": {Layer: config.LayerProject},
		}
		plan := cadencePlanFor(cfg, origins, brief)
		assert.Equal(t, cadenceChoice{Cadence: config.CadencePhase, Source: "config"}, plan[1])
	})

	t.Run("the embedded default does not beat the suggestion", func(t *testing.T) {
		t.Parallel()
		cfg := base
		cfg.Implement.ReviewCadence = config.CadenceChange
		origins := map[string]config.Origin{
			"implement.review_cadence": {Layer: config.LayerDefault},
		}
		plan := cadencePlanFor(cfg, origins, brief)
		assert.Equal(t, config.CadenceTask, plan[1].Cadence)
		assert.Equal(t, "suggested", plan[1].Source)
	})
}

func TestDraftEditOwnsTheCadenceSource(t *testing.T) {
	t.Parallel()
	phases := []change.Phase{{
		Number:     1,
		Name:       "Phase 1",
		Complexity: change.LevelHigh,
		Risk:       change.LevelHigh,
	}}
	cfg := config.Config{
		DefaultHarness: "claude",
		Implement: config.ImplementConfig{
			Style:     config.StyleOrchestrated,
			Worker:    "mid",
			Reviewers: []string{"top"},
			MaxRounds: 2,
			Suggest:   cadenceSuggestRule(),
		},
	}
	brief := &implement.Brief{
		Ratings: change.Ratings{Complexity: change.LevelHigh, Risk: change.LevelHigh},
		Phases:  phases,
	}
	plan, err := PlanStart(StartInput{Config: cfg, Brief: brief})
	require.NoError(t, err)

	draft := NewDraft(plan.Default(), phases)
	require.True(t, draft.Planning())
	lineup, ok := FindLineup(draft.Roster(), 1)
	require.True(t, ok)
	require.Equal(t, config.CadenceTask, lineup.Cadence)
	require.Equal(t, "suggested", lineup.CadenceSource)

	lineup.Cadence = config.CadenceChange
	draft.SetPhase(lineup)

	got, ok := FindLineup(draft.Roster(), 1)
	require.True(t, ok)
	assert.Equal(t, config.CadenceChange, got.Cadence)
	assert.Equal(t, "edit", got.CadenceSource)
	assert.Empty(t, got.CadenceReason)

	draft.SetAll(Roles{
		Worker:    Role{Harness: "claude", Tier: "top"},
		Reviewers: []Role{{Harness: "claude", Tier: "top"}},
	})
	got, ok = FindLineup(draft.Roster(), 1)
	require.True(t, ok)
	assert.Equal(t, "edit", got.CadenceSource, "a run-wide agent edit keeps the cadence source")
}

func TestResumeKeepsSavedCadenceSource(t *testing.T) {
	t.Parallel()
	phases := []change.Phase{{Number: 1, Name: "Phase 1"}}
	saved := []PhaseLineup{{
		Phase:         1,
		PhaseName:     "Phase 1",
		Worker:        Role{Harness: "claude", Tier: "mid"},
		Reviewers:     []Role{{Harness: "claude", Tier: "top"}},
		Cadence:       config.CadenceTask,
		CadenceSource: "suggested",
		CadenceReason: "risk high, complexity high",
	}}

	draft := ResumeDraft(ResumePlan{Roster: saved}, phases)
	got := draft.Roster()
	require.Len(t, got, 1)
	assert.Equal(t, config.CadenceTask, got[0].Cadence)
	assert.Equal(t, "suggested", got[0].CadenceSource)
	assert.Equal(t, "risk high, complexity high", got[0].CadenceReason)
}
