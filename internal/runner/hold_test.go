package runner

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/harness"
)

// holdHost plays a script of agent states for the hold tests.
type holdHost struct {
	mu       sync.Mutex
	statuses []string
	last     string
	gets     int
}

func (h *holdHost) probe(context.Context) error { return nil }

func (h *holdHost) get(context.Context, string) (agentInfo, bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.gets++
	if len(h.statuses) > 0 {
		h.last = h.statuses[0]
		h.statuses = h.statuses[1:]
	}
	return agentInfo{Status: h.last}, true, nil
}

func (h *holdHost) start(context.Context, string, string, harness.Command, string) (agentInfo, error) {
	return agentInfo{}, nil
}

func (h *holdHost) prompt(context.Context, string, string) (agentInfo, error) {
	return agentInfo{}, nil
}

func (h *holdHost) wait(context.Context, string) (agentInfo, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.statuses) > 0 {
		h.last = h.statuses[0]
		h.statuses = h.statuses[1:]
	}
	return agentInfo{Status: h.last}, nil
}

func (h *holdHost) read(context.Context, string, int) (string, error) { return "", nil }

func (h *holdHost) stop(context.Context, string) error { return nil }

// TestUnblockedWaitsForAgent pins the hold wait: it polls a blocked agent until
// no longer blocked, and returns the context error when the wait ends first.
func TestUnblockedWaitsForAgent(t *testing.T) {
	t.Parallel()

	t.Run("clears", func(t *testing.T) {
		t.Parallel()
		host := &holdHost{
			statuses: []string{statusBlocked, statusBlocked, statusIdle},
			last:     statusIdle,
		}
		runner := &Runner{host: host, opts: Options{Settle: SettleOptions{Poll: time.Millisecond}}}
		adapter := &roleAdapter{runner: runner, role: "worker", name: "worker"}

		require.NoError(t, adapter.Unblocked(context.Background()))
		host.mu.Lock()
		gets := host.gets
		host.mu.Unlock()
		assert.GreaterOrEqual(t, gets, 3)
	})

	t.Run("context ends", func(t *testing.T) {
		t.Parallel()
		host := &holdHost{statuses: []string{statusBlocked}, last: statusBlocked}
		runner := &Runner{host: host, opts: Options{Settle: SettleOptions{Poll: time.Hour}}}
		adapter := &roleAdapter{runner: runner, role: "worker", name: "worker"}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
		defer cancel()

		require.ErrorIs(t, adapter.Unblocked(ctx), context.DeadlineExceeded)
	})
}

// answerHost plays scripted agent states for an answer turn. get and wait pop
// their own queues and repeat the last state when a queue runs out.
type answerHost struct {
	mu    sync.Mutex
	gets  []agentInfo
	waits []agentInfo
	last  agentInfo
	polls int
}

func (h *answerHost) probe(context.Context) error { return nil }

func (h *answerHost) get(context.Context, string) (agentInfo, bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.polls++
	if len(h.gets) > 0 {
		h.last = h.gets[0]
		h.gets = h.gets[1:]
	}
	return h.last, true, nil
}

func (h *answerHost) start(context.Context, string, string, harness.Command, string) (agentInfo, error) {
	return agentInfo{}, nil
}

func (h *answerHost) prompt(context.Context, string, string) (agentInfo, error) {
	return agentInfo{}, nil
}

func (h *answerHost) wait(context.Context, string) (agentInfo, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.waits) > 0 {
		h.last = h.waits[0]
		h.waits = h.waits[1:]
	}
	return h.last, nil
}

func (h *answerHost) read(context.Context, string, int) (string, error) { return "", nil }

func (h *answerHost) stop(context.Context, string) error { return nil }

func (h *answerHost) getsCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.polls
}

// TestAnswerStartedWaitsForAnswerTurn pins the answer rule: the question turn's
// counter never counts as the answer, and once it moves the settle returns the
// new turn.
func TestAnswerStartedWaitsForAnswerTurn(t *testing.T) {
	t.Parallel()

	t.Run("turn counter moves", func(t *testing.T) {
		t.Parallel()
		host := &answerHost{
			gets: []agentInfo{
				{Status: statusIdle, Turn: 4},
				{Status: statusIdle, Turn: 4},
				{Status: statusWorking, Turn: 5},
			},
			waits: []agentInfo{{Status: statusIdle, Turn: 5}},
			last:  agentInfo{Status: statusIdle, Turn: 4},
		}
		runner := &Runner{host: host, opts: Options{Settle: SettleOptions{Poll: time.Millisecond}}}
		adapter := &roleAdapter{runner: runner, role: "worker", name: "worker"}

		require.NoError(t, adapter.AnswerStarted(context.Background()))
		assert.GreaterOrEqual(t, host.getsCount(), 3, "the question turn is polled past, not taken")

		result, err := adapter.Answered(context.Background(), harness.Request{})
		require.NoError(t, err)
		assert.False(t, result.Blocked)
	})

	t.Run("working status without a counter", func(t *testing.T) {
		t.Parallel()
		host := &answerHost{
			gets: []agentInfo{
				{Status: statusIdle},
				{Status: statusWorking},
			},
			waits: []agentInfo{{Status: statusIdle}},
			last:  agentInfo{Status: statusIdle},
		}
		runner := &Runner{host: host, opts: Options{Settle: SettleOptions{Poll: time.Millisecond}}}
		adapter := &roleAdapter{runner: runner, role: "worker", name: "worker"}

		require.NoError(t, adapter.AnswerStarted(context.Background()))
		assert.GreaterOrEqual(t, host.getsCount(), 2)

		_, err := adapter.Answered(context.Background(), harness.Request{})
		require.NoError(t, err)
	})

	t.Run("context ends", func(t *testing.T) {
		t.Parallel()
		host := &answerHost{last: agentInfo{Status: statusIdle, Turn: 4}}
		runner := &Runner{host: host, opts: Options{Settle: SettleOptions{Poll: time.Hour}}}
		adapter := &roleAdapter{runner: runner, role: "worker", name: "worker"}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
		defer cancel()

		require.ErrorIs(t, adapter.AnswerStarted(ctx), context.DeadlineExceeded)
	})
}

// TestSettleBeforePromptReturnsBlocked pins that a still-blocked earlier turn is
// an unprompted block the lane can hold, not an error.
func TestSettleBeforePromptReturnsBlocked(t *testing.T) {
	t.Parallel()

	host := &holdHost{last: statusBlocked}
	runner := &Runner{host: host, opts: Options{Settle: SettleOptions{Poll: time.Millisecond}}}
	adapter := &roleAdapter{runner: runner, role: "worker", name: "worker"}

	blocked, err := adapter.settleBeforePrompt(context.Background())
	require.NoError(t, err)
	assert.True(t, blocked)

	host.last = statusIdle
	blocked, err = adapter.settleBeforePrompt(context.Background())
	require.NoError(t, err)
	assert.False(t, blocked)
}
