package orchestrate

import (
	"context"
	"fmt"
	"time"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/harness"
)

// warmCloseTimeout bounds a run's final stop of its warm agents. The run's own
// context may already be canceled, so the close uses a fresh one.
const warmCloseTimeout = 15 * time.Second

// warmer starts an agent ahead of the turn that will use it. The Herdr runner
// implements it; orchestrate tests fake it so they can see the warm points
// without a Herdr terminal.
type warmer interface {
	Warm(ctx context.Context, role string, inner harness.Adapter, req harness.Request)
	Close(ctx context.Context) error
}

// warmAhead starts the agents the next fresh turns will use, so their start and
// ready overlap verify, review, and the checkpoint. It runs after a worker turn
// settles and was not blocked. A lane without a hosted runner does nothing.
func (l *lane) warmAhead(ctx context.Context, todo *change.Todo, phase change.Phase) {
	if l.warmer == nil {
		return
	}
	l.warmNextWorker(ctx, todo, phase)
	l.warmTaskReviewers(ctx, phase)
}

// warmNextWorker starts the worker for the next turn that begins a new session.
// Another task in this phase reuses the current lineup. The first task of the
// next sequential phase uses that phase's roster lineup. The final gate, a
// parallel group's start, and the last phase warm no worker.
func (l *lane) warmNextWorker(ctx context.Context, todo *change.Todo, phase change.Phase) {
	target, roles, ok := l.nextFreshWorkerPhase(todo, phase)
	if !ok {
		return
	}
	l.warmRole(ctx, roles.Worker, fmt.Sprintf("worker-p%d", target.Number))
}

// nextFreshWorkerPhase returns the phase and lineup whose first task will start
// the next fresh worker session.
func (l *lane) nextFreshWorkerPhase(
	todo *change.Todo,
	phase change.Phase,
) (change.Phase, Roles, bool) {
	if hasWorkerTaskAfter(phase, l.cur().Task) {
		return phase, l.lineup(), true
	}
	// A group lane owns one phase. Every later phase runs in another lane, so
	// this lane must not start agents under their names.
	if l.scope.tag != "" {
		return change.Phase{}, Roles{}, false
	}
	next, ok := nextPhase(todo, phase.Number)
	if !ok {
		return change.Phase{}, Roles{}, false
	}
	// A group's first phase gets its own lanes, each of which warms inside its
	// own phase.
	if _, grouped := groupStartingAt(todo, next.Number); grouped && l.r.teams() > 1 {
		return change.Phase{}, Roles{}, false
	}
	roles := l.lineup()
	if planned, ok := FindLineup(l.r.run.Roster, next.Number); ok {
		roles = planned.Roles(l.lineup().MaxRounds)
	}
	return next, roles, true
}

// hasWorkerTaskAfter reports whether a task after index starts a worker
// session. A Docs: none task runs no worker turn, so it needs no spare.
func hasWorkerTaskAfter(phase change.Phase, index int) bool {
	start := min(index, len(phase.Tasks))
	for _, task := range phase.Tasks[start:] {
		if !task.Done && !task.IsDocsNone() {
			return true
		}
	}
	return false
}

// warmTaskReviewers starts the reviewers for a task-cadence review that begins
// a new reviewer conversation. A fix round that continues a live reviewer
// conversation warms nothing; the next fresh task review warms again.
func (l *lane) warmTaskReviewers(ctx context.Context, phase change.Phase) {
	if !l.reviewsPerTask() {
		return
	}
	for i, role := range l.lineup().Reviewers {
		if l.cur().Sessions[l.reviewerSessionKey(i)] != "" {
			continue
		}
		l.warmRole(ctx, role, fmt.Sprintf("reviewer-%d-p%d", i+1, phase.Number))
	}
}

// warmRole asks the warmer for one role's next agent. A harness the run cannot
// resolve warms nothing; the turn that needs it reports the real error.
func (l *lane) warmRole(ctx context.Context, role Role, name string) {
	adapter, err := l.r.opts.Harness(role.Harness, harnessOptions(l.r.opts.Config, role.Harness))
	if err != nil {
		return
	}
	l.warmer.Warm(ctx, name, adapter, harness.Request{
		Dir:         l.worktree.Dir,
		Model:       modelFor(l.r.opts.Config, role),
		Effort:      role.Effort,
		Permissions: l.workerPermissions(),
		Role:        name,
	})
}

// registerWarmer adds a hosted runner to the set a finished run closes. Each
// lane's runner and an injected test warmer are registered once.
func (r *runner) registerWarmer(w warmer) {
	if w == nil {
		return
	}
	r.warmMu.Lock()
	defer r.warmMu.Unlock()
	r.warmers = append(r.warmers, w)
}

// closeWarmers stops every spare a lane started, using a fresh context because
// the run's own may already be canceled.
func (r *runner) closeWarmers() {
	r.warmMu.Lock()
	warmers := append([]warmer(nil), r.warmers...)
	r.warmers = nil
	r.warmMu.Unlock()
	if len(warmers) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), warmCloseTimeout)
	defer cancel()
	for _, w := range warmers {
		if err := w.Close(ctx); err != nil {
			r.report("warning: close warm agents: %v", err)
		}
	}
}
