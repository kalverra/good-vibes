package orchestrate

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLaneTotalsMergesCheckpointAndInFlightRoles(t *testing.T) {
	t.Parallel()
	cursor := Cursor{
		Checkpoints: []Checkpoint{
			{
				DurationMS: 1000, CostUSD: 0.10, HasCost: true,
				InputTokens: 100, OutputTokens: 20, CacheReadTokens: 5,
				Roles: map[string]RoleUsage{"worker": {
					DurationMS: 500, CostUSD: 0.06, HasCost: true, InputTokens: 60, OutputTokens: 12,
				}},
			},
			{
				DurationMS: 500, CostUSD: 0.04, HasCost: true,
				InputTokens: 40, OutputTokens: 8,
				Roles: map[string]RoleUsage{
					"worker":     {DurationMS: 200, CostUSD: 0.02, HasCost: true, InputTokens: 20, OutputTokens: 4},
					"reviewer-1": {DurationMS: 300, CostUSD: 0.02, HasCost: true, InputTokens: 20, OutputTokens: 4},
				},
			},
		},
		InFlight: &UsageTotals{
			DurationMS: 250, CostUSD: 0.03, HasCost: true,
			InputTokens: 30, OutputTokens: 6,
			Roles: map[string]RoleUsage{
				"worker": {DurationMS: 250, CostUSD: 0.03, HasCost: true, InputTokens: 30, OutputTokens: 6},
			},
		},
	}
	saved := LaneState{Cursor: cursor}

	totals := laneTotals(saved)

	assert.Equal(t, 1750*time.Millisecond, totals.duration)
	assert.InDelta(t, 0.17, totals.costUSD, 1e-9)
	assert.True(t, totals.hasCost)
	assert.Equal(t, 170, totals.inputTokens)
	assert.Equal(t, 34, totals.outputTokens)
	assert.Equal(t, 5, totals.cacheReadTokens)
	require.Len(t, totals.roles, 2)
	assert.Equal(t, RoleUsage{
		DurationMS: 950, CostUSD: 0.11, HasCost: true, InputTokens: 110, OutputTokens: 22,
	}, totals.roles["worker"])
	assert.Equal(t, RoleUsage{
		DurationMS: 300, CostUSD: 0.02, HasCost: true, InputTokens: 20, OutputTokens: 4,
	}, totals.roles["reviewer-1"])

	combined := addTotals(taskUsageTotals{
		roles: map[string]RoleUsage{"integrator": {
			DurationMS: 100, CostUSD: 0.01, HasCost: true, InputTokens: 9,
		}},
	}, totals)
	assert.Equal(t, 9, combined.roles["integrator"].InputTokens)
	assert.Equal(t, 110, combined.roles["worker"].InputTokens, "an integration round keeps the lane's roles")
}
