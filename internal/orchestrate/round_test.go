package orchestrate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/gate"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/herdr"
)

type recordingSink struct {
	calls []string
}

func (s *recordingSink) verifyFailed(label string, _ gate.Result, note failureNote) {
	if note != failureNone {
		s.calls = append(s.calls, "verifyFailed:"+string(note)+":"+label)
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

func (s *persistingStage) set(stage roundStage) bool {
	prev := s.stage
	s.stage = stage
	s.history = append(s.history, stage)
	return prev != stage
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

func TestRunRoundsStopsOnReorderedFailure(t *testing.T) {
	t.Parallel()

	l := newTestRoundLane(t)
	sink := &recordingSink{}
	round := 1
	budgets := Budgets{Attempt: 1}
	outputs := []string{
		"--- FAIL: TestB (0.10s)\nmain_test.go:9: boom\n--- FAIL: TestA (0.20s)\nmain_test.go:3: boom",
		"--- FAIL: TestA (0.30s)\nmain_test.go:3: boom\n--- FAIL: TestB (0.40s)\nmain_test.go:9: boom",
		"--- FAIL: TestB (0.50s)\nmain_test.go:9: boom\n--- FAIL: TestA (0.60s)\nmain_test.go:3: boom",
	}
	calls := 0

	err := runRounds(context.Background(), l, roundSpec{
		label:     "task 1",
		roundsMsg: "for task 1",
		round:     &round,
		maxRounds: 2,
		budgets:   &budgets,
		maxFails:  5,
		stage:     &localStage{stage: stageWork},
		feedback:  sink,
		work: func(_ context.Context) error {
			return nil
		},
		verify: func(_ context.Context) gate.Result {
			output := outputs[calls]
			calls++
			return gate.Result{Checks: []gate.CheckResult{{
				Name:   "unit",
				Status: gate.Failed,
				Output: output,
			}}}
		},
	})

	require.ErrorIs(t, err, ErrStopped)
	assert.Contains(t, err.Error(), "the same verify failure came back 3 times for task 1")
	assert.Equal(t, 3, calls)
}

func TestRunRoundsNoChangeGuard(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name          string
		turns         []progressTurn
		failVerifies  int
		failOutput    string
		wantErr       string
		wantWork      int
		wantVerify    int
		wantUnchanged int
		wantNoChange  int
	}{
		{
			name:          "two no-op fix turns stop",
			turns:         []progressTurn{turnCode, turnNone, turnNone},
			failVerifies:  10,
			wantErr:       "worker made no changes in 2 turns in a row for task 1; still failing: unit. The worker may be blocked by a host permission or gate. Check its transcript, fix the cause, then resume.",
			wantWork:      3,
			wantVerify:    1,
			wantUnchanged: 2,
			wantNoChange:  noChangeLimit,
		},
		{
			name:          "one read-only turn is fine",
			turns:         []progressTurn{turnCode, turnNone, turnCode},
			failVerifies:  1,
			wantWork:      3,
			wantVerify:    2,
			wantUnchanged: 1,
		},
		{
			name:         "first turn already complete still runs the gate",
			turns:        []progressTurn{turnNone},
			failVerifies: 0,
			wantWork:     1,
			wantVerify:   1,
		},
		{
			name:          "note-only turn is a no-op",
			turns:         []progressTurn{turnCode, turnNote, turnCode},
			failVerifies:  1,
			wantWork:      3,
			wantVerify:    2,
			wantUnchanged: 1,
		},
		{
			name:         "phase handoff edit counts as progress",
			turns:        []progressTurn{turnCode, turnHandoff},
			failVerifies: 1,
			wantWork:     2,
			wantVerify:   2,
		},
		{
			name:         "note edit counts when failing gate mentions the note",
			turns:        []progressTurn{turnCode, turnNote},
			failVerifies: 1,
			failOutput:   "changes/test-slug/handoffs/notes/task-1.md:1:121 [MD013] Line length",
			wantWork:     2,
			wantVerify:   2,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			l, dir := newRoundProgressLane(t)
			sink := &recordingSink{}
			round := 1
			budgets := Budgets{Attempt: 1}
			workCalls := 0
			verifyCalls := 0

			err := runRounds(context.Background(), l, roundSpec{
				label:     "task 1",
				roundsMsg: "for task 1",
				round:     &round,
				maxRounds: 10,
				budgets:   &budgets,
				maxFails:  20,
				stage:     &localStage{stage: stageWork},
				feedback:  sink,
				save:      func() error { return nil },
				work: func(_ context.Context) error {
					workCalls++
					turn := turnNone
					if workCalls-1 < len(tc.turns) {
						turn = tc.turns[workCalls-1]
					}
					switch turn {
					case turnCode:
						return os.WriteFile(
							filepath.Join(dir, "code.txt"),
							[]byte(fmt.Sprintf("round %d\n", workCalls)),
							0o600,
						)
					case turnNote:
						path := filepath.Join(l.notesDir(), change.TaskNoteName(1))
						if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
							return err
						}
						return os.WriteFile(
							path,
							[]byte(fmt.Sprintf("# Task 1\n\n## Done\n\nRound %d.\n", workCalls)),
							0o600,
						)
					case turnHandoff:
						path := filepath.Join(l.changes.Dir(l.r.opts.Slug), change.HandoffsDir, "phase-1.md")
						if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
							return err
						}
						return os.WriteFile(
							path,
							[]byte(fmt.Sprintf("# Phase 1\n\n## Done\n\nRound %d.\n", workCalls)),
							0o600,
						)
					}
					return nil
				},
				verify: func(_ context.Context) gate.Result {
					verifyCalls++
					result := passingGate()
					if verifyCalls <= tc.failVerifies {
						result = failingGate("unit")
						if tc.failOutput != "" {
							result.Checks[0].Output = tc.failOutput
						}
					}
					l.lastVerify = result
					return result
				},
				review: func(_ context.Context, _ gate.Result) (reviewOutcome, error) {
					return reviewOutcome{}, nil
				},
				approve: func(_ context.Context, _ gate.Result) error {
					return nil
				},
			})

			if tc.wantErr != "" {
				require.ErrorIs(t, err, ErrStopped)
				assert.Contains(t, err.Error(), tc.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.wantWork, workCalls)
			assert.Equal(t, tc.wantVerify, verifyCalls, "an unchanged turn skips the gate")
			assert.Equal(t, tc.wantNoChange, budgets.NoChange)
			assert.Equal(t, tc.wantUnchanged, countCalls(sink.calls, "verifyFailed:unchanged:task 1"))
		})
	}
}

func TestRunRoundsResumeGetsFreshNoChangeBudget(t *testing.T) {
	t.Parallel()

	l, _ := newRoundProgressLane(t)
	sink := &recordingSink{}
	round := 1
	budgets := Budgets{Attempt: 5, VerifyFails: 2, NoChange: noChangeLimit, LastFailure: "stale"}
	budgets.resetGateFailures()
	require.Zero(t, budgets.NoChange, "a resume zeroes the no-change counter")

	workCalls := 0
	verifyCalls := 0
	err := runRounds(context.Background(), l, roundSpec{
		label:     "task 1",
		roundsMsg: "for task 1",
		round:     &round,
		maxRounds: 10,
		budgets:   &budgets,
		maxFails:  20,
		stage:     &localStage{stage: stageWork},
		feedback:  sink,
		save:      func() error { return nil },
		work: func(_ context.Context) error {
			workCalls++
			return nil
		},
		verify: func(_ context.Context) gate.Result {
			verifyCalls++
			return passingGate()
		},
		review: func(_ context.Context, _ gate.Result) (reviewOutcome, error) {
			return reviewOutcome{}, nil
		},
		approve: func(_ context.Context, _ gate.Result) error {
			return nil
		},
	})

	require.NoError(t, err)
	assert.Equal(t, 1, workCalls)
	assert.Equal(t, 1, verifyCalls, "a resumed loop runs the gate before the guard applies")
	assert.Zero(t, budgets.NoChange)
}

// progressTurn is what a fake fix turn writes. A note-only turn is the binary's
// bookkeeping, not progress.
type progressTurn string

const (
	turnNone    progressTurn = ""
	turnCode    progressTurn = "code"
	turnNote    progressTurn = "note"
	turnHandoff progressTurn = "handoff"
)

// newRoundProgressLane returns a test lane whose worktree is a real git repo,
// so the no-change snapshot sees the same paths git status reports.
func newRoundProgressLane(t *testing.T) (*lane, string) {
	t.Helper()
	dir := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		//nolint:gosec // test helper with fixed arguments
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = dir
		output, err := cmd.CombinedOutput()
		require.NoError(t, err, string(output))
	}
	runGit("init", "-q")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "base.txt"), []byte("base\n"), 0o600))
	runGit("add", "-A")
	runGit("commit", "-q", "-m", "base")

	l := newTestRoundLane(t)
	l.worktree = &gitx.Worktree{Dir: dir}
	l.changes = change.NewStore(filepath.Join(dir, "changes"))
	return l, dir
}

// countCalls counts one recorded sink call.
func countCalls(calls []string, want string) int {
	count := 0
	for _, call := range calls {
		if call == want {
			count++
		}
	}
	return count
}

func TestRunRoundVerifyRepeatNoteMatchesFingerprint(t *testing.T) {
	t.Parallel()

	l := newTestRoundLane(t)
	sink := &recordingSink{}
	budgets := Budgets{Attempt: 1}
	result := gate.Result{Checks: []gate.CheckResult{{
		Name:   "unit",
		Status: gate.Failed,
		Output: "--- FAIL: TestA\nmain_test.go:3: boom",
	}}}
	spec := roundSpec{
		label:    "task 1",
		budgets:  &budgets,
		stage:    &localStage{stage: stageWork},
		feedback: sink,
		verify: func(_ context.Context) gate.Result {
			return result
		},
	}

	for range 2 {
		_, failed, err := runRoundVerify(context.Background(), l, spec)
		require.NoError(t, err)
		require.True(t, failed)
	}

	result.Checks[0].Output = "--- FAIL: TestA\nmain_test.go:4: boom"
	_, failed, err := runRoundVerify(context.Background(), l, spec)
	require.NoError(t, err)
	require.True(t, failed)

	assert.Equal(t, []string{
		"verifyFailed:task 1",
		"verifyFailed:repeated:task 1",
		"verifyFailed:task 1",
	}, sink.calls, "only a matching fingerprint carries the repeat note")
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
			name:      "persisting stage saves on failures, work-to-verify, and verify pass",
			persists:  true,
			wantSaves: 7,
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

func TestRunRoundsReviewFirstEntry(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		maxRounds   int
		reviewIssue bool
		verifyFails int
		wantErr     error
		wantMsg     string
		wantSteps   []string
		wantCalls   []string
		wantRound   int
		wantAttempt int
		wantSaves   int
	}{
		{
			name:        "approves immediately without work or verify",
			maxRounds:   2,
			wantSteps:   []string{"review", "approve"},
			wantCalls:   []string{"approved"},
			wantRound:   1,
			wantAttempt: 1,
			wantSaves:   0,
		},
		{
			name:        "issues trigger fix, verify fail, passed hook, and approval",
			maxRounds:   2,
			reviewIssue: true,
			verifyFails: 1,
			wantSteps:   []string{"review", "work", "verify", "work", "verify", "passed", "review", "approve"},
			wantCalls:   []string{"issues:phase 1", "consumed", "verifyFailed:phase 1", "consumed", "approved"},
			wantRound:   2,
			wantAttempt: 3,
			wantSaves:   3,
		},
		{
			name:        "issues at max rounds stop before fix turn",
			maxRounds:   1,
			reviewIssue: true,
			wantErr:     ErrStopped,
			wantMsg:     "max rounds (1) reached for phase 1",
			wantSteps:   []string{"review"},
			wantCalls:   []string{"issues:phase 1"},
			wantRound:   2,
			wantAttempt: 2,
			wantSaves:   1,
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
			reviews := 0
			verifies := 0
			phaseReview := false
			var steps []string

			err := runRounds(context.Background(), l, roundSpec{
				label:     "phase 1",
				roundsMsg: "for phase 1",
				round:     &round,
				maxRounds: tc.maxRounds,
				budgets:   &budgets,
				maxFails:  3,
				stage: &localStage{
					stage: stageReview,
					onSet: func(s roundStage) bool {
						next := s == stageWork || s == stageVerify
						changed := phaseReview != next
						phaseReview = next
						return changed
					},
				},
				feedback: sink,
				save: func() error {
					saves++
					return nil
				},
				work: func(_ context.Context) error {
					steps = append(steps, "work")
					return nil
				},
				verify: func(_ context.Context) gate.Result {
					steps = append(steps, "verify")
					verifies++
					if verifies <= tc.verifyFails {
						return failingGate("check-1")
					}
					return passingGate()
				},
				passed: func(_ gate.Result) error {
					steps = append(steps, "passed")
					return nil
				},
				review: func(_ context.Context, _ gate.Result) (reviewOutcome, error) {
					steps = append(steps, "review")
					reviews++
					if tc.reviewIssue && reviews == 1 {
						return reviewOutcome{issues: []string{"fix phase"}}, nil
					}
					return reviewOutcome{}, nil
				},
				approve: func(_ context.Context, _ gate.Result) error {
					steps = append(steps, "approve")
					return nil
				},
				nextRound: func() {
					round++
					budgets.nextReviewRound()
				},
			})

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Contains(t, err.Error(), tc.wantMsg)
			} else {
				require.NoError(t, err)
			}
			assert.Nil(t, l.active)
			assert.Equal(t, tc.wantSteps, steps)
			assert.Equal(t, tc.wantCalls, sink.calls)
			assert.Equal(t, tc.wantRound, round)
			assert.Equal(t, tc.wantAttempt, budgets.Attempt)
			assert.Equal(t, tc.wantSaves, saves)
		})
	}
}

func TestPhaseReviewStageMapping(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name            string
		initialFlag     bool
		reviewIssue     bool
		verifyFail      bool
		wantEntry       roundStage
		wantSavedStates []bool
		wantFinalFlag   bool
	}{
		{
			name:            "starts at review when PhaseReview is false and approves",
			initialFlag:     false,
			wantEntry:       stageReview,
			wantSavedStates: nil,
			wantFinalFlag:   false,
		},
		{
			name:            "review issues flip PhaseReview true, verify pass clears and saves",
			initialFlag:     false,
			reviewIssue:     true,
			wantEntry:       stageReview,
			wantSavedStates: []bool{true, false},
			wantFinalFlag:   false,
		},
		{
			name:            "resumes at work when PhaseReview is true, verify fail keeps true",
			initialFlag:     true,
			verifyFail:      true,
			wantEntry:       stageWork,
			wantSavedStates: []bool{true, false},
			wantFinalFlag:   false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			l := newTestRoundLane(t)
			cur := &Cursor{Round: 1, Attempt: 1, PhaseReview: tc.initialFlag}

			entry := stageReview
			if cur.PhaseReview {
				entry = stageWork
			}
			stage := &localStage{
				stage: entry,
				onSet: func(s roundStage) bool {
					next := s == stageWork || s == stageVerify
					changed := cur.PhaseReview != next
					cur.PhaseReview = next
					return changed
				},
			}
			assert.Equal(t, tc.wantEntry, stage.get())

			var savedStates []bool
			reviews := 0
			verifies := 0

			err := runRounds(context.Background(), l, roundSpec{
				label:     "phase 1",
				roundsMsg: "for phase 1",
				round:     &cur.Round,
				maxRounds: 3,
				budgets:   &cur.Budgets,
				maxFails:  3,
				stage:     stage,
				feedback:  &recordingSink{},
				save: func() error {
					savedStates = append(savedStates, cur.PhaseReview)
					return nil
				},
				work: func(_ context.Context) error {
					assert.True(t, cur.PhaseReview)
					return nil
				},
				verify: func(_ context.Context) gate.Result {
					verifies++
					if tc.verifyFail && verifies == 1 {
						return failingGate("lint")
					}
					return passingGate()
				},
				review: func(_ context.Context, _ gate.Result) (reviewOutcome, error) {
					assert.False(t, cur.PhaseReview)
					reviews++
					if tc.reviewIssue && reviews == 1 {
						return reviewOutcome{issues: []string{"needs fix"}}, nil
					}
					return reviewOutcome{}, nil
				},
				nextRound: cur.nextReviewRound,
			})

			require.NoError(t, err)
			assert.Equal(t, tc.wantSavedStates, savedStates)
			assert.Equal(t, tc.wantFinalFlag, cur.PhaseReview)
		})
	}
}

func TestGateStageEntry(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		entry     string
		wantSteps []string
	}{
		{
			name:      "entry at verify",
			entry:     GateStageVerify,
			wantSteps: []string{"verify", "review", "approve"},
		},
		{
			name:      "entry at fix",
			entry:     GateStageFix,
			wantSteps: []string{"work", "verify", "review", "approve"},
		},
		{
			name:      "entry at review",
			entry:     GateStageReview,
			wantSteps: []string{"review", "approve"},
		},
		{
			name:      "entry at approved",
			entry:     GateStageApproved,
			wantSteps: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			l := newTestRoundLane(t)
			gateState := &GateState{
				Stage:   tc.entry,
				Attempt: 1,
			}
			var steps []string
			saves := 0

			err := runRounds(context.Background(), l, roundSpec{
				label:     "the final gate",
				roundsMsg: "in the final gate",
				round:     &gateState.Round,
				maxRounds: 2,
				budgets:   &gateState.Budgets,
				maxFails:  2,
				stage:     &gateStage{gate: gateState},
				feedback:  &gateFeedback{gate: gateState},
				save: func() error {
					saves++
					return nil
				},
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
				nextRound: gateState.nextReviewRound,
			})

			require.NoError(t, err)
			assert.Equal(t, tc.wantSteps, steps)
			assert.Equal(t, GateStageApproved, gateState.Stage)
		})
	}
}

func TestGateFeedbackClearsAfterFixTurn(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		entry      string
		initVerify string
		initIssues []string
		failVerify bool
		failReview bool
		wantVerify string
		wantIssues []string
	}{
		{
			name:       "preloaded verify and issues clear after fix turn",
			entry:      GateStageFix,
			initVerify: "old verify error",
			initIssues: []string{"old review issue"},
			wantVerify: "",
			wantIssues: nil,
		},
		{
			name:       "verify failure populates Verify then fix turn clears it",
			entry:      GateStageVerify,
			failVerify: true,
			wantVerify: "",
			wantIssues: nil,
		},
		{
			name:       "review issues populate Issues then fix turn clears them",
			entry:      GateStageReview,
			failReview: true,
			wantVerify: "",
			wantIssues: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			l := newTestRoundLane(t)
			gateState := &GateState{
				Stage:   tc.entry,
				Attempt: 1,
				Verify:  tc.initVerify,
				Issues:  tc.initIssues,
			}
			verifies := 0
			reviews := 0
			var seenVerify string
			var seenIssues []string
			clearedAfterWork := false

			err := runRounds(context.Background(), l, roundSpec{
				label:     "the final gate",
				roundsMsg: "in the final gate",
				round:     &gateState.Round,
				maxRounds: 2,
				budgets:   &gateState.Budgets,
				maxFails:  2,
				stage:     &gateStage{gate: gateState},
				feedback:  &gateFeedback{gate: gateState},
				save:      func() error { return nil },
				work: func(_ context.Context) error {
					seenVerify = gateState.Verify
					seenIssues = append([]string(nil), gateState.Issues...)
					return nil
				},
				verify: func(_ context.Context) gate.Result {
					if tc.entry == GateStageFix || verifies > 0 || reviews > 0 {
						clearedAfterWork = gateState.Verify == "" && gateState.Issues == nil
					}
					verifies++
					if tc.failVerify && verifies == 1 {
						return failingGate("lint")
					}
					return passingGate()
				},
				review: func(_ context.Context, _ gate.Result) (reviewOutcome, error) {
					reviews++
					if tc.failReview && reviews == 1 {
						return reviewOutcome{issues: []string{"fix doc"}}, nil
					}
					return reviewOutcome{}, nil
				},
				nextRound: gateState.nextReviewRound,
			})

			require.NoError(t, err)
			assert.True(
				t,
				clearedAfterWork,
				"gateFeedback.consumed must clear Verify and Issues right after the fix turn",
			)
			assert.Equal(t, tc.wantVerify, gateState.Verify)
			assert.Equal(t, tc.wantIssues, gateState.Issues)
			if tc.failVerify {
				assert.Contains(t, seenVerify, "lint failed")
			}
			if tc.failReview {
				assert.Equal(t, []string{"fix doc"}, seenIssues)
			}
			if tc.initVerify != "" {
				assert.Equal(t, tc.initVerify, seenVerify)
			}
			if len(tc.initIssues) > 0 {
				assert.Equal(t, tc.initIssues, seenIssues)
			}
		})
	}
}

func TestGateStageSavesVerifyAndClearedFeedbackAfterFixTurn(t *testing.T) {
	t.Parallel()

	l := newTestRoundLane(t)
	gateState := &GateState{
		Stage:   GateStageFix,
		Attempt: 1,
		Verify:  "stale verify output",
		Issues:  []string{"stale review issue"},
	}

	var saved []GateState
	err := runRounds(context.Background(), l, roundSpec{
		label:     "the final gate",
		roundsMsg: "in the final gate",
		round:     &gateState.Round,
		maxRounds: 2,
		budgets:   &gateState.Budgets,
		maxFails:  2,
		stage:     &gateStage{gate: gateState},
		feedback:  &gateFeedback{gate: gateState},
		save: func() error {
			snap := *gateState
			if gateState.Issues != nil {
				snap.Issues = append([]string(nil), gateState.Issues...)
			}
			saved = append(saved, snap)
			return nil
		},
		work: func(_ context.Context) error {
			return nil
		},
		verify: func(_ context.Context) gate.Result {
			return passingGate()
		},
		review: func(_ context.Context, _ gate.Result) (reviewOutcome, error) {
			return reviewOutcome{}, nil
		},
		nextRound: gateState.nextReviewRound,
	})

	require.NoError(t, err)
	require.GreaterOrEqual(t, len(saved), 1)
	assert.Equal(t, GateStageVerify, saved[0].Stage)
	assert.Empty(t, saved[0].Verify)
	assert.Nil(t, saved[0].Issues)
}

func TestRunRoundsApproveErrorLeavesStageUnapprovedAndSkipsFeedbackApproved(t *testing.T) {
	t.Parallel()

	l := newTestRoundLane(t)
	gateState := &GateState{
		Stage:   GateStageReview,
		Attempt: 1,
	}
	sink := &recordingSink{}
	approveErr := errors.New("checkpoint failed")

	err := runRounds(context.Background(), l, roundSpec{
		label:     "the final gate",
		roundsMsg: "in the final gate",
		round:     &gateState.Round,
		maxRounds: 2,
		budgets:   &gateState.Budgets,
		maxFails:  2,
		stage:     &gateStage{gate: gateState},
		feedback:  sink,
		review: func(_ context.Context, _ gate.Result) (reviewOutcome, error) {
			return reviewOutcome{}, nil
		},
		approve: func(_ context.Context, _ gate.Result) error {
			return approveErr
		},
		nextRound: gateState.nextReviewRound,
	})

	require.ErrorIs(t, err, approveErr)
	assert.Equal(t, GateStageReview, gateState.Stage)
	assert.NotContains(t, sink.calls, "approved")
	assert.Nil(t, l.active)
}
