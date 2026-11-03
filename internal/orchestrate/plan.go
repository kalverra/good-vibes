package orchestrate

import (
	"time"

	"github.com/kalverra/good-vibes/internal/change"
)

// planFor builds the display plan from a parsed TODO and the totals saved on
// completed task checkpoints.
func planFor(todo *change.Todo, checkpoints []Checkpoint) []PlanPhase {
	if todo == nil {
		return nil
	}
	saved := make(map[int]Checkpoint, len(checkpoints))
	for _, checkpoint := range checkpoints {
		saved[checkpoint.Task] = checkpoint
	}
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
			item := PlanTask{Text: task.Text, Done: task.Done}
			if checkpoint, ok := saved[global]; ok && checkpoint.Phase == phase.Number {
				item.Duration = time.Duration(checkpoint.DurationMS) * time.Millisecond
				item.CostUSD = checkpoint.CostUSD
				item.HasCost = checkpoint.HasCost
			}
			planned.Tasks = append(planned.Tasks, item)
		}
		plan = append(plan, planned)
	}
	return plan
}

// setPlan refreshes the plan attached to events.
func (r *runner) setPlan(todo *change.Todo) {
	plan := planFor(todo, r.run.Checkpoints)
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
