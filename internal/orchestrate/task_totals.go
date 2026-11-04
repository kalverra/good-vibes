package orchestrate

import (
	"maps"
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
	// roles is the per-role breakdown when the totals fold a finished lane or
	// an integration round. A single turn window leaves it nil.
	roles map[string]RoleUsage
}

// beginTask starts the clock for one task and clears its usage. A retry round
// keeps the same clock.
func (l *lane) beginTask() {
	l.taskMu.Lock()
	defer l.taskMu.Unlock()
	l.taskStarted = l.r.opts.Now()
	l.taskUsage = taskUsageTotals{}
	// InFlight mirrors the open window in state.json, so a person can see the
	// turns a task or handoff has already spent before it checkpoints.
	l.cur().InFlight = &UsageTotals{}
}

// beginHandoff starts collecting usage for the end-of-phase worker turn. That
// turn runs after the last task is cleared, so it gets its own accumulator
// instead of counting toward a task.
func (l *lane) beginHandoff() {
	l.taskMu.Lock()
	defer l.taskMu.Unlock()
	l.handingOff = true
	l.handoffUsage = taskUsageTotals{}
	l.cur().InFlight = &UsageTotals{}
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
	l.cur().InFlight = nil
}

// addRoleUsage adds one harness usage delta to the active task or handoff
// window and to the in-flight totals. Timer and token deltas accumulate
// independently: a harness without a USD cost still reports tokens. Late
// reviewer output after both windows close is dropped, so it never lands on a
// finished task.
func (l *lane) addRoleUsage(role string, usage harness.Usage) {
	l.taskMu.Lock()
	defer l.taskMu.Unlock()
	switch {
	case l.handingOff:
		l.handoffUsage.add(usage)
	case !l.taskStarted.IsZero():
		l.taskUsage.add(usage)
	default:
		return
	}
	if inFlight := l.cur().InFlight; inFlight != nil {
		inFlight.addRoleUsage(role, usage)
	}
}

// addRoleDuration records one turn's wall-clock time against its role. A turn
// that reports no token usage still contributes to phase and run timing.
func (l *lane) addRoleDuration(role string, duration time.Duration) {
	ms := max(duration, 0).Milliseconds()
	l.taskMu.Lock()
	defer l.taskMu.Unlock()
	inFlight := l.cur().InFlight
	if inFlight == nil {
		return
	}
	inFlight.DurationMS += ms
	if role == "" {
		return
	}
	if inFlight.Roles == nil {
		inFlight.Roles = map[string]RoleUsage{}
	}
	roleUsage := inFlight.Roles[role]
	roleUsage.DurationMS += ms
	inFlight.Roles[role] = roleUsage
}

// inFlightRoles copies the open window's per-role totals, or returns nil when
// it has none. The copy keeps a checkpoint from sharing the live map.
func (l *lane) inFlightRoles() map[string]RoleUsage {
	l.taskMu.Lock()
	defer l.taskMu.Unlock()
	inFlight := l.cur().InFlight
	if inFlight == nil || len(inFlight.Roles) == 0 {
		return nil
	}
	roles := make(map[string]RoleUsage, len(inFlight.Roles))
	maps.Copy(roles, inFlight.Roles)
	return roles
}

// addRoleUsage folds one harness usage delta into the totals and its role.
func (t *UsageTotals) addRoleUsage(role string, usage harness.Usage) {
	t.InputTokens += usage.InputTokens
	t.OutputTokens += usage.OutputTokens
	t.CacheReadTokens += usage.CacheReadTokens
	if usage.HasCost {
		t.CostUSD += usage.CostUSD
		t.HasCost = true
	}
	if role == "" {
		return
	}
	if t.Roles == nil {
		t.Roles = map[string]RoleUsage{}
	}
	roleUsage := t.Roles[role]
	roleUsage.InputTokens += usage.InputTokens
	roleUsage.OutputTokens += usage.OutputTokens
	roleUsage.CacheReadTokens += usage.CacheReadTokens
	if usage.HasCost {
		roleUsage.CostUSD += usage.CostUSD
		roleUsage.HasCost = true
	}
	t.Roles[role] = roleUsage
}

// cloneUsageTotals copies in-flight usage so a saved snapshot never shares a
// role map with the live lane.
func cloneUsageTotals(totals *UsageTotals) *UsageTotals {
	if totals == nil {
		return nil
	}
	clone := *totals
	clone.Roles = maps.Clone(totals.Roles)
	return &clone
}

// mergeRoles adds b's role totals onto a, allocating only when b has entries.
func mergeRoles(a, b map[string]RoleUsage) map[string]RoleUsage {
	if len(b) == 0 {
		return a
	}
	if a == nil {
		a = make(map[string]RoleUsage, len(b))
	}
	for name, usage := range b {
		current := a[name]
		current.DurationMS += usage.DurationMS
		current.CostUSD += usage.CostUSD
		current.HasCost = current.HasCost || usage.HasCost
		current.InputTokens += usage.InputTokens
		current.OutputTokens += usage.OutputTokens
		current.CacheReadTokens += usage.CacheReadTokens
		a[name] = current
	}
	return a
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
	l.cur().InFlight = nil
}
