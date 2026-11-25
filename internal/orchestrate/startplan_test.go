package orchestrate

import (
	"testing"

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
			name: "by rating opens when complexity or risk matches",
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
						Complexity: map[string]config.ComplexityConfig{
							"low":  {Worker: "codex:low", MaxRounds: 2},
							"high": {Worker: "claude@high-worker", MaxRounds: 6},
						},
						Risk: map[string]config.RiskConfig{
							"low":  {Reviewers: []string{}, ReviewCadence: config.CadenceChange},
							"high": {Reviewers: []string{"top"}, ReviewCadence: config.CadenceTask},
						},
					},
				},
				Profiles: baseProfiles,
				Brief:    ratingBrief,
			},
			wantLabels:    []string{"single session", "by rating", "orchestrated", "careful", "quick"},
			wantInitial:   1,
			wantRosterLen: 3,
			wantDefault: StartChoice{
				Style: StyleOrchestrated,
				Label: "by rating",
				Roles: Roles{
					Worker:    Role{Harness: "claude", Model: "quick-worker"},
					Reviewers: []Role{{Harness: "claude", Model: "quick-reviewer"}},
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
						Complexity: map[string]config.ComplexityConfig{
							"low": {Worker: "codex:low"},
						},
					},
				},
				Profiles:        baseProfiles,
				Brief:           ratingBrief,
				ExplicitProfile: true,
			},
			wantLabels:      []string{"single session", "by rating", "orchestrated", "careful", "quick"},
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
						Complexity: map[string]config.ComplexityConfig{
							"medium": {Worker: "claude@med"},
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

func TestPlanStartByRatingComposition(t *testing.T) {
	t.Parallel()

	t.Run("composes per-phase worker, reviewers, cadence, max_rounds, and final overlay", func(t *testing.T) {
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
					Reviewers: []string{"claude@base-final-r"},
					MaxRounds: 2,
					Ship:      []string{config.ShipAsk},
				},
				Complexity: map[string]config.ComplexityConfig{
					"low":  {Worker: "codex:low", MaxRounds: 2},
					"high": {Worker: "claude@high-w", MaxRounds: 7},
				},
				Risk: map[string]config.RiskConfig{
					"low": {
						Reviewers:     []string{},
						ReviewCadence: config.CadenceChange,
					},
					"medium": {
						// Reviewers omitted (nil): inherits base reviewers.
						ReviewCadence: config.CadencePhase,
					},
					"high": {
						// Bare tier inherits the phase's complexity-selected worker harness.
						Reviewers:     []string{"top"},
						ReviewCadence: config.CadenceTask,
						Final: config.FinalConfig{
							Reviewers: []string{"codex:top"},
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
		assert.Equal(t, "by rating", def.Label)
		assert.Equal(t, 7, def.Roles.MaxRounds)

		require.Len(t, def.Roster, 4)
		// Phase 1: low complexity worker (codex:low) + high risk bare-tier reviewer inheriting codex + task cadence.
		assert.Equal(t, Role{Harness: "codex", Tier: "low"}, def.Roster[0].Worker)
		assert.Equal(t, []Role{{Harness: "codex", Tier: "top"}}, def.Roster[0].Reviewers)
		assert.Equal(t, config.CadenceTask, def.Roster[0].Cadence)

		// Phase 2: high complexity worker + explicit empty reviewers [] + change cadence.
		assert.Equal(t, Role{Harness: "claude", Model: "high-w"}, def.Roster[1].Worker)
		assert.Empty(t, def.Roster[1].Reviewers)
		assert.Equal(t, config.CadenceChange, def.Roster[1].Cadence)

		// Phase 3: base worker + omitted reviewers inherits base reviewers + phase cadence.
		assert.Equal(t, Role{Harness: "claude", Tier: "mid"}, def.Roster[2].Worker)
		assert.Equal(t, []Role{{Harness: "claude", Tier: "top"}}, def.Roster[2].Reviewers)
		assert.Equal(t, config.CadencePhase, def.Roster[2].Cadence)

		// Phase 4: unrated phase keeps base roles.
		assert.Equal(t, Role{Harness: "claude", Tier: "mid"}, def.Roster[3].Worker)
		assert.Equal(t, []Role{{Harness: "claude", Tier: "top"}}, def.Roster[3].Reviewers)
		assert.Equal(t, config.CadencePhase, def.Roster[3].Cadence)

		// Final gate: overlaid from risk.high.final while keeping non-overlaid base Final.Worker.
		require.NotNil(t, def.Final)
		assert.Equal(t, Role{Harness: "claude", Model: "base-final-w"}, def.Final.Worker)
		assert.Equal(t, []Role{{Harness: "codex", Tier: "top"}}, def.Final.Reviewers)
		assert.Equal(t, FinalReviewersFromFinal, def.Final.ReviewersFrom)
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
				Complexity: map[string]config.ComplexityConfig{
					"high": {Worker: "top", MaxRounds: 9},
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
		assert.Equal(t, "by rating", def.Label)
		assert.Equal(t, 4, def.Roles.MaxRounds)
	})

	t.Run("invalid rating role returns error", func(t *testing.T) {
		t.Parallel()
		cfg := config.Config{
			DefaultHarness: "claude",
			Implement: config.ImplementConfig{
				Style:     config.StyleOrchestrated,
				Worker:    "mid",
				MaxRounds: 2,
				Complexity: map[string]config.ComplexityConfig{
					"high": {Worker: "claude@"},
				},
			},
		}
		brief := &implement.Brief{
			Ratings: change.Ratings{Complexity: change.LevelHigh},
			Phases:  []change.Phase{{Number: 1, Name: "Phase 1", Complexity: change.LevelHigh}},
		}
		_, err := PlanStart(StartInput{Config: cfg, Brief: brief})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "implement.complexity.high.worker")
	})
}
