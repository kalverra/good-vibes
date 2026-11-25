package orchestrate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/harness"
)

// requestAdapter writes a block request at the path callHarness put in the
// prompt, then returns the result the test asked for.
type requestAdapter struct {
	body   string
	result harness.Result
	err    error
	seen   *harness.Request
	path   string
}

func (a *requestAdapter) Name() string { return "fake" }

func (a *requestAdapter) Run(_ context.Context, req harness.Request) (harness.Result, error) {
	sent := req
	a.seen = &sent
	path := blockRequestPathFromPrompt(req.Prompt)
	a.path = path
	if path != "" && a.body != "" {
		if err := os.WriteFile(path, []byte(a.body), 0o600); err != nil {
			return harness.Result{}, err
		}
	}
	return a.result, a.err
}

// promptHasBlockGuidance reports whether the appended request section is
// present.
func promptHasBlockGuidance(prompt string) bool {
	return strings.Contains(prompt, "\n\n## If you need a person\n")
}

// blockRequestPathFromPrompt reads the absolute path callHarness names in the
// appended section.
func blockRequestPathFromPrompt(prompt string) string {
	_, rest, ok := strings.CutLast(prompt, "write this file:\n")
	if !ok {
		return ""
	}
	line, _, _ := strings.Cut(rest, "\n")
	return strings.TrimSpace(line)
}

func TestCallHarnessAppendsBlockGuidance(t *testing.T) {
	t.Parallel()
	l := usageLane(t, &eventCollector{})
	adapter := &requestAdapter{}

	result, err := l.callHarness(context.Background(), turn{
		adapter: adapter,
		req:     harness.Request{Dir: l.worktree.Dir, Prompt: "custom role prompt"},
		role:    "worker",
		spec:    Role{Harness: "fake"},
		logName: "custom-turn.log",
	})
	require.NoError(t, err)
	require.False(t, result.Blocked)
	require.NotNil(t, adapter.seen)
	assert.Contains(t, adapter.seen.Prompt, "custom role prompt",
		"the role template stays first")
	assert.True(t, promptHasBlockGuidance(adapter.seen.Prompt),
		"the request guidance is appended after the template")
	assert.Contains(t, adapter.seen.Prompt, l.blockRequestPath("custom-turn.log"))
	assert.True(t, filepath.IsAbs(adapter.path), "the agent gets an absolute path")
	assert.True(t,
		strings.HasPrefix(adapter.path, l.worktree.Dir+string(filepath.Separator)),
		"the request stays inside the lane worktree")
	assert.NoDirExists(t, filepath.Join(l.worktree.Dir, "blockers"),
		"the request folder lives under the run folder, not the tree root")
}

func TestCallHarnessReadsAndConsumesBlockRequest(t *testing.T) {
	t.Parallel()
	l := usageLane(t, &eventCollector{})
	adapter := &requestAdapter{body: `{"question":"Which environment?","remedy":"Pick staging"}`}

	result, err := l.callHarness(context.Background(), turn{
		adapter: adapter,
		req:     harness.Request{Dir: l.worktree.Dir, Prompt: "task"},
		role:    "worker",
		spec:    Role{Harness: "fake"},
		logName: "worker-p1-t1-a1.log",
	})
	require.NoError(t, err)
	assert.True(t, result.Blocked, "an explicit request blocks even when the adapter exits cleanly")
	assert.False(t, result.Prompted, "a headless turn did not submit a prompt to a pane")
	require.NotNil(t, result.BlockRequest)
	assert.Equal(t, "Which environment?", result.BlockRequest.Question)
	assert.Equal(t, "Pick staging", result.BlockRequest.Remedy)
	assert.NoFileExists(t, adapter.path, "a valid request is consumed when read")
}

func TestCallHarnessIgnoresMissingBlockRequest(t *testing.T) {
	t.Parallel()
	l := usageLane(t, &eventCollector{})
	adapter := &requestAdapter{}

	result, err := l.callHarness(context.Background(), turn{
		adapter: adapter,
		req:     harness.Request{Dir: l.worktree.Dir, Prompt: "task"},
		role:    "worker",
		spec:    Role{Harness: "fake"},
		logName: "worker-p1-t1-a1.log",
	})
	require.NoError(t, err)
	assert.False(t, result.Blocked)
	assert.Nil(t, result.BlockRequest)
}

func TestCallHarnessRejectsMalformedBlockRequest(t *testing.T) {
	t.Parallel()
	l := usageLane(t, &eventCollector{})
	adapter := &requestAdapter{body: `{"question":`}

	_, err := l.callHarness(context.Background(), turn{
		adapter: adapter,
		req:     harness.Request{Dir: l.worktree.Dir, Prompt: "task"},
		role:    "worker",
		spec:    Role{Harness: "fake"},
		logName: "worker-p1-t1-a1.log",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), adapter.path, "the error names the request file")
	assert.Contains(t, err.Error(), "parse block request")
	assert.FileExists(t, adapter.path, "only a valid request is consumed")
}

func TestCallHarnessExitCodeWinsOverBlockRequest(t *testing.T) {
	t.Parallel()
	l := usageLane(t, &eventCollector{})
	adapter := &requestAdapter{
		body:   `{"question":"Which environment?"}`,
		result: harness.Result{ExitCode: 2},
	}

	result, err := l.callHarness(context.Background(), turn{
		adapter: adapter,
		req:     harness.Request{Dir: l.worktree.Dir, Prompt: "task"},
		role:    "worker",
		spec:    Role{Harness: "fake"},
		logName: "worker-p1-t1-a1.log",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "exited with code 2")
	assert.False(t, result.Blocked)
	assert.Nil(t, result.BlockRequest)
}

func TestReadBlockRequest(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		body    string
		want    *harness.BlockRequest
		wantErr string
		consume bool
	}{
		{
			name:    "valid without remedy",
			body:    `{"question":"  Which branch?  "}`,
			want:    &harness.BlockRequest{Question: "Which branch?"},
			consume: true,
		},
		{
			name:    "unknown field",
			body:    `{"question":"Which branch?","owner":"me"}`,
			wantErr: "unknown field",
		},
		{
			name:    "empty question",
			body:    `{"question":"   ","remedy":"answer"}`,
			wantErr: "empty question",
		},
		{
			name:    "trailing data",
			body:    `{"question":"Which branch?"} {}`,
			wantErr: "unexpected trailing data",
		},
		{
			name:    "not json",
			body:    `question: which branch?`,
			wantErr: "parse block request",
		},
		{
			name:    "oversized field",
			body:    `{"question":"` + strings.Repeat("a", maxBlockFieldBytes+1) + `"}`,
			wantErr: "oversized text",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "turn.json")
			require.NoError(t, os.WriteFile(path, []byte(tt.body), 0o600))

			got, err := readBlockRequest(path)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				assert.Contains(t, err.Error(), path)
				assert.FileExists(t, path)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			if tt.consume {
				assert.NoFileExists(t, path)
			}
		})
	}
}

func TestReadBlockRequestMissingFile(t *testing.T) {
	t.Parallel()
	got, err := readBlockRequest(filepath.Join(t.TempDir(), "absent.json"))
	require.NoError(t, err)
	assert.Nil(t, got)
}

func TestReadBlockRequestOversizedFile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "turn.json")
	body := strings.Repeat(" ", maxBlockRequestBytes+1)
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))

	_, err := readBlockRequest(path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "too large")
}

func TestStopBlockedSavesBlockerAndEmitsIt(t *testing.T) {
	t.Parallel()
	observer := &eventCollector{}
	l := usageLane(t, observer)
	l.r.run.Slug = "blocker-lane"
	l.r.opts.Slug = "blocker-lane"

	err := l.stopBlocked(
		"worker",
		"lane-worker-phase1",
		true,
		&harness.BlockRequest{Question: "Which environment?", Remedy: "Pick staging"},
	)
	require.ErrorIs(t, err, ErrStopped)
	assert.Contains(t, err.Error(), "worker needs you: Which environment?")
	assert.NotContains(t, err.Error(), "--run")

	saved, loadErr := l.r.runs.Load("run-1")
	require.NoError(t, loadErr)
	assert.Equal(t, "worker", saved.Pending)
	require.NotNil(t, saved.Blocker)
	assert.Equal(t, Blocker{
		Role:     "worker",
		Agent:    "lane-worker-phase1",
		Question: "Which environment?",
		Remedy:   "Pick staging",
	}, *saved.Blocker)

	var stopped *Event
	for i := range observer.events {
		if observer.events[i].Kind == EventStopped {
			stopped = &observer.events[i]
		}
	}
	require.NotNil(t, stopped)
	require.NotNil(t, stopped.Blocker)
	assert.Equal(t, *saved.Blocker, *stopped.Blocker)
	assert.NotSame(t, saved.Blocker, stopped.Blocker, "the event carries a copy")
}

func TestNextBlockerPreservesRepeatedQuestion(t *testing.T) {
	t.Parallel()
	prev := &Blocker{Role: "worker", Agent: "old", Question: "Which environment?", Remedy: "Pick staging"}

	got := nextBlocker(prev, "worker", "new", nil)
	assert.Equal(t, Blocker{
		Role:     "worker",
		Agent:    "new",
		Question: "Which environment?",
		Remedy:   "Pick staging",
	}, *got, "a repeated block keeps the question and refreshes the agent")

	other := nextBlocker(prev, "reviewer-1", "new", nil)
	assert.Empty(t, other.Question, "another role does not inherit the worker's question")

	fresh := nextBlocker(prev, "worker", "new", &harness.BlockRequest{Question: "New?"})
	assert.Equal(t, "New?", fresh.Question)
	assert.Empty(t, fresh.Remedy)
}

func TestClearBlockedMarkers(t *testing.T) {
	t.Parallel()
	l := usageLane(t, &eventCollector{})
	l.r.run.Slug = "blocker-lane"
	l.cur().Pending = "worker"
	l.cur().Blocker = &Blocker{Role: "worker", Question: "Which?"}

	require.NoError(t, l.clearBlocked("worker"))
	assert.Empty(t, l.cur().Pending)
	assert.Nil(t, l.cur().Blocker)
}

func TestClearBlockerLeavesPending(t *testing.T) {
	t.Parallel()
	l := usageLane(t, &eventCollector{})
	l.r.run.Slug = "blocker-lane"
	l.cur().Pending = "worker"
	l.cur().Blocker = &Blocker{Role: "worker", Question: "Which?"}

	require.NoError(t, l.clearBlocker("worker"))
	assert.Equal(t, "worker", l.cur().Pending,
		"a settle error must not replay an in-flight prompt")
	assert.Nil(t, l.cur().Blocker)
}

func TestPrepareBlockRequestClearsStaleFile(t *testing.T) {
	t.Parallel()
	l := usageLane(t, &eventCollector{})
	path, err := l.prepareBlockRequest("worker.log")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, []byte(`{"question":"old"}`), 0o600))

	again, err := l.prepareBlockRequest("worker.log")
	require.NoError(t, err)
	assert.Equal(t, path, again)
	assert.NoFileExists(t, path, "a resumed turn starts with no stale request")
}

func TestCallHarnessWrapsHarnessError(t *testing.T) {
	t.Parallel()
	l := usageLane(t, &eventCollector{})
	adapter := &requestAdapter{err: errors.New("boom")}

	_, err := l.callHarness(context.Background(), turn{
		adapter: adapter,
		req:     harness.Request{Dir: l.worktree.Dir, Prompt: "task"},
		role:    "worker",
		spec:    Role{Harness: "fake"},
		logName: "worker-p1-t1-a1.log",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "boom")
}
