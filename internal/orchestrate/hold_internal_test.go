package orchestrate

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/harness"
)

// holdAdapter is a hosted adapter whose Unblocked and Answered the test
// supplies.
type holdAdapter struct {
	turnAdapterFunc

	mu       sync.Mutex
	runs     int
	unblocks int
	starts   int
	answers  int
	unblock  func(context.Context) error
	started  func(context.Context) error
	answered func(context.Context, harness.Request) (harness.Result, error)
}

func (a *holdAdapter) Unblocked(ctx context.Context) error {
	a.mu.Lock()
	a.unblocks++
	a.mu.Unlock()
	return a.unblock(ctx)
}

// AnswerStarted waits for the person's answer to start a new turn. A test that
// supplies no started function returns at once, as a pane already working does.
func (a *holdAdapter) AnswerStarted(ctx context.Context) error {
	a.mu.Lock()
	a.starts++
	a.mu.Unlock()
	if a.started != nil {
		return a.started(ctx)
	}
	return nil
}

// Answered settles a new turn after a question. A test that supplies no
// answered function runs the adapter again, as a plain answer turn would.
func (a *holdAdapter) Answered(ctx context.Context, req harness.Request) (harness.Result, error) {
	a.mu.Lock()
	a.answers++
	a.mu.Unlock()
	if a.answered != nil {
		return a.answered(ctx, req)
	}
	return a.turnAdapterFunc(ctx, req)
}

func (a *holdAdapter) counts() (runs, unblocks int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.runs, a.unblocks
}

func (a *holdAdapter) answerCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.answers
}

// TestHoldBlockedTurnSettlesOnceAndClears pins the exactly-once rule: a hosted
// turn blocked after its prompt stores the markers and a hold, settles the same
// turn through ResumePending, and clears everything on success.
func TestHoldBlockedTurnSettlesOnceAndClears(t *testing.T) {
	t.Parallel()

	l, dir, _ := newTurnLane(t)
	l.r.waitTimeout = time.Hour
	var requests []harness.Request
	adapter := &holdAdapter{unblock: func(context.Context) error { return nil }}
	adapter.turnAdapterFunc = func(_ context.Context, req harness.Request) (harness.Result, error) {
		adapter.mu.Lock()
		adapter.runs++
		run := adapter.runs
		adapter.mu.Unlock()
		requests = append(requests, req)
		if run == 1 {
			return harness.Result{Blocked: true, Prompted: true, Agent: "worker-pane", Session: "sess-1"}, nil
		}
		if err := os.WriteFile(filepath.Join(dir, "work.txt"), []byte("done\n"), 0o600); err != nil {
			return harness.Result{}, err
		}
		return harness.Result{Session: "sess-2"}, nil
	}

	_, err := l.takeTurn(context.Background(), turnSpecFor(adapter, "worker-p1-t1-a1.log"))
	require.NoError(t, err)

	runs, unblocks := adapter.counts()
	assert.Equal(t, 2, runs, "the blocked turn runs again after the agent clears")
	assert.Equal(t, 1, unblocks)
	require.Len(t, requests, 2)
	assert.True(t, requests[1].ResumePending, "the resumed turn settles the in-flight prompt")
	assert.Equal(t, "sess-1", requests[1].Session)
	assert.Empty(t, l.cur().Pending)
	assert.Nil(t, l.cur().Blocker)
	assert.Nil(t, l.cur().Hold, "a successful hold leaves no marker")
	assert.Equal(t, "sess-2", l.cur().Sessions["worker"])
	assert.FileExists(t, filepath.Join(dir, "work.txt"))
}

// TestHoldBlockedBeforePromptSendsOnce pins that a held turn blocked before its
// prompt leaves no pending marker, so the resumed turn sends the prompt once.
func TestHoldBlockedBeforePromptSendsOnce(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	l.r.waitTimeout = time.Hour
	var requests []harness.Request
	pendingWhileCleared := "unset"
	adapter := &holdAdapter{unblock: func(context.Context) error { return nil }}
	adapter.turnAdapterFunc = func(_ context.Context, req harness.Request) (harness.Result, error) {
		adapter.mu.Lock()
		adapter.runs++
		run := adapter.runs
		adapter.mu.Unlock()
		requests = append(requests, req)
		if run == 1 {
			return harness.Result{Blocked: true, Prompted: false, Agent: "worker-pane"}, nil
		}
		pendingWhileCleared = l.cur().Pending
		return harness.Result{Session: "sess-1"}, nil
	}

	_, err := l.takeTurn(context.Background(), turnSpecFor(adapter, "worker-p1-t1-a1.log"))
	require.NoError(t, err)

	require.Len(t, requests, 2)
	assert.False(t, requests[1].ResumePending, "the prompt is sent once the dialog is clear")
	assert.Empty(t, pendingWhileCleared, "an unprompted block never sets pending")
	assert.Empty(t, l.cur().Pending)
	assert.Nil(t, l.cur().Hold)
}

// TestHoldBlockedDeadlineStopsWithMarkers pins that a hold past its deadline
// stops with the same pending and blocker a stop saves, and that a zero timeout
// keeps today's immediate stop with no hold.
func TestHoldBlockedDeadlineStopsWithMarkers(t *testing.T) {
	t.Parallel()

	t.Run("deadline", func(t *testing.T) {
		t.Parallel()
		l, _, _ := newTurnLane(t)
		l.r.opts.Now = time.Now
		l.r.waitTimeout = 20 * time.Millisecond
		adapter := &holdAdapter{unblock: func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		}}
		adapter.turnAdapterFunc = func(context.Context, harness.Request) (harness.Result, error) {
			adapter.mu.Lock()
			adapter.runs++
			adapter.mu.Unlock()
			return harness.Result{Blocked: true, Prompted: true, Agent: "worker-pane", Session: "sess-1"}, nil
		}

		_, err := l.takeTurn(context.Background(), turnSpecFor(adapter, "worker-p1-t1-a1.log"))
		require.ErrorIs(t, err, ErrStopped)
		assert.Equal(t, "worker", l.cur().Pending)
		require.NotNil(t, l.cur().Blocker)
		assert.Equal(t, "worker", l.cur().Blocker.Role)
		assert.Nil(t, l.cur().Hold, "a stop is not a live hold")
		assert.Contains(t, l.r.run.StopReason, "blocked")

		runs, _ := adapter.counts()
		assert.Equal(t, 1, runs, "the turn is not re-run after the deadline")
	})

	t.Run("zero timeout", func(t *testing.T) {
		t.Parallel()
		l, _, _ := newTurnLane(t)
		l.r.waitTimeout = 0
		adapter := &holdAdapter{unblock: func(context.Context) error { return nil }}
		adapter.turnAdapterFunc = func(context.Context, harness.Request) (harness.Result, error) {
			adapter.mu.Lock()
			adapter.runs++
			adapter.mu.Unlock()
			return harness.Result{Blocked: true, Prompted: true, Agent: "worker-pane"}, nil
		}

		_, err := l.takeTurn(context.Background(), turnSpecFor(adapter, "worker-p1-t1-a1.log"))
		require.ErrorIs(t, err, ErrStopped)
		_, unblocks := adapter.counts()
		assert.Zero(t, unblocks, "a zero timeout never waits")
		assert.Nil(t, l.cur().Hold)
		assert.Equal(t, "worker", l.cur().Pending)
		require.NotNil(t, l.cur().Blocker)
	})
}

// TestHoldBlockedAgainKeepsFirstDeadline pins that a turn which blocks again
// after clearing stays in the same hold under its original deadline.
func TestHoldBlockedAgainKeepsFirstDeadline(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	l.r.waitTimeout = time.Hour
	var first Hold
	adapter := &holdAdapter{}
	adapter.unblock = func(context.Context) error {
		_, unblocks := adapter.counts()
		require.NotNil(t, l.cur().Hold)
		if unblocks == 1 {
			first = *l.cur().Hold
		} else {
			assert.Equal(t, first.Since, l.cur().Hold.Since, "the hold keeps its start")
			assert.Equal(t, first.Until, l.cur().Hold.Until, "the hold keeps its first deadline")
		}
		return nil
	}
	adapter.turnAdapterFunc = func(context.Context, harness.Request) (harness.Result, error) {
		adapter.mu.Lock()
		adapter.runs++
		run := adapter.runs
		adapter.mu.Unlock()
		if run < 3 {
			return harness.Result{Blocked: true, Prompted: true, Agent: "worker-pane", Session: "sess-1"}, nil
		}
		return harness.Result{Session: "sess-2"}, nil
	}

	_, err := l.takeTurn(context.Background(), turnSpecFor(adapter, "worker-p1-t1-a1.log"))
	require.NoError(t, err)
	runs, unblocks := adapter.counts()
	assert.Equal(t, 3, runs)
	assert.Equal(t, 2, unblocks)
	assert.Nil(t, l.cur().Hold)
	assert.Empty(t, l.cur().Pending)
	assert.Nil(t, l.cur().Blocker)
}

// TestHoldBlockedClearsThenAsksQuestion pins the seam between a dialog hold and
// a question hold: the person clears the dialog and the resumed turn ends with a
// request file. The lane must hold that request as a question under the first
// deadline, not drop it, and only settle once the answer turn runs.
func TestHoldBlockedClearsThenAsksQuestion(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	l.r.waitTimeout = time.Hour
	logName := "worker-p1-t1-a1.log"
	requestPath := l.blockRequestPath(logName)

	var first Hold
	adapter := &holdAdapter{}
	adapter.turnAdapterFunc = func(context.Context, harness.Request) (harness.Result, error) {
		adapter.mu.Lock()
		adapter.runs++
		run := adapter.runs
		adapter.mu.Unlock()
		if run == 1 {
			return harness.Result{Blocked: true, Prompted: true, Agent: "worker-pane", Session: "sess-1"}, nil
		}
		// The cleared dialog's turn settles, then asks a question.
		writeBlockRequest(t, requestPath)
		return harness.Result{Session: "sess-2"}, nil
	}
	adapter.unblock = func(context.Context) error {
		require.NotNil(t, l.cur().Hold)
		assert.Equal(t, HoldBlocked, l.cur().Hold.Kind)
		first = *l.cur().Hold
		return nil
	}
	adapter.started = func(context.Context) error {
		require.NotNil(t, l.cur().Hold, "the request keeps the lane waiting as a question")
		assert.Equal(t, HoldQuestion, l.cur().Hold.Kind)
		assert.Equal(t, first.Since, l.cur().Hold.Since, "the question keeps the first hold's start")
		assert.Equal(t, first.Until, l.cur().Hold.Until, "the question keeps the first deadline")
		require.NotNil(t, l.cur().Blocker)
		assert.Equal(t, "Which way?", l.cur().Blocker.Question)
		return nil
	}
	adapter.answered = func(context.Context, harness.Request) (harness.Result, error) {
		assert.Nil(t, l.cur().Hold, "the answer turn works, so the hold is gone")
		return harness.Result{Session: "sess-3"}, nil
	}

	_, err := l.takeTurn(context.Background(), turnSpecFor(adapter, logName))
	require.NoError(t, err)

	runs, unblocks := adapter.counts()
	assert.Equal(t, 2, runs, "the dialog turn and its resumed run")
	assert.Equal(t, 1, unblocks)
	assert.Equal(t, 1, adapter.answerCount(), "the request is settled by one answer turn")
	assert.Empty(t, l.cur().Pending)
	assert.Nil(t, l.cur().Blocker)
	assert.Nil(t, l.cur().Hold)
	assert.Equal(t, "sess-3", l.cur().Sessions["worker"])
}

// TestHoldBlockedContextStopsWithMarkers pins each context exit: a canceled
// context and a run deadline each end the hold as a stop with its markers.
func TestHoldBlockedContextStopsWithMarkers(t *testing.T) {
	t.Parallel()

	t.Run("canceled", func(t *testing.T) {
		t.Parallel()
		l, _, _ := newTurnLane(t)
		l.r.opts.Now = time.Now
		l.r.waitTimeout = time.Hour
		ctx, cancel := context.WithCancel(context.Background())
		adapter := &holdAdapter{unblock: func(context.Context) error {
			cancel()
			return context.Canceled
		}}
		adapter.turnAdapterFunc = func(context.Context, harness.Request) (harness.Result, error) {
			return harness.Result{Blocked: true, Prompted: true, Agent: "worker-pane"}, nil
		}

		_, err := l.takeTurn(ctx, turnSpecFor(adapter, "worker-p1-t1-a1.log"))
		require.ErrorIs(t, err, ErrStopped)
		assert.Contains(t, l.r.run.StopReason, "canceled")
		assert.Equal(t, "worker", l.cur().Pending)
		require.NotNil(t, l.cur().Blocker)
		assert.Nil(t, l.cur().Hold)
	})

	t.Run("run deadline", func(t *testing.T) {
		t.Parallel()
		l, _, _ := newTurnLane(t)
		l.r.opts.Now = time.Now
		l.r.waitTimeout = time.Hour
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		defer cancel()
		adapter := &holdAdapter{unblock: func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		}}
		adapter.turnAdapterFunc = func(context.Context, harness.Request) (harness.Result, error) {
			return harness.Result{Blocked: true, Prompted: true, Agent: "worker-pane"}, nil
		}

		_, err := l.takeTurn(ctx, turnSpecFor(adapter, "worker-p1-t1-a1.log"))
		require.ErrorIs(t, err, ErrStopped)
		assert.Contains(t, l.r.run.StopReason, "max_run_duration reached")
		assert.Equal(t, "worker", l.cur().Pending)
		require.NotNil(t, l.cur().Blocker)
		assert.Nil(t, l.cur().Hold)
	})
}

// TestTakeTurnsHoldsBlockedReviewer pins the batch hold: the other reviewers
// finish, the blocked one waits in place, settles the same turn through
// ResumePending, and clears every marker before the batch returns.
func TestTakeTurnsHoldsBlockedReviewer(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	l.r.waitTimeout = time.Hour

	verdictOne := l.runFile("reviewer-1.md")
	verdictTwo := l.runFile("reviewer-2.md")
	adapterOne := turnAdapterFunc(func(context.Context, harness.Request) (harness.Result, error) {
		writeTurnVerdict(t, verdictOne)
		return harness.Result{Session: "sess-1"}, nil
	})
	var requests []harness.Request
	blocked := &holdAdapter{}
	blocked.turnAdapterFunc = func(_ context.Context, req harness.Request) (harness.Result, error) {
		blocked.mu.Lock()
		blocked.runs++
		run := blocked.runs
		blocked.mu.Unlock()
		requests = append(requests, req)
		if run == 1 {
			return harness.Result{Blocked: true, Prompted: true, Agent: "reviewer-pane", Session: "sess-2"}, nil
		}
		writeTurnVerdict(t, verdictTwo)
		return harness.Result{Session: "sess-2b"}, nil
	}
	var held Hold
	blocked.unblock = func(context.Context) error {
		assert.Equal(t, "reviewer-2", l.cur().Pending)
		require.NotNil(t, l.cur().Blocker)
		assert.Equal(t, "reviewer-2", l.cur().Blocker.Role)
		require.NotNil(t, l.cur().Hold)
		held = *l.cur().Hold
		return nil
	}

	results, err := l.takeTurns(context.Background(), []turnSpec{
		turnReviewerSpec(adapterOne, "reviewer-1", "reviewer-1-p1-a1.log", verdictOne),
		turnReviewerSpec(blocked, "reviewer-2", "reviewer-2-p1-a1.log", verdictTwo),
	})
	require.NoError(t, err)
	require.Len(t, results, 2)
	assert.False(t, results[1].Blocked, "the held reviewer settles before the batch returns")
	assert.Equal(t, HoldBlocked, held.Kind)
	require.Len(t, requests, 2)
	assert.True(t, requests[1].ResumePending, "the held reviewer settles its in-flight prompt")
	assert.Equal(t, "sess-2", requests[1].Session)
	assert.Empty(t, l.cur().Pending)
	assert.Nil(t, l.cur().Blocker)
	assert.Nil(t, l.cur().Hold, "a successful batch hold leaves no marker")
	assert.Equal(t, "sess-1", l.cur().Sessions["reviewer-1"])
	assert.Equal(t, "sess-2b", l.cur().Sessions["reviewer-2"])
	assert.FileExists(t, verdictOne)
	assert.FileExists(t, verdictTwo)
}

// TestTakeTurnsHoldsReviewersInIndexOrder pins that a batch with several
// blocked reviewers waits for them one at a time, in index order.
func TestTakeTurnsHoldsReviewersInIndexOrder(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	l.r.waitTimeout = time.Hour

	var order []string
	reviewer := func(role string) *holdAdapter {
		adapter := &holdAdapter{}
		adapter.turnAdapterFunc = func(context.Context, harness.Request) (harness.Result, error) {
			adapter.mu.Lock()
			adapter.runs++
			run := adapter.runs
			adapter.mu.Unlock()
			if run == 1 {
				return harness.Result{Blocked: true, Prompted: true, Agent: role, Session: role + "-prompt"}, nil
			}
			return harness.Result{Session: role + "-settled"}, nil
		}
		adapter.unblock = func(context.Context) error {
			order = append(order, role)
			return nil
		}
		return adapter
	}
	one := reviewer("reviewer-1")
	two := reviewer("reviewer-2")

	_, err := l.takeTurns(context.Background(), []turnSpec{
		turnReviewerSpec(one, "reviewer-1", "reviewer-1-p1-a1.log", l.runFile("reviewer-1.md")),
		turnReviewerSpec(two, "reviewer-2", "reviewer-2-p1-a1.log", l.runFile("reviewer-2.md")),
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"reviewer-1", "reviewer-2"}, order)
	assert.Equal(t, "reviewer-1-settled", l.cur().Sessions["reviewer-1"])
	assert.Equal(t, "reviewer-2-settled", l.cur().Sessions["reviewer-2"])
	assert.Empty(t, l.cur().Pending)
	assert.Nil(t, l.cur().Blocker)
	assert.Nil(t, l.cur().Hold)
}

// TestTakeTurnsHoldDeadlineStops pins that a reviewer hold past its deadline
// stops the batch with the same pending and blocker a stop saves, while the
// other reviewers keep their sessions.
func TestTakeTurnsHoldDeadlineStops(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	l.r.opts.Now = time.Now
	l.r.waitTimeout = 20 * time.Millisecond

	adapterOne := turnAdapterFunc(func(context.Context, harness.Request) (harness.Result, error) {
		return harness.Result{Session: "sess-1"}, nil
	})
	blocked := &holdAdapter{unblock: func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}}
	blocked.turnAdapterFunc = func(context.Context, harness.Request) (harness.Result, error) {
		blocked.mu.Lock()
		blocked.runs++
		blocked.mu.Unlock()
		return harness.Result{Blocked: true, Prompted: true, Agent: "reviewer-pane", Session: "sess-2"}, nil
	}

	results, err := l.takeTurns(context.Background(), []turnSpec{
		turnReviewerSpec(adapterOne, "reviewer-1", "reviewer-1-p1-a1.log", l.runFile("reviewer-1.md")),
		turnReviewerSpec(blocked, "reviewer-2", "reviewer-2-p1-a1.log", l.runFile("reviewer-2.md")),
	})
	require.ErrorIs(t, err, ErrStopped)
	require.Len(t, results, 2)
	assert.True(t, results[1].Blocked, "the expired hold leaves the blocked result for the stop")
	assert.Equal(t, "reviewer-2", l.cur().Pending)
	require.NotNil(t, l.cur().Blocker)
	assert.Equal(t, "reviewer-2", l.cur().Blocker.Role)
	assert.Nil(t, l.cur().Hold, "a stop is not a live hold")
	assert.Equal(t, "sess-1", l.cur().Sessions["reviewer-1"], "the other reviewer still settles")
	assert.Contains(t, l.r.run.StopReason, "blocked")
}

// TestTakeTurnsStopsAfterFirstHoldExpires pins that a batch spends one hold
// timeout, not one per blocked reviewer. The first expired hold leaves the later
// blocked reviewers for the settle and stop, so no second wait can overwrite the
// saved role or double the batch's wait.
func TestTakeTurnsStopsAfterFirstHoldExpires(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	l.r.opts.Now = time.Now
	// The timeout is long enough that the tree snapshot and reset around the
	// batch stay well inside one hold's share of the timing bound. A slow or
	// loaded machine can spend hundreds of milliseconds on git here, so leave
	// generous room around the one hold the batch may wait.
	l.r.waitTimeout = 2 * time.Second

	var secondUnblocks int
	blocked := func(role string, second bool) *holdAdapter {
		adapter := &holdAdapter{}
		adapter.turnAdapterFunc = func(context.Context, harness.Request) (harness.Result, error) {
			return harness.Result{Blocked: true, Prompted: true, Agent: role, Session: "sess-" + role}, nil
		}
		adapter.unblock = func(ctx context.Context) error {
			if second {
				secondUnblocks++
			}
			<-ctx.Done()
			return ctx.Err()
		}
		return adapter
	}
	one := blocked("reviewer-1", false)
	two := blocked("reviewer-2", true)

	start := time.Now()
	results, err := l.takeTurns(context.Background(), []turnSpec{
		turnReviewerSpec(one, "reviewer-1", "reviewer-1-p1-a1.log", l.runFile("reviewer-1.md")),
		turnReviewerSpec(two, "reviewer-2", "reviewer-2-p1-a1.log", l.runFile("reviewer-2.md")),
	})
	elapsed := time.Since(start)

	require.ErrorIs(t, err, ErrStopped)
	require.Len(t, results, 2)
	assert.Zero(t, secondUnblocks, "the first expired hold stops the batch instead of holding reviewer 2")
	assert.True(t, results[0].Blocked)
	assert.True(t, results[1].Blocked, "the later reviewer stays blocked for the settle and stop")
	assert.Less(t, elapsed, 2*l.r.waitTimeout, "the batch stops within one hold timeout")
	assert.Equal(t, "reviewer-1", l.cur().Pending)
	require.NotNil(t, l.cur().Blocker)
	assert.Equal(t, "reviewer-1", l.cur().Blocker.Role)
	assert.Nil(t, l.cur().Hold, "a stop is not a live hold")
}

// TestHoldQuestionAnswersInPane pins the question hold: a hosted request waits
// for the person's answer in the pane, a second request keeps the same hold, and
// no request ends it with every marker cleared.
func TestHoldQuestionAnswersInPane(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	l.r.waitTimeout = time.Hour
	logName := "worker-p1-t1-a1.log"
	requestPath := l.blockRequestPath(logName)
	adapter := &holdAdapter{}
	adapter.turnAdapterFunc = func(context.Context, harness.Request) (harness.Result, error) {
		writeBlockRequest(t, requestPath)
		return harness.Result{Session: "sess-1"}, nil
	}
	answers := 0
	adapter.started = func(context.Context) error {
		require.NotNil(t, l.cur().Hold, "the lane waits on this answer")
		assert.Equal(t, HoldQuestion, l.cur().Hold.Kind)
		return nil
	}
	adapter.answered = func(context.Context, harness.Request) (harness.Result, error) {
		answers++
		assert.Nil(t, l.cur().Hold, "the answer turn works, so the hold is gone")
		if answers == 1 {
			// The agent asks another question after the first answer.
			writeBlockRequest(t, requestPath)
			return harness.Result{Session: "sess-2"}, nil
		}
		return harness.Result{Session: "sess-3"}, nil
	}

	_, err := l.takeTurn(context.Background(), turnSpecFor(adapter, logName))
	require.NoError(t, err)

	assert.Equal(t, 2, adapter.answerCount(), "each answer is a new turn, and a second request holds again")
	assert.Empty(t, l.cur().Pending, "the question turn finished, so no prompt is in flight")
	assert.Nil(t, l.cur().Blocker)
	assert.Nil(t, l.cur().Hold, "the second answer ends the hold")
	assert.Equal(t, "sess-3", l.cur().Sessions["worker"])
}

// TestHoldQuestionSettlesAfterTheHoldDeadline pins that only the wait for the
// answer to start is bounded by the hold. An answer given before Until whose
// turn settles after it still returns its result, so the run does not stop.
func TestHoldQuestionSettlesAfterTheHoldDeadline(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	l.r.opts.Now = time.Now
	l.r.waitTimeout = 20 * time.Millisecond
	logName := "worker-p1-t1-a1.log"
	requestPath := l.blockRequestPath(logName)
	adapter := &holdAdapter{}
	adapter.turnAdapterFunc = func(context.Context, harness.Request) (harness.Result, error) {
		writeBlockRequest(t, requestPath)
		return harness.Result{Session: "sess-1"}, nil
	}
	started := make(chan struct{})
	adapter.started = func(context.Context) error {
		close(started)
		return nil
	}
	adapter.answered = func(ctx context.Context, _ harness.Request) (harness.Result, error) {
		<-started
		// The answer turn starts before the hold's deadline and settles after it.
		time.Sleep(60 * time.Millisecond)
		if err := ctx.Err(); err != nil {
			return harness.Result{}, err
		}
		return harness.Result{Session: "sess-2"}, nil
	}

	_, err := l.takeTurn(context.Background(), turnSpecFor(adapter, logName))
	require.NoError(t, err, "a settle past the hold deadline is not a hold timeout")
	assert.Equal(t, 1, adapter.answerCount())
	assert.Equal(t, "sess-2", l.cur().Sessions["worker"], "the answer turn's result is used")
	assert.Empty(t, l.r.run.StopReason, "the run does not stop mid-turn")
	assert.Nil(t, l.cur().Hold)
	assert.Nil(t, l.cur().Blocker)
}

// TestHoldQuestionHeadlessStops pins that a request from a headless harness
// still stops at once, since no live session can take an answer.
func TestHoldQuestionHeadlessStops(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	l.r.waitTimeout = time.Hour
	logName := "worker-p1-t1-a1.log"
	requestPath := l.blockRequestPath(logName)
	adapter := turnAdapterFunc(func(context.Context, harness.Request) (harness.Result, error) {
		writeBlockRequest(t, requestPath)
		return harness.Result{Session: "sess-1", Prompted: true}, nil
	})

	_, err := l.takeTurn(context.Background(), turnSpecFor(adapter, logName))
	require.ErrorIs(t, err, ErrStopped)
	assert.Equal(t, "worker", l.cur().Pending)
	require.NotNil(t, l.cur().Blocker)
	assert.Equal(t, "Which way?", l.cur().Blocker.Question)
	assert.Nil(t, l.cur().Hold, "a headless request is a stop, not a hold")
}

// TestTakeTurnsHoldsQuestionReviewer pins that a reviewer's request is held in
// the batch: the other verdicts settle, the waited reviewer's verdict is read
// after the answer, and the batch clears every marker.
func TestTakeTurnsHoldsQuestionReviewer(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	l.r.waitTimeout = time.Hour
	verdictOne := l.runFile("reviewer-1.md")
	verdictTwo := l.runFile("reviewer-2.md")
	adapterOne := turnAdapterFunc(func(context.Context, harness.Request) (harness.Result, error) {
		writeTurnVerdict(t, verdictOne)
		return harness.Result{Session: "sess-1"}, nil
	})
	logName := "reviewer-2-p1-a1.log"
	requestPath := l.blockRequestPath(logName)
	asked := &holdAdapter{}
	asked.turnAdapterFunc = func(context.Context, harness.Request) (harness.Result, error) {
		writeBlockRequest(t, requestPath)
		return harness.Result{Session: "sess-2"}, nil
	}
	asked.started = func(context.Context) error {
		require.NotNil(t, l.cur().Hold, "the reviewer waits on this answer")
		assert.Equal(t, HoldQuestion, l.cur().Hold.Kind)
		return nil
	}
	asked.answered = func(context.Context, harness.Request) (harness.Result, error) {
		assert.Nil(t, l.cur().Hold, "the answer turn works, so the hold is gone")
		writeTurnVerdict(t, verdictTwo)
		return harness.Result{Session: "sess-2b"}, nil
	}

	results, err := l.takeTurns(context.Background(), []turnSpec{
		turnReviewerSpec(adapterOne, "reviewer-1", "reviewer-1-p1-a1.log", verdictOne),
		turnReviewerSpec(asked, "reviewer-2", logName, verdictTwo),
	})
	require.NoError(t, err)
	require.Len(t, results, 2)
	assert.False(t, results[1].Blocked, "the answered reviewer settles before the batch returns")
	assert.Equal(t, 1, asked.answerCount())
	assert.Empty(t, l.cur().Pending)
	assert.Nil(t, l.cur().Blocker)
	assert.Nil(t, l.cur().Hold)
	assert.Equal(t, "sess-1", l.cur().Sessions["reviewer-1"])
	assert.Equal(t, "sess-2b", l.cur().Sessions["reviewer-2"])
	assert.FileExists(t, verdictOne)
	assert.FileExists(t, verdictTwo)
}

// TestHoldEndsWhenRunHalts pins that a sibling lane's stop ends a hold as a
// halt with the markers a stop saves, and that the hold leaves the sibling
// lane free to do its own turn.
func TestHoldEndsWhenRunHalts(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	l.r.opts.Now = time.Now
	l.r.waitTimeout = time.Hour
	waiting := make(chan struct{})
	adapter := &holdAdapter{}
	adapter.turnAdapterFunc = func(context.Context, harness.Request) (harness.Result, error) {
		return harness.Result{Blocked: true, Prompted: true, Agent: "worker-pane", Session: "sess-1"}, nil
	}
	adapter.unblock = func(ctx context.Context) error {
		close(waiting)
		<-ctx.Done()
		return ctx.Err()
	}

	done := make(chan error, 1)
	go func() {
		_, err := l.takeTurn(context.Background(), turnSpecFor(adapter, "worker-p1-t1-a1.log"))
		done <- err
	}()
	<-waiting

	sibling := &lane{
		r:        l.r,
		store:    &groupProgress{r: l.r, index: 0, state: &LaneState{Phase: 2, Task: 1, Sessions: map[string]string{}}},
		worktree: l.worktree,
		changes:  l.changes,
	}
	l.r.run.Group = &GroupState{
		Base:  l.r.run.Base,
		Lanes: []LaneState{*sibling.store.(*groupProgress).state},
	}
	siblingAdapter := turnAdapterFunc(func(context.Context, harness.Request) (harness.Result, error) {
		return harness.Result{Session: "sess-sibling"}, nil
	})
	_, err := sibling.takeTurn(context.Background(), turnSpecFor(siblingAdapter, "worker-p2-t1-a1.log"))
	require.NoError(t, err, "a sibling lane runs while the other holds")
	require.NotNil(t, l.cur().Hold, "the held lane is still waiting")

	_ = l.r.runRecorder().Stop("sibling stopped")
	require.ErrorIs(t, <-done, ErrStopped)
	assert.Contains(t, l.r.run.StopReason, "sibling stopped")
	assert.Equal(t, "worker", l.cur().Pending)
	require.NotNil(t, l.cur().Blocker)
	assert.Nil(t, l.cur().Hold, "a halted hold clears its live marker")
}

// TestResumeRunClearsStaleHold pins that a crashed run's saved hold is dropped
// when the resume loads the record.
func TestResumeRunClearsStaleHold(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	runs := NewStore(dir)
	run, err := runs.New("test-slug", "careful", time.Unix(0, 0).UTC())
	require.NoError(t, err)
	run.Worktree = "/tmp/worktree"
	run.Branch = "gv/test-slug"
	run.Base = "abc123"
	run.Status = Stopped
	run.Pending = "worker"
	run.Blocker = &Blocker{Role: "worker", Agent: "worker-pane"}
	run.Hold = &Hold{
		Kind:  HoldBlocked,
		Since: time.Unix(0, 0).UTC(),
		Until: time.Unix(3600, 0).UTC(),
	}
	run.Group = &GroupState{Lanes: make([]LaneState, 1)}
	run.Group.Lanes[0].Hold = &Hold{Kind: HoldQuestion}
	require.NoError(t, runs.Save(run))

	plan := ResumePlan{
		RunID: run.ID,
		Roles: Roles{Worker: Role{Harness: "fake"}, MaxRounds: 1},
	}
	loaded, _, err := resumeRun(runs, Options{Slug: "test-slug", Plan: &plan})
	require.NoError(t, err)
	assert.Nil(t, loaded.Hold, "the run's stale hold is cleared on load")
	require.NotNil(t, loaded.Group)
	assert.Nil(t, loaded.Group.Lanes[0].Hold, "a group lane's stale hold is cleared on load")
	assert.Equal(t, "worker", loaded.Pending, "the pending marker survives for the resume")
	require.NotNil(t, loaded.Blocker)
}
