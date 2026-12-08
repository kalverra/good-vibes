package orchestrate_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// configPolicy is the policy a run with no saved settings gets from the base
// config.
func configPolicy() orchestrate.Policy {
	return orchestrate.Policy{
		MaxRounds:          3,
		FinalMaxRounds:     3,
		MaxVerifyFails:     5,
		Cadence:            config.CadenceChange,
		ReviewerSession:    "task",
		ReviewContext:      []string{"@default"},
		FinalVerify:        config.VerifyConfig{MaxFails: 5, Parallel: true, AutoFix: true},
		FinalEffort:        "high",
		BlockingAfter:      2,
		LateBlocking:       []string{"Correctness", "Docs"},
		FinalBlockingAfter: 2,
		FinalLateBlocking:  []string{"Correctness", "Docs"},
		DocsPass:           true,
		Ship:               config.DefaultShip(),
		Teams:              1,
	}
}

func TestPolicyFor(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		run  *orchestrate.Run
		edit func(*config.Config)
		want orchestrate.Policy
	}{
		{
			name: "nil run uses config",
			want: configPolicy(),
		},
		{
			name: "run without settings uses config",
			run:  &orchestrate.Run{ID: "old"},
			want: configPolicy(),
		},
		{
			name: "saved optional fields fall back to config",
			run: &orchestrate.Run{
				ID:       "old",
				Settings: orchestrate.RunSettings{ReviewerSession: "phase"},
			},
			edit: func(cfg *config.Config) {
				cfg.Implement.ReviewCadence = config.CadenceTask
				cfg.Implement.Teams = 3
				cfg.Implement.Verify.MaxFails = 4
				cfg.Implement.Final.Ship = []string{config.ShipMerge}
				cfg.Implement.BlockingAfter = 1
				cfg.Implement.LateBlocking = []string{"Correctness"}
			},
			want: func() orchestrate.Policy {
				want := configPolicy()
				want.Cadence = config.CadenceTask
				want.Teams = 3
				want.MaxVerifyFails = 4
				want.Ship = []string{config.ShipMerge}
				want.ReviewerSession = "phase"
				want.BlockingAfter = 1
				want.LateBlocking = []string{"Correctness"}
				// Saved settings win even when they are empty, so an old run
				// that saved no standards keeps reviewing without them.
				want.ReviewContext = nil
				want.FinalVerify = config.VerifyConfig{}
				return want
			}(),
		},
		{
			name: "optional fields apply without a saved reviewer session",
			run: &orchestrate.Run{
				ID: "old",
				Settings: orchestrate.RunSettings{
					ReviewCadence:  config.CadenceTask,
					Land:           config.LandCheckout,
					Teams:          6,
					VerifyMaxFails: 4,
					BlockingAfter:  new(4),
					LateBlocking:   []string{"Tests"},
				},
			},
			edit: func(cfg *config.Config) {
				cfg.Implement.ReviewCadence = config.CadencePhase
				cfg.Implement.Final.Ship = []string{config.ShipMerge}
				cfg.Implement.Teams = 2
				cfg.Implement.Verify.MaxFails = 3
			},
			want: func() orchestrate.Policy {
				want := configPolicy()
				want.Cadence = config.CadenceTask
				want.Ship = []string{config.ShipCheckout}
				want.Teams = 6
				want.MaxVerifyFails = 4
				want.BlockingAfter = 4
				want.LateBlocking = []string{"Tests"}
				return want
			}(),
		},
		{
			name: "saved fields win over a different config",
			run: &orchestrate.Run{
				ID:    "run-1",
				Roles: &orchestrate.Roles{MaxRounds: 5},
				Final: &orchestrate.FinalLineup{MaxRounds: 3},
				Settings: orchestrate.RunSettings{
					ReviewerSession: "phase",
					ReviewCadence:   config.CadenceTask,
					ReviewContext:   []string{"saved.md"},
					Prompts:         config.PromptConfig{Reviewer: "saved-reviewer"},
					FinalVerify: config.VerifyConfig{
						Checks:   []config.CheckConfig{{Name: "saved", Run: "true"}},
						MaxFails: 2,
					},
					FinalEffort:        "low",
					BlockingAfter:      new(4),
					LateBlocking:       []string{"Tests"},
					FinalBlockingAfter: new(4),
					FinalLateBlocking:  []string{"Tests"},
					VerifyMaxFails:     4,
					Ship:               []string{config.ShipCheckout},
					Teams:              6,
				},
			},
			edit: func(cfg *config.Config) {
				cfg.Implement.ReviewerSession = "task"
				cfg.Implement.ReviewCadence = config.CadencePhase
				cfg.Implement.ReviewContext = []string{"new.md"}
				cfg.Implement.Prompts = config.PromptConfig{Reviewer: "new-reviewer"}
				cfg.Implement.BlockingAfter = 1
				cfg.Implement.LateBlocking = []string{"Correctness"}
				cfg.Implement.Final.Verify = config.VerifyConfig{
					Checks:   []config.CheckConfig{{Name: "new", Run: "false"}},
					MaxFails: 9,
				}
				cfg.Implement.Final.Effort = "max"
				cfg.Implement.Final.BlockingAfter = 1
				cfg.Implement.Final.LateBlocking = []string{"Correctness"}
				cfg.Implement.Verify.MaxFails = 3
				cfg.Implement.Final.Ship = []string{config.ShipMerge}
				cfg.Implement.Teams = 2
			},
			want: orchestrate.Policy{
				MaxRounds:       5,
				FinalMaxRounds:  3,
				MaxVerifyFails:  4,
				Cadence:         config.CadenceTask,
				ReviewerSession: "phase",
				ReviewContext:   []string{"saved.md"},
				Prompts:         config.PromptConfig{Reviewer: "saved-reviewer"},
				FinalVerify: config.VerifyConfig{
					Checks:   []config.CheckConfig{{Name: "saved", Run: "true"}},
					MaxFails: 2,
				},
				FinalEffort:        "low",
				BlockingAfter:      4,
				LateBlocking:       []string{"Tests"},
				FinalBlockingAfter: 4,
				FinalLateBlocking:  []string{"Tests"},
				DocsPass:           true,
				Ship:               []string{config.ShipCheckout},
				Teams:              6,
			},
		},
		{
			name: "ship asks when nothing sets it",
			run: &orchestrate.Run{
				ID:       "old",
				Settings: orchestrate.RunSettings{ReviewerSession: "phase"},
			},
			edit: func(cfg *config.Config) {
				cfg.Implement.Final.Ship = nil
			},
			want: func() orchestrate.Policy {
				want := configPolicy()
				want.ReviewerSession = "phase"
				want.ReviewContext = nil
				want.FinalVerify = config.VerifyConfig{}
				return want
			}(),
		},
		{
			name: "teams and verify budget floor at one",
			run:  &orchestrate.Run{ID: "old"},
			edit: func(cfg *config.Config) {
				cfg.Implement.Teams = 0
				cfg.Implement.Verify.MaxFails = 0
			},
			want: func() orchestrate.Policy {
				want := configPolicy()
				want.Teams = 1
				want.MaxVerifyFails = 1
				return want
			}(),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg := baseConfig(t)
			if tt.edit != nil {
				tt.edit(&cfg)
			}
			assert.Equal(t, tt.want, orchestrate.PolicyFor(tt.run, cfg))
		})
	}
}

func TestPolicyForSavedShipRecipe(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		settings orchestrate.RunSettings
		want     []string
	}{
		{
			name: "saved recipe wins",
			settings: orchestrate.RunSettings{
				ReviewerSession: "task",
				Ship:            []string{config.ShipSign, config.ShipMerge},
			},
			want: []string{config.ShipSign, config.ShipMerge},
		},
		{
			name:     "saved empty recipe keeps the branch",
			settings: orchestrate.RunSettings{ReviewerSession: "task", Ship: []string{}},
			want:     []string{},
		},
		{
			name:     "legacy land reads as a one-step recipe",
			settings: orchestrate.RunSettings{ReviewerSession: "task", Land: config.LandPR},
			want:     []string{config.ShipPR},
		},
		{
			name:     "legacy none reads as an empty recipe",
			settings: orchestrate.RunSettings{ReviewerSession: "task", Land: config.LandNone},
			want:     []string{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			run := &orchestrate.Run{ID: "run-1", Settings: tt.settings}
			assert.Equal(t, tt.want, orchestrate.PolicyFor(run, baseConfig(t)).Ship)
		})
	}
}

func TestPolicyForRoundBudgets(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		run         *orchestrate.Run
		maxRounds   int
		finalRounds int
		want        int
		wantFinal   int
	}{
		{
			name:      "no run uses config",
			want:      3,
			wantFinal: 3,
		},
		{
			name:      "saved roles budget wins",
			run:       &orchestrate.Run{Roles: &orchestrate.Roles{MaxRounds: 4}},
			want:      4,
			wantFinal: 4,
		},
		{
			name:        "config final budget wins over the run budget",
			run:         &orchestrate.Run{Roles: &orchestrate.Roles{MaxRounds: 4}},
			finalRounds: 6,
			want:        4,
			wantFinal:   6,
		},
		{
			name: "saved final budget wins",
			run: &orchestrate.Run{
				Roles: &orchestrate.Roles{MaxRounds: 4},
				Final: &orchestrate.FinalLineup{MaxRounds: 2},
			},
			finalRounds: 6,
			want:        4,
			wantFinal:   2,
		},
		{
			name:      "missing saved budget falls back to config",
			run:       &orchestrate.Run{Roles: &orchestrate.Roles{MaxRounds: 0}},
			maxRounds: 5,
			want:      5,
			wantFinal: 5,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg := baseConfig(t)
			if tt.maxRounds > 0 {
				cfg.Implement.MaxRounds = tt.maxRounds
			}
			if tt.finalRounds > 0 {
				cfg.Implement.Final.MaxRounds = tt.finalRounds
			}
			policy := orchestrate.PolicyFor(tt.run, cfg)
			assert.Equal(t, tt.want, policy.MaxRounds)
			assert.Equal(t, tt.wantFinal, policy.FinalMaxRounds)
		})
	}
}

func TestPolicyPhaseCadence(t *testing.T) {
	t.Parallel()
	policy := orchestrate.Policy{Cadence: config.CadencePhase}
	roster := []orchestrate.PhaseLineup{
		{Phase: 1, Cadence: config.CadenceTask},
		{Phase: 2},
	}
	assert.Equal(t, config.CadenceTask, policy.PhaseCadence(roster, 1))
	assert.Equal(t, config.CadencePhase, policy.PhaseCadence(roster, 2), "an empty entry uses the run cadence")
	assert.Equal(t, config.CadencePhase, policy.PhaseCadence(roster, 3), "a missing entry uses the run cadence")
	assert.Equal(t, config.CadencePhase, policy.PhaseCadence(nil, 1))
}

func TestPolicyFinalMaxVerifyFails(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 1, (orchestrate.Policy{}).FinalMaxVerifyFails())
	assert.Equal(t, 1, (orchestrate.Policy{
		FinalVerify: config.VerifyConfig{MaxFails: 0},
	}).FinalMaxVerifyFails())
	assert.Equal(t, 3, (orchestrate.Policy{
		FinalVerify: config.VerifyConfig{MaxFails: 3},
	}).FinalMaxVerifyFails())
}
