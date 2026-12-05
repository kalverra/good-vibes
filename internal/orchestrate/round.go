package orchestrate

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kalverra/good-vibes/internal/gate"
)

// roundStage is the current step inside a round loop.
type roundStage int

const (
	stageWork roundStage = iota
	stageVerify
	stageReview
	stageApproved
	// stageSync is the final gate's base sync before verify. It is last so the
	// zero value stays stageWork for loops that never save a sync stage.
	stageSync
)

// stageStore holds a round loop's current stage across passes.
type stageStore interface {
	get() roundStage
	set(roundStage) bool
}

// localStage keeps the round stage in memory for loops whose resume point does
// not need its own persisted stage string.
type localStage struct {
	stage roundStage
	onSet func(roundStage) bool
}

func (s *localStage) get() roundStage {
	return s.stage
}

func (s *localStage) set(stage roundStage) bool {
	s.stage = stage
	if s.onSet != nil {
		return s.onSet(stage)
	}
	return false
}

// gateStage persists the round stage onto GateState.Stage so a stopped final
// gate resumes at its saved stage.
type gateStage struct {
	gate *GateState
}

func (s *gateStage) get() roundStage {
	switch s.gate.Stage {
	case GateStageVerify:
		return stageVerify
	case GateStageFix:
		return stageWork
	case GateStageReview:
		return stageReview
	case GateStageApproved:
		return stageApproved
	case GateStageSync:
		return stageSync
	default:
		return stageVerify
	}
}

func (s *gateStage) set(stage roundStage) bool {
	prev := s.gate.Stage
	switch stage {
	case stageWork:
		s.gate.Stage = GateStageFix
	case stageVerify:
		s.gate.Stage = GateStageVerify
	case stageReview:
		s.gate.Stage = GateStageReview
	case stageApproved:
		s.gate.Stage = GateStageApproved
	case stageSync:
		s.gate.Stage = GateStageSync
	}
	return s.gate.Stage != prev
}

// failureNote tells the next worker turn how to word the last gate failure.
type failureNote string

// Failure notes. A note is none unless the failure repeats or the last turn
// changed nothing.
const (
	failureNone      failureNote = "none"
	failureRepeated  failureNote = "repeated"
	failureUnchanged failureNote = "unchanged"
)

// feedbackSink delivers gate failures and reviewer issues to the next worker
// turn and clears them when consumed or approved.
type feedbackSink interface {
	verifyFailed(label string, v gate.Result, note failureNote)
	issues(label string, v gate.Result, outcome reviewOutcome)
	consumed()
	approved()
}

// fileFeedback writes feedback to the lane's feedback file and emits
// EventFeedback, then removes the file on approval.
type fileFeedback struct {
	l     *lane
	label string
}

func (f *fileFeedback) feedbackLabel(label string) string {
	if f.label != "" {
		return f.label
	}
	return label
}

func (f *fileFeedback) verifyFailed(label string, v gate.Result, note failureNote) {
	f.l.failAttempt(f.feedbackLabel(label), v, nil, note)
}

func (f *fileFeedback) issues(label string, v gate.Result, outcome reviewOutcome) {
	f.l.failAttempt(f.feedbackLabel(label), v, outcome.verdicts, failureNone)
}

func (f *fileFeedback) consumed() {}

func (f *fileFeedback) approved() {
	_ = os.Remove(filepath.Join(f.l.r.runs.Dir(f.l.runID()), f.l.feedbackName()))
}

// gateFeedback stores verify failures and review issues on GateState and
// clears them once the fix turn consumes them.
type gateFeedback struct {
	gate *GateState
}

func (f *gateFeedback) verifyFailed(_ string, v gate.Result, _ failureNote) {
	f.gate.Verify = v.Feedback(0)
}

func (f *gateFeedback) issues(_ string, _ gate.Result, outcome reviewOutcome) {
	f.gate.Issues = outcome.issues
}

func (f *gateFeedback) consumed() {
	f.gate.Verify = ""
	f.gate.Issues = nil
}

func (f *gateFeedback) approved() {}

// roundMessages holds the caller-specific report lines emitted on failure.
type roundMessages struct {
	verifyFailed string
	issues       string
}

// reviewOutcome bundles reviewer verdicts with the issue lines that block
// approval.
type reviewOutcome struct {
	verdicts []Verdict
	issues   []string
}

// roundSpec parameterizes runRounds for one of the four round loops.
type roundSpec struct {
	label     string
	roundsMsg string
	round     *int
	maxRounds int
	budgets   *Budgets
	maxFails  int
	stage     stageStore
	feedback  feedbackSink
	save      func() error
	msgs      roundMessages

	begin     func() error
	work      func(ctx context.Context) error
	verify    func(ctx context.Context) gate.Result
	passed    func(gate.Result) error
	review    func(ctx context.Context, v gate.Result) (reviewOutcome, error)
	approve   func(ctx context.Context, v gate.Result) error
	nextRound func()
	// syncStage runs once before verify when the loop's saved stage is sync.
	// Only the final gate sets it.
	syncStage func(ctx context.Context) error
	// budgetStop words a stop for a spent round budget. It returns "" to use
	// the default message. Only the final gate sets it, to name the open
	// findings and the remedy.
	budgetStop func() string
}

// runRounds drives one work -> verify -> review -> approve loop until it
// approves, stops on a budget or context limit, or returns an error.
func runRounds(ctx context.Context, l *lane, spec roundSpec) error {
	// A round can nest: the final gate's sync stage runs a base-sync
	// integration round before its own verify. Restore the caller's spec so the
	// outer loop keeps its budgets and failure limit.
	previous := l.active
	l.active = &spec
	defer func() {
		l.active = previous
	}()

	var lastVerify gate.Result
	for {
		if err := checkRoundEntry(ctx, l, spec); err != nil {
			return err
		}

		stage := spec.stage.get()
		if stage == stageSync {
			if spec.syncStage != nil {
				if err := spec.syncStage(ctx); err != nil {
					return err
				}
			}
			stage = stageVerify
			if spec.stage.set(stage) && spec.save != nil {
				if err := spec.save(); err != nil {
					return err
				}
			}
		}
		if stage == stageApproved {
			return nil
		}
		if stage == stageWork {
			advance, err := runRoundWorkStep(ctx, l, spec, lastVerify)
			if err != nil {
				return err
			}
			if !advance {
				continue
			}
			stage = stageVerify
			if spec.stage.set(stage) && spec.save != nil {
				if err := spec.save(); err != nil {
					return err
				}
			}
		}
		if stage == stageVerify {
			if err := ctx.Err(); err != nil {
				return l.recorder().Stop(stopReason(ctx))
			}
			var retry bool
			var err error
			lastVerify, retry, err = runRoundVerify(ctx, l, spec)
			if err != nil {
				return err
			}
			if retry {
				continue
			}
			stage = stageReview
			if spec.stage.set(stage) && spec.save != nil {
				if err := spec.save(); err != nil {
					return err
				}
			}
		}
		if stage == stageReview {
			if err := ctx.Err(); err != nil {
				return l.recorder().Stop(stopReason(ctx))
			}
			retry, err := runRoundReview(ctx, l, spec, lastVerify)
			if err != nil {
				return err
			}
			if retry {
				continue
			}
			return nil
		}
	}
}

func checkRoundEntry(ctx context.Context, l *lane, spec roundSpec) error {
	if err := ctx.Err(); err != nil {
		return l.recorder().Stop(stopReason(ctx))
	}
	if spec.round != nil && *spec.round > spec.maxRounds {
		if spec.budgetStop != nil {
			if message := spec.budgetStop(); message != "" {
				return l.recorder().Stop(message)
			}
		}
		return l.recorder().Stop(fmt.Sprintf("max rounds (%d) reached %s", spec.maxRounds, spec.roundsMsg))
	}
	return l.gateBudgetStop(spec.label)
}

func runRoundWork(ctx context.Context, spec roundSpec) error {
	if spec.begin != nil {
		if err := spec.begin(); err != nil {
			return err
		}
	}
	if err := spec.work(ctx); err != nil {
		return err
	}
	if spec.feedback != nil {
		spec.feedback.consumed()
	}
	return nil
}

// runRoundWorkStep runs one work turn and decides whether the loop advances to
// the gate. A fix turn after a failed gate is judged on progress: when the
// worktree is unchanged, the step writes the unchanged feedback, spends an
// attempt, and returns false so the loop re-enters at work and skips the gate.
// A task's first turn and a turn after a review rejection are not fix turns.
// A resumed loop has no failed result in memory, so it always reaches the gate
// once.
func runRoundWorkStep(ctx context.Context, l *lane, spec roundSpec, lastVerify gate.Result) (bool, error) {
	judged := spec.budgets.VerifyFails > 0 && !lastVerify.Passed()
	var before map[string]string
	if judged {
		snapshot, err := l.progressSnapshot(ctx)
		if err != nil {
			l.r.report("warning: snapshot the worktree before the worker turn: %v", err)
		} else {
			before = snapshot
		}
	}
	if err := runRoundWork(ctx, spec); err != nil {
		return false, err
	}
	if judged && before != nil {
		after, err := l.progressSnapshot(ctx)
		if err != nil {
			l.r.report("warning: snapshot the worktree after the worker turn: %v", err)
		} else if !l.progressChanged(before, after, lastVerify) {
			spec.budgets.NoChange++
			spec.budgets.Attempt++
			if spec.feedback != nil {
				spec.feedback.verifyFailed(spec.label, lastVerify, failureUnchanged)
			}
			if spec.save != nil {
				if err := spec.save(); err != nil {
					return false, err
				}
			}
			return false, nil
		}
	}
	spec.budgets.NoChange = 0
	return true, nil
}

func runRoundVerify(ctx context.Context, l *lane, spec roundSpec) (gate.Result, bool, error) {
	if spec.verify == nil {
		return gate.Result{}, false, nil
	}
	v := spec.verify(ctx)
	if !v.Passed() {
		if spec.msgs.verifyFailed != "" {
			l.r.report("%s: %s", spec.msgs.verifyFailed, strings.Join(v.FailedNames(), ", "))
		}
		if spec.feedback != nil {
			note := failureNone
			if spec.budgets.repeatsLast(v) {
				note = failureRepeated
			}
			spec.feedback.verifyFailed(spec.label, v, note)
		}
		spec.budgets.nextGateAttempt(v)
		spec.stage.set(stageWork)
		if spec.save != nil {
			if err := spec.save(); err != nil {
				return v, false, err
			}
		}
		return v, true, nil
	}
	spec.budgets.clearGateFailures()
	if spec.passed != nil {
		if err := spec.passed(v); err != nil {
			return v, false, err
		}
	}
	return v, false, nil
}

func runRoundReview(ctx context.Context, l *lane, spec roundSpec, lastVerify gate.Result) (bool, error) {
	if spec.review != nil {
		outcome, err := spec.review(ctx, lastVerify)
		if err != nil {
			return false, err
		}
		if len(outcome.issues) > 0 {
			if spec.msgs.issues != "" {
				l.r.report(spec.msgs.issues, len(outcome.issues))
			}
			if spec.feedback != nil {
				spec.feedback.issues(spec.label, lastVerify, outcome)
			}
			if spec.nextRound != nil {
				spec.nextRound()
			}
			spec.stage.set(stageWork)
			if spec.save != nil {
				if err := spec.save(); err != nil {
					return false, err
				}
			}
			return true, nil
		}
	}
	if spec.approve != nil {
		if err := spec.approve(ctx, lastVerify); err != nil {
			return false, err
		}
	}
	spec.stage.set(stageApproved)
	if spec.feedback != nil {
		spec.feedback.approved()
	}
	return false, nil
}
