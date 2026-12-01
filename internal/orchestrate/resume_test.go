package orchestrate_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// resumeTodo builds a TODO with one task in each phase.
func resumeTodo(t *testing.T, phases int) *change.Todo {
	t.Helper()
	var b strings.Builder
	b.WriteString("## TODO\n\n")
	for i := 1; i <= phases; i++ {
		fmt.Fprintf(&b, "### Phase %d: P%d\n\n- [ ] task %d\n\n", i, i, i)
	}
	todo, err := change.ParseTodo(b.String())
	require.NoError(t, err)
	return todo
}

func savedRoles() orchestrate.Roles {
	return orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Model: "saved-worker"},
		Reviewers: []orchestrate.Role{{Harness: "claude", Model: "saved-reviewer"}},
		MaxRounds: 3,
	}
}

func resumeRunFixtures() *orchestrate.Run {
	return &orchestrate.Run{
		ID:     "run-1",
		Slug:   "rate-limit-api",
		Phase:  1,
		Roles:  new(savedRoles()),
		Status: orchestrate.Stopped,
	}
}

func TestPlanResumeKeepsSavedRoles(t *testing.T) {
	t.Parallel()
	run := resumeRunFixtures()

	plan, err := orchestrate.PlanResume(orchestrate.ResumeInput{Run: run, Config: baseConfig(t)})
	require.NoError(t, err)

	assert.Equal(t, savedRoles(), plan.Roles)
	assert.Equal(t, "run-1", plan.RunID)
}

func TestPlanResumeFallsBackWhenSavedWorkerHasNoHarness(t *testing.T) {
	t.Parallel()
	run := resumeRunFixtures()
	run.Roles = new(orchestrate.Roles{Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}}})
	cfg := baseConfig(t)

	plan, err := orchestrate.PlanResume(orchestrate.ResumeInput{Run: run, Config: cfg})
	require.NoError(t, err)

	assert.Equal(t, orchestrate.Role{Harness: "claude", Tier: "mid"}, plan.Roles.Worker)
	assert.Equal(t, cfg.Implement.MaxRounds, plan.Roles.MaxRounds)
}

func TestPlanResumeTakesConfigBudgetWhenSavedBudgetIsLow(t *testing.T) {
	t.Parallel()
	run := resumeRunFixtures()
	run.Roles = new(orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Model: "saved-worker"},
		MaxRounds: 0,
	})
	cfg := baseConfig(t)
	cfg.Implement.MaxRounds = 5

	plan, err := orchestrate.PlanResume(orchestrate.ResumeInput{Run: run, Config: cfg})
	require.NoError(t, err)

	assert.Equal(t, "saved-worker", plan.Roles.Worker.Model)
	assert.Equal(t, 5, plan.Roles.MaxRounds)
}

func TestPlanResumeCurrentPhaseRosterEntryWins(t *testing.T) {
	t.Parallel()
	run := resumeRunFixtures()
	run.Roster = []orchestrate.PhaseLineup{
		{
			Phase:     1,
			PhaseName: "Storage",
			Worker:    orchestrate.Role{Harness: "opencode", Model: "phase-one"},
			Reviewers: []orchestrate.Role{{Harness: "opencode", Model: "phase-one-review"}},
		},
	}

	plan, err := orchestrate.PlanResume(orchestrate.ResumeInput{Run: run, Config: baseConfig(t)})
	require.NoError(t, err)

	assert.Equal(t, "phase-one", plan.Roles.Worker.Model)
	assert.Equal(t, []orchestrate.Role{{Harness: "opencode", Model: "phase-one-review"}}, plan.Roles.Reviewers)
	assert.Equal(t, 3, plan.Roles.MaxRounds, "the phase lineup keeps the run budget")
}

func TestPlanResumeKeepsSavedRolesWithoutRosterEntry(t *testing.T) {
	t.Parallel()
	run := resumeRunFixtures()
	run.Roster = []orchestrate.PhaseLineup{
		{Phase: 2, PhaseName: "API", Worker: orchestrate.Role{Harness: "opencode", Model: "phase-two"}},
	}

	plan, err := orchestrate.PlanResume(orchestrate.ResumeInput{Run: run, Config: baseConfig(t)})
	require.NoError(t, err)

	assert.Equal(t, savedRoles(), plan.Roles)
}

func TestPlanResumeTeamsPrecedence(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		flag   int
		saved  int
		config int
		want   int
	}{
		{name: "flag wins", flag: 2, saved: 3, config: 4, want: 2},
		{name: "saved beats config", saved: 3, config: 4, want: 3},
		{name: "config when nothing is saved", config: 4, want: 4},
		{name: "at least one", want: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			run := resumeRunFixtures()
			run.Settings.Teams = tt.saved
			cfg := baseConfig(t)
			cfg.Implement.Teams = tt.config

			plan, err := orchestrate.PlanResume(orchestrate.ResumeInput{
				Run: run, Config: cfg, Teams: tt.flag,
			})
			require.NoError(t, err)

			assert.Equal(t, tt.want, plan.Teams)
		})
	}
}

func TestPlanResumeKeepsSavedFinalLineup(t *testing.T) {
	t.Parallel()
	run := resumeRunFixtures()
	saved := orchestrate.FinalLineup{
		Worker:    orchestrate.Role{Harness: "claude", Model: "saved-final"},
		Reviewers: []orchestrate.Role{{Harness: "opencode", Model: "saved-final-review"}},
		MaxRounds: 2,
	}
	run.Final = &saved
	cfg := baseConfig(t)
	cfg.Implement.Final.Worker = "opencode@config-final"
	cfg.Implement.Final.Reviewers = []string{"opencode:top"}
	cfg.Implement.Final.Verify = config.VerifyConfig{Checks: []config.CheckConfig{{Name: "test", Run: "go test ./..."}}}

	plan, err := orchestrate.PlanResume(orchestrate.ResumeInput{Run: run, Config: cfg})
	require.NoError(t, err)

	require.NotNil(t, plan.Final)
	assert.Equal(t, saved, *plan.Final)
}

func TestPlanResumeInheritsLastTaskPhaseWorker(t *testing.T) {
	t.Parallel()
	run := resumeRunFixtures()
	run.Roster = []orchestrate.PhaseLineup{
		{Phase: 1, PhaseName: "Storage", Worker: orchestrate.Role{Harness: "claude", Model: "phase-one"}},
		{Phase: 2, PhaseName: "API", Worker: orchestrate.Role{Harness: "opencode", Model: "phase-two"}},
	}
	cfg := baseConfig(t)
	cfg.Implement.Final.Reviewers = []string{"claude:top"}

	plan, err := orchestrate.PlanResume(orchestrate.ResumeInput{
		Run: run, Config: cfg, Todo: resumeTodo(t, 2),
	})
	require.NoError(t, err)

	require.NotNil(t, plan.Final)
	assert.Equal(t, "phase-two", plan.Final.Worker.Model,
		"an older run inherits the last phase's worker, not the stopped phase's")
}

func TestPlanResumeMissingTodoFallsBackToPlanRoles(t *testing.T) {
	t.Parallel()
	run := resumeRunFixtures()
	run.Roster = []orchestrate.PhaseLineup{
		{Phase: 2, PhaseName: "API", Worker: orchestrate.Role{Harness: "opencode", Model: "phase-two"}},
	}
	cfg := baseConfig(t)
	cfg.Implement.Final.Reviewers = []string{"claude:top"}

	plan, err := orchestrate.PlanResume(orchestrate.ResumeInput{Run: run, Config: cfg})
	require.NoError(t, err)

	require.NotNil(t, plan.Final)
	assert.Equal(t, "saved-worker", plan.Final.Worker.Model)
}

func TestPlanResumeSavedVerifyBeatsConfig(t *testing.T) {
	t.Parallel()
	run := resumeRunFixtures()
	saved := config.VerifyConfig{Checks: []config.CheckConfig{{Name: "saved", Run: "go test ./..."}}}
	run.Settings.ReviewerSession = "phase"
	run.Settings.FinalVerify = saved
	cfg := baseConfig(t)
	cfg.Implement.Final.Verify = config.VerifyConfig{
		Checks: []config.CheckConfig{{Name: "config", Run: "go vet ./..."}},
	}

	plan, err := orchestrate.PlanResume(orchestrate.ResumeInput{Run: run, Config: cfg})
	require.NoError(t, err)

	assert.Equal(t, saved, plan.FinalVerify)
}

func TestPlanResumeOldRunReadsConfigVerify(t *testing.T) {
	t.Parallel()
	run := resumeRunFixtures()
	cfg := baseConfig(t)
	cfg.Implement.Final.Verify = config.VerifyConfig{
		Checks: []config.CheckConfig{{Name: "config", Run: "go vet ./..."}},
	}

	plan, err := orchestrate.PlanResume(orchestrate.ResumeInput{Run: run, Config: cfg})
	require.NoError(t, err)

	assert.Equal(t, cfg.Implement.Final.Verify, plan.FinalVerify)
}

func TestPlanResumeGateOffWithoutVerifyOrReviewers(t *testing.T) {
	t.Parallel()
	run := resumeRunFixtures()
	cfg := baseConfig(t)
	cfg.Implement.ReviewCadence = config.CadencePhase
	cfg.Implement.Final.Verify = config.VerifyConfig{}
	cfg.Implement.Final.Reviewers = nil

	plan, err := orchestrate.PlanResume(orchestrate.ResumeInput{Run: run, Config: cfg})
	require.NoError(t, err)

	assert.Nil(t, plan.Final)
}

func TestPlanResumeChangeCadenceFallsBackToRunReviewers(t *testing.T) {
	t.Parallel()
	run := resumeRunFixtures()
	cfg := baseConfig(t)
	cfg.Implement.ReviewCadence = config.CadenceChange
	cfg.Implement.Final.Verify = config.VerifyConfig{}
	cfg.Implement.Final.Reviewers = nil

	plan, err := orchestrate.PlanResume(orchestrate.ResumeInput{Run: run, Config: cfg})
	require.NoError(t, err)

	require.NotNil(t, plan.Final)
	assert.Equal(t, "run", plan.Final.ReviewersFrom)
	assert.Equal(t, []orchestrate.Role{{Harness: "claude", Tier: "top"}}, plan.Final.Reviewers)
}

func TestPlanResumeConfigFinalWorkerOverridesInheritance(t *testing.T) {
	t.Parallel()
	run := resumeRunFixtures()
	cfg := baseConfig(t)
	cfg.Implement.Final.Worker = "opencode@config-final"
	cfg.Implement.Final.Reviewers = []string{"claude:top"}

	plan, err := orchestrate.PlanResume(orchestrate.ResumeInput{
		Run: run, Config: cfg, Todo: resumeTodo(t, 1),
	})
	require.NoError(t, err)

	require.NotNil(t, plan.Final)
	assert.Equal(t, orchestrate.Role{Harness: "opencode", Model: "config-final"}, plan.Final.Worker)
}

func TestRunPosition(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		run  *orchestrate.Run
		want orchestrate.ResumePosition
	}{
		{
			name: "nil run",
			want: orchestrate.ResumePosition{},
		},
		{
			name: "final gate stage and round",
			run: &orchestrate.Run{
				Phase: 2, Task: 3, Round: 1,
				Gate: &orchestrate.GateState{Stage: orchestrate.GateStageFix, Round: 3},
			},
			want: orchestrate.ResumePosition{
				Stage:     orchestrate.ResumeStageFinalGate,
				Round:     3,
				GateStage: orchestrate.GateStageFix,
			},
		},
		{
			name: "final gate with no stage is pending",
			run: &orchestrate.Run{
				Gate: &orchestrate.GateState{Round: 1},
			},
			want: orchestrate.ResumePosition{
				Stage:     orchestrate.ResumeStageFinalGate,
				Round:     1,
				GateStage: "pending",
			},
		},
		{
			name: "integration beats an approved gate",
			run: &orchestrate.Run{
				Phase: 3, Task: 4, Round: 2,
				Gate:  &orchestrate.GateState{Stage: orchestrate.GateStageApproved, Round: 5},
				Group: &orchestrate.GroupState{Name: "api", Round: 2, Integrating: true},
			},
			want: orchestrate.ResumePosition{
				Stage: orchestrate.ResumeStageIntegration,
				Round: 2,
				Group: "api",
			},
		},
		{
			name: "landed group is a task",
			run: &orchestrate.Run{
				Phase: 3, Task: 4, Round: 2,
				Gate:  &orchestrate.GateState{Stage: orchestrate.GateStageApproved, Round: 5},
				Group: &orchestrate.GroupState{Name: "api", Round: 2},
			},
			want: orchestrate.ResumePosition{Round: 2},
		},
		{
			name: "task uses the run round",
			run: &orchestrate.Run{
				Phase: 4, Task: 5, Round: 2,
			},
			want: orchestrate.ResumePosition{Round: 2},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, tt.run.Position())
		})
	}
}

func TestStoreResumable(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store := orchestrate.NewStore(dir)

	_, err := store.Resumable("rate-limit-api", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "has no run to resume")

	run, err := store.New("rate-limit-api", "careful", time.Now())
	require.NoError(t, err)
	_, err = store.Resumable("rate-limit-api", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "has no worktree")

	run.Worktree = dir
	require.NoError(t, store.Save(run))
	loaded, err := store.Resumable("rate-limit-api", run.ID)
	require.NoError(t, err)
	assert.Equal(t, run.ID, loaded.ID)

	loaded.Status = orchestrate.Done
	require.NoError(t, store.Save(loaded))
	_, err = store.Resumable("rate-limit-api", run.ID)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "is done")
}

func TestPlanResumeAppliesMaxRoundsOverride(t *testing.T) {
	t.Parallel()
	run := resumeRunFixtures()
	run.Final = &orchestrate.FinalLineup{
		Worker:    orchestrate.Role{Harness: "claude", Model: "saved-final"},
		Reviewers: []orchestrate.Role{{Harness: "opencode", Model: "saved-final-review"}},
		MaxRounds: 2,
	}
	cfg := baseConfig(t)
	cfg.Implement.MaxRounds = 5

	kept, err := orchestrate.PlanResume(orchestrate.ResumeInput{Run: run, Config: cfg})
	require.NoError(t, err)
	assert.Equal(t, 3, kept.Roles.MaxRounds, "unset override keeps saved Roles.MaxRounds")
	require.NotNil(t, kept.Final)
	assert.Equal(t, 2, kept.Final.MaxRounds, "unset override keeps saved Final.MaxRounds")

	overridden, err := orchestrate.PlanResume(orchestrate.ResumeInput{
		Run:       run,
		Config:    cfg,
		MaxRounds: 4,
	})
	require.NoError(t, err)
	assert.Equal(t, 4, overridden.Roles.MaxRounds)
	require.NotNil(t, overridden.Final)
	assert.Equal(t, 4, overridden.Final.MaxRounds)

	// When Final is nil on the run, PlanFinal's result also gets MaxRounds.
	run.Final = nil
	plannedFinal, err := orchestrate.PlanResume(orchestrate.ResumeInput{
		Run:       run,
		Config:    cfg,
		MaxRounds: 6,
	})
	require.NoError(t, err)
	assert.Equal(t, 6, plannedFinal.Roles.MaxRounds)
	require.NotNil(t, plannedFinal.Final)
	assert.Equal(t, 6, plannedFinal.Final.MaxRounds)
}
