package orchestrate

import (
	"time"

	"github.com/kalverra/good-vibes/internal/harness"
)

// beginTask starts the clock for one task and clears its spend. A retry round
// keeps the same clock.
func (r *runner) beginTask() {
	r.taskMu.Lock()
	defer r.taskMu.Unlock()
	r.taskStarted = r.opts.Now()
	r.taskCost = 0
	r.taskHasCost = false
}

// addTaskUsage adds one harness spend delta to the active task. Handoff turns
// and late reviewer output land after the task is cleared, so they do not
// count toward a task.
func (r *runner) addTaskUsage(usage harness.Usage) {
	r.taskMu.Lock()
	defer r.taskMu.Unlock()
	if r.taskStarted.IsZero() || !usage.HasCost {
		return
	}
	r.taskCost += usage.CostUSD
	r.taskHasCost = true
}

// taskTotals returns the active task's elapsed time and spend.
func (r *runner) taskTotals() (time.Duration, float64, bool) {
	r.taskMu.Lock()
	defer r.taskMu.Unlock()
	var duration time.Duration
	if !r.taskStarted.IsZero() {
		duration = max(r.opts.Now().Sub(r.taskStarted), 0)
	}
	return duration, r.taskCost, r.taskHasCost
}

// clearTask forgets the active task after approval.
func (r *runner) clearTask() {
	r.taskMu.Lock()
	defer r.taskMu.Unlock()
	r.taskStarted = time.Time{}
	r.taskCost = 0
	r.taskHasCost = false
}
