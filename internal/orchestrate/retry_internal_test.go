package orchestrate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/harness"
)

// configureRetry turns retries on for one test lane with a fast backoff.
func configureRetry(l *lane, maxTries int, patterns ...string) {
	l.r.retryMaxTries = maxTries
	l.r.retryBackoff = time.Millisecond
	l.r.retryPatterns = patterns
}

// TestRetryTransientFailureRunsAgain pins the retry shape: a headless turn that
// fails with a matching error twice and then succeeds runs three tries, reuses
// the session each failure named, appends a marker per retry, and leaves no hold.
func TestRetryTransientFailureRunsAgain(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	configureRetry(l, 3, "429")

	var requests []harness.Request
	runs := 0
	adapter := turnAdapterFunc(func(_ context.Context, req harness.Request) (harness.Result, error) {
		runs++
		requests = append(requests, req)
		if runs < 3 {
			if _, err := fmt.Fprintln(req.Stdout, "429 Too Many Requests"); err != nil {
				return harness.Result{}, err
			}
			return harness.Result{Session: fmt.Sprintf("sess-%d", runs), ExitCode: 1}, nil
		}
		return harness.Result{Session: "sess-done"}, nil
	})
	before := l.cur().Budgets

	_, err := l.takeTurn(context.Background(), turnSpecFor(adapter, "worker-p1-t1-a1.log"))
	require.NoError(t, err)

	assert.Equal(t, 3, runs)
	require.Len(t, requests, 3)
	assert.Equal(t, "sess-1", requests[1].Session, "the retry reuses the failed try's session")
	assert.Equal(t, "sess-2", requests[2].Session)
	assert.Equal(t, before, l.cur().Budgets, "retries spend no round or no-change budget")
	assert.Nil(t, l.cur().Hold, "a successful retry clears its hold")
	assert.Empty(t, l.cur().Pending)
	assert.Nil(t, l.cur().Blocker)
	assert.Equal(t, "sess-done", l.cur().Sessions["worker"])

	content, err := os.ReadFile(l.turnLogPath("worker-p1-t1-a1.log"))
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(string(content), "--- retry 2/3 ---"))
	assert.Equal(t, 1, strings.Count(string(content), "--- retry 3/3 ---"))
	assert.Contains(t, string(content), "429 Too Many Requests")
}

// TestRetryMatchesTranscriptTail pins that a retry can match the tail of the
// turn transcript even when the error text says nothing about the transient
// cause.
func TestRetryMatchesTranscriptTail(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	configureRetry(l, 2, "connection reset")

	runs := 0
	adapter := turnAdapterFunc(func(_ context.Context, req harness.Request) (harness.Result, error) {
		runs++
		if runs == 1 {
			if _, err := fmt.Fprintln(req.Stdout, "read tcp: connection reset by peer"); err != nil {
				return harness.Result{}, err
			}
			return harness.Result{Session: "sess-1", ExitCode: 1}, nil
		}
		return harness.Result{Session: "sess-2"}, nil
	})

	_, err := l.takeTurn(context.Background(), turnSpecFor(adapter, "worker-p1-t1-a1.log"))
	require.NoError(t, err)
	assert.Equal(t, 2, runs)
	assert.Nil(t, l.cur().Hold)
}

// TestRetryIgnoresTranscriptPath pins that the run id in the transcript hint
// is not searched: its timestamp digits could match a short pattern such as
// "429" and retry a real failure.
func TestRetryIgnoresTranscriptPath(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	configureRetry(l, 2, l.r.run.ID)

	runs := 0
	adapter := turnAdapterFunc(func(context.Context, harness.Request) (harness.Result, error) {
		runs++
		return harness.Result{ExitCode: 1}, nil
	})

	_, err := l.takeTurn(context.Background(), turnSpecFor(adapter, "worker-p1-t1-a1.log"))
	require.Error(t, err)
	assert.Equal(t, 1, runs, "the transcript hint's run id does not match")
}

// TestRetryMatchesOnlyCurrentTry pins that an earlier try's transient error
// cannot keep a later real failure retrying. Each retry appends to the same
// transcript after a marker, so only the text after the last marker counts.
func TestRetryMatchesOnlyCurrentTry(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	configureRetry(l, 3, "429")

	runs := 0
	adapter := turnAdapterFunc(func(_ context.Context, req harness.Request) (harness.Result, error) {
		runs++
		if runs == 1 {
			if _, err := fmt.Fprintln(req.Stdout, "429 Too Many Requests"); err != nil {
				return harness.Result{}, err
			}
			return harness.Result{Session: "sess-1", ExitCode: 1}, nil
		}
		if _, err := fmt.Fprintln(req.Stdout, "a real failure"); err != nil {
			return harness.Result{}, err
		}
		return harness.Result{Session: "sess-2", ExitCode: 1}, nil
	})

	_, err := l.takeTurn(context.Background(), turnSpecFor(adapter, "worker-p1-t1-a1.log"))
	require.Error(t, err)
	assert.NotContains(t, retryErrorText(err), "429", "the failure is the current try's")
	assert.Equal(t, 2, runs, "the earlier try's 429 does not spend the rest of the budget")
	assert.Nil(t, l.cur().Hold)
}

// TestRetryStopsOnNonMatchingFailure pins that a real failure still stops on
// its first try.
func TestRetryStopsOnNonMatchingFailure(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	configureRetry(l, 3, "429")

	runs := 0
	adapter := turnAdapterFunc(func(context.Context, harness.Request) (harness.Result, error) {
		runs++
		return harness.Result{ExitCode: 1}, nil
	})

	_, err := l.takeTurn(context.Background(), turnSpecFor(adapter, "worker-p1-t1-a1.log"))
	require.Error(t, err)
	_, ok := errors.AsType[*turnFailure](err)
	require.True(t, ok)
	assert.Equal(t, 1, runs)
	assert.Nil(t, l.cur().Hold)
}

// TestRetryStopsWithPendingPrompt pins that an in-flight prompt is never sent
// again by a retry.
func TestRetryStopsWithPendingPrompt(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	configureRetry(l, 3, "429")
	l.cur().Pending = "worker"

	runs := 0
	adapter := turnAdapterFunc(func(context.Context, harness.Request) (harness.Result, error) {
		runs++
		return harness.Result{ExitCode: 1}, errors.New("worker: 429 rate limit")
	})

	_, err := l.takeTurn(context.Background(), turnSpecFor(adapter, "worker-p1-t1-a1.log"))
	require.Error(t, err)
	assert.Equal(t, 1, runs)
	assert.Equal(t, "worker", l.cur().Pending)
	assert.Nil(t, l.cur().Hold)
}

// TestRetrySkipsCallTimeout pins that a call timeout stops at once even when
// its text names a configured pattern.
func TestRetrySkipsCallTimeout(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	configureRetry(l, 3, "timed out")
	l.r.callTimeout = 20 * time.Millisecond

	runs := 0
	adapter := turnAdapterFunc(func(ctx context.Context, _ harness.Request) (harness.Result, error) {
		runs++
		<-ctx.Done()
		return harness.Result{}, ctx.Err()
	})

	_, err := l.takeTurn(context.Background(), turnSpecFor(adapter, "worker-p1-t1-a1.log"))
	require.Error(t, err)
	_, timeout := errors.AsType[*callTimeoutError](err)
	require.True(t, timeout, "the failure stays a call-timeout error")
	assert.Equal(t, 1, runs)
	assert.Nil(t, l.cur().Hold)
}

// TestRetryExhaustedStopsWithLastError pins that spent tries stop the run with
// the last failure and leave no live hold.
func TestRetryExhaustedStopsWithLastError(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	configureRetry(l, 3, "429")

	runs := 0
	adapter := turnAdapterFunc(func(context.Context, harness.Request) (harness.Result, error) {
		runs++
		return harness.Result{ExitCode: 1}, errors.New("worker: 429 still limited")
	})

	_, err := l.takeTurn(context.Background(), turnSpecFor(adapter, "worker-p1-t1-a1.log"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "429 still limited")
	assert.Equal(t, 3, runs, "max_tries counts every try, the first included")
	assert.Nil(t, l.cur().Hold, "spent tries leave no live hold")

	content, err := os.ReadFile(l.turnLogPath("worker-p1-t1-a1.log"))
	require.NoError(t, err)
	assert.Equal(t, 2, strings.Count(string(content), "--- retry "))
}

// TestRetryHoldRecord pins the saved pause between tries: its kind, the try it
// is about to run, and the budget it names.
func TestRetryHoldRecord(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	spec := turnSpecFor(turnAdapterFunc(nil), "worker-p1-t1-a1.log")
	hold := l.newRetryHold(2, 3, 20*time.Millisecond)
	require.NoError(t, l.saveRetryHold(spec, harness.Result{Session: "sess-1"}, hold))

	saved := l.cur().Hold
	require.NotNil(t, saved)
	assert.Equal(t, HoldRetry, saved.Kind)
	assert.Equal(t, 2, saved.Try)
	assert.Equal(t, 3, saved.Of)
	assert.Equal(t, hold.Until, saved.Until)
	assert.Equal(t, "sess-1", l.cur().Sessions["worker"])

	require.NoError(t, l.clearHold(HoldRetry))
	assert.Nil(t, l.cur().Hold)
}

// TestTakeTurnsRetriesFailedReviewer pins that a reviewer batch retries a
// transient failure and keeps the verdict the successful try wrote.
func TestTakeTurnsRetriesFailedReviewer(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	configureRetry(l, 2, "429")

	verdictPath := l.runFile("reviewer-1.md")
	runs := 0
	adapter := turnAdapterFunc(func(_ context.Context, req harness.Request) (harness.Result, error) {
		runs++
		if runs == 1 {
			if _, err := fmt.Fprintln(req.Stdout, "429 Too Many Requests"); err != nil {
				return harness.Result{}, err
			}
			return harness.Result{Session: "sess-1", ExitCode: 1}, nil
		}
		writeTurnVerdict(t, verdictPath)
		return harness.Result{Session: "sess-2"}, nil
	})

	results, err := l.takeTurns(context.Background(), []turnSpec{
		turnReviewerSpec(adapter, "reviewer-1", "reviewer-1-p1-a1.log", verdictPath),
	})
	require.NoError(t, err)
	require.Len(t, results, 1)
	require.NoError(t, results[0].err)
	assert.Equal(t, 2, runs)
	assert.Equal(t, "sess-2", l.cur().Sessions["reviewer-1"])
	assert.Nil(t, l.cur().Hold)
	assert.FileExists(t, verdictPath)
}
