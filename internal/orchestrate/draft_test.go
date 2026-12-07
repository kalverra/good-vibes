package orchestrate

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/implement"
)

func testDraftPhases() []change.Phase {
	return []change.Phase{
		{Number: 1, Name: "Phase 1: Storage"},
		{Number: 2, Name: "Phase 2: API"},
	}
}

func testDraftPlan(t *testing.T, cfg config.Config, phases []change.Phase) StartPlan {
	t.Helper()
	var brief *implement.Brief
	if len(phases) > 0 {
		brief = &implement.Brief{Phases: phases}
	}
	plan, err := PlanStart(StartInput{
		Config: cfg,
		Brief:  brief,
	})
	require.NoError(t, err)
	return plan
}

func TestNewDraftInitRoster(t *testing.T) {
	t.Parallel()

	workerA := Role{Harness: "claude", Model: "a"}
	workerB := Role{Harness: "claude", Model: "b"}
	revA := Role{Harness: "claude", Model: "rev-a"}
	revB := Role{Harness: "claude", Model: "rev-b"}

	tests := []struct {
		name         string
		choice       StartChoice
		phases       []change.Phase
		wantPlanning bool
		wantRoster   []PhaseLineup
		wantFinalNil bool
	}{
		{
			name: "single session has no roster or final gate",
			choice: StartChoice{
				Style: StyleSingle,
				Roles: Roles{Worker: workerA, MaxRounds: 1},
				Final: &FinalLineup{Worker: workerA, Reviewers: []Role{revA}, MaxRounds: 1},
				Teams: 2,
			},
			phases:       testDraftPhases(),
			wantPlanning: false,
			wantRoster:   nil,
			wantFinalNil: true,
		},
		{
			name: "one phase with empty prefilled roster does not plan per phase",
			choice: StartChoice{
				Style: StyleOrchestrated,
				Roles: Roles{Worker: workerA, Reviewers: []Role{revA}, MaxRounds: 2, Cadence: config.CadenceChange},
			},
			phases:       []change.Phase{{Number: 1, Name: "Phase 1: Only"}},
			wantPlanning: false,
			wantRoster:   nil,
			wantFinalNil: true,
		},
		{
			name: "multi phase fills from choice roles with default cadence",
			choice: StartChoice{
				Style: StyleOrchestrated,
				Roles: Roles{Worker: workerA, Reviewers: []Role{revA}, MaxRounds: 2},
			},
			phases:       testDraftPhases(),
			wantPlanning: true,
			wantRoster: []PhaseLineup{
				{
					Phase:     1,
					PhaseName: "Phase 1: Storage",
					Worker:    workerA,
					Reviewers: []Role{revA},
					Cadence:   config.CadenceChange,
				},
				{
					Phase:     2,
					PhaseName: "Phase 2: API",
					Worker:    workerA,
					Reviewers: []Role{revA},
					Cadence:   config.CadenceChange,
				},
			},
			wantFinalNil: true,
		},
		{
			name: "partial prefilled roster inherits from preceding prefilled phase",
			choice: StartChoice{
				Style: StyleOrchestrated,
				Roles: Roles{Worker: workerA, Reviewers: []Role{revA}, MaxRounds: 2, Cadence: config.CadenceChange},
				Roster: []PhaseLineup{
					{
						Phase:     1,
						PhaseName: "Phase 1: Storage",
						Worker:    workerB,
						Reviewers: []Role{revB},
						Profile:   "careful",
					},
				},
			},
			phases:       testDraftPhases(),
			wantPlanning: true,
			wantRoster: []PhaseLineup{
				{Phase: 1, PhaseName: "Phase 1: Storage", Worker: workerB, Reviewers: []Role{revB}, Profile: "careful"},
				{
					Phase:     2,
					PhaseName: "Phase 2: API",
					Worker:    workerB,
					Reviewers: []Role{revB},
					Cadence:   config.CadenceChange,
				},
			},
			wantFinalNil: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := NewDraft(tc.choice, tc.phases)
			assert.Equal(t, tc.wantPlanning, d.Planning())
			assert.Equal(t, tc.wantRoster, d.Roster())
			if tc.wantFinalNil {
				assert.Nil(t, d.Final())
			} else {
				assert.NotNil(t, d.Final())
			}
		})
	}
}

func TestDraftSetPhaseAndSetAll(t *testing.T) {
	t.Parallel()

	workerA := Role{Harness: "claude", Model: "a"}
	workerB := Role{Harness: "claude", Model: "b"}
	revA := Role{Harness: "claude", Model: "rev-a"}
	revB := Role{Harness: "claude", Model: "rev-b"}

	phases := testDraftPhases()
	choice := StartChoice{
		Style: StyleOrchestrated,
		Roles: Roles{Worker: workerA, Reviewers: []Role{revA}, MaxRounds: 2, Cadence: config.CadenceChange},
		Roster: []PhaseLineup{
			{
				Phase:     1,
				PhaseName: "Phase 1: Storage",
				Worker:    workerA,
				Reviewers: []Role{revA},
				Cadence:   config.CadencePhase,
				Profile:   "quick",
			},
			{
				Phase:     2,
				PhaseName: "Phase 2: API",
				Worker:    workerB,
				Reviewers: []Role{revB},
				Cadence:   config.CadenceTask,
				Profile:   "careful",
			},
		},
	}

	t.Run("SetPhase clears edited phase profile and keeps unedited phase profile", func(t *testing.T) {
		t.Parallel()
		d := NewDraft(choice, phases)
		edited := d.Lineup(1).ForPhase(1, "Phase 1: Storage")
		edited.Worker = workerB
		d.SetPhase(edited)

		p1, ok := FindLineup(d.Roster(), 1)
		require.True(t, ok)
		assert.Empty(t, p1.Profile)
		assert.Equal(t, workerB, p1.Worker)
		assert.Equal(t, config.CadencePhase, p1.Cadence)

		p2, ok := FindLineup(d.Roster(), 2)
		require.True(t, ok)
		assert.Equal(t, "careful", p2.Profile)
		assert.Equal(t, config.CadenceTask, p2.Cadence)
	})

	t.Run("SetAll replaces agents, clears all profiles, and preserves each phase cadence", func(t *testing.T) {
		t.Parallel()
		d := NewDraft(choice, phases)
		newWorker := Role{Harness: "claude", Model: "all-w"}
		newRev := Role{Harness: "claude", Model: "all-r"}
		d.SetAll(Roles{Worker: newWorker, Reviewers: []Role{newRev}, MaxRounds: 2})

		for _, want := range []struct {
			phase   int
			cadence string
		}{
			{1, config.CadencePhase},
			{2, config.CadenceTask},
		} {
			got, ok := FindLineup(d.Roster(), want.phase)
			require.True(t, ok)
			assert.Empty(t, got.Profile)
			assert.Equal(t, newWorker, got.Worker)
			assert.Equal(t, []Role{newRev}, got.Reviewers)
			assert.Equal(t, want.cadence, got.Cadence)
		}
	})
}

func TestDraftRecomputeFinalAfterEdit(t *testing.T) {
	t.Parallel()

	baseCfg := func() config.Config {
		return config.Config{
			DefaultHarness: "claude",
			Implement: config.ImplementConfig{
				Style:         config.StyleOrchestrated,
				Worker:        "claude@worker-1",
				Reviewers:     []string{"claude@rev-1"},
				ReviewCadence: config.CadenceChange,
				MaxRounds:     2,
			},
		}
	}

	t.Run("final gate turns off when no phase defers review and no verify/final reviewers", func(t *testing.T) {
		t.Parallel()
		plan := testDraftPlan(t, baseCfg(), testDraftPhases())
		d := NewDraft(plan.Default(), testDraftPhases())
		require.NotNil(t, d.Final())

		for _, p := range testDraftPhases() {
			l := d.Lineup(p.Number).ForPhase(p.Number, p.Name)
			l.Cadence = config.CadencePhase
			d.SetPhase(l)
		}
		assert.Nil(t, d.Final())
	})

	t.Run("unedited final reviewers follow last change-cadence phase on replan", func(t *testing.T) {
		t.Parallel()
		plan := testDraftPlan(t, baseCfg(), testDraftPhases())
		d := NewDraft(plan.Default(), testDraftPhases())
		require.NotNil(t, d.Final())
		assert.Equal(t, FinalReviewersFromRun, d.Final().ReviewersFrom)

		newRev := Role{Harness: "claude", Model: "rev-new"}
		p2 := d.Lineup(2).ForPhase(2, "Phase 2: API")
		p2.Reviewers = []Role{newRev}
		d.SetPhase(p2)

		require.NotNil(t, d.Final())
		assert.Equal(t, []Role{newRev}, d.Final().Reviewers)
		assert.Equal(t, FinalReviewersFromRun, d.Final().ReviewersFrom)
	})

	t.Run("adding reviewers to a no-review draft populates final reviewers on SetAll", func(t *testing.T) {
		t.Parallel()
		cfg := baseCfg()
		cfg.Implement.Reviewers = nil
		cfg.Implement.Final.Verify = config.VerifyConfig{
			Checks: []config.CheckConfig{{Name: "test", Run: "go test ./..."}},
		}
		plan := testDraftPlan(t, cfg, testDraftPhases())
		d := NewDraft(plan.Default(), testDraftPhases())
		require.NotNil(t, d.Final())
		assert.Empty(t, d.Final().Reviewers)
		assert.Empty(t, d.Final().ReviewersFrom)

		addedRev := Role{Harness: "claude", Model: "sonnet"}
		d.SetAll(Roles{
			Worker:    Role{Harness: "opencode", Model: "deepseek"},
			Reviewers: []Role{addedRev},
		})

		require.NotNil(t, d.Final())
		assert.Equal(t, []Role{addedRev}, d.Final().Reviewers)
		assert.Equal(t, FinalReviewersFromRun, d.Final().ReviewersFrom)
	})

	t.Run("edited final reviewers survive replan", func(t *testing.T) {
		t.Parallel()
		plan := testDraftPlan(t, baseCfg(), testDraftPhases())
		d := NewDraft(plan.Default(), testDraftPhases())
		require.NotNil(t, d.Final())

		pinnedRev := Role{Harness: "claude", Model: "pinned-rev"}
		d.SetFinal(d.Final().Worker, []Role{pinnedRev}, true)

		p2 := d.Lineup(2).ForPhase(2, "Phase 2: API")
		p2.Reviewers = []Role{{Harness: "claude", Model: "phase-rev"}}
		d.SetPhase(p2)

		require.NotNil(t, d.Final())
		assert.Equal(t, []Role{pinnedRev}, d.Final().Reviewers)
		assert.Equal(t, FinalReviewersFromFinal, d.Final().ReviewersFrom)
	})

	t.Run("edited final worker survives replan and keeps its budget", func(t *testing.T) {
		t.Parallel()
		cfg := baseCfg()
		cfg.Implement.Final.MaxRounds = 5
		plan := testDraftPlan(t, cfg, testDraftPhases())
		d := NewDraft(plan.Default(), testDraftPhases())
		require.NotNil(t, d.Final())
		assert.Equal(t, 5, d.Final().MaxRounds)

		pinnedWorker := Role{Harness: "claude", Model: "pinned-final-w"}
		d.SetFinal(pinnedWorker, d.Final().Reviewers, false)

		p2 := d.Lineup(2).ForPhase(2, "Phase 2: API")
		p2.Worker = Role{Harness: "claude", Model: "phase2-w"}
		d.SetPhase(p2)

		require.NotNil(t, d.Final())
		assert.Equal(t, pinnedWorker, d.Final().Worker)
		assert.Equal(t, 5, d.Final().MaxRounds)
	})

	t.Run("unedited final worker follows last phase worker on replan", func(t *testing.T) {
		t.Parallel()
		plan := testDraftPlan(t, baseCfg(), testDraftPhases())
		d := NewDraft(plan.Default(), testDraftPhases())
		require.NotNil(t, d.Final())

		p2Worker := Role{Harness: "claude", Model: "phase2-w"}
		p2 := d.Lineup(2).ForPhase(2, "Phase 2: API")
		p2.Worker = p2Worker
		d.SetPhase(p2)

		require.NotNil(t, d.Final())
		assert.Equal(t, p2Worker, d.Final().Worker)
	})

	t.Run("a pair keeps its final config and follows a run-wide edit", func(t *testing.T) {
		t.Parallel()
		cfg := baseCfg()
		cfg.Implement.Pairs = map[string]config.PairConfig{
			"deep": {Worker: "claude@high-w", Reviewers: []string{"claude:top"}},
		}
		cfg.Implement.RatingPairs = map[string]string{"high": "deep"}
		cfg.Implement.Complexity = map[string]config.ComplexityConfig{
			"high": {MaxRounds: 6},
		}
		cfg.Implement.Risk = map[string]config.RiskConfig{
			"high": {
				ReviewCadence: config.CadenceTask,
				Final: config.RiskFinalConfig{
					MaxRounds: 4,
				},
			},
		}
		brief := &implement.Brief{
			Ratings: change.Ratings{
				Complexity: change.LevelHigh,
				Risk:       change.LevelHigh,
			},
			Phases: testDraftPhases(),
		}
		plan, err := PlanStart(StartInput{
			Config: cfg,
			Brief:  brief,
		})
		require.NoError(t, err)

		def := plan.Default()
		assert.Equal(t, "Pair · deep · config", def.Label)
		d := NewDraft(def, testDraftPhases())
		assert.Equal(t, 6, d.MaxRounds())
		require.NotNil(t, d.Final())
		assert.Equal(t, []Role{{Harness: "claude", Tier: "top"}}, d.Final().Reviewers)
		assert.Equal(t, FinalReviewersFromPair, d.Final().ReviewersFrom)
		assert.Equal(t, 4, d.Final().MaxRounds)

		// A high-rated change keeps its suggested final worker when a phase's
		// worker changes, while the pair's reviewers and overlaid round budget
		// stay.
		editedWorker := Role{Harness: "claude", Model: "edited-p2"}
		p2 := d.Lineup(2).ForPhase(2, "Phase 2: API")
		p2.Worker = editedWorker
		d.SetPhase(p2)

		require.NotNil(t, d.Final())
		assert.Equal(t, Role{Harness: "claude", Tier: "top"}, d.Final().Worker)
		assert.Equal(t, FinalWorkerSourceSuggested, d.Final().WorkerSource)
		assert.Equal(t, []Role{{Harness: "claude", Tier: "top"}}, d.Final().Reviewers)
		assert.Equal(t, 4, d.Final().MaxRounds)

		// A run-wide reviewer edit moves the pair's final gate too, and the
		// suggested worker follows the new first phase reviewer.
		d.SetAll(Roles{
			Worker:    Role{Harness: "claude", Model: "run-wide-w"},
			Reviewers: []Role{{Harness: "codex", Model: "run-wide-r"}},
		})
		require.NotNil(t, d.Final())
		assert.Equal(t, []Role{{Harness: "codex", Model: "run-wide-r"}}, d.Final().Reviewers)
		assert.Equal(t, FinalReviewersFromPair, d.Final().ReviewersFrom)
		assert.Equal(t, Role{Harness: "codex", Model: "run-wide-r"}, d.Final().Worker)
	})
}

func TestDraftSetTeams(t *testing.T) {
	t.Parallel()

	grouped := []change.Phase{
		{Number: 1, Name: "Phase 1", Group: "core"},
		{Number: 2, Name: "Phase 2", Group: "core"},
		{Number: 3, Name: "Phase 3", Group: "ui"},
	}

	tests := []struct {
		name      string
		style     string
		phases    []change.Phase
		initial   int
		setTo     int
		wantTeams int
		wantRes   int
	}{
		{
			name:      "capped by widest group",
			style:     StyleOrchestrated,
			phases:    grouped,
			initial:   5,
			setTo:     4,
			wantTeams: 2,
			wantRes:   2,
		},
		{
			name:      "minimum is 1",
			style:     StyleOrchestrated,
			phases:    grouped,
			initial:   0,
			setTo:     0,
			wantTeams: 1,
			wantRes:   1,
		},
		{
			name:      "uncapped when no group",
			style:     StyleOrchestrated,
			phases:    testDraftPhases(),
			initial:   3,
			setTo:     3,
			wantTeams: 3,
			wantRes:   3,
		},
		{
			name:      "single session result returns 0 teams",
			style:     StyleSingle,
			phases:    grouped,
			initial:   2,
			setTo:     2,
			wantTeams: 2,
			wantRes:   0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			choice := StartChoice{
				Style: tc.style,
				Roles: Roles{Worker: Role{Harness: "claude"}, MaxRounds: 2},
				Teams: tc.initial,
			}
			d := NewDraft(choice, tc.phases)
			d.SetTeams(tc.setTo)
			assert.Equal(t, tc.wantTeams, d.Teams())
			res, err := d.Result(1)
			require.NoError(t, err)
			assert.Equal(t, tc.wantRes, res.Teams)
		})
	}
}

func TestDraftResultValidation(t *testing.T) {
	t.Parallel()

	validWorker := Role{Harness: "claude", Model: "w"}
	dupRev := Role{Harness: "claude", Model: "dup"}

	tests := []struct {
		name    string
		setup   func() Draft
		current int
		wantErr string
	}{
		{
			name: "duplicate reviewer in phase roster",
			setup: func() Draft {
				d := NewDraft(StartChoice{
					Style: StyleOrchestrated,
					Roles: Roles{Worker: validWorker, MaxRounds: 2},
				}, testDraftPhases())
				l := d.Lineup(1).ForPhase(1, "Phase 1: Storage")
				l.Reviewers = []Role{dupRev, dupRev}
				d.SetPhase(l)
				return d
			},
			current: 1,
			wantErr: "phase 1:",
		},
		{
			name: "zero max rounds fails validation",
			setup: func() Draft {
				return NewDraft(StartChoice{
					Style: StyleOrchestrated,
					Roles: Roles{Worker: validWorker, MaxRounds: 0},
				}, []change.Phase{{Number: 1, Name: "Only"}})
			},
			current: 1,
			wantErr: "implement.max_rounds must be at least 1",
		},
		{
			name: "final gate validation error has final gate prefix",
			setup: func() Draft {
				d := NewDraft(StartChoice{
					Style: StyleOrchestrated,
					Roles: Roles{Worker: validWorker, MaxRounds: 2},
					Final: &FinalLineup{Worker: validWorker, Reviewers: []Role{dupRev}, MaxRounds: 2},
				}, testDraftPhases())
				d.SetFinal(validWorker, []Role{dupRev, dupRev}, true)
				return d
			},
			current: 1,
			wantErr: "final gate:",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := tc.setup()
			_, err := d.Result(tc.current)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}

func TestResumeDraftGateAndEdits(t *testing.T) {
	t.Parallel()

	workerA := Role{Harness: "claude", Model: "a"}
	workerB := Role{Harness: "claude", Model: "b"}
	workerC := Role{Harness: "opencode", Model: "c"}
	revA := Role{Harness: "claude", Model: "rev-a"}
	revB := Role{Harness: "opencode", Model: "rev-b"}
	runWorker := Role{Harness: "opencode", Model: "run-w"}
	runRev := Role{Harness: "claude", Model: "run-r"}
	pinnedWorker := Role{Harness: "claude", Model: "pinned-w"}
	pinnedRev := Role{Harness: "opencode", Model: "pinned-r"}

	taskPhases := []change.Phase{
		{Number: 1, Name: "Phase 1: Storage", Tasks: []change.Task{{Text: "t1", Line: 1}}},
		{Number: 2, Name: "Phase 2: API", Tasks: []change.Task{{Text: "t2", Line: 2}}},
		{Number: 3, Name: "Phase 3: Empty"},
	}

	baseRoster := []PhaseLineup{
		{
			Phase:     1,
			PhaseName: "Phase 1: Storage",
			Worker:    workerA,
			Reviewers: []Role{revA},
			Cadence:   config.CadencePhase,
			Profile:   "quick",
		},
		{
			Phase:     2,
			PhaseName: "Phase 2: API",
			Worker:    workerB,
			Reviewers: []Role{revB},
			Cadence:   config.CadenceChange,
			Profile:   "careful",
		},
		{
			Phase:     3,
			PhaseName: "Phase 3: Empty",
			Worker:    workerC,
			Reviewers: []Role{revA},
			Cadence:   config.CadenceChange,
		},
	}

	tests := []struct {
		name            string
		plan            ResumePlan
		phases          []change.Phase
		act             func(d *Draft)
		wantPlanning    bool
		wantFinalWorker Role
		wantFinalRevs   []Role
		wantFinalFrom   string
		wantFinalRounds int
		wantResultRoles Role
	}{
		{
			name: "saved gate stays as saved across SetPhase",
			plan: ResumePlan{
				RunID:       "run-1",
				Roles:       baseRoster[0].Roles(3),
				Roster:      baseRoster[:2],
				Final:       &FinalLineup{Worker: pinnedWorker, Reviewers: []Role{revA}, MaxRounds: 4},
				FinalVerify: config.VerifyConfig{Checks: []config.CheckConfig{{Name: "test", Run: "go test ./..."}}},
				Teams:       2,
			},
			phases: taskPhases[:2],
			act: func(d *Draft) {
				d.SetPhase(PhaseLineup{
					Phase:     2,
					PhaseName: "Phase 2: API",
					Worker:    runWorker,
					Reviewers: []Role{runRev},
					Cadence:   config.CadenceTask,
				})
			},
			wantPlanning:    true,
			wantFinalWorker: pinnedWorker,
			wantFinalRevs:   []Role{revA},
			wantFinalRounds: 4,
			wantResultRoles: workerA,
		},
		{
			name: "following gate inherits from last phase with tasks on SetAll",
			plan: ResumePlan{
				RunID:  "run-2",
				Roles:  baseRoster[0].Roles(3),
				Roster: baseRoster,
				Final: &FinalLineup{
					Worker:        workerB, // matches phase 2 (last with tasks), not phase 3
					Reviewers:     []Role{revB},
					MaxRounds:     3,
					ReviewersFrom: FinalReviewersFromRun,
				},
				Teams: 1,
			},
			phases: taskPhases,
			act: func(d *Draft) {
				d.SetAll(Roles{Worker: runWorker, Reviewers: []Role{runRev}})
			},
			wantPlanning:    true,
			wantFinalWorker: runWorker,
			wantFinalRevs:   []Role{runRev},
			wantFinalFrom:   FinalReviewersFromRun,
			wantFinalRounds: 3,
			wantResultRoles: runWorker,
		},
		{
			name: "worker matching empty trailing phase does not follow SetAll",
			plan: ResumePlan{
				RunID:  "run-3",
				Roles:  baseRoster[0].Roles(3),
				Roster: baseRoster,
				Final: &FinalLineup{
					Worker:        workerC, // matches phase 3 (no tasks), not phase 2
					Reviewers:     []Role{revB},
					MaxRounds:     3,
					ReviewersFrom: FinalReviewersFromRun,
				},
				Teams: 1,
			},
			phases: taskPhases,
			act: func(d *Draft) {
				d.SetAll(Roles{Worker: runWorker, Reviewers: []Role{runRev}})
			},
			wantPlanning:    true,
			wantFinalWorker: workerC,
			wantFinalRevs:   []Role{runRev},
			wantFinalFrom:   FinalReviewersFromRun,
			wantFinalRounds: 3,
			wantResultRoles: runWorker,
		},
		{
			name: "pinned gate survives SetAll",
			plan: ResumePlan{
				RunID:  "run-4",
				Roles:  baseRoster[0].Roles(3),
				Roster: baseRoster[:2],
				Final: &FinalLineup{
					Worker:        pinnedWorker,
					Reviewers:     []Role{pinnedRev},
					MaxRounds:     4,
					ReviewersFrom: FinalReviewersFromFinal,
				},
				Teams: 1,
			},
			phases: taskPhases[:2],
			act: func(d *Draft) {
				d.SetAll(Roles{Worker: runWorker, Reviewers: []Role{runRev}})
			},
			wantPlanning:    true,
			wantFinalWorker: pinnedWorker,
			wantFinalRevs:   []Role{pinnedRev},
			wantFinalFrom:   FinalReviewersFromFinal,
			wantFinalRounds: 4,
			wantResultRoles: runWorker,
		},
		{
			name: "SetFinal pins a previously following gate",
			plan: ResumePlan{
				RunID:  "run-5",
				Roles:  baseRoster[0].Roles(3),
				Roster: baseRoster[:2],
				Final: &FinalLineup{
					Worker:        workerB,
					Reviewers:     []Role{revB},
					MaxRounds:     3,
					ReviewersFrom: FinalReviewersFromRun,
				},
				Teams: 1,
			},
			phases: taskPhases[:2],
			act: func(d *Draft) {
				d.SetFinal(pinnedWorker, []Role{pinnedRev}, true)
				d.SetAll(Roles{Worker: runWorker, Reviewers: []Role{runRev}})
			},
			wantPlanning:    true,
			wantFinalWorker: pinnedWorker,
			wantFinalRevs:   []Role{pinnedRev},
			wantFinalFrom:   FinalReviewersFromFinal,
			wantFinalRounds: 3,
			wantResultRoles: runWorker,
		},
		{
			name: "legacy resume without roster keeps planning off",
			plan: ResumePlan{
				RunID: "run-6",
				Roles: Roles{Worker: workerA, Reviewers: []Role{revA}, MaxRounds: 2},
				Final: &FinalLineup{Worker: workerA, Reviewers: []Role{revA}, MaxRounds: 2},
				Teams: 1,
			},
			phases: taskPhases[:2],
			act: func(d *Draft) {
				d.SetAll(Roles{Worker: runWorker, Reviewers: []Role{runRev}})
			},
			wantPlanning:    false,
			wantFinalWorker: runWorker,
			wantFinalRevs:   []Role{runRev},
			wantFinalFrom:   FinalReviewersFromRun,
			wantFinalRounds: 2,
			wantResultRoles: runWorker,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := ResumeDraft(tc.plan, tc.phases)
			assert.Equal(t, tc.wantPlanning, d.Planning())
			if tc.act != nil {
				tc.act(&d)
			}
			res, err := d.Result(1)
			require.NoError(t, err)
			require.NotNil(t, res.Plan)
			assert.Equal(t, tc.plan.RunID, res.Plan.RunID)
			assert.Equal(t, tc.wantResultRoles, res.Roles.Worker)
			assert.Equal(t, tc.wantResultRoles, res.Plan.Roles.Worker)
			require.NotNil(t, res.Final)
			assert.Equal(t, tc.wantFinalWorker, res.Final.Worker)
			assert.Equal(t, tc.wantFinalRevs, res.Final.Reviewers)
			assert.Equal(t, tc.wantFinalFrom, res.Final.ReviewersFrom)
			assert.Equal(t, tc.wantFinalRounds, res.Final.MaxRounds)
			assert.Equal(t, res.Final, res.Plan.Final)
		})
	}
}

func TestDraftSyncPhasePreservesProfile(t *testing.T) {
	t.Parallel()
	phases := []change.Phase{{Number: 1, Name: "Core"}, {Number: 2, Name: "Tests"}}
	orig := Role{Harness: "claude", Model: "sonnet"}
	norm := Role{Harness: "codex", Model: "o3"}
	rev := Role{Harness: "claude", Model: "opus"}
	d := NewDraft(StartChoice{
		Style: StyleOrchestrated,
		Roles: Roles{Worker: orig, Reviewers: []Role{rev}, Cadence: config.CadencePhase, MaxRounds: 2},
		Roster: []PhaseLineup{
			{
				Phase:     1,
				PhaseName: "Core",
				Profile:   "fast",
				Worker:    orig,
				Reviewers: []Role{rev},
				Cadence:   config.CadencePhase,
			},
			{
				Phase:     2,
				PhaseName: "Tests",
				Profile:   "deep",
				Worker:    orig,
				Reviewers: []Role{rev},
				Cadence:   config.CadencePhase,
			},
		},
	}, phases)

	d.SyncPhase(
		PhaseLineup{Phase: 1, PhaseName: "Core", Worker: norm, Reviewers: []Role{rev}, Cadence: config.CadencePhase},
	)
	res, err := d.Result(1)
	require.NoError(t, err)
	require.Len(t, res.Roster, 2)
	assert.Equal(t, norm, res.Roster[0].Worker)
	assert.Equal(t, "fast", res.Roster[0].Profile)
}

func TestDraftRunEditSavesEditedPair(t *testing.T) {
	t.Parallel()

	pair := &PairRecord{
		Name:      "deep",
		Worker:    Role{Harness: "claude", Model: "pair-worker"},
		Reviewers: []Role{{Harness: "codex", Model: "pair-reviewer"}},
		Rating:    "high",
		Source:    PairSourceConfig,
	}
	d := NewDraft(StartChoice{
		Style: StyleOrchestrated,
		Label: "by rating",
		Roles: Roles{
			Worker:    pair.Worker,
			Reviewers: pair.Reviewers,
			MaxRounds: 2,
			Cadence:   config.CadenceChange,
		},
		Pair: pair,
	}, testDraftPhases())

	got, err := d.Result(1)
	require.NoError(t, err)
	require.NotNil(t, got.Pair)
	assert.Equal(t, pair.Name, got.Pair.Name)
	assert.Equal(t, pair.Source, got.Pair.Source)

	// A single-phase edit leaves the pair record alone.
	phase := d.Lineup(1).ForPhase(1, "Phase 1: Storage")
	phase.Worker = Role{Harness: "claude", Model: "single-phase"}
	d.SetPhase(phase)
	got, err = d.Result(1)
	require.NoError(t, err)
	require.NotNil(t, got.Pair)
	assert.Equal(t, "deep", got.Pair.Name)
	assert.Equal(t, PairSourceConfig, got.Pair.Source)

	// A run-wide edit replaces the pair with the edited lineup.
	edited := Role{Harness: "opencode", Model: "edited-worker"}
	reviewer := Role{Harness: "claude", Model: "edited-reviewer"}
	d.SetAll(Roles{Worker: edited, Reviewers: []Role{reviewer}})
	got, err = d.Result(1)
	require.NoError(t, err)
	require.NotNil(t, got.Pair)
	assert.Empty(t, got.Pair.Name)
	assert.Equal(t, edited, got.Pair.Worker)
	assert.Equal(t, []Role{reviewer}, got.Pair.Reviewers)
	assert.Equal(t, "high", got.Pair.Rating, "the resolved rating stays for history")
	assert.Equal(t, PairSourceEdited, got.Pair.Source)
}

func TestDraftRunEditKeepsPairRatingFromPlainOrchestrated(t *testing.T) {
	t.Parallel()

	cfg := config.Config{
		DefaultHarness: "claude",
		Implement: config.ImplementConfig{
			Style:         config.StyleOrchestrated,
			Worker:        "claude@plain-worker",
			Reviewers:     []string{"claude@plain-reviewer"},
			ReviewCadence: config.CadenceChange,
			MaxRounds:     2,
		},
	}
	brief := &implement.Brief{
		Ratings: change.Ratings{Complexity: change.LevelHigh, Risk: change.LevelLow},
		Phases:  testDraftPhases(),
	}
	plan, err := PlanStart(StartInput{Config: cfg, Brief: brief})
	require.NoError(t, err)

	def := plan.Default()
	require.Nil(t, def.Pair, "no pair resolves, so the run starts from the plain roles")
	require.Equal(t, "high", def.PairRating)

	d := NewDraft(def, testDraftPhases())
	d.SetAll(Roles{
		Worker:    Role{Harness: "opencode", Model: "edited-worker"},
		Reviewers: []Role{{Harness: "codex", Model: "edited-reviewer"}},
	})
	got, err := d.Result(1)
	require.NoError(t, err)
	require.NotNil(t, got.Pair)
	assert.Equal(t, "high", got.Pair.Rating, "history needs the rating to offer the edit again")
	assert.Equal(t, PairSourceEdited, got.Pair.Source)
}

func TestDraftSetMaxRoundsAndFinalMaxRounds(t *testing.T) {
	t.Parallel()

	worker := Role{Harness: "claude", Model: "w"}
	reviewer := Role{Harness: "claude", Model: "r"}
	choice := StartChoice{
		Style: StyleOrchestrated,
		Roles: Roles{Worker: worker, Reviewers: []Role{reviewer}, MaxRounds: 3},
		Final: &FinalLineup{Worker: worker, Reviewers: []Role{reviewer}, MaxRounds: 3},
	}

	d := NewDraft(choice, testDraftPhases())
	d.SetMaxRounds(5)
	assert.Equal(t, 5, d.MaxRounds())
	assert.Equal(t, 5, d.FinalMaxRounds(), "final gate tracks run rounds when not separately set")

	d.SetFinalMaxRounds(7)
	assert.Equal(t, 7, d.FinalMaxRounds())
	d.SetMaxRounds(4)
	assert.Equal(t, 7, d.FinalMaxRounds(), "explicit final gate rounds survive run-wide round edits")

	got, err := d.Result(1)
	require.NoError(t, err)
	assert.Equal(t, 4, got.Roles.MaxRounds)
	require.NotNil(t, got.Final)
	assert.Equal(t, 7, got.Final.MaxRounds)
}
