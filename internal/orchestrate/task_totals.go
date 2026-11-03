package orchestrate

import (
	"time"

	"github.com/kalverra/good-vibes/internal/harness"
)

// taskUsageTotals is one task's elapsed time, spend, and token use. USD cost
// and tokens are both optional, so a harness that reports only one still
// contributes what it knows.
type taskUsageTotals struct {
	duration        time.Duration
	costUSD         float64
	hasCost         bool
	inputTokens     int
	outputTokens    int
	cacheReadTokens int
}

// beginTask starts the clock for one task and clears its usage. A retry round
// keeps the same clock.
func (r *runner) beginTask() {
	r.taskMu.Lock()
	defer r.taskMu.Unlock()
	r.taskStarted = r.opts.Now()
	r.taskUsage = taskUsageTotals{}
}

// beginHandoff starts collecting usage for the end-of-phase worker turn. That
// turn runs after the last task is cleared, so it gets its own accumulator
// instead of counting toward a task.
func (r *runner) beginHandoff() {
	r.taskMu.Lock()
	defer r.taskMu.Unlock()
	r.handingOff = true
	r.handoffUsage = taskUsageTotals{}
}

// handoffTotals returns the end-of-phase worker turn's usage.
func (r *runner) handoffTotals() taskUsageTotals {
	r.taskMu.Lock()
	defer r.taskMu.Unlock()
	return r.handoffUsage
}

// clearHandoff stops collecting end-of-phase usage.
func (r *runner) clearHandoff() {
	r.taskMu.Lock()
	defer r.taskMu.Unlock()
	r.handingOff = false
	r.handoffUsage = taskUsageTotals{}
}

// addTaskUsage adds one harness usage delta to the active task or handoff
// window. Timer and token deltas accumulate independently: a harness without a
// USD cost still reports tokens. Late reviewer output after both windows close
// is dropped, so it never lands on a finished task.
func (r *runner) addTaskUsage(usage harness.Usage) {
	r.taskMu.Lock()
	defer r.taskMu.Unlock()
	switch {
	case r.handingOff:
		r.handoffUsage.add(usage)
	case !r.taskStarted.IsZero():
		r.taskUsage.add(usage)
	}
}

// add folds one harness usage delta into the totals.
func (t *taskUsageTotals) add(usage harness.Usage) {
	t.inputTokens += usage.InputTokens
	t.outputTokens += usage.OutputTokens
	t.cacheReadTokens += usage.CacheReadTokens
	if !usage.HasCost {
		return
	}
	t.costUSD += usage.CostUSD
	t.hasCost = true
}

// taskTotals returns the active task's elapsed time and usage.
func (r *runner) taskTotals() taskUsageTotals {
	r.taskMu.Lock()
	defer r.taskMu.Unlock()
	totals := r.taskUsage
	if !r.taskStarted.IsZero() {
		totals.duration = max(r.opts.Now().Sub(r.taskStarted), 0)
	}
	return totals
}

// clearTask forgets the active task after approval.
func (r *runner) clearTask() {
	r.taskMu.Lock()
	defer r.taskMu.Unlock()
	r.taskStarted = time.Time{}
	r.taskUsage = taskUsageTotals{}
}
