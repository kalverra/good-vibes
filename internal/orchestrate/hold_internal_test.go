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

// holdAdapter is a hosted adapter whose Unblocked the test supplies.
type holdAdapter struct {
	turnAdapterFunc

	mu       sync.Mutex
	runs     int
	unblocks int
	unblock  func(context.Context) error
}

func (a *holdAdapter) Unblocked(ctx context.Context) error {
	a.mu.Lock()
	a.unblocks++
	a.mu.Unlock()
	return a.unblock(ctx)
}

func (a *holdAdapter) counts() (runs, unblocks int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.runs, a.unblocks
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
