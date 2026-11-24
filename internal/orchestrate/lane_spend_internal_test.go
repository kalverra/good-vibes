package orchestrate

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/harness"
)

func TestSpendWindowKeepsReviewerSpendOutsideATask(t *testing.T) {
	t.Parallel()
	l := newTestRoundLane(t)
	l.r.opts.Now = func() time.Time { return time.Unix(0, 0).UTC() }
	require.Nil(t, l.cur().InFlight, "no task window is open")

	boom := errors.New("review failed")
	spent, err := l.spendWindow(func() error {
		l.addRoleUsage("reviewer-1", "claude-sonnet-5-5", harness.Usage{
			InputTokens: 100, OutputTokens: 10, CostUSD: 0.25, HasCost: true,
		})
		return boom
	})

	require.ErrorIs(t, err, boom, "the review's error comes back")
	assert.InDelta(t, 0.25, spent.CostUSD, 1e-9)
	assert.Equal(t, 110, spent.TotalTokens())
	assert.Contains(t, spent.Models, "claude-sonnet-5-5")
	assert.Nil(t, l.cur().InFlight, "the window closes")
}

func TestSpendWindowReusesAnOpenWindow(t *testing.T) {
	t.Parallel()
	l := newTestRoundLane(t)
	l.r.opts.Now = func() time.Time { return time.Unix(0, 0).UTC() }
	l.beginTask()

	spent, err := l.spendWindow(func() error {
		l.addRoleUsage("reviewer-1", "m", harness.Usage{InputTokens: 5, CostUSD: 0.1, HasCost: true})
		return nil
	})

	require.NoError(t, err)
	assert.Zero(t, spent.CostUSD, "the open window keeps the spend, so it counts once")
	require.NotNil(t, l.cur().InFlight)
	assert.InDelta(t, 0.1, l.cur().InFlight.CostUSD, 1e-9)
}

func TestFoldPhaseUsageAddsToTheLastCheckpoint(t *testing.T) {
	t.Parallel()
	l := newTestRoundLane(t)
	l.cur().Checkpoints = []Checkpoint{
		{Phase: 1, Usage: Usage{CostUSD: 0.1, HasCost: true}},
	}

	l.foldPhaseUsage(phaseOne(), Usage{CostUSD: 0.2, HasCost: true})

	assert.InDelta(t, 0.3, l.cur().Checkpoints[0].Usage.CostUSD, 1e-9)
}
