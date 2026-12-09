package orchestrate

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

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
	// touchNothing lets a reviewer change nothing.
	touchNothing
)

// mayTouch is a turn's may-touch policy: what it may leave changed in the lane
// worktree. The turn guard enforces it on every outcome.
type mayTouch struct {
	kind touchKind // touchWork, touchPath, touchNothing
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

// mayTouchNothing lets a reviewer change nothing.
func mayTouchNothing() mayTouch {
	return mayTouch{kind: touchNothing}
}

// turnSpec is one role turn.
type turnSpec struct {
	role    string // lane-local key: "worker", "reviewer-2"
	spec    Role   // harness and model, for usage and events
	agent   int    // 0 for the worker, 1..N for reviewers
	adapter harness.Adapter
	prompt  string
	// system is run-constant role text for this agent, such as the verdict
	// format and review standards. A turn without it sends none.
	system string
	// effort overrides the role's own effort. Leave it empty to use
	// spec.spec.Effort; final gate turns set the fallback here. An empty
	// result means the harness default.
	effort     string
	step       harness.Step
	sessionKey string // key in Cursor.Sessions
	logName    string
	detail     string // event detail
	stream     bool
	touch      mayTouch
	// batch marks a turn that runs beside others on one lane. The batch saves
	// the shared step once, before its goroutines start.
	batch bool
	// retry is the try a retried turn starts, counting the first try as 1. It
	// is zero on a turn's first try. retryOf is the try budget the retry
	// marker names.
	retry   int
	retryOf int
}

// turnResult is what the turn left: the harness result, the tree before it, and
// the turn's failure when it ran and failed. takeTurns reports a failed turn here
// for its caller to word, because one batch can have several failures.
type turnResult struct {
	harness.Result
	// before is the worktree tree the turn started from. It is set for path
	// turns and reviewer batches only, the kinds that compare trees. A worker
	// turn leaves it empty because nothing reads it.
	before string
	err    error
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
	l.observeTurnStart(spec)
	l.observeSession(spec.agent, spec.spec, l.cur().Sessions[spec.sessionKey])
	result, runErr := l.runTurn(ctx, spec)
	stopReason := ""
	tries := 1
	var guardStop error
	for {
		if runErr == nil && result.Blocked && l.canHold(spec) {
			result, runErr = l.holdTurn(ctx, spec, result)
			if expired, ok := errors.AsType[*holdExpired](runErr); ok {
				runErr = nil
				stopReason = expired.reason
			}
		}
		if runErr == nil {
			break
		}
		if !l.retryable(spec, runErr, tries) {
			break
		}
		// A failed try is guarded before the next one starts, as a failed turn
		// is today. The retry then runs from the tree the guard left.
		if guardErr := l.enforceTurn(guard, true); guardErr != nil {
			guardStop = guardErr
			break
		}
		tries++
		next, attempted, nextErr := l.retryAttempt(ctx, spec, result, runErr, tries)
		if !attempted {
			break
		}
		result, runErr = next, nextErr
	}
	out := turnResult{Result: result, before: guard.before}
	if guardStop != nil {
		return out, guardStop
	}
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
	guardErr := l.enforceTurn(guard, false)
	if result.Blocked || stopReason != "" {
		// Save the blocker even when the guard stopped. The turn still waits on
		// a person, and a resume must not replay its prompt.
		if result.Session != "" {
			l.cur().Sessions[spec.sessionKey] = result.Session
			l.observeSession(spec.agent, spec.spec, result.Session)
		}
		stopErr := l.stopBlockedReason(
			spec.role,
			result.Agent,
			result.Prompted,
			result.BlockRequest,
			stopReason,
		)
		if guardErr != nil {
			return out, fmt.Errorf("%w (and saving the blocker failed: %w)", guardErr, stopErr)
		}
		return out, stopErr
	}
	if guardErr != nil {
		return out, guardErr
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

// holdExpired reports that a hold ended without the agent clearing. An empty
// reason means the hold's own deadline passed, so the stop reads like today's
// blocked stop. A run deadline or cancellation names its own reason.
type holdExpired struct {
	reason string
}

func (h *holdExpired) Error() string { return "hold expired" }

// canHold reports whether a blocked turn can wait in place. Only a hosted
// adapter holds: a dialog and a request file both wait for a person in the
// pane, while a headless request still stops because no live session can take
// an answer. A zero wait timeout keeps today's stop.
func (l *lane) canHold(spec turnSpec) bool {
	if l.r.waitTimeout <= 0 {
		return false
	}
	_, ok := spec.adapter.(harness.Holder)
	return ok
}

// holdTurn holds a blocked turn in place until its blocker clears. A hosted
// agent blocked in its pane waits on a dialog; one that wrote a request file
// waits for the person's answer as a new turn. Each re-run is dispatched by the
// block it leaves, so a cleared dialog that ends with a request file becomes a
// question and an answer that raises a dialog becomes a blocked wait. Every
// wait keeps the first hold's start and deadline.
func (l *lane) holdTurn(
	ctx context.Context,
	spec turnSpec,
	result harness.Result,
) (harness.Result, error) {
	since := l.r.opts.Now()
	until := since.Add(l.r.waitTimeout)
	for {
		hold := &Hold{Kind: HoldBlocked, Since: since, Until: until}
		var err error
		if result.BlockRequest != nil {
			hold.Kind = HoldQuestion
			result, err = l.holdQuestion(ctx, spec, result, hold)
		} else {
			result, err = l.holdBlocked(ctx, spec, result, hold)
		}
		if err != nil {
			return result, err
		}
		if !result.Blocked {
			return result, nil
		}
	}
}

// holdBlocked saves the lane's hold and waits for the agent to leave its blocked
// state, then runs the same turn again through ResumePending. The live hold is
// dropped as soon as the agent works again, so only a turn that is still waiting
// reads as a hold; Pending and Blocker stay for a crash. It returns the re-run's
// result, or a *holdExpired when the deadline, the run deadline, or a group halt
// ends the hold. holdTurn dispatches on the block the re-run leaves.
func (l *lane) holdBlocked(
	ctx context.Context,
	spec turnSpec,
	result harness.Result,
	hold *Hold,
) (harness.Result, error) {
	holder := spec.adapter.(harness.Holder)
	if err := l.saveHold(spec, result, hold); err != nil {
		return result, err
	}
	if err := l.waitUnblocked(ctx, holder, hold.Until); err != nil {
		if expired := l.holdExpiredFrom(ctx, err, hold.Until); expired != nil {
			return result, expired
		}
		return result, err
	}
	// The agent is working again. Drop the saved deadline while its turn
	// settles; Pending and Blocker stay so a crash still resumes.
	if err := l.clearHold(HoldBlocked); err != nil {
		return result, err
	}
	return l.runTurn(ctx, spec)
}

// holdQuestion holds a hosted agent that wrote a request file until the person
// answers in the pane. Each answer is a new turn: the person's reply starts it,
// the runner settles it, and the lane reads the request path again. The live
// hold is dropped once the answer turn starts, so the settle runs under the run
// context, not the hold's deadline. It returns the answer turn's result, or a
// *holdExpired when the deadline, the run deadline, or a group halt ends the
// wait for an answer. holdTurn dispatches on the block the answer leaves.
func (l *lane) holdQuestion(
	ctx context.Context,
	spec turnSpec,
	result harness.Result,
	hold *Hold,
) (harness.Result, error) {
	holder := spec.adapter.(harness.Holder)
	if err := l.saveHold(spec, result, hold); err != nil {
		return result, err
	}
	if err := l.waitAnswerStarted(ctx, holder, hold.Until); err != nil {
		if expired := l.holdExpiredFrom(ctx, err, hold.Until); expired != nil {
			return result, expired
		}
		return result, err
	}
	// The answer turn is working. Drop the saved deadline while it settles;
	// Pending and Blocker stay so a crash still resumes.
	if err := l.clearHold(HoldQuestion); err != nil {
		return result, err
	}
	return l.answerTurn(ctx, spec)
}

// newHold starts a hold at the configured timeout.
func (l *lane) newHold(kind string) *Hold {
	hold := &Hold{Kind: kind, Since: l.r.opts.Now()}
	hold.Until = hold.Since.Add(l.r.waitTimeout)
	return hold
}

// holdExpiredFrom maps a wait error to a *holdExpired when the hold ended for
// one of its own reasons, and returns nil when it is a real failure. The last
// case covers a runner that returns its own deadline error.
func (l *lane) holdExpiredFrom(ctx context.Context, err error, until time.Time) *holdExpired {
	switch {
	case ctx.Err() != nil:
		return &holdExpired{reason: stopReason(ctx)}
	case l.r.isHalted():
		return &holdExpired{}
	case errors.Is(err, context.DeadlineExceeded), !l.r.opts.Now().Before(until):
		return &holdExpired{}
	default:
		return nil
	}
}

// waitUnblocked waits on the agent until it is free, the hold deadline passes,
// the run deadline passes, or the run halts.
func (l *lane) waitUnblocked(ctx context.Context, holder harness.Holder, until time.Time) error {
	waitCtx, done := l.holdContext(ctx, until)
	defer done()
	return holder.Unblocked(waitCtx)
}

// waitAnswerStarted waits for a person's answer to start a new turn under the
// same exits as a blocked hold: the hold deadline, the run deadline, or a halt.
// The answer turn's settle runs later under the run context, so a live turn is
// never cut off just because the hold's deadline passed while it worked.
func (l *lane) waitAnswerStarted(ctx context.Context, holder harness.Holder, until time.Time) error {
	waitCtx, done := l.holdContext(ctx, until)
	defer done()
	return holder.AnswerStarted(waitCtx)
}

// holdContext bounds a wait by the hold deadline and cancels it when the run
// halts. The returned done function releases the watcher.
func (l *lane) holdContext(ctx context.Context, until time.Time) (context.Context, func()) {
	waitCtx, cancel := context.WithDeadline(ctx, until)
	done := make(chan struct{})
	go func() {
		select {
		case <-l.r.haltSignal():
			cancel()
		case <-waitCtx.Done():
		}
		close(done)
	}()
	return waitCtx, func() {
		cancel()
		<-done
	}
}

// saveHold records the markers a blocked turn saves today plus the hold that
// keeps the lane waiting in place.
func (l *lane) saveHold(spec turnSpec, result harness.Result, hold *Hold) error {
	if result.Session != "" {
		l.cur().Sessions[spec.sessionKey] = result.Session
		l.observeSession(spec.agent, spec.spec, result.Session)
	}
	saved := *hold
	if err := l.recorder().SaveWith(func(cur *Cursor) {
		if result.Prompted {
			cur.Pending = spec.role
		} else if cur.Pending == spec.role {
			cur.Pending = ""
		}
		cur.Blocker = nextBlocker(cur.Blocker, spec.role, result.Agent, result.BlockRequest)
		next := saved
		cur.Hold = &next
	}); err != nil {
		return err
	}
	// SaveWith deliberately skips the state trigger. A hold can last minutes,
	// so a live display must learn about it from this save alone.
	l.observe(EventState, nil)
	return nil
}

// retryable reports whether a failed try can run again. A role whose prompt is
// still in flight never retries, because a second send could double it. A call
// timeout and a failure that matches no configured pattern stop at once, as
// does a turn with no tries left.
func (l *lane) retryable(spec turnSpec, runErr error, try int) bool {
	if l.r.retryMaxTries <= try || len(l.r.retryPatterns) == 0 {
		return false
	}
	if l.cur().Pending == spec.role {
		return false
	}
	if _, ok := errors.AsType[*callTimeoutError](runErr); ok {
		return false
	}
	return l.matchesRetry(runErr, l.turnLogPath(spec.logName))
}

// retryAttempt pauses for the try's backoff and runs the turn once more. It
// reports whether the try ran; false means the wait ended first, so the caller
// keeps the last failure. The failed result's session is reused, and the retry
// appends to the same transcript after a marker.
func (l *lane) retryAttempt(
	ctx context.Context,
	spec turnSpec,
	result harness.Result,
	runErr error,
	try int,
) (harness.Result, bool, error) {
	backoff := l.retryWait(try)
	hold := l.newRetryHold(try, l.r.retryMaxTries, backoff)
	if err := l.saveRetryHold(spec, result, hold); err != nil {
		return result, false, err
	}
	if err := l.waitRetry(ctx, backoff); err != nil {
		_ = l.clearHold(HoldRetry)
		return result, false, runErr
	}
	if err := l.clearHold(HoldRetry); err != nil {
		return result, false, err
	}
	spec.retry = try
	spec.retryOf = l.r.retryMaxTries
	next, err := l.runTurn(ctx, spec)
	return next, true, err
}

// saveRetryHold saves the pause between tries and the session the failed try
// named, so the retry continues the same conversation. A retry is not a person
// blocker, so no pending or blocker marker is touched. It sends its own state
// event because the pause can outlast a display's poll.
func (l *lane) saveRetryHold(spec turnSpec, result harness.Result, hold *Hold) error {
	if result.Session != "" {
		l.cur().Sessions[spec.sessionKey] = result.Session
		l.observeSession(spec.agent, spec.spec, result.Session)
	}
	saved := *hold
	if err := l.recorder().SaveWith(func(cur *Cursor) {
		next := saved
		cur.Hold = &next
	}); err != nil {
		return err
	}
	l.observe(EventState, nil)
	return nil
}

// clearHold drops a hold of one kind once the lane stops waiting.
func (l *lane) clearHold(kind string) error {
	cur := l.cur()
	if cur.Hold == nil || cur.Hold.Kind != kind {
		return nil
	}
	if err := l.recorder().SaveWith(func(cur *Cursor) {
		if cur.Hold != nil && cur.Hold.Kind == kind {
			cur.Hold = nil
		}
	}); err != nil {
		return err
	}
	l.observe(EventState, nil)
	return nil
}

// newRetryHold starts a pause between tries. Its deadline is the next try's
// time, so a view can say when the retry runs.
func (l *lane) newRetryHold(try, of int, backoff time.Duration) *Hold {
	since := l.r.opts.Now()
	return &Hold{
		Kind:  HoldRetry,
		Since: since,
		Until: since.Add(backoff),
		Try:   try,
		Of:    of,
	}
}

// retryWait is the pause before a try. The first retry waits the configured
// backoff and each later retry doubles it.
func (l *lane) retryWait(try int) time.Duration {
	backoff := l.r.retryBackoff
	for n := 2; n < try; n++ {
		backoff *= 2
	}
	return backoff
}

// waitRetry sleeps out the backoff, ending early when the context or the run
// ends.
func (l *lane) waitRetry(ctx context.Context, backoff time.Duration) error {
	if backoff <= 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-l.r.haltSignal():
			return errors.New("run halted")
		default:
			return nil
		}
	}
	timer := time.NewTimer(backoff)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-l.r.haltSignal():
		return errors.New("run halted")
	}
}

// Retry pattern matching reads only the error and the tail of the current
// try's own transcript, so a broad pattern cannot match unrelated earlier
// output.
const retryTranscriptLines = 40

// retryMarker starts the transcript block of a retried try. openTurnLog writes
// it before the try's output, so the text after the last marker is the failed
// try's own.
const retryMarker = "--- retry "

// matchesRetry reports whether a failure's text or the tail of the failed try's
// transcript names a configured transient error. A retry appends to the same
// transcript after a marker, so only the lines after the last marker count; an
// earlier try's transient error cannot keep a later real failure retrying.
// The transcript hint's path is cut from the error text first, because a run id
// holds time digits that a short pattern such as "429" would otherwise match.
func (l *lane) matchesRetry(runErr error, logPath string) bool {
	if l.matchesRetryPattern(retryErrorText(runErr)) {
		return true
	}
	content, err := os.ReadFile(logPath) //nolint:gosec // run folder path
	if err != nil {
		return false
	}
	lines := strings.Split(strings.TrimRight(currentTryTranscript(string(content)), "\n"), "\n")
	if len(lines) > retryTranscriptLines {
		lines = lines[len(lines)-retryTranscriptLines:]
	}
	return l.matchesRetryPattern(strings.Join(lines, "\n"))
}

// currentTryTranscript returns the output after the last retry marker. A first
// try writes no marker, so its whole transcript belongs to it.
func currentTryTranscript(content string) string {
	at := strings.LastIndex(content, retryMarker)
	if at < 0 {
		return content
	}
	end := strings.IndexByte(content[at:], '\n')
	if end < 0 {
		return ""
	}
	return content[at+end+1:]
}

// retryErrorText is a turn error without the transcript hint's path. The path
// carries the run id, whose timestamp digits a short pattern like "429" can
// match by accident.
func retryErrorText(runErr error) string {
	text := runErr.Error()
	if head, _, ok := strings.Cut(text, "; transcript: "); ok {
		return head
	}
	if head, _, ok := strings.Cut(text, " (transcript: "); ok {
		return head
	}
	return text
}

// matchesRetryPattern reports whether text holds one configured pattern. The
// match ignores case, so a harness's uppercase error reads the same as a
// lowercase pattern.
func (l *lane) matchesRetryPattern(text string) bool {
	text = strings.ToLower(text)
	for _, pattern := range l.r.retryPatterns {
		if pattern == "" {
			continue
		}
		if strings.Contains(text, strings.ToLower(pattern)) {
			return true
		}
	}
	return false
}

// takeTurns runs a batch of reviewer turns in parallel. It snapshots the
// worktree and guards it once, because parallel reviewers share one tree, and
// it saves their shared step once before any goroutine starts. Marks and
// sessions settle in index order after every turn finishes.
//
// A failed turn is left in its result for the caller to word, since one batch
// can have several failures. err is the first blocked role's stop, after every
// finished turn is settled, or a guard or recorder stop.
func (l *lane) takeTurns(ctx context.Context, specs []turnSpec) ([]turnResult, error) {
	if len(specs) == 0 {
		return nil, nil
	}
	guard, err := l.snapshotTurn(mayTouchNothing())
	if err != nil {
		return nil, err
	}
	for _, spec := range specs {
		l.observe(EventReviewStarted, func(event *Event) {
			event.Agent = spec.agent
			event.AgentRole = spec.spec
			event.State = AgentWorking
			event.Detail = spec.detail
		})
		l.observeSession(spec.agent, spec.spec, l.cur().Sessions[spec.sessionKey])
	}
	if step := specs[0].step.Kind; step != "" {
		// Every reviewer in a batch runs the same kind of step, so save it once
		// here. Saving from each goroutine would race with the others' usage
		// writes.
		if err := l.saveStep(step); err != nil {
			return nil, err
		}
	}

	results := make([]turnResult, len(specs))
	errs := make([]error, len(specs))
	var wg sync.WaitGroup
	for i := range specs {
		wg.Go(func() {
			spec := specs[i]
			spec.batch = true
			result, err := l.runTurn(ctx, spec)
			results[i] = turnResult{Result: result}
			errs[i] = err
		})
	}
	wg.Wait()

	// Every reviewer has finished. A transient failure is retried before a
	// blocked reviewer waits in place, so a held retry does not delay either.
	l.retryTurns(ctx, specs, results, errs)
	holdStopReason := l.holdBlockedTurns(ctx, specs, results, errs)

	var settleErr error
	blocked := -1
	for i, spec := range specs {
		results[i].before = guard.before
		results[i].err = errs[i]
		if errs[i] != nil {
			if clearErr := l.clearBlocker(spec.role); clearErr != nil {
				errs[i] = fmt.Errorf("%w (and clearing the blocker failed: %w)", errs[i], clearErr)
				results[i].err = errs[i]
			}
			continue
		}
		if result := results[i]; result.Session != "" {
			l.cur().Sessions[spec.sessionKey] = result.Session
		}
		if results[i].Blocked {
			if blocked < 0 {
				blocked = i
			}
			continue
		}
		if err := l.clearBlocked(spec.role); err != nil && settleErr == nil {
			settleErr = err
		}
	}

	changed, guardErr := l.resetNothing(guard)
	if guardErr != nil {
		return results, guardErr
	}
	firstFailure := false
	for _, result := range results {
		if result.err != nil {
			firstFailure = true
			break
		}
	}
	if changed {
		switch {
		case blocked >= 0 || firstFailure:
			l.r.report("warning: a reviewer changed the worktree; its changes were reset")
		default:
			return results, l.recorder().Stop("a reviewer changed the worktree; its changes were reset")
		}
	}
	if settleErr != nil {
		return results, settleErr
	}
	if blocked >= 0 && !firstFailure {
		spec := specs[blocked]
		result := results[blocked]
		return results, l.stopBlockedReason(
			spec.role,
			result.Agent,
			result.Prompted,
			result.BlockRequest,
			holdStopReason,
		)
	}
	return results, nil
}

// retryTurns retries each failed reviewer whose failure matches a transient
// pattern, in index order. A retry that blocks leaves a blocked result for the
// hold pass. The batch already saved its shared step, so a retry must not save
// it again.
func (l *lane) retryTurns(
	ctx context.Context,
	specs []turnSpec,
	results []turnResult,
	errs []error,
) {
	for i, spec := range specs {
		if errs[i] == nil {
			continue
		}
		spec.batch = true
		result, runErr := results[i].Result, errs[i]
		tries := 1
		for runErr != nil && l.retryable(spec, runErr, tries) {
			tries++
			next, attempted, nextErr := l.retryAttempt(ctx, spec, result, runErr, tries)
			if !attempted {
				break
			}
			result, runErr = next, nextErr
		}
		results[i] = turnResult{Result: result}
		errs[i] = runErr
	}
}

// holdBlockedTurns holds each blocked reviewer that can wait in place, in index
// order, until one hold expires. Every hold shares the batch's one timeout, so
// the expired hold ends the pass and leaves the remaining blocked results in
// their slots for the caller to settle and stop on. It returns the stop reason a
// canceled hold should use, or "" for the saved blocker's wording.
func (l *lane) holdBlockedTurns(
	ctx context.Context,
	specs []turnSpec,
	results []turnResult,
	errs []error,
) string {
	reason := ""
	for i, spec := range specs {
		if errs[i] != nil {
			continue
		}
		result := results[i].Result
		if !result.Blocked || !l.canHold(spec) {
			continue
		}
		// The batch already saved its shared step, so a held re-run must not
		// save it again.
		spec.batch = true
		held, holdErr := l.holdTurn(ctx, spec, result)
		results[i] = turnResult{Result: held}
		if holdErr == nil {
			continue
		}
		if expired, ok := errors.AsType[*holdExpired](holdErr); ok {
			if reason == "" {
				reason = expired.reason
			}
			errs[i] = nil
			// The first hold used the batch's one timeout. Holding another
			// reviewer would wait past that limit and overwrite the slots with
			// a second role. Leave the rest blocked for the settle and stop.
			break
		}
		errs[i] = holdErr
	}
	return reason
}

// observeTurnStart sends the event a turn opens with. Only the worker's turns
// have a started event; reviewers share a batch event.
func (l *lane) observeTurnStart(spec turnSpec) {
	if spec.agent != 0 {
		return
	}
	l.observe(EventWorkerStarted, func(event *Event) {
		event.Agent = 0
		event.AgentRole = spec.spec
		event.State = AgentWorking
		event.Detail = spec.detail
	})
}

// runTurn reads the role's session, builds its request, and runs the harness.
func (l *lane) runTurn(ctx context.Context, spec turnSpec) (harness.Result, error) {
	return l.callHarness(ctx, spec, l.turnRequest(spec))
}

// answerTurn rebuilds the turn's request and settles the new turn a person's
// answer started. The settle runs under the run context with the usual call
// timeout, like any turn; only the wait for the answer to start is bounded by
// the hold. It re-reads the request path after the call, so a second question
// keeps the hold and none ends it.
func (l *lane) answerTurn(ctx context.Context, spec turnSpec) (harness.Result, error) {
	holder, ok := spec.adapter.(harness.Holder)
	if !ok {
		return harness.Result{}, errors.New("adapter cannot take an answer")
	}
	return l.harnessCall(ctx, spec, l.turnRequest(spec), holder.Answered)
}

// roleEffort returns the role's own effort, or the fallback when it names none.
// Final gate turns pass implement.final.effort as the fallback; every other
// turn leaves spec.effort empty and turnRequest reads the role directly. An
// empty result means the harness default.
func roleEffort(role Role, fallback string) string {
	if role.Effort != "" {
		return role.Effort
	}
	return fallback
}

// turnRequest builds the harness request for one role turn. An explicit
// spec.effort wins; otherwise the role's own effort applies.
func (l *lane) turnRequest(spec turnSpec) harness.Request {
	effort := spec.effort
	if effort == "" {
		effort = spec.spec.Effort
	}
	return harness.Request{
		Dir:           l.worktree.Dir,
		Prompt:        spec.prompt,
		System:        spec.system,
		Mode:          harness.Batch,
		Model:         modelFor(l.r.opts.Config, spec.spec),
		Effort:        effort,
		Session:       l.cur().Sessions[spec.sessionKey],
		Permissions:   l.workerPermissions(),
		Role:          spec.role,
		Step:          spec.step,
		ResumePending: l.resumePending(spec.role),
	}
}

// turnGuard is the state a turn may not change, read before the call and
// checked after it on every outcome: success, block, or failure. It undoes
// whatever the turn's may-touch policy forbids. A guard stop ends the run; a
// repaired turn continues with a warning.
type turnGuard struct {
	touch      mayTouch
	before     string // path turns and reviewer batches: the worktree tree before the turn
	head       string // the branch head before the turn
	design     string // touchWork: the design text before the turn
	designPath string // touchWork: the design file
}

// snapshotTurn reads the state a turn's may-touch policy protects. A worker
// guard needs the head and the design text but never the tree, because only a
// path turn or a reviewer batch compares trees. Writing that tree costs a git
// process per worker turn for an answer nobody reads.
func (l *lane) snapshotTurn(touch mayTouch) (turnGuard, error) {
	guard := turnGuard{touch: touch, head: l.store.head()}
	if touch.kind != touchWork {
		before, err := l.worktree.Tree()
		if err != nil {
			return guard, err
		}
		guard.before = before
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
	case touchNothing:
		changed, err := l.resetNothing(guard)
		if err != nil {
			return err
		}
		if changed {
			return l.recorder().Stop("a reviewer changed the worktree; its changes were reset")
		}
	}
	return nil
}

// resetNothing resets the worktree to the tree the batch started from and
// reports whether a reviewer changed anything. A batch result decides whether a
// change stops the run or only warns beside a block.
func (l *lane) resetNothing(guard turnGuard) (bool, error) {
	post, err := l.worktree.Tree()
	if err != nil {
		return false, err
	}
	if post == guard.before {
		return false, nil
	}
	if err := l.worktree.ResetToTree(guard.before); err != nil {
		return true, l.recorder().Stop(fmt.Sprintf("a reviewer changed the worktree and the reset failed: %v", err))
	}
	return true, nil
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
	if !failed {
		// The file the turn may write is itself a change, so a tree comparison
		// cannot tell a good turn from a stray edit. Name the changed paths
		// first: a turn that wrote only its file needs no repair.
		only, err := l.changedOnlyPath(guard, post)
		if err != nil {
			return err
		}
		if only {
			return nil
		}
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

// changedOnlyPath reports whether a turn changed its configured file and nothing
// else. ChangedBetweenTrees reads worktree-relative paths, so the guard's path is
// compared in that form.
func (l *lane) changedOnlyPath(guard turnGuard, post string) (bool, error) {
	rel, err := filepath.Rel(l.worktree.Dir, guard.touch.path)
	if err != nil {
		return false, fmt.Errorf("locate %s in the worktree: %w", filepath.Base(guard.touch.path), err)
	}
	rel = filepath.ToSlash(filepath.Clean(rel))
	changed, err := l.worktree.ChangedBetweenTrees(guard.before, post)
	if err != nil {
		return false, fmt.Errorf("read the turn's changes: %w", err)
	}
	if len(changed) == 0 {
		return false, nil
	}
	for _, path := range changed {
		if filepath.ToSlash(filepath.Clean(path)) != rel {
			return false, nil
		}
	}
	return true, nil
}

// resumePending reports whether a role's last turn was still in flight, either
// from before a resume or from a hold in this process.
func (l *lane) resumePending(role string) bool {
	return l.cur().Pending == role
}

// abandonTurn drops a role's pending marker and its blocker after a turn that
// no longer exists. A run saved by an older binary may have stopped during its
// handoff worker turn, which the binary assembles itself now. A close-out turn
// the run stopped on still exists, so its markers stay for the resume to settle.
func (l *lane) abandonTurn(role string) error {
	cur := l.cur()
	if cur.Pending != role || cur.Step == StepCloseout {
		return nil
	}
	l.clearTask()
	return l.recorder().SaveWith(func(cur *Cursor) {
		if cur.Pending == role {
			cur.Pending = ""
		}
		if cur.Blocker != nil && cur.Blocker.Role == role {
			cur.Blocker = nil
			cur.Hold = nil
		}
	})
}

// resetMarkers drops both turn markers. A run that moves to a new phase has no
// turn in flight, so beginPhase clears what a stopped turn left behind.
func (l *lane) resetMarkers() {
	cur := l.cur()
	cur.Pending = ""
	cur.Blocker = nil
	cur.Hold = nil
}

// clearBlocked drops a completed turn's pending, blocker, and hold markers. A
// successful unblocked turn no longer waits on a person.
func (l *lane) clearBlocked(role string) error {
	cur := l.cur()
	hasPending := cur.Pending == role
	hasBlocker := cur.Blocker != nil && cur.Blocker.Role == role
	clearHold := cur.Hold != nil && (hasPending || hasBlocker)
	if !hasPending && !hasBlocker && !clearHold {
		return nil
	}
	return l.recorder().SaveWith(func(cur *Cursor) {
		if cur.Pending == role {
			cur.Pending = ""
		}
		if cur.Blocker != nil && cur.Blocker.Role == role {
			cur.Blocker = nil
		}
		if clearHold {
			cur.Hold = nil
		}
	})
}

// clearBlocker drops only the blocker and hold markers. An unblocked turn that
// later fails still no longer waits on that answer, but its pending marker
// stays so a settle error never replays an in-flight prompt.
func (l *lane) clearBlocker(role string) error {
	cur := l.cur()
	if cur.Blocker == nil || cur.Blocker.Role != role {
		return nil
	}
	return l.recorder().SaveWith(func(cur *Cursor) {
		if cur.Blocker != nil && cur.Blocker.Role == role {
			cur.Blocker = nil
			cur.Hold = nil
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
	return l.stopBlockedReason(role, agent, prompted, request, "")
}

// stopBlockedReason is stopBlocked with an explicit stop reason. An empty
// reason uses the saved blocker's wording.
func (l *lane) stopBlockedReason(
	role, agent string,
	prompted bool,
	request *harness.BlockRequest,
	reason string,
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
		// A hold that ends in a stop is a stop, not a live wait.
		cur.Hold = nil
	}); err != nil {
		return err
	}
	if reason == "" {
		reason = blockedReason(saved)
	}
	return l.recorder().Stop(reason)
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
