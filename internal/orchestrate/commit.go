package orchestrate

import (
	"errors"
	"fmt"
	"strings"

	"github.com/kalverra/good-vibes/internal/gitx"
)

// Commit groupings for replay.
const (
	PerTask   = "task"
	PerPhase  = "phase"
	PerSquash = "squash"
)

// CommitPlans turns a run's checkpoints into the commits a replay should write.
// The grouping is task (one per checkpoint), phase (one per phase, using the
// last tree), or squash (one commit with the final tree).
func CommitPlans(run *Run, per string) ([]gitx.CommitPlan, error) {
	if run == nil {
		return nil, errors.New("build commit plans: nil run")
	}
	if len(run.Checkpoints) == 0 {
		return nil, fmt.Errorf("run %s has no checkpoints", run.ID)
	}
	switch per {
	case PerTask:
		return taskPlans(run), nil
	case PerPhase:
		return phasePlans(run)
	case PerSquash:
		return squashPlans(run), nil
	default:
		return nil, fmt.Errorf(
			"unknown commit grouping %q: use %s, %s, or %s",
			per,
			PerTask,
			PerPhase,
			PerSquash,
		)
	}
}

// taskPlans writes one commit per approved task. The final gate checkpoint gets
// its own commit with a subject that names it.
func taskPlans(run *Run) []gitx.CommitPlan {
	plans := make([]gitx.CommitPlan, 0, len(run.Checkpoints))
	for _, checkpoint := range run.Checkpoints {
		message := fmt.Sprintf(
			"%s\n\nChange: %s\nPhase %d: %s\n",
			checkpoint.Message,
			run.Slug,
			checkpoint.Phase,
			checkpoint.PhaseName,
		)
		if checkpoint.Final {
			message = finalCommitMessage(run)
		}
		plans = append(plans, gitx.CommitPlan{
			Tree:    checkpoint.Tree,
			Date:    checkpoint.At,
			Message: message,
		})
	}
	return plans
}

// finalCommitMessage is the commit the final gate's checkpoint writes.
func finalCommitMessage(run *Run) string {
	return fmt.Sprintf("Final gate fixes for %s\n\nChange: %s\n", run.Slug, run.Slug)
}

// phasePlans writes one commit per phase, using that phase's last tree.
func phasePlans(run *Run) ([]gitx.CommitPlan, error) {
	var plans []gitx.CommitPlan
	phase := 0
	var tasks []string
	var tree string
	var name string
	var date string
	flush := func() {
		if phase == 0 {
			return
		}
		plans = append(plans, gitx.CommitPlan{
			Tree: tree,
			Date: date,
			Message: fmt.Sprintf(
				"Phase %d: %s\n\n%s\n\nChange: %s\n",
				phase,
				name,
				taskList(tasks),
				run.Slug,
			),
		})
	}
	for _, checkpoint := range run.Checkpoints {
		if checkpoint.Phase < phase {
			return nil, fmt.Errorf(
				"checkpoint %s is out of order: phase %d after phase %d",
				checkpoint.Name,
				checkpoint.Phase,
				phase,
			)
		}
		if checkpoint.Final {
			// The gate fix is not a task, so it gets its own commit instead
			// of folding into the last phase.
			flush()
			plans = append(plans, gitx.CommitPlan{
				Tree:    checkpoint.Tree,
				Date:    checkpoint.At,
				Message: finalCommitMessage(run),
			})
			phase = 0
			name = ""
			tasks = nil
			tree = ""
			date = ""
			continue
		}
		if checkpoint.Phase != phase {
			flush()
			phase = checkpoint.Phase
			name = checkpoint.PhaseName
			tasks = nil
		}
		tasks = append(tasks, checkpoint.Message)
		tree = checkpoint.Tree
		date = checkpoint.At
	}
	flush()
	return plans, nil
}

// squashPlans writes one commit for the whole run.
func squashPlans(run *Run) []gitx.CommitPlan {
	last := run.Checkpoints[len(run.Checkpoints)-1]
	var phases []string
	phase := 0
	var name string
	var tasks []string
	flush := func() {
		if phase == 0 {
			return
		}
		phases = append(phases, fmt.Sprintf("Phase %d: %s\n%s", phase, name, taskList(tasks)))
	}
	for _, checkpoint := range run.Checkpoints {
		if checkpoint.Phase != phase {
			flush()
			phase = checkpoint.Phase
			name = checkpoint.PhaseName
			tasks = nil
		}
		tasks = append(tasks, checkpoint.Message)
	}
	flush()
	return []gitx.CommitPlan{{
		Tree: last.Tree,
		Date: last.At,
		Message: fmt.Sprintf(
			"Complete %s\n\n%s\n\nChange: %s\n",
			run.Slug,
			strings.Join(phases, "\n\n"),
			run.Slug,
		),
	}}
}

// taskList renders task texts as a Markdown list.
func taskList(tasks []string) string {
	lines := make([]string, 0, len(tasks))
	for _, task := range tasks {
		lines = append(lines, "- "+task)
	}
	return strings.Join(lines, "\n")
}
