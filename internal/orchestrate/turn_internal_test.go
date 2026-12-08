package orchestrate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/harness"
)

const turnDesign = `# Design

## TODO

### Phase 1: One

- [ ] Do the thing
`

// turnAdapterFunc is a fake adapter whose Run the test supplies.
type turnAdapterFunc func(context.Context, harness.Request) (harness.Result, error)

func (turnAdapterFunc) Name() string { return "fake" }

func (f turnAdapterFunc) Run(ctx context.Context, req harness.Request) (harness.Result, error) {
	return f(ctx, req)
}

// newTurnLane builds the smallest lane a turn needs on a real git worktree: a
// design with one open task, a clean tree, and a recorder-backed run record.
func newTurnLane(t *testing.T) (*lane, string, string) {
	t.Helper()
	l, dir := newRoundProgressLane(t)
	l.r.opts.Now = func() time.Time { return time.Unix(1_700_000_000, 0).UTC() }
	l.r.opts.ProjectDir = dir
	l.r.opts.Stdout = io.Discard
	l.r.opts.Stderr = io.Discard
	l.r.opts.Plan = &ResumePlan{}

	require.NoError(t, os.WriteFile(
		filepath.Join(dir, ".gitignore"),
		[]byte(".good-vibes/\n"),
		0o600,
	))
	designPath := filepath.Join(l.changes.Dir(l.r.opts.Slug), change.DesignFile)
	require.NoError(t, os.MkdirAll(filepath.Dir(designPath), 0o750))
	require.NoError(t, os.WriteFile(designPath, []byte(turnDesign), 0o600))
	turnGit(t, dir, "add", "-A")
	turnGit(t, dir, "commit", "-q", "-m", "design")
	head := turnGit(t, dir, "rev-parse", "HEAD")
	l.r.run.Base = head
	l.r.run.BranchHead = head
	return l, dir, designPath
}

// turnGit runs one git command in a test repo and trims its output.
func turnGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	//nolint:gosec // test helper with fixed arguments
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, string(output))
	return strings.TrimSpace(string(output))
}

// turnSpecFor builds a worker turn spec on logName.
func turnSpecFor(adapter harness.Adapter, logName string) turnSpec {
	return turnSpec{
		role:       "worker",
		spec:       Role{Harness: "fake", Model: "fake-model"},
		agent:      0,
		adapter:    adapter,
		prompt:     "Do the thing.",
		step:       harness.Step{Kind: StepTask, Phase: 1, Task: 1},
		sessionKey: "worker",
		logName:    logName,
		detail:     "attempt 1",
		touch:      mayTouchWork(),
	}
}

// writeBlockRequest writes the request file callHarness reads after the turn.
func writeBlockRequest(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(
		path,
		[]byte(`{"question":`+quoteJSON("Which way?")+`}`),
		0o600,
	))
}

// quoteJSON quotes a test string for the request file.
func quoteJSON(text string) string {
	return `"` + strings.ReplaceAll(text, `"`, `\"`) + `"`
}

// tickDesign ticks the lane's one task and returns the new body.
func tickDesign(t *testing.T, path string) {
	t.Helper()
	body, err := os.ReadFile(path) //nolint:gosec // test file
	require.NoError(t, err)
	require.NoError(t, os.WriteFile( //nolint:gosec // test file in a temp worktree
		path,
		[]byte(strings.ReplaceAll(string(body), "- [ ] Do the thing", "- [x] Do the thing")),
		0o600,
	))
}

// TestTakeTurnBlockedResumedAndCleared pins the exactly-once resume markers: a
// blocked turn saves its session, pending marker, and blocker; the resumed turn
// sends ResumePending and clears both markers.
func TestTakeTurnBlockedResumedAndCleared(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	logName := "worker-p1-t1-a1.log"
	requestPath := l.blockRequestPath(logName)
	blocked := turnAdapterFunc(func(context.Context, harness.Request) (harness.Result, error) {
		writeBlockRequest(t, requestPath)
		return harness.Result{Session: "sess-1", Prompted: true}, nil
	})

	_, err := l.takeTurn(context.Background(), turnSpecFor(blocked, logName))
	require.ErrorIs(t, err, ErrStopped)
	assert.Equal(t, "worker", l.cur().Pending)
	require.NotNil(t, l.cur().Blocker)
	assert.Equal(t, "worker", l.cur().Blocker.Role)
	assert.Equal(t, "Which way?", l.cur().Blocker.Question)
	assert.Equal(t, "sess-1", l.cur().Sessions["worker"])

	var got harness.Request
	resumed := turnAdapterFunc(func(_ context.Context, req harness.Request) (harness.Result, error) {
		got = req
		return harness.Result{Session: "sess-2"}, nil
	})
	_, err = l.takeTurn(context.Background(), turnSpecFor(resumed, "worker-p1-t1-a2.log"))
	require.NoError(t, err)
	assert.True(t, got.ResumePending, "the resumed turn settles the in-flight prompt")
	assert.Equal(t, "sess-1", got.Session)
	assert.Empty(t, l.cur().Pending)
	assert.Nil(t, l.cur().Blocker)
	assert.Equal(t, "sess-2", l.cur().Sessions["worker"])
}

// TestTakeTurnBlockedBeforePromptDropsStalePending pins that a turn that
// blocked before its prompt does not leave a pending marker, and drops a stale
// one.
func TestTakeTurnBlockedBeforePromptDropsStalePending(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	l.cur().Pending = "worker"
	l.cur().Blocker = &Blocker{Role: "worker", Question: "Earlier question"}

	blocked := turnAdapterFunc(func(context.Context, harness.Request) (harness.Result, error) {
		return harness.Result{Blocked: true, Prompted: false}, nil
	})
	_, err := l.takeTurn(context.Background(), turnSpecFor(blocked, "worker-p1-t1-a1.log"))
	require.ErrorIs(t, err, ErrStopped)
	assert.Empty(t, l.cur().Pending, "the prompt never went out, so a resume sends it")
	require.NotNil(t, l.cur().Blocker)
	assert.Equal(t, "Earlier question", l.cur().Blocker.Question)
}

// TestTakeTurnBlockedGuardStopKeepsBlocker pins that a blocked turn saves its
// blocker and pending marker even when the worker guard stops first, so a resume
// continues the blocked turn instead of replaying a prompt no one can answer.
func TestTakeTurnBlockedGuardStopKeepsBlocker(t *testing.T) {
	t.Parallel()

	l, _, designPath := newTurnLane(t)
	logName := "worker-p1-t1-a1.log"
	requestPath := l.blockRequestPath(logName)
	broken := turnAdapterFunc(func(context.Context, harness.Request) (harness.Result, error) {
		require.NoError(t, os.WriteFile(designPath, []byte("# Design\n\nNo TODO here.\n"), 0o600))
		writeBlockRequest(t, requestPath)
		return harness.Result{Session: "sess-1", Prompted: true}, nil
	})

	_, err := l.takeTurn(context.Background(), turnSpecFor(broken, logName))
	require.ErrorIs(t, err, ErrStopped)
	assert.Equal(t, "worker", l.cur().Pending, "the delivered prompt stays pending for the resume")
	require.NotNil(t, l.cur().Blocker)
	assert.Equal(t, "worker", l.cur().Blocker.Role)
	assert.Equal(t, "Which way?", l.cur().Blocker.Question)
	assert.Equal(t, "sess-1", l.cur().Sessions["worker"], "the session is saved even when the guard stops")
}

// TestTakeTurnFailureKeepsPending pins that a failed turn clears only the
// blocker. The pending marker stays, so a resume never replays the prompt.
func TestTakeTurnFailureKeepsPending(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	l.cur().Pending = "worker"
	l.cur().Blocker = &Blocker{Role: "worker", Question: "Earlier question"}

	failed := turnAdapterFunc(func(context.Context, harness.Request) (harness.Result, error) {
		return harness.Result{ExitCode: 1}, nil
	})
	_, err := l.takeTurn(context.Background(), turnSpecFor(failed, "worker-p1-t1-a1.log"))
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrStopped, "a worker attempt decides to stop on a failure")
	_, ok := errors.AsType[*turnFailure](err)
	require.True(t, ok)
	assert.Equal(t, "worker", l.cur().Pending)
	assert.Nil(t, l.cur().Blocker)
}

// TestAbandonTurnClearsLegacyHandoff pins endPhase's legacy branch: a handoff
// worker turn a run saved by an older binary stopped on leaves no marker behind.
func TestAbandonTurnClearsLegacyHandoff(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	l.cur().Pending = "worker"
	l.cur().Blocker = &Blocker{Role: "worker", Agent: "old", Question: "Which way?"}
	l.cur().Step = StepHandoff

	require.NoError(t, l.abandonTurn("worker"))
	assert.Empty(t, l.cur().Pending, "the handoff turn no longer exists, so a resume sends nothing")
	assert.Nil(t, l.cur().Blocker, "the abandoned turn's question is gone too")
}

// TestAbandonTurnKeepsCloseout pins the exception: a close-out turn still
// exists, so its markers stay for the resume to settle instead of resending.
func TestAbandonTurnKeepsCloseout(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	l.cur().Pending = "worker"
	l.cur().Blocker = &Blocker{Role: "worker", Question: "Which way?"}
	l.cur().Step = StepCloseout

	require.NoError(t, l.abandonTurn("worker"))
	assert.Equal(t, "worker", l.cur().Pending)
	require.NotNil(t, l.cur().Blocker)
	assert.Equal(t, "Which way?", l.cur().Blocker.Question)
}

// TestBeginPhaseResetsMarkers pins that a phase boundary drops the turn markers
// instead of writing them itself.
func TestBeginPhaseResetsMarkers(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	l.r.seq = l
	l.cur().Pending = "worker"
	l.cur().Blocker = &Blocker{Role: "worker", Question: "Which way?"}
	l.cur().Review = &ReviewState{Rounds: 1, Reviewed: "tree-1"}
	l.cur().FollowUps = []GateFinding{{Category: "Tests", Text: "[Tests] one"}}

	l.r.beginPhase(change.Phase{Number: 2})
	assert.Empty(t, l.cur().Pending)
	assert.Nil(t, l.cur().Blocker)
	assert.Nil(t, l.cur().Review, "a phase boundary ends the previous phase's review")
	assert.Len(t, l.cur().FollowUps, 1, "deferred findings survive a phase boundary")
}

// TestTaskApprovalClearsReview pins that a new task never starts in follow-up
// mode with the previous task's findings and reviewed tree.
func TestTaskApprovalClearsReview(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	l.cur().Review = &ReviewState{Rounds: 2, Reviewed: "tree-1", Verdicts: []string{"review-t1-a1-1.md"}}
	l.cur().FollowUps = []GateFinding{{Category: "Tests", Text: "[Tests] one"}}

	require.NoError(t, l.approve(change.Task{Text: "Do the thing"}, change.Phase{Number: 1, Name: "One"}, 1))
	assert.Nil(t, l.cur().Review, "approval clears the task's review history")
	assert.Len(t, l.cur().FollowUps, 1)
}

// TestTakeTurnWorkerPolicy pins that the work policy undoes ticks and commits
// on a successful turn and on a blocked one, while keeping the worker's file
// edits.
func TestTakeTurnWorkerPolicy(t *testing.T) {
	t.Parallel()

	l, dir, designPath := newTurnLane(t)
	head := turnGit(t, dir, "rev-parse", "HEAD")

	tickAndCommit := func(write string) turnAdapterFunc {
		return func(context.Context, harness.Request) (harness.Result, error) {
			tickDesign(t, designPath)
			require.NoError(t, os.WriteFile(filepath.Join(dir, write), []byte(write+"\n"), 0o600))
			turnGit(t, dir, "add", "-A")
			turnGit(t, dir, "commit", "-q", "-m", "worker commit")
			return harness.Result{Session: "sess-1"}, nil
		}
	}

	result, err := l.takeTurn(context.Background(), turnSpecFor(tickAndCommit("work.txt"), "worker-p1-t1-a1.log"))
	require.NoError(t, err)
	assert.Empty(t, result.before, "a worker turn writes no pre-turn tree because nothing reads it")
	assert.Equal(t, head, turnGit(t, dir, "rev-parse", "HEAD"), "an agent commit is rewound")
	assert.NotContains(t, turnGit(t, dir, "show", "HEAD:"+filepath.ToSlash(
		mustRel(t, dir, designPath),
	)), "[x] Do the thing", "the tick never reaches the branch")
	assert.Equal(t,
		turnDesign,
		readTurnFile(t, designPath),
		"the working tree tick is reverted too",
	)
	assert.FileExists(t, filepath.Join(dir, "work.txt"), "the worker's real edit stays")

	blocked := func(context.Context, harness.Request) (harness.Result, error) {
		tickDesign(t, designPath)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "blocked.txt"), []byte("work\n"), 0o600))
		turnGit(t, dir, "add", "-A")
		turnGit(t, dir, "commit", "-q", "-m", "blocked commit")
		return harness.Result{Blocked: true, Prompted: true, Session: "sess-2"}, nil
	}
	_, err = l.takeTurn(context.Background(), turnSpecFor(turnAdapterFunc(blocked), "worker-p1-t1-a2.log"))
	require.ErrorIs(t, err, ErrStopped)
	assert.Equal(t, head, turnGit(t, dir, "rev-parse", "HEAD"), "a blocked turn's commit is rewound too")
	assert.Equal(t, turnDesign, readTurnFile(t, designPath), "a blocked turn's tick is reverted too")
	assert.FileExists(t, filepath.Join(dir, "blocked.txt"))
}

// TestTakeTurnPathPolicy pins that the path policy keeps its one file and
// resets everything else, and that a failed turn keeps nothing.
func TestTakeTurnPathPolicy(t *testing.T) {
	t.Parallel()

	t.Run("success keeps the path", func(t *testing.T) {
		t.Parallel()
		l, dir, _ := newTurnLane(t)
		path := filepath.Join(l.changes.Dir(l.r.opts.Slug), change.CloseoutFile)
		adapter := turnAdapterFunc(func(context.Context, harness.Request) (harness.Result, error) {
			require.NoError(t, os.WriteFile(path, []byte("# Close-out\n"), 0o600))
			require.NoError(t, os.WriteFile(filepath.Join(dir, "stray.txt"), []byte("stray\n"), 0o600))
			return harness.Result{Session: "sess-1"}, nil
		})
		spec := turnSpecFor(adapter, "worker-closeout-a1.log")
		spec.touch = mayTouchPath(path)
		result, err := l.takeTurn(context.Background(), spec)
		require.NoError(t, err)
		assert.NotEmpty(t, result.before, "a path turn reports the tree it started from")
		assert.Equal(t, "# Close-out\n", readTurnFile(t, path))
		assert.NoFileExists(t, filepath.Join(dir, "stray.txt"))
	})

	t.Run("blocked keeps the path", func(t *testing.T) {
		t.Parallel()
		l, dir, _ := newTurnLane(t)
		path := filepath.Join(l.changes.Dir(l.r.opts.Slug), change.CloseoutFile)
		adapter := turnAdapterFunc(func(context.Context, harness.Request) (harness.Result, error) {
			require.NoError(t, os.WriteFile(path, []byte("# Close-out\n"), 0o600))
			require.NoError(t, os.WriteFile(filepath.Join(dir, "stray.txt"), []byte("stray\n"), 0o600))
			return harness.Result{Blocked: true, Prompted: true, Session: "sess-1"}, nil
		})
		spec := turnSpecFor(adapter, "worker-closeout-a1.log")
		spec.touch = mayTouchPath(path)
		_, err := l.takeTurn(context.Background(), spec)
		require.ErrorIs(t, err, ErrStopped)
		assert.Equal(t, "# Close-out\n", readTurnFile(t, path), "a blocked turn keeps its file")
		assert.NoFileExists(t, filepath.Join(dir, "stray.txt"), "a blocked turn drops a stray file")
	})

	t.Run("failure keeps nothing", func(t *testing.T) {
		t.Parallel()
		l, dir, _ := newTurnLane(t)
		path := filepath.Join(l.changes.Dir(l.r.opts.Slug), change.CloseoutFile)
		adapter := turnAdapterFunc(func(context.Context, harness.Request) (harness.Result, error) {
			require.NoError(t, os.WriteFile(path, []byte("# Half written\n"), 0o600))
			require.NoError(t, os.WriteFile(filepath.Join(dir, "stray.txt"), []byte("stray\n"), 0o600))
			return harness.Result{ExitCode: 1}, nil
		})
		spec := turnSpecFor(adapter, "worker-closeout-a1.log")
		spec.touch = mayTouchPath(path)
		_, err := l.takeTurn(context.Background(), spec)
		_, ok := errors.AsType[*turnFailure](err)
		require.True(t, ok)
		assert.NoFileExists(t, path)
		assert.NoFileExists(t, filepath.Join(dir, "stray.txt"))
	})
}

// TestTurnGuardIgnoresDoneFile pins that the done file lives under the run
// folder, so a reviewer or a close-out turn that writes it changes nothing the
// guard sees.
func TestTurnGuardIgnoresDoneFile(t *testing.T) {
	t.Parallel()

	t.Run("reviewer", func(t *testing.T) {
		t.Parallel()
		l, _, _ := newTurnLane(t)
		logName := "reviewer-1-p1-t1-a1.log"
		done := l.doneFilePath(logName)
		verdictPath := l.runFile("reviewer-1.md")
		adapter := turnAdapterFunc(func(context.Context, harness.Request) (harness.Result, error) {
			writeTurnVerdict(t, verdictPath)
			writeTurnDone(t, done)
			return harness.Result{Session: "sess-1"}, nil
		})

		_, err := l.takeTurns(context.Background(), []turnSpec{
			turnReviewerSpec(adapter, "reviewer-1", logName, verdictPath),
		})
		require.NoError(t, err)
		assert.FileExists(t, done)
	})

	t.Run("closeout", func(t *testing.T) {
		t.Parallel()
		l, _, _ := newTurnLane(t)
		logName := "worker-closeout-a1.log"
		done := l.doneFilePath(logName)
		path := filepath.Join(l.changes.Dir(l.r.opts.Slug), change.CloseoutFile)
		adapter := turnAdapterFunc(func(context.Context, harness.Request) (harness.Result, error) {
			require.NoError(t, os.WriteFile(path, []byte("# Close-out\n"), 0o600))
			writeTurnDone(t, done)
			return harness.Result{Session: "sess-1"}, nil
		})
		spec := turnSpecFor(adapter, logName)
		spec.touch = mayTouchPath(path)

		_, err := l.takeTurn(context.Background(), spec)
		require.NoError(t, err)
		assert.Equal(t, "# Close-out\n", readTurnFile(t, path))
		assert.FileExists(t, done)
	})
}

// writeTurnDone writes a hosted turn's done file.
func writeTurnDone(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte("finished\n"), 0o600))
}

// turnReviewerSpec builds a reviewer turn spec on logName.
func turnReviewerSpec(adapter harness.Adapter, role, logName, verdictPath string) turnSpec {
	return turnSpec{
		role:       role,
		spec:       Role{Harness: "fake", Model: "fake-model"},
		agent:      1,
		adapter:    adapter,
		prompt:     "Review it.",
		step:       harness.Step{Kind: StepFinalReview, Output: verdictPath},
		sessionKey: role,
		logName:    logName,
		detail:     "fake:top",
		touch:      mayTouchNothing(),
	}
}

// writeTurnVerdict writes an approving verdict file for a reviewer.
func writeTurnVerdict(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte(`---
verdict: approve
reviewer: fake
---
# Review

## Intent

Reviewing the change.

## Good

- Keeps the seam.
`), 0o600))
}

// TestTakeTurnsReviewerEditResetsAndStops pins the reviewer policy: an edit is
// reset and the turn stops with the reviewer message.
func TestTakeTurnsReviewerEditResetsAndStops(t *testing.T) {
	t.Parallel()

	l, dir, _ := newTurnLane(t)
	path := filepath.Join(l.r.runs.Dir(l.runID()), "reviewer-1.md")
	adapter := turnAdapterFunc(func(context.Context, harness.Request) (harness.Result, error) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "stray.txt"), []byte("stray\n"), 0o600))
		writeTurnVerdict(t, path)
		return harness.Result{Session: "sess-1"}, nil
	})

	_, err := l.takeTurns(context.Background(), []turnSpec{
		turnReviewerSpec(adapter, "reviewer-1", "reviewer-1-p1-t1-a1.log", path),
	})
	require.ErrorIs(t, err, ErrStopped)
	assert.Contains(t, l.r.run.StopReason, "a reviewer changed the worktree; its changes were reset")
	assert.NoFileExists(t, filepath.Join(dir, "stray.txt"), "the reviewer's edit is reset")
	assert.Equal(t, "sess-1", l.cur().Sessions["reviewer-1"], "the session still settles")
}

// TestTakeTurnsReviewerEditAndBlockStopsBlocked pins that a reviewer that edits
// and blocks is reset too, and the blocker's reason is the stop.
func TestTakeTurnsReviewerEditAndBlockStopsBlocked(t *testing.T) {
	t.Parallel()

	l, dir, _ := newTurnLane(t)
	logName := "reviewer-1-p1-t1-a1.log"
	requestPath := l.blockRequestPath(logName)
	adapter := turnAdapterFunc(func(context.Context, harness.Request) (harness.Result, error) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "stray.txt"), []byte("stray\n"), 0o600))
		writeBlockRequest(t, requestPath)
		return harness.Result{Session: "sess-1", Prompted: true}, nil
	})

	_, err := l.takeTurns(context.Background(), []turnSpec{
		turnReviewerSpec(adapter, "reviewer-1", logName, filepath.Join(dir, "reviewer-1.md")),
	})
	require.ErrorIs(t, err, ErrStopped)
	assert.Contains(t, l.r.run.StopReason, "reviewer-1 needs you: Which way?")
	assert.NotContains(t, l.r.run.StopReason, "changed the worktree")
	assert.NoFileExists(t, filepath.Join(dir, "stray.txt"), "the reviewer's edit is reset")
	require.NotNil(t, l.cur().Blocker)
	assert.Equal(t, "reviewer-1", l.cur().Blocker.Role)
}

// TestRunReviewersBatchOneBlocked pins the batch order: one blocked reviewer
// stops the batch, while the others archive their verdicts and clear their
// markers.
func TestRunReviewersBatchOneBlocked(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	l.cur().Pending = "reviewer-1"
	l.cur().Blocker = &Blocker{Role: "reviewer-1", Question: "Earlier question"}

	turns := make([]reviewerTurn, 0, 3)
	for i := 1; i <= 3; i++ {
		role := fmt.Sprintf("reviewer-%d", i)
		name := fmt.Sprintf("final-review-%d.md", i)
		path := l.runFile(name)
		archivePath := filepath.Join(l.r.runs.Dir(l.runID()), name)
		logName := fmt.Sprintf("final-review-%d.log", i)
		requestPath := l.blockRequestPath(logName)
		index := i
		adapter := turnAdapterFunc(func(context.Context, harness.Request) (harness.Result, error) {
			if index == 2 {
				writeBlockRequest(t, requestPath)
				return harness.Result{Session: fmt.Sprintf("sess-%d", index), Prompted: true}, nil
			}
			writeTurnVerdict(t, path)
			return harness.Result{Session: fmt.Sprintf("sess-%d", index)}, nil
		})
		turns = append(turns, reviewerTurn{
			turnSpec:    turnReviewerSpec(adapter, role, logName, path),
			reviewer:    role,
			path:        path,
			archivePath: archivePath,
		})
	}

	_, err := l.runReviewers(context.Background(), turns)
	require.ErrorIs(t, err, ErrStopped)
	assert.Contains(t, l.r.run.StopReason, "reviewer-2 needs you: Which way?")

	for _, i := range []int{1, 3} {
		archived := filepath.Join(l.r.runs.Dir(l.runID()), fmt.Sprintf("final-review-%d.md", i))
		assert.FileExists(t, archived, "a reviewer beside the blocked one still archives its verdict")
		assert.Equal(t, fmt.Sprintf("sess-%d", i), l.cur().Sessions[fmt.Sprintf("reviewer-%d", i)])
	}
	assert.Equal(t, "reviewer-2", l.cur().Pending)
	require.NotNil(t, l.cur().Blocker)
	assert.Equal(t, "reviewer-2", l.cur().Blocker.Role)
}

// turnTraceStore records the order of step saves and adapter runs.
type turnTraceStore struct {
	laneStore
	mu    sync.Mutex
	trace []string
}

// put records the step a save writes, then saves as usual.
func (s *turnTraceStore) put(run *Run) error {
	s.mu.Lock()
	step := s.cursor().Step
	s.trace = append(s.trace, "save:"+step)
	s.mu.Unlock()
	return s.laneStore.put(run)
}

// add records one adapter run.
func (s *turnTraceStore) add(entry string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.trace = append(s.trace, entry)
}

// TestTakeTurnsSavesStepOnceBeforeRuns pins the lane-recorder rule: a batch
// saves its shared step once, before any reviewer goroutine starts.
func TestTakeTurnsSavesStepOnceBeforeRuns(t *testing.T) {
	t.Parallel()

	l, _, _ := newTurnLane(t)
	store := &turnTraceStore{laneStore: l.store}
	l.store = store
	l.rec = nil

	specs := make([]turnSpec, 0, 3)
	for i := 1; i <= 3; i++ {
		role := fmt.Sprintf("reviewer-%d", i)
		adapter := turnAdapterFunc(func(context.Context, harness.Request) (harness.Result, error) {
			store.add("run:" + role)
			return harness.Result{}, nil
		})
		specs = append(specs, turnReviewerSpec(adapter, role, role+"-p1-a1.log", l.runFile(role+".md")))
	}

	_, err := l.takeTurns(context.Background(), specs)
	require.NoError(t, err)

	store.mu.Lock()
	trace := append([]string(nil), store.trace...)
	store.mu.Unlock()
	saves := 0
	firstRun := -1
	for i, entry := range trace {
		if entry == "save:"+string(StepFinalReview) {
			saves++
		}
		if strings.HasPrefix(entry, "run:") && firstRun < 0 {
			firstRun = i
		}
	}
	assert.Equal(t, 1, saves, "the batch saves its shared step once")
	require.NotNil(t, firstRun)
	assert.Less(t, slices.Index(trace, "save:"+string(StepFinalReview)), firstRun,
		"the step save lands before any reviewer runs")
}

func mustRel(t *testing.T, dir, path string) string {
	t.Helper()
	rel, err := filepath.Rel(dir, path)
	require.NoError(t, err)
	return rel
}

// readTurnFile reads a test file as a string.
func readTurnFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path) //nolint:gosec // test file
	require.NoError(t, err)
	return string(content)
}
