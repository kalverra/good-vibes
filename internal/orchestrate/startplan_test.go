package orchestrate

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/implement"
)

func TestRunProfile(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		flag       string
		configured string
		wantName   string
		wantSource string
	}{
		{
			name:       "explicit flag beats configured",
			flag:       "fast",
			configured: "careful",
			wantName:   "fast",
			wantSource: "--profile",
		},
		{
			name:       "configured profile is fallback",
			configured: "careful",
			wantName:   "careful",
			wantSource: "implement.profile",
		},
		{
			name:     "empty when nothing matches",
			wantName: "",
		},
		{
			name:       "trims whitespace",
			flag:       "  fast  ",
			wantName:   "fast",
			wantSource: "--profile",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := config.Config{
				Implement: config.ImplementConfig{
					Profile: tc.configured,
				},
			}
			gotName, gotSource := RunProfile(tc.flag, cfg)
			assert.Equal(t, tc.wantName, gotName)
			assert.Equal(t, tc.wantSource, gotSource)
		})
	}
}

func TestPlanStart(t *testing.T) {
	t.Parallel()

	baseProfiles := map[string]config.Config{
		"quick": {
			DefaultHarness: "claude",
			Implement: config.ImplementConfig{
				Style:         config.StyleOrchestrated,
				Profile:       "quick",
				Worker:        "claude@quick-worker",
				Reviewers:     []string{"claude@quick-reviewer"},
				ReviewCadence: config.CadenceChange,
				MaxRounds:     2,
				Teams:         1,
			},
		},
		"careful": {
			DefaultHarness: "claude",
			Implement: config.ImplementConfig{
				Style:         config.StyleOrchestrated,
				Profile:       "careful",
				Worker:        "claude@careful-worker",
				Reviewers:     []string{"claude@careful-reviewer"},
				ReviewCadence: config.CadencePhase,
				MaxRounds:     5,
				Teams:         2,
			},
		},
	}

	ratingBrief := &implement.Brief{
		Ratings: change.Ratings{
			Complexity: change.LevelHigh,
			Risk:       change.LevelHigh,
		},
		Phases: []change.Phase{
			{Number: 1, Name: "Phase 1: Storage", Complexity: change.LevelLow, Risk: change.LevelHigh},
			{Number: 2, Name: "Phase 2: API", Complexity: change.LevelHigh, Risk: change.LevelLow},
			{Number: 3, Name: "Phase 3: Docs"},
		},
	}

	tests := []struct {
		name            string
		in              StartInput
		wantErr         string
		wantLabels      []string
		wantInitial     int
		wantDefault     StartChoice
		wantRosterLen   int
		wantFinalFrom   string
		wantDefaultProf string
	}{
		{
			name:    "no harness returns error",
			in:      StartInput{Config: config.Config{}},
			wantErr: "no harness selected",
		},
		{
			name: "single session default",
			in: StartInput{
				Config: config.Config{
					DefaultHarness: "claude",
					Implement: config.ImplementConfig{
						Style:     config.StyleSession,
						Worker:    "mid",
						Reviewers: []string{"top"},
						MaxRounds: 2,
						Teams:     1,
					},
				},
			},
			wantLabels:  []string{"single session", "orchestrated"},
			wantInitial: 0,
			wantDefault: StartChoice{
				Style: StyleSingle,
				Label: "single session",
				Roles: Roles{Worker: Role{Harness: "claude"}, MaxRounds: 1},
				Teams: 1,
			},
		},
		{
			name: "plain orchestrated with profiles",
			in: StartInput{
				Config: config.Config{
					DefaultHarness: "claude",
					Implement: config.ImplementConfig{
						Style:         config.StyleOrchestrated,
						Worker:        "mid",
						Reviewers:     []string{"top"},
						ReviewCadence: config.CadencePhase,
						MaxRounds:     3,
						Teams:         1,
					},
				},
				Profiles: baseProfiles,
			},
			wantLabels:  []string{"single session", "orchestrated", "careful", "quick"},
			wantInitial: 1,
			wantDefault: StartChoice{
				Style: StyleOrchestrated,
				Label: "orchestrated",
				Roles: Roles{
					Worker:    Role{Harness: "claude", Tier: "mid"},
					Reviewers: []Role{{Harness: "claude", Tier: "top"}},
					Cadence:   config.CadencePhase,
					MaxRounds: 3,
				},
				Teams: 1,
			},
		},
		{
			name: "configured profile selected when profiles loaded",
			in: StartInput{
				Config: config.Config{
					DefaultHarness: "claude",
					Implement: config.ImplementConfig{
						Style:         config.StyleOrchestrated,
						Profile:       "careful",
						Worker:        "claude@careful-worker",
						Reviewers:     []string{"claude@careful-reviewer"},
						ReviewCadence: config.CadencePhase,
						MaxRounds:     5,
						Teams:         2,
					},
				},
				Profiles: baseProfiles,
			},
			wantLabels:      []string{"single session", "orchestrated", "careful", "quick"},
			wantInitial:     2,
			wantDefaultProf: "careful",
			wantDefault: StartChoice{
				Style:   StyleOrchestrated,
				Label:   "careful",
				Profile: "careful",
				Roles: Roles{
					Worker:    Role{Harness: "claude", Model: "careful-worker"},
					Reviewers: []Role{{Harness: "claude", Model: "careful-reviewer"}},
					Cadence:   config.CadencePhase,
					MaxRounds: 5,
				},
				Teams: 2,
			},
		},
		{
			name: "configured profile preserved on Default when profiles not loaded",
			in: StartInput{
				Config: config.Config{
					DefaultHarness: "claude",
					Implement: config.ImplementConfig{
						Style:         config.StyleOrchestrated,
						Profile:       "careful",
						Worker:        "claude@careful-worker",
						Reviewers:     []string{"claude@careful-reviewer"},
						ReviewCadence: config.CadencePhase,
						MaxRounds:     5,
						Teams:         2,
					},
				},
			},
			wantLabels:      []string{"single session", "orchestrated"},
			wantInitial:     1,
			wantDefaultProf: "careful",
			wantDefault: StartChoice{
				Style:   StyleOrchestrated,
				Label:   "orchestrated",
				Profile: "careful",
				Roles: Roles{
					Worker:    Role{Harness: "claude", Model: "careful-worker"},
					Reviewers: []Role{{Harness: "claude", Model: "careful-reviewer"}},
					Cadence:   config.CadencePhase,
					MaxRounds: 5,
				},
				Teams: 2,
			},
		},
		{
			name: "by rating opens when the rating maps to a pair",
			in: StartInput{
				Config: config.Config{
					DefaultHarness: "claude",
					Implement: config.ImplementConfig{
						Style:         config.StyleOrchestrated,
						Profile:       "quick",
						Worker:        "claude@quick-worker",
						Reviewers:     []string{"claude@quick-reviewer"},
						ReviewCadence: config.CadenceChange,
						MaxRounds:     2,
						Teams:         1,
						Pairs: map[string]config.PairConfig{
							"flash": {Worker: "codex:low", Reviewers: []string{"claude:top"}},
							"deep":  {Worker: "claude@high-worker", Reviewers: []string{"top"}},
						},
						RatingPairs: map[string]string{
							"low":  "flash",
							"high": "deep",
						},
						Complexity: map[string]config.ComplexityConfig{
							"low":  {MaxRounds: 2},
							"high": {MaxRounds: 6},
						},
						Risk: map[string]config.RiskConfig{
							"low":  {ReviewCadence: config.CadenceChange},
							"high": {ReviewCadence: config.CadenceTask},
						},
					},
				},
				Profiles: baseProfiles,
				Brief:    ratingBrief,
			},
			wantLabels:    []string{"single session", "Pair · deep · config", "orchestrated", "careful", "quick"},
			wantInitial:   1,
			wantRosterLen: 3,
			wantFinalFrom: FinalReviewersFromPair,
			wantDefault: StartChoice{
				Style: StyleOrchestrated,
				Label: "Pair · deep · config",
				Roles: Roles{
					Worker:    Role{Harness: "claude", Model: "high-worker"},
					Reviewers: []Role{{Harness: "claude", Tier: "top"}},
					Cadence:   config.CadenceChange,
					MaxRounds: 6,
				},
				Teams: 1,
			},
		},
		{
			name: "explicit profile beats by rating",
			in: StartInput{
				Config: config.Config{
					DefaultHarness: "claude",
					Implement: config.ImplementConfig{
						Style:         config.StyleOrchestrated,
						Profile:       "careful",
						Worker:        "claude@careful-worker",
						Reviewers:     []string{"claude@careful-reviewer"},
						ReviewCadence: config.CadencePhase,
						MaxRounds:     5,
						Teams:         2,
						Pairs: map[string]config.PairConfig{
							"flash": {Worker: "codex:low"},
						},
						RatingPairs: map[string]string{
							"high": "flash",
						},
					},
				},
				Profiles:        baseProfiles,
				Brief:           ratingBrief,
				ExplicitProfile: true,
			},
			wantLabels:      []string{"single session", "Pair · flash · config", "orchestrated", "careful", "quick"},
			wantInitial:     3,
			wantDefaultProf: "careful",
			wantDefault: StartChoice{
				Style:   StyleOrchestrated,
				Label:   "careful",
				Profile: "careful",
				Roles: Roles{
					Worker:    Role{Harness: "claude", Model: "careful-worker"},
					Reviewers: []Role{{Harness: "claude", Model: "careful-reviewer"}},
					Cadence:   config.CadencePhase,
					MaxRounds: 5,
				},
				Teams: 2,
			},
		},
		{
			name: "by rating skipped when no rating matches",
			in: StartInput{
				Config: config.Config{
					DefaultHarness: "claude",
					Implement: config.ImplementConfig{
						Style:         config.StyleOrchestrated,
						Worker:        "mid",
						Reviewers:     []string{"top"},
						ReviewCadence: config.CadencePhase,
						MaxRounds:     2,
						Teams:         1,
						Pairs: map[string]config.PairConfig{
							"med": {Worker: "claude@med"},
						},
						RatingPairs: map[string]string{
							"medium": "med",
						},
					},
				},
				Profiles: baseProfiles,
				Brief: &implement.Brief{
					Ratings: change.Ratings{Complexity: change.LevelHigh},
					Phases:  []change.Phase{{Number: 1, Name: "Phase 1: Storage"}},
				},
			},
			wantLabels:  []string{"single session", "orchestrated", "careful", "quick"},
			wantInitial: 1,
			wantDefault: StartChoice{
				Style: StyleOrchestrated,
				Label: "orchestrated",
				Roles: Roles{
					Worker:    Role{Harness: "claude", Tier: "mid"},
					Reviewers: []Role{{Harness: "claude", Tier: "top"}},
					Cadence:   config.CadencePhase,
					MaxRounds: 2,
				},
				Teams: 1,
			},
		},
		{
			name: "invalid profile returns error",
			in: StartInput{
				Config: config.Config{
					DefaultHarness: "claude",
					Implement: config.ImplementConfig{
						Style:     config.StyleOrchestrated,
						MaxRounds: 2,
					},
				},
				Profiles: map[string]config.Config{
					"broken": {Implement: config.ImplementConfig{MaxRounds: 0}},
				},
			},
			wantErr: `profile "broken"`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			plan, err := PlanStart(tc.in)
			if tc.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
				return
			}
			require.NoError(t, err)

			labels := make([]string, 0, len(plan.Choices))
			for _, c := range plan.Choices {
				labels = append(labels, c.Label)
			}
			assert.Equal(t, tc.wantLabels, labels)
			assert.Equal(t, tc.wantInitial, plan.Initial)

			def := plan.Default()
			assert.Equal(t, tc.wantDefault.Style, def.Style)
			assert.Equal(t, tc.wantDefault.Label, def.Label)
			assert.Equal(t, tc.wantDefaultProf, def.Profile)
			assert.Equal(t, tc.wantDefault.Roles, def.Roles)
			assert.Equal(t, tc.wantDefault.Teams, def.Teams)
			assert.Len(t, def.Roster, tc.wantRosterLen)
			if tc.wantFinalFrom != "" {
				require.NotNil(t, def.Final)
				assert.Equal(t, tc.wantFinalFrom, def.Final.ReviewersFrom)
			}
		})
	}
}

func TestFillRoster(t *testing.T) {
	t.Parallel()

	baseRoles := Roles{
		Worker:    Role{Harness: "claude", Tier: "mid"},
		Reviewers: []Role{{Harness: "claude", Tier: "top"}},
		Cadence:   config.CadenceChange,
		MaxRounds: 2,
	}
	prefilled := []PhaseLineup{
		{
			Phase:     2,
			PhaseName: "Old Name",
			Worker:    Role{Harness: "codex", Tier: "top"},
			Reviewers: []Role{{Harness: "codex", Tier: "mid"}},
			Profile:   "careful",
		},
	}
	phases := []change.Phase{
		{Number: 1, Name: "Phase 1: Storage"},
		{Number: 2, Name: "Phase 2: API"},
	}

	choice := StartChoice{
		Roles:  baseRoles,
		Roster: prefilled,
	}
	got := choice.FillRoster(phases)
	require.Len(t, got, 2)
	assert.Equal(t, baseRoles.ForPhase(1, "Phase 1: Storage"), got[0])
	assert.Equal(t, PhaseLineup{
		Phase:     2,
		PhaseName: "Phase 2: API",
		Worker:    Role{Harness: "codex", Tier: "top"},
		Reviewers: []Role{{Harness: "codex", Tier: "mid"}},
		Profile:   "careful",
	}, got[1])

	// Mutating the returned slice does not mutate the prefilled reviewers.
	got[1].Reviewers[0].Tier = "low"
	assert.Equal(t, "mid", prefilled[0].Reviewers[0].Tier)
}

func TestPlanStartPairComposition(t *testing.T) {
	t.Parallel()

	t.Run("applies the pair to every phase and the final gate", func(t *testing.T) {
		t.Parallel()
		cfg := config.Config{
			DefaultHarness: "claude",
			Implement: config.ImplementConfig{
				Style:         config.StyleOrchestrated,
				Worker:        "mid",
				Reviewers:     []string{"top"},
				ReviewCadence: config.CadencePhase,
				MaxRounds:     3,
				Teams:         1,
				Final: config.FinalConfig{
					Worker:    "claude@base-final-w",
					MaxRounds: 2,
					Ship:      []string{config.ShipAsk},
				},
				Pairs: map[string]config.PairConfig{
					"deep": {
						Worker:    "claude@high-w",
						Reviewers: []string{"top", "codex:top"},
					},
				},
				RatingPairs: map[string]string{
					"high": "deep",
				},
				Complexity: map[string]config.ComplexityConfig{
					"low":  {MaxRounds: 2},
					"high": {MaxRounds: 7},
				},
				Risk: map[string]config.RiskConfig{
					"low":    {ReviewCadence: config.CadenceChange},
					"medium": {ReviewCadence: config.CadencePhase},
					"high": {
						ReviewCadence: config.CadenceTask,
						Final: config.RiskFinalConfig{
							MaxRounds: 5,
							Verify: config.VerifyConfig{
								Checks: []config.CheckConfig{{Name: "test", Run: "go test ./..."}},
							},
							Ship: []string{config.ShipSign, config.ShipMerge},
						},
					},
				},
			},
		}
		brief := &implement.Brief{
			Ratings: change.Ratings{
				Complexity: change.LevelHigh,
				Risk:       change.LevelHigh,
			},
			Phases: []change.Phase{
				{Number: 1, Name: "Phase 1: Low/High", Complexity: change.LevelLow, Risk: change.LevelHigh},
				{Number: 2, Name: "Phase 2: High/Low", Complexity: change.LevelHigh, Risk: change.LevelLow},
				{Number: 3, Name: "Phase 3: Unrated/Med", Risk: change.LevelMedium},
				{Number: 4, Name: "Phase 4: Unrated"},
			},
		}

		plan, err := PlanStart(StartInput{Config: cfg, Brief: brief})
		require.NoError(t, err)
		def := plan.Default()
		assert.Equal(t, "Pair · deep · config", def.Label)
		assert.Equal(t, 7, def.Roles.MaxRounds)
		assert.Equal(t, Role{Harness: "claude", Model: "high-w"}, def.Roles.Worker)

		pairReviewers := []Role{{Harness: "claude", Tier: "top"}, {Harness: "codex", Tier: "top"}}
		require.Len(t, def.Roster, 4)
		for i, cadence := range []string{
			config.CadenceTask,
			config.CadenceChange,
			config.CadencePhase,
			config.CadencePhase,
		} {
			assert.Equal(t, Role{Harness: "claude", Model: "high-w"}, def.Roster[i].Worker)
			assert.Equal(t, pairReviewers, def.Roster[i].Reviewers)
			assert.Equal(t, cadence, def.Roster[i].Cadence)
		}

		// The final gate inherits the pair's reviewers from the change-cadence
		// phase and keeps the risk.high.final overlay.
		require.NotNil(t, def.Final)
		assert.Equal(t, Role{Harness: "claude", Model: "base-final-w"}, def.Final.Worker)
		assert.Equal(t, pairReviewers, def.Final.Reviewers)
		assert.Equal(t, FinalReviewersFromPair, def.Final.ReviewersFrom)
		assert.Equal(t, 5, def.Final.MaxRounds)
		require.NotNil(t, def.FinalConfig)
		assert.Equal(t, []string{config.ShipSign, config.ShipMerge}, def.FinalConfig.Ship)
		assert.Equal(t, []string{"go test ./..."}, def.FinalConfig.Verify.Commands())
	})

	t.Run("explicit max_rounds overrides max-complexity max_rounds", func(t *testing.T) {
		t.Parallel()
		cfg := config.Config{
			DefaultHarness: "claude",
			Implement: config.ImplementConfig{
				Style:     config.StyleOrchestrated,
				Worker:    "mid",
				MaxRounds: 4,
				Pairs: map[string]config.PairConfig{
					"top": {Worker: "top"},
				},
				RatingPairs: map[string]string{
					"high": "top",
				},
				Complexity: map[string]config.ComplexityConfig{
					"high": {MaxRounds: 9},
				},
			},
		}
		brief := &implement.Brief{
			Ratings: change.Ratings{Complexity: change.LevelHigh},
			Phases:  []change.Phase{{Number: 1, Name: "Phase 1", Complexity: change.LevelHigh}},
		}

		plan, err := PlanStart(StartInput{
			Config:            cfg,
			Brief:             brief,
			ExplicitMaxRounds: true,
		})
		require.NoError(t, err)
		def := plan.Default()
		assert.Equal(t, "Pair · top · config", def.Label)
		assert.Equal(t, 4, def.Roles.MaxRounds)
	})

	t.Run("invalid pair role returns error", func(t *testing.T) {
		t.Parallel()
		cfg := config.Config{
			DefaultHarness: "claude",
			Implement: config.ImplementConfig{
				Style:     config.StyleOrchestrated,
				Worker:    "mid",
				MaxRounds: 2,
				Pairs: map[string]config.PairConfig{
					"high": {Worker: "claude@"},
				},
				RatingPairs: map[string]string{
					"high": "high",
				},
			},
		}
		brief := &implement.Brief{
			Ratings: change.Ratings{Complexity: change.LevelHigh},
			Phases:  []change.Phase{{Number: 1, Name: "Phase 1", Complexity: change.LevelHigh}},
		}
		_, err := PlanStart(StartInput{Config: cfg, Brief: brief})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "implement.pairs.high.worker")
	})
}

func TestPlanStartListsResolvedPairs(t *testing.T) {
	t.Parallel()

	cfg := config.Config{
		DefaultHarness: "claude",
		Implement: config.ImplementConfig{
			Style:         config.StyleOrchestrated,
			Worker:        "claude:mid",
			Reviewers:     []string{"claude:top"},
			ReviewCadence: config.CadenceChange,
			MaxRounds:     2,
			Pairs: map[string]config.PairConfig{
				"cfg": {Worker: "claude@cfg-worker", Reviewers: []string{"claude@cfg-reviewer"}},
			},
			RatingPairs: map[string]string{"high": "cfg"},
		},
	}
	brief := &implement.Brief{
		Ratings: change.Ratings{Complexity: change.LevelHigh},
		Phases:  []change.Phase{{Number: 1, Name: "Phase 1"}},
	}
	store := NewStore(t.TempDir())
	addPairRun(t, store, "saved", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), &PairRecord{
		Name:      "hist",
		Worker:    Role{Harness: "claude", Model: "hist-worker"},
		Reviewers: []Role{{Harness: "claude", Model: "hist-reviewer"}},
		Rating:    "high",
		Source:    PairSourceConfig,
	})
	worker := PairCandidate{
		Role:   Role{Harness: "claude", Model: "suggested-worker"},
		Family: "alpha",
		IQ:     90,
		Price:  1,
	}
	reviewer := PairCandidate{
		Role:   Role{Harness: "codex", Model: "suggested-reviewer"},
		Family: "beta",
		IQ:     90,
		Price:  2,
	}

	plan, err := PlanStart(StartInput{
		Config: cfg,
		Brief:  brief,
		Store:  store,
		Machine: fakeMachine{
			harnesses:  map[string]PairHarness{"claude": {Installed: true}, "codex": {Installed: true}},
			candidates: []PairCandidate{worker, reviewer},
		},
	})
	require.NoError(t, err)

	labels := make([]string, 0, len(plan.Choices))
	for _, choice := range plan.Choices {
		labels = append(labels, choice.Label)
	}
	assert.Equal(t, []string{
		"single session",
		"Pair · cfg · config",
		"Pair · hist · used",
		"Pair · suggested",
		"orchestrated",
	}, labels)
	assert.Equal(t, 1, plan.Initial)
	assert.Equal(t, PairSourceConfig, plan.Default().Pair.Source)
}

func TestPlanStartOpensOnMostUsedLineup(t *testing.T) {
	t.Parallel()

	cfg := config.Config{
		DefaultHarness: "claude",
		Implement: config.ImplementConfig{
			Style:         config.StyleOrchestrated,
			Worker:        "claude:mid",
			Reviewers:     []string{"claude:top"},
			ReviewCadence: config.CadenceChange,
			MaxRounds:     2,
		},
	}
	brief := &implement.Brief{
		Ratings: change.Ratings{Complexity: change.LevelHigh},
		Phases:  []change.Phase{{Number: 1, Name: "Phase 1"}},
	}
	store := NewStore(t.TempDir())
	started := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	deepseek := Role{Harness: "opencode", Model: "deepseek"}
	sonnet := Role{Harness: "claude", Model: "sonnet"}
	opus := Role{Harness: "claude", Model: "opus"}
	for i := range 23 {
		addRunState(t, store, fmt.Sprintf("sonnet-%d", i), started.Add(time.Duration(i)*time.Minute), Run{
			Roster: []PhaseLineup{{Phase: 1, Worker: deepseek, Reviewers: []Role{sonnet}}},
		})
	}
	for i := range 6 {
		addRunState(t, store, fmt.Sprintf("opus-%d", i), started.Add(time.Duration(100+i)*time.Minute), Run{
			Roster: []PhaseLineup{{Phase: 1, Worker: deepseek, Reviewers: []Role{opus}}},
		})
	}
	addRunState(t, store, "newest", started.Add(200*time.Minute), Run{
		Roster: []PhaseLineup{{
			Phase:     1,
			Worker:    Role{Harness: "claude", Model: "terra"},
			Reviewers: []Role{opus},
		}},
	})
	// The catalog ranks unused models cheapest, so only history can put the
	// person's most used lineup first.
	cands := []PairCandidate{
		{Role: Role{Harness: "test", Model: "cheap"}, Family: "alpha", IQ: 50, Price: 1},
		{Role: Role{Harness: "test", Model: "strong"}, Family: "beta", IQ: 100, Price: 10},
		{Role: Role{Harness: "test", Model: "best"}, Family: "gamma", IQ: 90, Price: 5},
		{Role: Role{Harness: "test", Model: "cheapest"}, Family: "delta", IQ: 60, Price: 2},
		{Role: Role{Harness: "test", Model: "near"}, Family: "epsilon", IQ: 98, Price: 7},
	}

	plan, err := PlanStart(StartInput{
		Config: cfg,
		Brief:  brief,
		Store:  store,
		Machine: fakeMachine{
			harnesses: map[string]PairHarness{
				"claude":   {Installed: true},
				"opencode": {Installed: true},
				"test":     {Installed: true},
			},
			candidates: cands,
		},
	})
	require.NoError(t, err)
	require.Equal(t, 1, plan.Initial, "the first pair choice opens")

	choice := plan.Default()
	require.NotNil(t, choice.Pair)
	assert.Equal(t, "Pair · used", choice.Label)
	assert.Equal(t, PairSourceHistory, choice.Pair.Source)
	assert.Equal(t, deepseek, choice.Pair.Worker)
	assert.Equal(t, []Role{sonnet}, choice.Pair.Reviewers)
	assert.Equal(t, "ran in 23 of 30 runs", choice.Pair.Reason)
}

func TestPlanStartGroupsTierAndModelSpellings(t *testing.T) {
	t.Parallel()

	cfg := config.Config{
		DefaultHarness: "claude",
		Implement: config.ImplementConfig{
			Style:         config.StyleOrchestrated,
			Worker:        "claude:mid",
			Reviewers:     []string{"claude:top"},
			ReviewCadence: config.CadenceChange,
			MaxRounds:     2,
		},
	}
	brief := &implement.Brief{
		Ratings: change.Ratings{Complexity: change.LevelHigh},
		Phases:  []change.Phase{{Number: 1, Name: "Phase 1"}},
	}
	store := NewStore(t.TempDir())
	started := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	tier := Role{Harness: "opencode", Tier: "mid"}
	exact := Role{Harness: "opencode", Model: "deepseek"}
	reviewer := Role{Harness: "claude", Model: "sonnet"}
	for i := range 2 {
		addRunState(t, store, fmt.Sprintf("exact-%d", i), started.Add(time.Duration(i)*time.Minute), Run{
			Roster: []PhaseLineup{{Phase: 1, Worker: exact, Reviewers: []Role{reviewer}}},
		})
	}
	for i := range 3 {
		addRunState(t, store, fmt.Sprintf("tier-%d", i), started.Add(time.Duration(10+i)*time.Minute), Run{
			Roster: []PhaseLineup{{Phase: 1, Worker: tier, Reviewers: []Role{reviewer}}},
		})
	}

	plan, err := PlanStart(StartInput{
		Config: cfg,
		Brief:  brief,
		Store:  store,
		Machine: fakeMachine{
			harnesses: map[string]PairHarness{"opencode": {Installed: true}, "claude": {Installed: true}},
			models:    map[Role]string{{Harness: "opencode", Tier: "mid"}: "deepseek"},
		},
	})
	require.NoError(t, err)

	used := make([]StartChoice, 0, 1)
	for _, choice := range plan.Choices {
		if choice.Pair != nil && choice.Pair.Source == PairSourceHistory {
			used = append(used, choice)
		}
	}
	require.Len(t, used, 1, "StartInput passes Resolve through, so both spellings group")
	assert.Equal(t, tier, used[0].Pair.Worker)
	assert.Equal(t, "ran in 5 of 5 runs", used[0].Pair.Reason)
}

func TestPlanStartResolvedPair(t *testing.T) {
	t.Parallel()

	cfg := config.Config{
		DefaultHarness: "claude",
		Implement: config.ImplementConfig{
			Style:         config.StyleOrchestrated,
			Worker:        "claude:mid",
			Reviewers:     []string{"claude:top"},
			ReviewCadence: config.CadenceChange,
			MaxRounds:     2,
			Pairs: map[string]config.PairConfig{
				"flag-pair": {
					Worker:    "opencode@flag-worker",
					Reviewers: []string{"codex@flag-reviewer"},
				},
				"rating-pair": {
					Worker:    "claude@rating-worker",
					Reviewers: []string{"claude@rating-reviewer"},
				},
			},
			RatingPairs: map[string]string{"high": "rating-pair"},
		},
	}
	brief := &implement.Brief{
		Ratings: change.Ratings{Complexity: change.LevelHigh},
		Phases:  []change.Phase{{Number: 1, Name: "Phase 1"}},
	}

	t.Run("flag pair opens the screen", func(t *testing.T) {
		t.Parallel()
		plan, err := PlanStart(StartInput{Config: cfg, Brief: brief, PairFlag: "flag-pair"})
		require.NoError(t, err)
		def := plan.Default()
		assert.Equal(t, "Pair · flag-pair · flag", def.Label)
		require.NotNil(t, def.Pair)
		assert.Equal(t, PairSourceFlag, def.Pair.Source)
		assert.Equal(t, "high", def.Pair.Rating)
		assert.Equal(t, Role{Harness: "opencode", Model: "flag-worker"}, def.Roles.Worker)
		require.Len(t, def.Roster, 1)
		assert.Equal(t, []Role{{Harness: "codex", Model: "flag-reviewer"}}, def.Roster[0].Reviewers)
		require.NotNil(t, def.Final)
		assert.Equal(t, FinalReviewersFromPair, def.Final.ReviewersFrom)
	})

	t.Run("profile pair beats the rating", func(t *testing.T) {
		t.Parallel()
		profileCfg := cfg
		profileCfg.Implement.Pair = "flag-pair"
		plan, err := PlanStart(StartInput{Config: profileCfg, Brief: brief})
		require.NoError(t, err)
		def := plan.Default()
		assert.Equal(t, "Pair · flag-pair · profile", def.Label)
		require.NotNil(t, def.Pair)
		assert.Equal(t, PairSourceProfile, def.Pair.Source)
		assert.Equal(t, Role{Harness: "opencode", Model: "flag-worker"}, def.Roles.Worker)
	})

	t.Run("rating pair keeps the config choice", func(t *testing.T) {
		t.Parallel()
		plan, err := PlanStart(StartInput{Config: cfg, Brief: brief})
		require.NoError(t, err)
		def := plan.Default()
		assert.Equal(t, "Pair · rating-pair · config", def.Label)
		require.NotNil(t, def.Pair)
		assert.Equal(t, PairSourceConfig, def.Pair.Source)
		assert.Equal(t, "rating-pair", def.Pair.Name)
	})
}

func TestPlanStartProfilePair(t *testing.T) {
	t.Parallel()

	deep := config.PairConfig{
		Worker:    "opencode@deep-worker",
		Reviewers: []string{"codex@deep-reviewer"},
	}
	deepCfg := func(name string) config.Config {
		return config.Config{
			DefaultHarness: "claude",
			Implement: config.ImplementConfig{
				Style:         config.StyleOrchestrated,
				Profile:       name,
				Worker:        "claude@" + name + "-worker",
				Reviewers:     []string{"claude@" + name + "-reviewer"},
				ReviewCadence: config.CadenceChange,
				MaxRounds:     3,
				Pairs:         map[string]config.PairConfig{"deep": deep},
			},
		}
	}
	profiles := map[string]config.Config{
		"deep": func() config.Config {
			cfg := deepCfg("deep")
			cfg.Implement.Pair = "deep"
			return cfg
		}(),
		"quick": deepCfg("quick"),
	}
	cfg := deepCfg("deep")
	cfg.Implement.Pair = "deep"
	brief := &implement.Brief{
		Ratings: change.Ratings{Complexity: change.LevelHigh, Risk: change.LevelLow},
		Phases: []change.Phase{
			{Number: 1, Name: "Phase 1: Storage"},
			{Number: 2, Name: "Phase 2: API"},
		},
	}

	plan, err := PlanStart(StartInput{
		Config:          cfg,
		Profiles:        profiles,
		Brief:           brief,
		ExplicitProfile: true,
	})
	require.NoError(t, err)

	labels := make([]string, 0, len(plan.Choices))
	for _, choice := range plan.Choices {
		labels = append(labels, choice.Label)
	}
	assert.Equal(t, []string{"single session", "orchestrated", "deep", "quick"}, labels,
		"the profile's own choice carries its pair, so no second pair choice appears")
	assert.Equal(t, 2, plan.Initial)

	choice := plan.Default()
	require.NotNil(t, choice.Pair)
	assert.Equal(t, "deep", choice.Pair.Name)
	assert.Equal(t, PairSourceProfile, choice.Pair.Source)
	assert.Equal(t, "high", choice.Pair.Rating)
	assert.Equal(t, Role{Harness: "opencode", Model: "deep-worker"}, choice.Roles.Worker)
	assert.Equal(t, []Role{{Harness: "codex", Model: "deep-reviewer"}}, choice.Roles.Reviewers)
	require.Len(t, choice.Roster, 2)
	for _, lineup := range choice.Roster {
		assert.Equal(t, choice.Pair.Worker, lineup.Worker)
		assert.Equal(t, choice.Pair.Reviewers, lineup.Reviewers)
	}
	require.NotNil(t, choice.Final)
	assert.Equal(t, FinalReviewersFromPair, choice.Final.ReviewersFrom)
	assert.Equal(t, choice.Pair.Reviewers, choice.Final.Reviewers)

	// Picking the profile choice saves the pair with the run.
	draft := NewDraft(choice, brief.Phases)
	result, err := draft.Result(1)
	require.NoError(t, err)
	require.NotNil(t, result.Pair)
	assert.Equal(t, "deep", result.Pair.Name)
	assert.Equal(t, PairSourceProfile, result.Pair.Source)
	assert.Equal(t, "high", result.Pair.Rating)
	assert.Equal(t, Role{Harness: "opencode", Model: "deep-worker"}, result.Roles.Worker)
	assert.Equal(t, []Role{{Harness: "codex", Model: "deep-reviewer"}}, result.Roles.Reviewers)
}

// styleNames lists the names in order.
func styleNames(choices []StartChoice) []string {
	names := make([]string, 0, len(choices))
	for _, choice := range choices {
		names = append(names, choice.Style)
	}
	return names
}

func TestStartChoicesIncludesSingleAndOrchestrated(t *testing.T) {
	t.Parallel()
	cfg := config.Config{
		DefaultHarness: "claude",
		Implement: config.ImplementConfig{
			Style:     config.StyleSession,
			Worker:    "mid",
			Reviewers: []string{"top"},
			MaxRounds: 3,
		},
	}

	plan, err := PlanStart(StartInput{Config: cfg})
	require.NoError(t, err)
	initial := plan.Default()

	assert.Equal(t, StyleSingle, initial.Style)
	assert.Equal(t, "claude", initial.Roles.Worker.Harness)
	names := styleNames(plan.Choices)
	assert.Contains(t, names, StyleSingle)
	assert.Contains(t, names, StyleOrchestrated)
}

func TestStartChoicesUsesConfigRoles(t *testing.T) {
	t.Parallel()
	cfg := config.Config{
		DefaultHarness: "claude",
		Implement: config.ImplementConfig{
			Style:     config.StyleOrchestrated,
			Worker:    "top",
			Reviewers: []string{"mid"},
			MaxRounds: 5,
		},
	}

	plan, err := PlanStart(StartInput{Config: cfg})
	require.NoError(t, err)
	initial := plan.Default()

	assert.Equal(t, StyleOrchestrated, initial.Style)
	assert.Equal(t, Role{Harness: "claude", Tier: "top"}, initial.Roles.Worker)
	assert.Equal(t, []Role{{Harness: "claude", Tier: "mid"}}, initial.Roles.Reviewers)
	assert.Equal(t, 5, initial.Roles.MaxRounds)
	assert.Contains(t, styleNames(plan.Choices), StyleOrchestrated)
}

func TestStartChoicesIncludesProfiles(t *testing.T) {
	t.Parallel()
	cfg := config.Config{
		DefaultHarness: "claude",
		Implement: config.ImplementConfig{
			Style:     config.StyleOrchestrated,
			Worker:    "mid",
			Reviewers: []string{"top"},
			MaxRounds: 3,
			Profiles: map[string]config.ProfileConfig{
				"careful": {MaxRounds: 5, Reviewers: []string{"top", "mid"}},
			},
		},
	}
	profiles := map[string]config.Config{
		"careful": {
			DefaultHarness: "claude",
			Implement: config.ImplementConfig{
				Style:     config.StyleOrchestrated,
				Profile:   "careful",
				Worker:    "mid",
				Reviewers: []string{"top", "mid"},
				MaxRounds: 5,
			},
		},
	}

	plan, err := PlanStart(StartInput{Config: cfg, Profiles: profiles})
	require.NoError(t, err)
	initial := plan.Default()

	assert.Equal(t, StyleOrchestrated, initial.Style)
	assert.Empty(t, initial.Profile)
	found := false
	for _, style := range plan.Choices {
		if style.Profile == "careful" {
			found = true
			assert.Equal(t, "careful", style.Label)
			assert.Equal(t, 5, style.Roles.MaxRounds)
			assert.Len(t, style.Roles.Reviewers, 2)
		}
	}
	assert.True(t, found, "the profile has its own start choice")
}

func TestStartChoicesSelectsConfiguredProfile(t *testing.T) {
	t.Parallel()
	cfg := config.Config{
		DefaultHarness: "claude",
		Implement: config.ImplementConfig{
			Style:     config.StyleOrchestrated,
			Profile:   "careful",
			Worker:    "mid",
			Reviewers: []string{"top"},
			MaxRounds: 3,
		},
	}
	profiles := map[string]config.Config{
		"careful": {
			DefaultHarness: "claude",
			Implement: config.ImplementConfig{
				Style:     config.StyleOrchestrated,
				Profile:   "careful",
				Worker:    "top",
				Reviewers: []string{"mid"},
				MaxRounds: 5,
			},
		},
	}

	plan, err := PlanStart(StartInput{Config: cfg, Profiles: profiles})
	require.NoError(t, err)
	initial := plan.Default()

	assert.Equal(t, StyleOrchestrated, initial.Style)
	assert.Equal(t, "careful", initial.Profile)
	assert.Equal(t, 5, initial.Roles.MaxRounds)
	assert.Equal(t, Role{Harness: "claude", Tier: "top"}, initial.Roles.Worker)
}

func TestDefaultSelectionOrchestrated(t *testing.T) {
	t.Parallel()
	cfg := config.Config{
		DefaultHarness: "claude",
		Implement: config.ImplementConfig{
			Style:     config.StyleOrchestrated,
			Worker:    "mid",
			Reviewers: []string{"top"},
			MaxRounds: 3,
		},
	}

	plan, err := PlanStart(StartInput{Config: cfg})
	require.NoError(t, err)
	selection := plan.Default()

	assert.Equal(t, StyleOrchestrated, selection.Style)
	assert.Equal(t, Role{Harness: "claude", Tier: "mid"}, selection.Roles.Worker)
	assert.Equal(t, []Role{{Harness: "claude", Tier: "top"}}, selection.Roles.Reviewers)
	assert.Equal(t, 3, selection.Roles.MaxRounds)
}

func TestStartChoicesNeedsHarness(t *testing.T) {
	t.Parallel()

	_, err := PlanStart(StartInput{Config: config.Config{}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no harness selected")
}

// ratingStartConfig is the run config the `by rating` tests share.
func ratingStartConfig() config.Config {
	return config.Config{
		DefaultHarness: "claude",
		Implement: config.ImplementConfig{
			Style:         config.StyleOrchestrated,
			Profile:       "quick",
			Worker:        "claude@run-worker",
			Reviewers:     []string{"claude@run-reviewer"},
			MaxRounds:     3,
			ReviewCadence: config.CadenceChange,
			Pairs: map[string]config.PairConfig{
				"quick":   {Worker: "claude@quick-worker", Reviewers: []string{"claude@quick-reviewer"}},
				"careful": {Worker: "claude@careful-worker", Reviewers: []string{"claude@careful-reviewer"}},
			},
			RatingPairs: map[string]string{
				"low":  "quick",
				"high": "careful",
			},
			Complexity: map[string]config.ComplexityConfig{
				"low":  {MaxRounds: 2},
				"high": {MaxRounds: 5},
			},
			Risk: map[string]config.RiskConfig{
				"low":  {ReviewCadence: config.CadenceChange},
				"high": {ReviewCadence: config.CadencePhase},
			},
			Profiles: map[string]config.ProfileConfig{
				"quick":   {},
				"careful": {},
			},
		},
	}
}

func TestRatingRosterAppliesPair(t *testing.T) {
	t.Parallel()
	cfg := ratingStartConfig()
	brief := &implement.Brief{
		Ratings: change.Ratings{Complexity: change.LevelHigh, Risk: change.LevelHigh},
		Phases: []change.Phase{
			{Name: "Phase 1: Storage", Number: 1, Complexity: change.LevelLow, Risk: change.LevelLow},
			{Name: "Phase 2: API", Number: 2, Complexity: change.LevelHigh, Risk: change.LevelHigh},
			{Name: "Phase 3: Docs", Number: 3, Complexity: change.LevelMedium, Risk: change.LevelMedium},
		},
	}
	plan, err := PlanStart(StartInput{
		Config: cfg,
		Brief:  brief,
	})
	require.NoError(t, err)
	roster := plan.Default().Roster
	require.Len(t, roster, 3)

	first, ok := FindLineup(roster, 1)
	require.True(t, ok)
	assert.Equal(t, "careful-worker", first.Worker.Model)
	assert.Equal(t, "careful-reviewer", first.Reviewers[0].Model)
	assert.Equal(t, config.CadenceChange, first.Cadence)

	second, ok := FindLineup(roster, 2)
	require.True(t, ok)
	assert.Equal(t, "careful-worker", second.Worker.Model)
	assert.Equal(t, "careful-reviewer", second.Reviewers[0].Model)
	assert.Equal(t, config.CadencePhase, second.Cadence)

	third, ok := FindLineup(roster, 3)
	require.True(t, ok)
	assert.Equal(t, "careful-worker", third.Worker.Model, "an unrated phase still gets the pair")
	assert.Equal(t, "careful-reviewer", third.Reviewers[0].Model)
	assert.Equal(t, config.CadenceChange, third.Cadence)
}

func TestRatingChoiceSkipsWhenNoRatingMaps(t *testing.T) {
	t.Parallel()
	cfg := ratingStartConfig()
	cfg.Implement.RatingPairs = map[string]string{
		"medium": "careful",
	}
	brief := &implement.Brief{
		Ratings: change.Ratings{Complexity: change.LevelHigh},
		Phases:  []change.Phase{{Name: "Phase 1: Storage", Number: 1, Complexity: change.LevelHigh}},
	}

	plan, err := PlanStart(StartInput{
		Config: cfg,
		Brief:  brief,
	})
	require.NoError(t, err)
	for _, choice := range plan.Choices {
		assert.NotContains(t, choice.Label, "Pair", "no rating maps, so no config pair choice")
	}
}

func TestDefaultSelectionMatchesRatingChoice(t *testing.T) {
	t.Parallel()
	cfg := ratingStartConfig()
	brief := &implement.Brief{
		Ratings: change.Ratings{Complexity: change.LevelLow},
		Phases:  []change.Phase{{Name: "Phase 1: Storage", Number: 1, Complexity: change.LevelLow}},
	}

	plan, err := PlanStart(StartInput{
		Config: cfg,
		Brief:  brief,
	})
	require.NoError(t, err)
	initial := plan.Default()
	var byRating StartChoice
	found := false
	for _, style := range plan.Choices {
		if style.Label == "Pair · quick · config" {
			byRating = style
			found = true
			break
		}
	}
	require.True(t, found, "the start screen offers the pair choice")
	assert.Equal(t, byRating.Roster, initial.Roster, "the pair is the initial selection")
	assert.Equal(t, "quick-worker", initial.Roles.Worker.Model, "its lineup comes from the low pair")

	selection := plan.Default()
	assert.Equal(t, byRating.Roster, selection.Roster, "--no-pick and --print use the same roster")
	assert.Equal(t, initial.Roles, selection.Roles)
	assert.Equal(t, initial.Final, selection.Final)
}

func TestDefaultSelectionHonorsExplicitProfile(t *testing.T) {
	t.Parallel()
	cfg := ratingStartConfig()

	plan, err := PlanStart(StartInput{
		Config: cfg,
		Profiles: map[string]config.Config{
			"quick": {
				DefaultHarness: "claude",
				Implement: config.ImplementConfig{
					Style:         config.StyleOrchestrated,
					Profile:       "quick",
					Worker:        "claude@quick-worker",
					Reviewers:     []string{"claude@quick-reviewer"},
					MaxRounds:     2,
					ReviewCadence: config.CadenceChange,
				},
			},
		},
		Brief: &implement.Brief{
			Ratings: change.Ratings{Complexity: change.LevelHigh, Risk: change.LevelHigh},
			Phases: []change.Phase{{
				Name:       "Phase 1: Storage",
				Number:     1,
				Complexity: change.LevelHigh,
				Risk:       change.LevelHigh,
			}},
		},
		ExplicitProfile: true,
	})
	require.NoError(t, err)
	selection := plan.Default()
	assert.Equal(t, "quick", selection.Profile)
	assert.Empty(t, selection.Roster, "--profile keeps every phase on the run lineup")
}
