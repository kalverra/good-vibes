package orchestrate

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/harness"
)

// usageLane builds the smallest lane callHarness needs: a run record, a run
// store for the transcript, and an observer for usage events.
func usageLane(t *testing.T, observer Observer) *lane {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".good-vibes", "runs", "run-1"), 0o750))
	r := &runner{
		opts: Options{
			Observer:   observer,
			Now:        func() time.Time { return time.Date(2026, 11, 6, 12, 0, 0, 0, time.UTC) },
			ProjectDir: dir,
			Stdout:     io.Discard,
			Stderr:     io.Discard,
		},
		run:  &Run{ID: "run-1"},
		runs: NewStore(dir),
	}
	r.display = newDisplay(r.opts)
	r.seq = newRunLane(r, &gitx.Worktree{Dir: dir}, nil)
	return r.seq
}

// resultUsageAdapter returns its spend in Result.Usage, the way a hosted
// runner does after reading the harness's ledger.
type resultUsageAdapter struct {
	usage harness.Usage
}

func (resultUsageAdapter) Name() string { return "fake" }

func (a resultUsageAdapter) Run(context.Context, harness.Request) (harness.Result, error) {
	usage := a.usage
	return harness.Result{Usage: &usage}, nil
}

// byModelUsageAdapter returns its spend split by model plus the same spend as
// one sum, the way the Herdr runner does after reading the harness's ledger.
type byModelUsageAdapter struct {
	usage   harness.Usage
	byModel []harness.Usage
}

func (byModelUsageAdapter) Name() string { return "fake" }

func (a byModelUsageAdapter) Run(context.Context, harness.Request) (harness.Result, error) {
	usage := a.usage
	return harness.Result{Usage: &usage, ByModel: a.byModel}, nil
}

// streamUsageAdapter narrates its spend and leaves Result.Usage nil, the way a
// headless adapter does.
type streamUsageAdapter struct {
	usage harness.Usage
}

func (streamUsageAdapter) Name() string { return "fake" }

func (a streamUsageAdapter) Narrator(string) harness.LineNarrator {
	usage := a.usage
	return func(line []byte) ([]harness.Note, bool) {
		if strings.TrimSpace(string(line)) != "usage" {
			return nil, false
		}
		return []harness.Note{{Usage: &usage}}, true
	}
}

func (a streamUsageAdapter) Run(_ context.Context, req harness.Request) (harness.Result, error) {
	if _, err := fmt.Fprintln(req.Stdout, "usage"); err != nil {
		return harness.Result{}, err
	}
	return harness.Result{}, nil
}

// usageEvents keeps the usage events an observer saw.
func usageEvents(events []Event) []Event {
	var usage []Event
	for _, event := range events {
		if event.Kind == EventUsage {
			usage = append(usage, event)
		}
	}
	return usage
}

func TestCallHarnessFoldsResultUsage(t *testing.T) {
	t.Parallel()
	observer := &eventCollector{}
	l := usageLane(t, observer)
	l.beginTask()
	want := harness.Usage{
		InputTokens: 100, OutputTokens: 20, CacheReadTokens: 5, CacheWriteTokens: 3,
		CostUSD: 0.02, HasCost: true,
	}

	result, err := l.callHarness(context.Background(), turn{
		adapter: resultUsageAdapter{usage: want},
		req:     harness.Request{Dir: l.worktree.Dir},
		role:    "worker",
		spec:    Role{Harness: "fake", Model: "fake-model"},
		logName: "result-usage.log",
	})
	require.NoError(t, err)
	require.NotNil(t, result.Usage)
	assert.Equal(t, want, *result.Usage)

	inFlight := l.cur().InFlight
	require.NotNil(t, inFlight, "a returned usage lands in the active window")
	assert.Equal(t, 100, inFlight.InputTokens)
	assert.Equal(t, 20, inFlight.OutputTokens)
	assert.Equal(t, 5, inFlight.CacheReadTokens)
	assert.InDelta(t, 0.02, inFlight.CostUSD, 1e-9)
	assert.True(t, inFlight.HasCost)
	require.Contains(t, inFlight.Roles, "worker")
	assert.Equal(t, 100, inFlight.Roles["worker"].InputTokens)
	assert.Equal(t, 20, inFlight.Roles["worker"].OutputTokens)
	assert.True(t, inFlight.Roles["worker"].HasCost)
	require.Contains(t, inFlight.Models, "fake-model", "a turn without ByModel groups under the role's model")
	assert.Equal(t, 100, inFlight.Models["fake-model"].InputTokens)

	events := usageEvents(observer.events)
	require.Len(t, events, 1, "a returned usage sends one EventUsage")
	assert.Equal(t, "worker", events[0].Detail)
	assert.Equal(t, want, events[0].Usage)
}

func TestCallHarnessCountsStreamedUsageOnce(t *testing.T) {
	t.Parallel()
	observer := &eventCollector{}
	l := usageLane(t, observer)
	l.beginTask()
	want := harness.Usage{
		InputTokens: 40, OutputTokens: 8, CacheReadTokens: 2, CostUSD: 0.01, HasCost: true,
	}

	result, err := l.callHarness(context.Background(), turn{
		adapter: streamUsageAdapter{usage: want},
		req:     harness.Request{Dir: l.worktree.Dir},
		role:    "worker",
		spec:    Role{Harness: "fake", Model: "fake-model"},
		logName: "stream-usage.log",
	})
	require.NoError(t, err)
	assert.Nil(t, result.Usage, "a headless adapter streams its usage instead of returning it")

	inFlight := l.cur().InFlight
	require.NotNil(t, inFlight)
	assert.Equal(t, 40, inFlight.InputTokens, "a headless turn is counted once")
	assert.Equal(t, 8, inFlight.OutputTokens)
	assert.Equal(t, 2, inFlight.CacheReadTokens)
	require.Contains(t, inFlight.Roles, "worker")
	assert.Equal(t, 40, inFlight.Roles["worker"].InputTokens)
	require.Contains(t, inFlight.Models, "fake-model", "a headless turn groups under the role's model")
	assert.Equal(t, 40, inFlight.Models["fake-model"].InputTokens)

	events := usageEvents(observer.events)
	require.Len(t, events, 1, "a headless turn sends one EventUsage")
	assert.Equal(t, want, events[0].Usage)
}

func TestCallHarnessRecordsByModelOnce(t *testing.T) {
	t.Parallel()
	observer := &eventCollector{}
	l := usageLane(t, observer)
	l.beginTask()
	opus := harness.Usage{
		Model: "claude-opus", InputTokens: 60, OutputTokens: 6, CostUSD: 0.06, HasCost: true,
	}
	sonnet := harness.Usage{
		Model: "claude-sonnet", InputTokens: 40, OutputTokens: 4, CostUSD: 0.01, HasCost: true,
	}
	sum := harness.Usage{
		InputTokens: 100, OutputTokens: 10, CostUSD: 0.07, HasCost: true,
	}

	result, err := l.callHarness(context.Background(), turn{
		adapter: byModelUsageAdapter{usage: sum, byModel: []harness.Usage{opus, sonnet}},
		req:     harness.Request{Dir: l.worktree.Dir},
		role:    "worker",
		spec:    Role{Harness: "fake", Model: "claude-sonnet"},
		logName: "by-model-usage.log",
	})
	require.NoError(t, err)
	require.NotNil(t, result.Usage)

	inFlight := l.cur().InFlight
	require.NotNil(t, inFlight)
	assert.Equal(t, 100, inFlight.InputTokens, "ByModel entries are recorded instead of Result.Usage")
	assert.Equal(t, 10, inFlight.OutputTokens)
	assert.InDelta(t, 0.07, inFlight.CostUSD, 1e-9)
	require.Len(t, inFlight.Models, 2)
	assert.Equal(t, 60, inFlight.Models["claude-opus"].InputTokens)
	assert.Equal(t, 40, inFlight.Models["claude-sonnet"].InputTokens)
	require.Contains(t, inFlight.Roles, "worker")
	assert.Equal(t, 100, inFlight.Roles["worker"].InputTokens, "the role keeps one total for the turn")

	events := usageEvents(observer.events)
	require.Len(t, events, 2, "the lane emits one EventUsage per model entry")
	assert.Equal(t, "claude-opus", events[0].Usage.Model)
	assert.Equal(t, "claude-sonnet", events[1].Usage.Model)
}
