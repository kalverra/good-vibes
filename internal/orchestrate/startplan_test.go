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
		mapping    map[string]string
		effort     change.Effort
		wantName   string
		wantSource string
	}{
		{
			name:       "explicit flag beats effort and configured",
			flag:       "fast",
			configured: "careful",
			mapping:    map[string]string{"hard": "deep"},
			effort:     change.EffortHard,
			wantName:   "fast",
			wantSource: "--profile",
		},
		{
			name:       "effort mapping beats configured profile",
			configured: "default",
			mapping:    map[string]string{"hard": "careful"},
			effort:     change.EffortHard,
			wantName:   "careful",
			wantSource: "effort hard",
		},
		{
			name:       "configured profile is fallback",
			configured: "careful",
			mapping:    map[string]string{"hard": "deep"},
			effort:     change.EffortEasy,
			wantName:   "careful",
			wantSource: "implement.profile",
		},
		{
			name:     "empty when nothing matches",
			mapping:  map[string]string{"hard": "deep"},
			effort:   change.EffortMedium,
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
					Effort:  tc.mapping,
				},
			}
			gotName, gotSource := RunProfile(tc.flag, cfg, tc.effort)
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

	effortBrief := &implement.Brief{
		Effort:       change.EffortEasy,
		DesignEffort: change.EffortEasy,
		Phases: []change.Phase{
			{Number: 1, Name: "Phase 1: Storage"},
			{Number: 2, Name: "Phase 2: API", Effort: change.EffortHard},
			{Number: 3, Name: "Phase 3: Docs", Effort: change.EffortMedium},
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
			name: "by effort opens when rating maps",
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
						Effort:        map[string]string{"easy": "quick", "hard": "careful"},
					},
				},
				Profiles: baseProfiles,
				Brief:    effortBrief,
			},
			wantLabels:    []string{"single session", "by effort", "orchestrated", "careful", "quick"},
			wantInitial:   1,
			wantRosterLen: 3,
			wantFinalFrom: "run",
			wantDefault: StartChoice{
				Style: StyleOrchestrated,
				Label: "by effort",
				Roles: Roles{
					Worker:    Role{Harness: "claude", Model: "quick-worker"},
					Reviewers: []Role{{Harness: "claude", Model: "quick-reviewer"}},
					Cadence:   config.CadenceChange,
					MaxRounds: 2,
				},
				Teams: 1,
			},
		},
		{
			name: "explicit profile beats by effort",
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
						Effort:        map[string]string{"easy": "quick", "hard": "careful"},
					},
				},
				Profiles:        baseProfiles,
				Brief:           effortBrief,
				ExplicitProfile: true,
			},
			wantLabels:      []string{"single session", "by effort", "orchestrated", "careful", "quick"},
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
			name: "by effort skipped when no rating maps",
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
						Effort:        map[string]string{"medium": "careful"},
					},
				},
				Profiles: baseProfiles,
				Brief: &implement.Brief{
					Effort:       change.EffortHard,
					DesignEffort: change.EffortHard,
					Phases:       []change.Phase{{Number: 1, Name: "Phase 1: Storage"}},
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
