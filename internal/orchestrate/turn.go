package orchestrate

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/harness"
)

// touchKind says what a turn may leave changed in its lane worktree.
type touchKind int

const (
	// touchWork lets a worker edit anything but TODO ticks and the branch.
	touchWork touchKind = iota
	// touchPath lets a turn write one file and nothing else.
	touchPath
)

// mayTouch is a turn's may-touch policy: what it may leave changed in the lane
// worktree. The Turn guard enforces it on every outcome.
type mayTouch struct {
	kind touchKind // touchWork, touchPath
	path string    // touchPath: the one file the turn may write
}

// mayTouchWork lets a worker change anything but TODO ticks and the branch.
func mayTouchWork() mayTouch {
	return mayTouch{kind: touchWork}
}

// mayTouchPath lets a turn write one file and nothing else.
func mayTouchPath(path string) mayTouch {
	return mayTouch{kind: touchPath, path: path}
}

// turnSpec is one role turn.
type turnSpec struct {
	role       string // lane-local key: "worker", "reviewer-2"
	spec       Role   // harness and model, for usage and events
	agent      int    // 0 for the worker, 1..N for reviewers
	adapter    harness.Adapter
	prompt     string
	step       harness.Step
	sessionKey string // key in Cursor.Sessions
	logName    string
	detail     string // event detail
	stream     bool
	touch      mayTouch
}

// turnResult is what the turn left: the harness result and the tree before it.
type turnResult struct {
	harness.Result
	before string
}

// turnFailure is a turn that ran and failed. The caller decides whether that
// stops the run, as a worker attempt does, or is kept as a result, as a
// close-out does.
type turnFailure struct {
	err error
}

func (f *turnFailure) Error() string { return f.err.Error() }

func (f *turnFailure) Unwrap() error { return f.err }

// takeTurn runs one turn. err is ErrStopped (blocked, guard stop, or a recorder
// stop) or a *turnFailure the caller may stop on or keep.
func (l *lane) takeTurn(ctx context.Context, spec turnSpec) (turnResult, error) {
	guard, err := l.snapshotTurn(spec.touch)
	if err != nil {
		return turnResult{}, err
	}
	if spec.agent == 0 {
		l.observe(EventWorkerStarted, func(event *Event) {
			event.Agent = 0
			event.AgentRole = spec.spec
			event.State = AgentWorking
			event.Detail = spec.detail
		})
	}
	session := l.cur().Sessions[spec.sessionKey]
	req := harness.Request{
		Dir:           l.worktree.Dir,
		Prompt:        spec.prompt,
		Mode:          harness.Batch,
		Model:         modelFor(l.r.opts.Config, spec.spec),
		Session:       session,
		Permissions:   l.workerPermissions(),
		Role:          spec.role,
		Step:          spec.step,
		ResumePending: l.resumePending(spec.role),
	}
	l.observeSession(spec.agent, spec.spec, session)
	result, runErr := l.callHarness(ctx, turn{
		adapter: spec.adapter,
		req:     req,
		role:    spec.role,
		spec:    spec.spec,
		agent:   spec.agent,
		logName: spec.logName,
		stream:  spec.stream,
	})
	out := turnResult{Result: result, before: guard.before}
	if runErr != nil {
		guardErr := l.enforceTurn(guard, true)
		if clearErr := l.clearBlocker(spec.role); clearErr != nil {
			runErr = fmt.Errorf("%w (and clearing the blocker failed: %w)", runErr, clearErr)
		}
		if guardErr != nil {
			return out, guardErr
		}
		return out, &turnFailure{err: runErr}
	}
	if err := l.enforceTurn(guard, false); err != nil {
		return out, err
	}
	if result.Blocked {
		if result.Session != "" {
			l.cur().Sessions[spec.sessionKey] = result.Session
			l.observeSession(spec.agent, spec.spec, result.Session)
		}
		return out, l.stopBlocked(spec.role, result.Agent, result.Prompted, result.BlockRequest)
	}
	if err := l.clearBlocked(spec.role); err != nil {
		return out, err
	}
	if result.Session != "" {
		l.cur().Sessions[spec.sessionKey] = result.Session
		l.observeSession(spec.agent, spec.spec, result.Session)
		if err := l.recorder().SaveWith(nil); err != nil {
			return out, err
		}
	}
	if spec.agent == 0 {
		l.observe(EventWorkerDone, func(event *Event) {
			event.Agent = 0
			event.AgentRole = spec.spec
			event.State = AgentPassed
		})
	}
	return out, nil
}

// turnGuard is the state a turn may not change, read before the call and
// checked after it.
type turnGuard struct {
	touch      mayTouch
	before     string // the worktree tree before the turn
	head       string // the branch head before the turn
	design     string // touchWork: the design text before the turn
	designPath string // touchWork: the design file
}

// snapshotTurn reads the state a turn's may-touch policy protects.
func (l *lane) snapshotTurn(touch mayTouch) (turnGuard, error) {
	guard := turnGuard{touch: touch, head: l.store.head()}
	before, err := l.worktree.Tree()
	if err != nil {
		return guard, err
	}
	guard.before = before
	if touch.kind != touchWork {
		return guard, nil
	}
	guard.designPath = filepath.Join(l.changes.Dir(l.r.opts.Slug), change.DesignFile)
	content, err := os.ReadFile(guard.designPath)
	if err != nil {
		return guard, l.recorder().Stop(fmt.Sprintf("read design before the turn: %v", err))
	}
	guard.design = string(content)
	return guard, nil
}

// enforceTurn undoes anything the turn left that its may-touch policy forbids.
// It runs on every outcome, success, block, and failure alike.
func (l *lane) enforceTurn(guard turnGuard, failed bool) error {
	switch guard.touch.kind {
	case touchWork:
		if err := l.revertAgentTicks(guard.design, guard.designPath); err != nil {
			return err
		}
		return l.restoreHead(guard.head)
	case touchPath:
		return l.guardPath(guard, failed)
	}
	return nil
}

// guardPath keeps a path-policy turn's one file and resets every other change.
// A failed turn keeps nothing, its own file included.
func (l *lane) guardPath(guard turnGuard, failed bool) error {
	if err := l.restoreHead(guard.head); err != nil {
		return err
	}
	post, err := l.worktree.Tree()
	if err != nil {
		return err
	}
	if post == guard.before {
		return nil
	}
	var kept []byte
	if !failed {
		kept, err = os.ReadFile(guard.touch.path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if err := l.worktree.ResetToTree(guard.before); err != nil {
		return fmt.Errorf("reset the worktree after the turn: %w", err)
	}
	if failed {
		l.r.report("warning: the failed turn changed the worktree; reset it")
		return nil
	}
	if kept == nil {
		l.r.report("warning: the turn wrote no file to keep; reset %s", filepath.Base(guard.touch.path))
		return nil
	}
	if err := fsx.WriteFile(guard.touch.path, kept); err != nil {
		return fmt.Errorf("restore %s: %w", filepath.Base(guard.touch.path), err)
	}
	l.r.report("warning: the turn changed other files; kept only %s", filepath.Base(guard.touch.path))
	return nil
}

// resumePending reports whether a role's last turn was still in flight when
// the lane stopped.
func (l *lane) resumePending(role string) bool {
	return l.r.opts.Plan != nil && l.cur().Pending == role
}

// clearBlocked drops a completed turn's pending and blocker markers. A
// successful unblocked turn no longer waits on a person.
func (l *lane) clearBlocked(role string) error {
	cur := l.cur()
	hasPending := cur.Pending == role
	hasBlocker := cur.Blocker != nil && cur.Blocker.Role == role
	if !hasPending && !hasBlocker {
		return nil
	}
	return l.recorder().SaveWith(func(cur *Cursor) {
		if cur.Pending == role {
			cur.Pending = ""
		}
		if cur.Blocker != nil && cur.Blocker.Role == role {
			cur.Blocker = nil
		}
	})
}

// clearBlocker drops only the blocker marker. An unblocked turn that later
// fails still no longer waits on that answer, but its pending marker stays so
// a settle error never replays an in-flight prompt.
func (l *lane) clearBlocker(role string) error {
	cur := l.cur()
	if cur.Blocker == nil || cur.Blocker.Role != role {
		return nil
	}
	return l.recorder().SaveWith(func(cur *Cursor) {
		if cur.Blocker != nil && cur.Blocker.Role == role {
			cur.Blocker = nil
		}
	})
}

// stopBlocked saves whether the role's prompt was in flight and who needs a
// person, then stops with a short reason.
func (l *lane) stopBlocked(
	role, agent string,
	prompted bool,
	request *harness.BlockRequest,
) error {
	var saved *Blocker
	if err := l.recorder().SaveWith(func(cur *Cursor) {
		if prompted {
			cur.Pending = role
		} else if cur.Pending == role {
			cur.Pending = ""
		}
		saved = nextBlocker(cur.Blocker, role, agent, request)
		cur.Blocker = saved
	}); err != nil {
		return err
	}
	return l.recorder().Stop(blockedReason(saved))
}

// revertAgentTicks un-ticks boxes the worker ticked.
func (l *lane) revertAgentTicks(designBefore, designPath string) error {
	after, err := os.ReadFile(designPath) //nolint:gosec // worktree file
	if err != nil {
		return l.recorder().Stop(fmt.Sprintf("read design after the turn: %v", err))
	}
	body, reverted, err := change.RevertTicks(designBefore, string(after))
	if err != nil {
		return l.recorder().Stop(fmt.Sprintf("design TODO no longer parses: %v", err))
	}
	if len(reverted) == 0 {
		return nil
	}
	if err := fsx.WriteFile(designPath, []byte(body)); err != nil {
		return err
	}
	l.r.report("warning: reset %d checkbox(es) the worker ticked: %s",
		len(reverted), strings.Join(reverted, ", "))
	return nil
}

// restoreBranch rewinds a branch the worker moved. The working tree keeps its
// changes, so no work is lost.
func (l *lane) restoreBranch() error {
	return l.restoreHead(l.store.head())
}

// restoreHead rewinds the branch to expected and keeps the working tree.
func (l *lane) restoreHead(expected string) error {
	head, err := l.worktree.Head()
	if err != nil {
		return err
	}
	if head == expected {
		return nil
	}
	if err := l.worktree.ResetMixed(expected); err != nil {
		return l.recorder().Stop(fmt.Sprintf("reset branch after the worker moved it: %v", err))
	}
	l.r.report("warning: the worker moved branch %s; reset to %s and kept the working tree",
		l.branchName(), shortCommit(expected))
	return nil
}
