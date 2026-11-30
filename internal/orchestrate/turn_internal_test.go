package orchestrate

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
func writeBlockRequest(t *testing.T, path, question string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(
		path,
		[]byte(`{"question":`+quoteJSON(question)+`}`),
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
		writeBlockRequest(t, requestPath, "Which way?")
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
	assert.NotEmpty(t, result.before, "the turn reports the tree it started from")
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
		_, err := l.takeTurn(context.Background(), spec)
		require.NoError(t, err)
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

// mustRel returns path relative to dir.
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
