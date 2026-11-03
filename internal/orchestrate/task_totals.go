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
func (l *lane) beginTask() {
	l.taskMu.Lock()
	defer l.taskMu.Unlock()
	l.taskStarted = l.r.opts.Now()
	l.taskUsage = taskUsageTotals{}
}

// beginHandoff starts collecting usage for the end-of-phase worker turn. That
// turn runs after the last task is cleared, so it gets its own accumulator
// instead of counting toward a task.
func (l *lane) beginHandoff() {
	l.taskMu.Lock()
	defer l.taskMu.Unlock()
	l.handingOff = true
	l.handoffUsage = taskUsageTotals{}
}

// handoffTotals returns the end-of-phase worker turn's usage.
func (l *lane) handoffTotals() taskUsageTotals {
	l.taskMu.Lock()
	defer l.taskMu.Unlock()
	return l.handoffUsage
}

// clearHandoff stops collecting end-of-phase usage.
func (l *lane) clearHandoff() {
	l.taskMu.Lock()
	defer l.taskMu.Unlock()
	l.handingOff = false
	l.handoffUsage = taskUsageTotals{}
}

// addTaskUsage adds one harness usage delta to the active task or handoff
// window. Timer and token deltas accumulate independently: a harness without a
// USD cost still reports tokens. Late reviewer output after both windows close
// is dropped, so it never lands on a finished task.
func (l *lane) addTaskUsage(usage harness.Usage) {
	l.taskMu.Lock()
	defer l.taskMu.Unlock()
	switch {
	case l.handingOff:
		l.handoffUsage.add(usage)
	case !l.taskStarted.IsZero():
		l.taskUsage.add(usage)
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
func (l *lane) taskTotals() taskUsageTotals {
	l.taskMu.Lock()
	defer l.taskMu.Unlock()
	totals := l.taskUsage
	if !l.taskStarted.IsZero() {
		totals.duration = max(l.r.opts.Now().Sub(l.taskStarted), 0)
	}
	return totals
}

// clearTask forgets the active task after approval.
func (l *lane) clearTask() {
	l.taskMu.Lock()
	defer l.taskMu.Unlock()
	l.taskStarted = time.Time{}
	l.taskUsage = taskUsageTotals{}
}
