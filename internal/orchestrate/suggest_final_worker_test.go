package orchestrate

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/implement"
)

func TestSuggestFinalWorkerRule(t *testing.T) {
	t.Parallel()
	firstReviewer := Role{Harness: "claude", Tier: "top"}
	secondReviewer := Role{Harness: "opencode", Tier: "top"}

	tests := []struct {
		name   string
		cfg    config.Config
		rating string
		roster []PhaseLineup
		roles  Roles
		want   Role
		reason string
		ok     bool
	}{
		{
			name:   "a high rating uses the first phase reviewer",
			rating: string(change.LevelHigh),
			roster: []PhaseLineup{
				{Phase: 1, Worker: Role{Harness: "claude", Tier: "mid"}, Reviewers: []Role{firstReviewer}},
				{Phase: 2, Worker: Role{Harness: "claude", Tier: "mid"}, Reviewers: []Role{secondReviewer}},
			},
			roles:  Roles{Worker: Role{Harness: "claude", Tier: "mid"}, Reviewers: []Role{secondReviewer}},
			want:   firstReviewer,
			reason: "high-rated change",
			ok:     true,
		},
		{
			name:   "no roster uses the run's first reviewer",
			rating: string(change.LevelHigh),
			roles:  Roles{Worker: Role{Harness: "claude", Tier: "mid"}, Reviewers: []Role{firstReviewer}},
			want:   firstReviewer,
			reason: "high-rated change",
			ok:     true,
		},
		{
			name:   "a lower rating does not suggest",
			rating: string(change.LevelMedium),
			roster: []PhaseLineup{{Phase: 1, Reviewers: []Role{firstReviewer}}},
			roles:  Roles{Reviewers: []Role{firstReviewer}},
		},
		{
			name: "a configured final worker wins",
			cfg: config.Config{Implement: config.ImplementConfig{
				Final: config.FinalConfig{Worker: "claude@configured"},
			}},
			rating: string(change.LevelHigh),
			roster: []PhaseLineup{{Phase: 1, Reviewers: []Role{firstReviewer}}},
			roles:  Roles{Reviewers: []Role{firstReviewer}},
		},
		{
			name:   "no reviewer means no suggestion",
			rating: string(change.LevelHigh),
			roster: []PhaseLineup{{Phase: 1, Worker: Role{Harness: "claude", Tier: "mid"}}},
			roles:  Roles{Worker: Role{Harness: "claude", Tier: "mid"}},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, ok := SuggestFinalWorker(test.cfg, test.rating, test.roster, test.roles)
			assert.Equal(t, test.ok, ok)
			assert.Equal(t, test.want, got.Worker)
			assert.Equal(t, test.reason, got.Reason)
		})
	}
}

func TestPlanStartSuggestsFinalWorkerForHighRating(t *testing.T) {
	t.Parallel()
	cfg := config.Config{
		DefaultHarness: "claude",
		Implement: config.ImplementConfig{
			Style:     config.StyleOrchestrated,
			Worker:    "mid",
			Reviewers: []string{"top"},
			MaxRounds: 2,
			Final: config.FinalConfig{
				Reviewers: []string{"claude:top"},
				MaxRounds: 2,
			},
		},
	}
	brief := &implement.Brief{
		Ratings: change.Ratings{Complexity: change.LevelHigh, Risk: change.LevelHigh},
		Phases: []change.Phase{{
			Number:     1,
			Name:       "Storage",
			Complexity: change.LevelHigh,
			Risk:       change.LevelHigh,
		}},
	}

	plan, err := PlanStart(StartInput{Config: cfg, Brief: brief})
	require.NoError(t, err)
	choice := plan.Default()
	require.NotNil(t, choice.Final)
	assert.Equal(t, Role{Harness: "claude", Tier: "top"}, choice.Final.Worker)
	assert.Equal(t, FinalWorkerSourceSuggested, choice.Final.WorkerSource)
	assert.Equal(t, "high-rated change", choice.Final.WorkerReason)
}

func TestDraftFinalWorkerEditClearsSuggestion(t *testing.T) {
	t.Parallel()
	cfg := config.Config{
		DefaultHarness: "claude",
		Implement: config.ImplementConfig{
			Style:     config.StyleOrchestrated,
			Worker:    "mid",
			Reviewers: []string{"top"},
			MaxRounds: 2,
			Final: config.FinalConfig{
				Reviewers: []string{"claude:top"},
				MaxRounds: 2,
			},
		},
	}
	brief := &implement.Brief{
		Ratings: change.Ratings{Complexity: change.LevelHigh, Risk: change.LevelHigh},
		Phases: []change.Phase{{
			Number:     1,
			Name:       "Storage",
			Complexity: change.LevelHigh,
			Risk:       change.LevelHigh,
		}},
	}

	plan, err := PlanStart(StartInput{Config: cfg, Brief: brief})
	require.NoError(t, err)
	draft := NewDraft(plan.Default(), brief.Phases)
	require.NotNil(t, draft.Final())
	require.Equal(t, FinalWorkerSourceSuggested, draft.Final().WorkerSource)

	edited := Role{Harness: "opencode", Model: "strong"}
	draft.SetFinal(edited, draft.Final().Reviewers, false)

	final := draft.Final()
	require.NotNil(t, final)
	assert.Equal(t, edited, final.Worker)
	assert.Empty(t, final.WorkerSource)
	assert.Empty(t, final.WorkerReason)
}

func TestRiskFinalWorkerOverlayBeatsTheSuggestion(t *testing.T) {
	t.Parallel()
	cfg := config.Config{
		DefaultHarness: "claude",
		Implement: config.ImplementConfig{
			Style:     config.StyleOrchestrated,
			Worker:    "mid",
			Reviewers: []string{"top"},
			MaxRounds: 2,
			Final: config.FinalConfig{
				Reviewers: []string{"claude:top"},
				MaxRounds: 2,
			},
			Pairs: map[string]config.PairConfig{
				"deep": {Worker: "claude:mid", Reviewers: []string{"claude:top"}},
			},
			RatingPairs: map[string]string{string(change.LevelHigh): "deep"},
			Risk: map[string]config.RiskConfig{
				string(change.LevelHigh): {
					Final: config.RiskFinalConfig{Worker: "claude@risk-final"},
				},
			},
		},
	}
	brief := &implement.Brief{
		Ratings: change.Ratings{Complexity: change.LevelHigh, Risk: change.LevelHigh},
		Phases: []change.Phase{{
			Number:     1,
			Name:       "Storage",
			Complexity: change.LevelHigh,
			Risk:       change.LevelHigh,
		}},
	}

	plan, err := PlanStart(StartInput{Config: cfg, Brief: brief})
	require.NoError(t, err)
	choice := plan.Default()
	require.NotNil(t, choice.Final)
	assert.Equal(t, Role{Harness: "claude", Model: "risk-final"}, choice.Final.Worker)
	assert.Empty(t, choice.Final.WorkerSource)
}

func TestResumeKeepsSavedFinalWorkerSuggestion(t *testing.T) {
	t.Parallel()
	saved := &FinalLineup{
		Worker:       Role{Harness: "claude", Tier: "top"},
		Reviewers:    []Role{{Harness: "claude", Tier: "top"}},
		MaxRounds:    2,
		WorkerSource: FinalWorkerSourceSuggested,
		WorkerReason: "high-rated change",
	}

	draft := ResumeDraft(ResumePlan{Final: saved}, nil)
	final := draft.Final()
	require.NotNil(t, final)
	assert.Equal(t, FinalWorkerSourceSuggested, final.WorkerSource)
	assert.Equal(t, "high-rated change", final.WorkerReason)
}
