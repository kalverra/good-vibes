package orchestrate

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLaneTotalsMergesCheckpointAndInFlightRoles(t *testing.T) {
	t.Parallel()
	cursor := Cursor{
		Checkpoints: []Checkpoint{
			{
				Usage: Usage{
					DurationMS: 1000, CostUSD: 0.10, HasCost: true,
					InputTokens: 100, OutputTokens: 20, CacheReadTokens: 5,
					Roles: map[string]Usage{"worker": {
						DurationMS: 500, CostUSD: 0.06, HasCost: true, InputTokens: 60, OutputTokens: 12,
					}},
				},
			},
			{
				Usage: Usage{
					DurationMS: 500, CostUSD: 0.04, HasCost: true,
					InputTokens: 40, OutputTokens: 8,
					Roles: map[string]Usage{
						"worker":     {DurationMS: 200, CostUSD: 0.02, HasCost: true, InputTokens: 20, OutputTokens: 4},
						"reviewer-1": {DurationMS: 300, CostUSD: 0.02, HasCost: true, InputTokens: 20, OutputTokens: 4},
					},
				},
			},
		},
		InFlight: &Usage{
			DurationMS: 250, CostUSD: 0.03, HasCost: true,
			InputTokens: 30, OutputTokens: 6,
			Roles: map[string]Usage{
				"worker": {DurationMS: 250, CostUSD: 0.03, HasCost: true, InputTokens: 30, OutputTokens: 6},
			},
		},
	}
	saved := LaneState{Cursor: cursor}

	totals := saved.Usage()

	assert.Equal(t, int64(1750), totals.DurationMS)
	assert.InDelta(t, 0.17, totals.CostUSD, 1e-9)
	assert.True(t, totals.HasCost)
	assert.Equal(t, 170, totals.InputTokens)
	assert.Equal(t, 34, totals.OutputTokens)
	assert.Equal(t, 5, totals.CacheReadTokens)
	require.Len(t, totals.Roles, 2)
	assert.Equal(t, Usage{
		DurationMS: 950, CostUSD: 0.11, HasCost: true, InputTokens: 110, OutputTokens: 22,
	}, totals.Roles["worker"])
	assert.Equal(t, Usage{
		DurationMS: 300, CostUSD: 0.02, HasCost: true, InputTokens: 20, OutputTokens: 4,
	}, totals.Roles["reviewer-1"])

	combined := Usage{
		Roles: map[string]Usage{"integrator": {
			DurationMS: 100, CostUSD: 0.01, HasCost: true, InputTokens: 9,
		}},
	}.Add(totals)
	assert.Equal(t, 9, combined.Roles["integrator"].InputTokens)
	assert.Equal(t, 110, combined.Roles["worker"].InputTokens, "an integration round keeps the lane's roles")
}

func TestLaneUsageUnknownCost(t *testing.T) {
	t.Parallel()

	t.Run("all checkpoints lack cost", func(t *testing.T) {
		t.Parallel()
		saved := LaneState{
			Checkpoints: []Checkpoint{
				{
					Usage: Usage{
						DurationMS:  1000,
						CostUSD:     0.10, // nonzero CostUSD must be ignored when HasCost is false
						HasCost:     false,
						InputTokens: 100,
						Roles: map[string]Usage{
							"worker": {
								DurationMS:  500,
								CostUSD:     0.06,
								HasCost:     false,
								InputTokens: 60,
							},
						},
					},
				},
				{
					Usage: Usage{
						DurationMS:  500,
						CostUSD:     0.04,
						HasCost:     false,
						InputTokens: 40,
					},
				},
			},
			InFlight: &Usage{
				DurationMS:  250,
				CostUSD:     0.03,
				HasCost:     false,
				InputTokens: 30,
				Roles: map[string]Usage{
					"worker": {
						DurationMS:  250,
						CostUSD:     0.03,
						HasCost:     false,
						InputTokens: 30,
					},
				},
			},
		}

		totals := saved.Usage()

		assert.False(t, totals.HasCost)
		assert.InDelta(t, 0.0, totals.CostUSD, 1e-9)
		assert.Equal(t, int64(1750), totals.DurationMS)
		assert.Equal(t, 170, totals.InputTokens)
		require.Len(t, totals.Roles, 1)
		assert.False(t, totals.Roles["worker"].HasCost)
		assert.InDelta(t, 0.0, totals.Roles["worker"].CostUSD, 1e-9)
		assert.Equal(t, int64(750), totals.Roles["worker"].DurationMS)
		assert.Equal(t, 90, totals.Roles["worker"].InputTokens)
	})

	t.Run("mixed known and unknown cost skips unknown CostUSD", func(t *testing.T) {
		t.Parallel()
		saved := LaneState{
			Checkpoints: []Checkpoint{
				{
					Usage: Usage{
						DurationMS:  1000,
						CostUSD:     0.99, // unknown cost with nonzero CostUSD
						HasCost:     false,
						InputTokens: 100,
					},
				},
				{
					Usage: Usage{
						DurationMS:  500,
						CostUSD:     0.05,
						HasCost:     true,
						InputTokens: 50,
					},
				},
			},
		}

		totals := saved.Usage()

		assert.True(t, totals.HasCost)
		assert.InDelta(t, 0.05, totals.CostUSD, 1e-9)
		assert.Equal(t, int64(1500), totals.DurationMS)
		assert.Equal(t, 150, totals.InputTokens)
	})
}
