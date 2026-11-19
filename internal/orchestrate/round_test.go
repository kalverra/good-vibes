package orchestrate

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/gate"
	"github.com/kalverra/good-vibes/internal/herdr"
)

type recordingSink struct {
	calls []string
}

func (s *recordingSink) verifyFailed(label string, _ gate.Result, repeated bool) {
	if repeated {
		s.calls = append(s.calls, "verifyFailed:repeated:"+label)
		return
	}
	s.calls = append(s.calls, "verifyFailed:"+label)
}

func (s *recordingSink) issues(label string, _ gate.Result, _ reviewOutcome) {
	s.calls = append(s.calls, "issues:"+label)
}

func (s *recordingSink) consumed() {
	s.calls = append(s.calls, "consumed")
}

func (s *recordingSink) approved() {
	s.calls = append(s.calls, "approved")
}

type persistingStage struct {
	stage   roundStage
	history []roundStage
}

func (s *persistingStage) get() roundStage {
	return s.stage
}

func (s *persistingStage) set(stage roundStage) {
	s.stage = stage
	s.history = append(s.history, stage)
}

func (s *persistingStage) persists() bool {
	return true
}

func newTestRoundLane(t *testing.T) *lane {
	t.Helper()
	runs := NewStore(t.TempDir())
	run, err := runs.New("test-slug", "careful", time.Unix(0, 0).UTC())
	require.NoError(t, err)
	r := &runner{
		opts:    Options{Slug: "test-slug"},
		runs:    runs,
		run:     run,
		display: herdr.New(herdr.Options{}),
	}
	return &lane{
		r:     r,
		store: &runProgress{r: r},
	}
}

func failingGate(name string) gate.Result {
	return gate.Result{
		Checks: []gate.CheckResult{{
			Name:   name,
			Status: gate.Failed,
			Output: name + " failed",
		}},
	}
}

func passingGate() gate.Result {
	return gate.Result{
		Checks: []gate.CheckResult{{
			Name:   "check-1",
			Status: gate.Passed,
		}},
	}
}

func TestRunRoundsStops(t *testing.T) {
	t.Parallel()

	stepErr := errors.New("boom")

	cases := []struct {
		name      string
		ctx       func() context.Context
		round     int
		maxRounds int
		budgets   Budgets
		maxFails  int
		workErr   error
		verify    func(ctx context.Context) gate.Result
		review    func(ctx context.Context, v gate.Result) (reviewOutcome, error)
		wantErr   error
		wantMsg   string
	}{
		{
			name: "context canceled",
			ctx: func() context.Context {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				return ctx
			},
			round:     1,
			maxRounds: 2,
			budgets:   Budgets{Attempt: 1},
			maxFails:  2,
			wantErr:   ErrStopped,
			wantMsg:   "canceled",
		},
		{
			name: "context deadline exceeded",
			ctx: func() context.Context {
				ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
				defer cancel()
				return ctx
			},
			round:     1,
			maxRounds: 2,
			budgets:   Budgets{Attempt: 1},
			maxFails:  2,
			wantErr:   ErrStopped,
			wantMsg:   "max_run_duration reached",
		},
		{
			name:      "max rounds reached",
			ctx:       context.Background,
			round:     3,
			maxRounds: 2,
			budgets:   Budgets{Attempt: 1},
			maxFails:  2,
			wantErr:   ErrStopped,
			wantMsg:   "max rounds (2) reached for task 1",
		},
		{
			name:      "max verify fails reached",
			ctx:       context.Background,
			round:     1,
			maxRounds: 2,
			budgets:   Budgets{Attempt: 1},
			maxFails:  1,
			verify: func(_ context.Context) gate.Result {
				return failingGate("lint")
			},
			wantErr: ErrStopped,
			wantMsg: "verify failed 2 times in a row for task 1",
		},
		{
			name:      "three repeated verify failures",
			ctx:       context.Background,
			round:     1,
			maxRounds: 2,
			budgets:   Budgets{Attempt: 1},
			maxFails:  5,
			verify: func(_ context.Context) gate.Result {
				return failingGate("unit")
			},
			wantErr: ErrStopped,
			wantMsg: "the same verify failure came back 3 times for task 1",
		},
		{
			name:      "work error clears active",
			ctx:       context.Background,
			round:     1,
			maxRounds: 2,
			budgets:   Budgets{Attempt: 1},
			maxFails:  2,
			workErr:   stepErr,
			wantErr:   stepErr,
			wantMsg:   "boom",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			l := newTestRoundLane(t)
			sink := &recordingSink{}
			round := tc.round
			budgets := tc.budgets
			saves := 0

			err := runRounds(tc.ctx(), l, roundSpec{
				label:     "task 1",
				roundsMsg: "for task 1",
				round:     &round,
				maxRounds: tc.maxRounds,
				budgets:   &budgets,
				maxFails:  tc.maxFails,
				stage:     &localStage{stage: stageWork},
				feedback:  sink,
				save: func() error {
					saves++
					return nil
				},
				work: func(_ context.Context) error {
					assert.NotNil(t, l.active)
					return tc.workErr
				},
				verify: tc.verify,
				review: tc.review,
				nextRound: func() {
					round++
					budgets.nextReviewRound()
				},
			})

			require.ErrorIs(t, err, tc.wantErr)
			assert.Contains(t, err.Error(), tc.wantMsg)
			assert.Nil(t, l.active, "l.active must be cleared after stop or error")
			assert.NotContains(t, sink.calls, "approved")
		})
	}
}

func TestRunRoundsEntryStages(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		entry     roundStage
		wantSteps []string
	}{
		{
			name:      "entry at work",
			entry:     stageWork,
			wantSteps: []string{"work", "verify", "review", "approve"},
		},
		{
			name:      "entry at verify",
			entry:     stageVerify,
			wantSteps: []string{"verify", "review", "approve"},
		},
		{
			name:      "entry at review",
			entry:     stageReview,
			wantSteps: []string{"review", "approve"},
		},
		{
			name:      "entry at approved",
			entry:     stageApproved,
			wantSteps: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			l := newTestRoundLane(t)
			sink := &recordingSink{}
			round := 1
			budgets := Budgets{Attempt: 1}
			var steps []string

			err := runRounds(context.Background(), l, roundSpec{
				label:     "task 1",
				roundsMsg: "for task 1",
				round:     &round,
				maxRounds: 2,
				budgets:   &budgets,
				maxFails:  2,
				stage:     &localStage{stage: tc.entry},
				feedback:  sink,
				work: func(_ context.Context) error {
					steps = append(steps, "work")
					return nil
				},
				verify: func(_ context.Context) gate.Result {
					steps = append(steps, "verify")
					return passingGate()
				},
				review: func(_ context.Context, _ gate.Result) (reviewOutcome, error) {
					steps = append(steps, "review")
					return reviewOutcome{}, nil
				},
				approve: func(_ context.Context, _ gate.Result) error {
					steps = append(steps, "approve")
					return nil
				},
			})

			require.NoError(t, err)
			assert.Equal(t, tc.wantSteps, steps)
			assert.Nil(t, l.active)
		})
	}
}

func TestRunRoundsSavesSinksAndActive(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		persists  bool
		wantSaves int
	}{
		{
			name:      "local stage saves only on failures",
			persists:  false,
			wantSaves: 2,
		},
		{
			name:      "persisting stage saves on failures and verify pass",
			persists:  true,
			wantSaves: 4,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			l := newTestRoundLane(t)
			sink := &recordingSink{}
			round := 1
			budgets := Budgets{Attempt: 1}
			saves := 0
			workCount := 0
			reviewCount := 0

			var stage stageStore = &localStage{stage: stageWork}
			if tc.persists {
				stage = &persistingStage{stage: stageWork}
			}

			spec := roundSpec{
				label:     "task 1",
				roundsMsg: "for task 1",
				round:     &round,
				maxRounds: 3,
				budgets:   &budgets,
				maxFails:  3,
				stage:     stage,
				feedback:  sink,
				save: func() error {
					saves++
					return nil
				},
				work: func(_ context.Context) error {
					require.NotNil(t, l.active)
					assert.Equal(t, &budgets, l.budgets())
					assert.Equal(t, 3, l.maxVerifyFails())
					workCount++
					return nil
				},
				verify: func(_ context.Context) gate.Result {
					require.NotNil(t, l.active)
					if workCount == 1 {
						return failingGate("check-1")
					}
					return passingGate()
				},
				review: func(_ context.Context, _ gate.Result) (reviewOutcome, error) {
					require.NotNil(t, l.active)
					reviewCount++
					if reviewCount == 1 {
						return reviewOutcome{issues: []string{"fix me"}}, nil
					}
					return reviewOutcome{}, nil
				},
				approve: func(_ context.Context, _ gate.Result) error {
					require.NotNil(t, l.active)
					return nil
				},
				nextRound: func() {
					round++
					budgets.nextReviewRound()
				},
			}

			err := runRounds(context.Background(), l, spec)
			require.NoError(t, err)
			assert.Nil(t, l.active)
			assert.Equal(t, tc.wantSaves, saves)
			assert.Equal(t, 2, round)
			assert.Equal(t, 3, budgets.Attempt)
			assert.Equal(t, 0, budgets.VerifyFails)
			assert.Equal(t, []string{
				"consumed",
				"verifyFailed:task 1",
				"consumed",
				"issues:task 1",
				"consumed",
				"approved",
			}, sink.calls)
		})
	}
}
