package orchestrate

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
)

// Resume stages a Run.Position can report. A resume continues the stage it
// saved instead of repeating an earlier step.
const (
	ResumeStageFinalGate   = "final gate"
	ResumeStageIntegration = "integration"
)

// ResumePosition is where a run stopped. Stage is empty for a task, so the
// saved phase and task decide what to focus.
type ResumePosition struct {
	// Stage is "", ResumeStageFinalGate, or ResumeStageIntegration.
	Stage string
	// Round is the round of the stage that stopped, or the run's task round.
	Round int
	// GateStage is the gate's own stage, "pending" when empty.
	GateStage string
	// Group is the integrating group's name.
	Group string
}

// Position decodes the run fields that say where a resume picks up.
func (r *Run) Position() ResumePosition {
	if r == nil {
		return ResumePosition{}
	}
	if r.Gate != nil && r.Gate.Stage != GateStageApproved {
		gateStage := r.Gate.Stage
		if gateStage == "" {
			gateStage = "pending"
		}
		return ResumePosition{
			Stage:     ResumeStageFinalGate,
			Round:     r.Gate.Round,
			GateStage: gateStage,
		}
	}
	if r.Group != nil && r.Group.Integrating {
		return ResumePosition{
			Stage: ResumeStageIntegration,
			Round: r.Group.Round,
			Group: r.Group.Name,
		}
	}
	return ResumePosition{Round: r.Round}
}

// ResumePlan is what a resume runs. The preview shows it, the form edits it,
// and Start runs it as given.
type ResumePlan struct {
	RunID       string
	Roles       Roles
	Roster      []PhaseLineup
	Final       *FinalLineup
	FinalVerify config.VerifyConfig
	Teams       int
	// AcceptFindings approves a final gate that spent its round budget with
	// open findings, moving them to follow-ups without another review. It is a
	// resume-only choice, so it is not saved on the run.
	AcceptFindings bool
}

// ResumeInput is the saved run, the shell's config, the run's TODO, and the
// person's team and round overrides.
type ResumeInput struct {
	Run    *Run
	Config config.Config
	// Todo is the run's TODO, or nil when it cannot be read.
	Todo *change.Todo
	// Teams is the --teams value; zero when it was not set.
	Teams int
	// MaxRounds is the --max-rounds value; zero when it was not set.
	MaxRounds int
}

// PlanResume works out what a resume runs. It is pure: no disk and no clock.
func PlanResume(in ResumeInput) (ResumePlan, error) {
	if in.Run == nil {
		return ResumePlan{}, errors.New("resume plan needs a run")
	}
	cfg := in.Config
	policy := PolicyFor(in.Run, cfg)
	// The saved final verify is copied onto the planning config, while the role
	// rules still plan from config. The run-wide cadence goes to resumeRoles
	// and resumeFinal as an argument.
	cfg.Implement.Final.Verify = policy.FinalVerify.Clone()

	plan := ResumePlan{
		RunID:  in.Run.ID,
		Roster: CloneLineups(in.Run.Roster),
	}
	roles, err := resumeRoles(cfg, policy.Cadence, in.Run)
	if err != nil {
		return ResumePlan{}, err
	}
	if in.MaxRounds > 0 {
		roles.MaxRounds = in.MaxRounds
	}
	if err := roles.Validate(); err != nil {
		return ResumePlan{}, fmt.Errorf("resume roles: %w", err)
	}
	plan.Roles = roles

	teams := in.Teams
	if teams < 1 {
		teams = policy.Teams
	}
	plan.Teams = teams

	final, err := resumeFinal(cfg, policy.Cadence, in.Run, roles, plan.Roster, in.Todo)
	if err != nil {
		return ResumePlan{}, err
	}
	plan.FinalVerify = policy.FinalVerify.Clone()
	if final == nil ||
		(plan.FinalVerify.Empty() && len(final.Reviewers) == 0) {
		// No final verify and no final reviewers means the gate is off.
		plan.Final = nil
		return plan, nil
	}
	if in.MaxRounds > 0 {
		final.MaxRounds = in.MaxRounds
	}
	plan.Final = final
	return plan, nil
}

// resumeRoles picks the current phase's lineup. A saved worker with a harness
// keeps its agents; a roster entry for the current phase replaces them. cadence
// is the run's saved cadence, used when the lineup falls back to config.
func resumeRoles(cfg config.Config, cadence string, run *Run) (Roles, error) {
	var roles Roles
	saved := run.Roles != nil && run.Roles.Worker.Harness != ""
	if saved {
		roles = *run.Roles
		roles.Reviewers = append([]Role(nil), run.Roles.Reviewers...)
	}
	if !saved || roles.MaxRounds < 1 {
		resolved, err := ResolveRoles(cfg)
		if err != nil {
			return Roles{}, err
		}
		if !saved {
			roles = resolved
			roles.Cadence = cadence
		} else {
			roles.MaxRounds = resolved.MaxRounds
		}
	}
	if roles.MaxRounds < 1 {
		roles.MaxRounds = cfg.Implement.MaxRounds
	}
	if planned, ok := FindLineup(run.Roster, run.Phase); ok {
		roles = planned.Roles(roles.MaxRounds)
	}
	return roles, nil
}

// resumeFinal keeps a saved final lineup with a worker, or plans one from the
// last phase with tasks. The final worker inherits that phase's worker.
func resumeFinal(
	cfg config.Config,
	cadence string,
	run *Run,
	roles Roles,
	roster []PhaseLineup,
	todo *change.Todo,
) (*FinalLineup, error) {
	if run.Final != nil && run.Final.Worker.Harness != "" {
		final := run.Final.Clone()
		return &final, nil
	}
	last := roles
	if todo != nil {
		if phase, ok := lastPhaseWithTasks(todo); ok {
			if planned, ok := FindLineup(roster, phase.Number); ok {
				last = planned.Roles(roles.MaxRounds)
			}
		}
	}
	return PlanFinal(cfg, cadence, roster, last)
}

// Resumable returns the run a resume will continue. A named run id wins; an
// empty id takes the newest run.
func (s *Store) Resumable(slug, runID string) (*Run, error) {
	var run *Run
	var err error
	if runID != "" {
		run, err = s.Find(slug, runID)
	} else {
		run, err = s.Latest(slug)
	}
	if err != nil {
		if errors.Is(err, ErrNoRun) {
			return nil, fmt.Errorf("change %q has no run to resume", slug)
		}
		return nil, err
	}
	if run.Status == Done {
		return nil, fmt.Errorf("run %s for %q is done", run.ID, slug)
	}
	if run.Worktree == "" {
		return nil, fmt.Errorf("run %s has no worktree; it cannot resume", run.ID)
	}
	return run, nil
}

// Resume is the run a resume will continue, its plan, and where it stopped.
type Resume struct {
	Run      *Run
	Plan     ResumePlan
	Position ResumePosition
}

// LoadResume loads the run a resume will continue and computes its plan.
// Callers use this one function so the preview and the run agree.
func LoadResume(
	projectDir string,
	cfg config.Config,
	slug, runID string,
	teams, maxRounds int,
) (Resume, error) {
	runs := NewStore(projectDir)
	run, err := runs.Resumable(slug, runID)
	if err != nil {
		return Resume{}, err
	}
	todo := loadRunTodo(cfg, projectDir, run)
	plan, err := PlanResume(ResumeInput{
		Run:       run,
		Config:    cfg,
		Todo:      todo,
		Teams:     teams,
		MaxRounds: maxRounds,
	})
	if err != nil {
		return Resume{}, err
	}
	return Resume{Run: run, Plan: plan, Position: run.Position()}, nil
}

// loadRunTodo reads the run's design from its worktree, falling back to the
// main tree. A missing or unreadable TODO returns nil.
func loadRunTodo(cfg config.Config, projectDir string, run *Run) *change.Todo {
	dirs := make([]string, 0, 2)
	if run.Worktree != "" {
		dirs = append(dirs, run.Worktree)
	}
	if projectDir != "" && filepath.Clean(projectDir) != filepath.Clean(run.Worktree) {
		dirs = append(dirs, projectDir)
	}
	for _, dir := range dirs {
		ch, err := change.NewStore(cfg.ChangesDir(dir)).Get(run.Slug)
		if err != nil {
			continue
		}
		design, err := ch.LoadDesign()
		if err != nil {
			continue
		}
		todo, err := design.Todo()
		if err != nil || todo == nil {
			continue
		}
		return todo
	}
	return nil
}
