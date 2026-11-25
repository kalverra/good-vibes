package orchestrate

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/harness"
)

// TestRecorderEmitCarriesLanePosition builds one event from every lane shape a
// run has. Each event carries the lane's own position and budgets, not the
// run's.
func TestRecorderEmitCarriesLanePosition(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		build func(t *testing.T, observer *eventCollector) *recorder
		want  Event
	}{
		{
			name: "run lane before setup",
			build: func(_ *testing.T, observer *eventCollector) *recorder {
				r := recorderRunner(observer, Policy{MaxRounds: 5, MaxVerifyFails: 4})
				return r.runRecorder()
			},
			want: Event{
				Phase:          2,
				Task:           3,
				TaskText:       "Build it",
				Round:          1,
				MaxRounds:      5,
				Attempt:        0,
				VerifyFails:    0,
				MaxVerifyFails: 4,
				Lane:           0,
			},
		},
		{
			name: "run lane after setup",
			build: func(t *testing.T, observer *eventCollector) *recorder {
				t.Helper()
				r := recorderRunner(observer, Policy{MaxRounds: 5, MaxVerifyFails: 4})
				r.seq = newRunLane(r, &gitx.Worktree{Dir: t.TempDir()}, nil)
				r.seq.roles = Roles{MaxRounds: 2}
				return r.runRecorder()
			},
			want: Event{
				Phase:          2,
				Task:           3,
				TaskText:       "Build it",
				Round:          1,
				MaxRounds:      2,
				Attempt:        1,
				VerifyFails:    1,
				MaxVerifyFails: 4,
				Lane:           0,
			},
		},
		{
			name: "group lane",
			build: func(_ *testing.T, observer *eventCollector) *recorder {
				r := recorderRunner(observer, Policy{MaxRounds: 5, MaxVerifyFails: 4})
				state := &LaneState{
					Phase:    4,
					Task:     2,
					TaskText: "Lane work",
					Round:    2,
					Attempt:  3, VerifyFails: 1,
				}
				store := &groupProgress{r: r, index: 1, state: state}
				l := &lane{
					r:     r,
					store: store,
					scope: laneScope{number: 2},
					roles: Roles{MaxRounds: 6},
				}
				return l.recorder()
			},
			want: Event{
				Phase:          4,
				Task:           2,
				TaskText:       "Lane work",
				Round:          2,
				MaxRounds:      6,
				Attempt:        3,
				VerifyFails:    1,
				MaxVerifyFails: 4,
				Lane:           2,
			},
		},
		{
			name: "active round loop",
			build: func(t *testing.T, observer *eventCollector) *recorder {
				t.Helper()
				r := recorderRunner(observer, Policy{MaxRounds: 5, MaxVerifyFails: 4})
				r.seq = newRunLane(r, &gitx.Worktree{Dir: t.TempDir()}, nil)
				r.seq.roles = Roles{MaxRounds: 2}
				r.seq.active = &roundSpec{
					budgets:  &Budgets{Attempt: 4, VerifyFails: 2},
					maxFails: 7,
				}
				return r.runRecorder()
			},
			want: Event{
				Phase:          2,
				Task:           3,
				TaskText:       "Build it",
				Round:          1,
				MaxRounds:      2,
				Attempt:        4,
				VerifyFails:    2,
				MaxVerifyFails: 7,
				Lane:           0,
			},
		},
	}

	kinds := []EventKind{
		EventRunStarted,
		EventRoles,
		EventState,
		EventPhaseStarted,
		EventTaskStarted,
		EventProgress,
		EventWorkerStarted,
		EventWorkerDone,
		EventVerifyStarted,
		EventVerifyDone,
		EventCheck,
		EventReviewStarted,
		EventReviewDone,
		EventReviewSkipped,
		EventApproved,
		EventFeedback,
		EventHandoffStart,
		EventHandoffDone,
		EventLog,
		EventSession,
		EventUsage,
		EventStopped,
		EventDone,
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			observer := &eventCollector{}
			rec := tt.build(t, observer)
			for _, kind := range kinds {
				observer.events = nil
				rec.Emit(kind, nil)
				require.Len(t, observer.events, 1)
				got := observer.events[0]
				assert.Equal(t, kind, got.Kind)
				assert.Equal(t, "run-1", got.RunID)
				assert.Equal(t, "lane-recorder", got.Change)
				assert.Equal(t, "careful", got.Mode)
				assert.Equal(t, tt.want.Phase, got.Phase, "%s phase", kind)
				assert.Equal(t, tt.want.Task, got.Task, "%s task", kind)
				assert.Equal(t, tt.want.TaskText, got.TaskText, "%s task text", kind)
				assert.Equal(t, tt.want.Round, got.Round, "%s round", kind)
				assert.Equal(t, tt.want.MaxRounds, got.MaxRounds, "%s max rounds", kind)
				assert.Equal(t, tt.want.Attempt, got.Attempt, "%s attempt", kind)
				assert.Equal(t, tt.want.VerifyFails, got.VerifyFails, "%s verify fails", kind)
				assert.Equal(t, tt.want.MaxVerifyFails, got.MaxVerifyFails, "%s max verify fails", kind)
				assert.Equal(t, tt.want.Lane, got.Lane, "%s lane", kind)
			}
		})
	}
}

// TestRecorderEmitKeepsMutation checks that a kind's own fields survive the
// common position fields.
func TestRecorderEmitKeepsMutation(t *testing.T) {
	t.Parallel()
	observer := &eventCollector{}
	r := recorderRunner(observer, Policy{MaxRounds: 5, MaxVerifyFails: 4})
	r.runRecorder().Emit(EventLog, func(event *Event) {
		event.Detail = "gv"
		event.Log = "one line"
	})

	require.Len(t, observer.events, 1)
	assert.Equal(t, EventLog, observer.events[0].Kind)
	assert.Equal(t, "gv", observer.events[0].Detail)
	assert.Equal(t, "one line", observer.events[0].Log)
	assert.Equal(t, 2, observer.events[0].Phase, "the mutation keeps the lane position")
}

// TestRecorderRecordDuringSave drives reviewer usage writes while the lane
// saves. Run it with -race to catch a window write outside windowMu or a save
// that encodes a window another goroutine is still updating.
func TestRecorderRecordDuringSave(t *testing.T) {
	t.Parallel()
	runs := NewStore(t.TempDir())
	run, err := runs.New("lane-recorder", "careful", time.Now())
	require.NoError(t, err)
	r := &runner{
		run:  run,
		runs: runs,
		opts: Options{Slug: "lane-recorder", Now: time.Now},
	}
	rec := r.runRecorder()
	rec.BeginWindow()
	rec.Record("reviewer-1", "model", harness.Usage{InputTokens: 1, OutputTokens: 1})

	const writers = 4
	var wg sync.WaitGroup
	stop := make(chan struct{})
	for range writers {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
					rec.Record("reviewer-1", "model", harness.Usage{InputTokens: 1, OutputTokens: 1})
					rec.RecordTurn("reviewer-1", time.Millisecond)
				}
			}
		})
	}
	for range 25 {
		require.NoError(t, rec.Save())
	}
	close(stop)
	wg.Wait()
	require.NoError(t, rec.Save())

	loaded, err := runs.Load(run.ID)
	require.NoError(t, err)
	require.NotNil(t, loaded.InFlight)
	assert.Positive(t, loaded.InFlight.InputTokens, "the saved window keeps the recorded usage")
}

// recorderRunner builds the smallest runner a recorder test needs.
func recorderRunner(observer *eventCollector, policy Policy) *runner {
	return &runner{
		run: &Run{
			ID:       "run-1",
			Slug:     "lane-recorder",
			Profile:  "careful",
			Phase:    2,
			Task:     3,
			TaskText: "Build it",
			Round:    1,
			Attempt:  1, VerifyFails: 1,
		},
		opts: Options{
			Slug:     "lane-recorder",
			Observer: observer,
			Now:      func() time.Time { return time.Time{} },
		},
		policy: policy,
	}
}
