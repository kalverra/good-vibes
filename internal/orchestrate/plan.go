package orchestrate

import (
	"maps"
	"time"

	"github.com/kalverra/good-vibes/internal/change"
)

// planFor builds the display plan from a parsed TODO and the totals saved on
// completed task checkpoints. Lane checkpoints mark tasks a parallel group has
// approved but not yet landed in the run design.
func planFor(todo *change.Todo, checkpoints []Checkpoint, lanes map[int]Checkpoint) []PlanPhase {
	if todo == nil {
		return nil
	}
	saved := make(map[int]Checkpoint, len(checkpoints)+len(lanes))
	for _, checkpoint := range checkpoints {
		saved[checkpoint.Task] = checkpoint
	}
	maps.Copy(saved, lanes)
	plan := make([]PlanPhase, 0, len(todo.Phases))
	global := 0
	for _, phase := range todo.Phases {
		planned := PlanPhase{
			Number: phase.Number,
			Name:   phase.Name,
			Tasks:  make([]PlanTask, 0, len(phase.Tasks)),
		}
		for _, task := range phase.Tasks {
			global++
			_, laneDone := lanes[global]
			item := PlanTask{Text: task.Text, Done: task.Done || laneDone}
			if checkpoint, ok := saved[global]; ok && checkpoint.Phase == phase.Number {
				item.Duration = time.Duration(checkpoint.Usage.DurationMS) * time.Millisecond
				item.CostUSD = checkpoint.Usage.CostUSD
				item.HasCost = checkpoint.Usage.HasCost
			}
			planned.Tasks = append(planned.Tasks, item)
		}
		plan = append(plan, planned)
	}
	return plan
}

// planPhaseName returns a phase's display name from the plan, or "" when the
// plan does not hold the phase yet.
func planPhaseName(plan []PlanPhase, number int) string {
	if number == 0 {
		return ""
	}
	for _, phase := range plan {
		if phase.Number == number {
			return displayPhaseName(change.Phase{Number: phase.Number, Name: phase.Name})
		}
	}
	return ""
}

// setPlan refreshes the plan attached to events.
func (r *runner) setPlan(todo *change.Todo) {
	r.mu.Lock()
	lanes := r.run.LaneApproved()
	r.mu.Unlock()
	plan := planFor(todo, r.run.Checkpoints, lanes)
	r.eventMu.Lock()
	r.plan = plan
	r.eventMu.Unlock()
}

// refreshPlan re-reads the design and updates the plan. A design that no
// longer parses leaves the previous plan in place; the loop reports the parse
// error on its own.
func (r *runner) refreshPlan(body string) {
	todo, err := change.ParseTodo(body)
	if err != nil {
		return
	}
	r.setPlan(todo)
}

// refreshPlan updates the display plan after the lane changed its design. A
// group lane's design holds only its own ticks, so the plan comes from the run
// design plus every unlanded lane's approved tasks.
func (l *lane) refreshPlan(body string) {
	if !l.groupLane() {
		l.r.refreshPlan(body)
		return
	}
	design, _, err := l.r.lane().readDesign()
	if err != nil {
		return
	}
	l.r.refreshPlan(design.Body)
}
