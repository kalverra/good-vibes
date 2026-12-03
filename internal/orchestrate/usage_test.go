package orchestrate_test

import (
	"encoding/json"
	"maps"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// usageCheckpoint returns the named checkpoint from a run.
func usageCheckpoint(t *testing.T, run *orchestrate.Run, name string) orchestrate.Checkpoint {
	t.Helper()
	for _, checkpoint := range run.Checkpoints {
		if checkpoint.Name == name {
			return checkpoint
		}
	}
	t.Fatalf("checkpoint %q not found", name)
	return orchestrate.Checkpoint{}
}

// checkpointNames lists the run's checkpoint names for a failure message.
func checkpointNames(run *orchestrate.Run) []string {
	names := make([]string, 0, len(run.Checkpoints))
	for _, checkpoint := range run.Checkpoints {
		names = append(names, checkpoint.Name)
	}
	return names
}

func TestUsageAddTable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		a        orchestrate.Usage
		b        orchestrate.Usage
		expected orchestrate.Usage
	}{
		{
			name: "both have cost",
			a: orchestrate.Usage{
				DurationMS: 100, ModelMS: 70, CommandMS: 20, VerifyMS: 5,
				CostUSD: 0.10, HasCost: true,
				InputTokens: 50, OutputTokens: 10, CacheReadTokens: 5,
			},
			b: orchestrate.Usage{
				DurationMS: 200, ModelMS: 150, CommandMS: 10, VerifyMS: 7,
				CostUSD: 0.20, HasCost: true,
				InputTokens: 70, OutputTokens: 20, CacheReadTokens: 10,
			},
			expected: orchestrate.Usage{
				DurationMS: 300, ModelMS: 220, CommandMS: 30, VerifyMS: 12,
				CostUSD: 0.30, HasCost: true,
				InputTokens: 120, OutputTokens: 30, CacheReadTokens: 15,
			},
		},
		{
			name: "unknown cost on left does not add cost",
			a: orchestrate.Usage{
				DurationMS: 100, CostUSD: 9.99, HasCost: false,
				InputTokens: 10, OutputTokens: 5,
			},
			b: orchestrate.Usage{
				DurationMS: 50, CostUSD: 0.05, HasCost: true,
				InputTokens: 20, OutputTokens: 10,
			},
			expected: orchestrate.Usage{
				DurationMS: 150, CostUSD: 0.05, HasCost: true,
				InputTokens: 30, OutputTokens: 15,
			},
		},
		{
			name: "unknown cost on right does not add cost",
			a: orchestrate.Usage{
				DurationMS: 50, CostUSD: 0.05, HasCost: true,
				InputTokens: 20, OutputTokens: 10,
			},
			b: orchestrate.Usage{
				DurationMS: 100, CostUSD: 9.99, HasCost: false,
				InputTokens: 10, OutputTokens: 5,
			},
			expected: orchestrate.Usage{
				DurationMS: 150, CostUSD: 0.05, HasCost: true,
				InputTokens: 30, OutputTokens: 15,
			},
		},
		{
			name: "neither has cost produces false HasCost and zero CostUSD",
			a: orchestrate.Usage{
				DurationMS: 50, CostUSD: 1.23, HasCost: false,
				InputTokens: 10, OutputTokens: 2,
			},
			b: orchestrate.Usage{
				DurationMS: 50, CostUSD: 4.56, HasCost: false,
				InputTokens: 20, OutputTokens: 4,
			},
			expected: orchestrate.Usage{
				DurationMS: 100, CostUSD: 0.0, HasCost: false,
				InputTokens: 30, OutputTokens: 6,
			},
		},
		{
			name: "role maps merge by name",
			a: orchestrate.Usage{
				Roles: map[string]orchestrate.Usage{
					"worker": {
						DurationMS: 100, ModelMS: 60, CommandMS: 30,
						CostUSD: 0.02, HasCost: true,
						InputTokens: 40, OutputTokens: 8,
					},
					"reviewer-1": {
						DurationMS: 50, CostUSD: 0.01, HasCost: true,
						InputTokens: 20, OutputTokens: 4,
					},
				},
			},
			b: orchestrate.Usage{
				Roles: map[string]orchestrate.Usage{
					"worker": {
						DurationMS: 80, ModelMS: 50, CommandMS: 20,
						CostUSD: 0.03, HasCost: true,
						InputTokens: 50, OutputTokens: 10,
					},
					"reviewer-2": {
						DurationMS: 60, CostUSD: 0.02, HasCost: true,
						InputTokens: 30, OutputTokens: 6,
					},
				},
			},
			expected: orchestrate.Usage{
				Roles: map[string]orchestrate.Usage{
					"worker": {
						DurationMS: 180, ModelMS: 110, CommandMS: 50,
						CostUSD: 0.05, HasCost: true,
						InputTokens: 90, OutputTokens: 18,
					},
					"reviewer-1": {
						DurationMS: 50, CostUSD: 0.01, HasCost: true,
						InputTokens: 20, OutputTokens: 4,
					},
					"reviewer-2": {
						DurationMS: 60, CostUSD: 0.02, HasCost: true,
						InputTokens: 30, OutputTokens: 6,
					},
				},
			},
		},
		{
			name: "a role entry's own Roles is ignored",
			a: orchestrate.Usage{
				Roles: map[string]orchestrate.Usage{
					"worker": {
						DurationMS: 100, CostUSD: 0.05, HasCost: true,
						Roles: map[string]orchestrate.Usage{
							"nested": {DurationMS: 999, CostUSD: 99.0},
						},
					},
				},
			},
			b: orchestrate.Usage{
				Roles: map[string]orchestrate.Usage{
					"worker": {
						DurationMS: 50, CostUSD: 0.02, HasCost: true,
						Roles: map[string]orchestrate.Usage{
							"nested2": {DurationMS: 888},
						},
					},
				},
			},
			expected: orchestrate.Usage{
				Roles: map[string]orchestrate.Usage{
					"worker": {
						DurationMS: 150, CostUSD: 0.07, HasCost: true,
					},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Snapshot original role maps to verify inputs are not mutated.
			var origARoles, origBRoles map[string]orchestrate.Usage
			if tt.a.Roles != nil {
				origARoles = make(map[string]orchestrate.Usage, len(tt.a.Roles))
				maps.Copy(origARoles, tt.a.Roles)
			}
			if tt.b.Roles != nil {
				origBRoles = make(map[string]orchestrate.Usage, len(tt.b.Roles))
				maps.Copy(origBRoles, tt.b.Roles)
			}

			result := tt.a.Add(tt.b)

			assert.Equal(t, tt.expected.DurationMS, result.DurationMS)
			assert.Equal(t, tt.expected.ModelMS, result.ModelMS)
			assert.Equal(t, tt.expected.CommandMS, result.CommandMS)
			assert.Equal(t, tt.expected.VerifyMS, result.VerifyMS)
			assert.InDelta(t, tt.expected.CostUSD, result.CostUSD, 1e-9)
			assert.Equal(t, tt.expected.HasCost, result.HasCost)
			assert.Equal(t, tt.expected.InputTokens, result.InputTokens)
			assert.Equal(t, tt.expected.OutputTokens, result.OutputTokens)
			assert.Equal(t, tt.expected.CacheReadTokens, result.CacheReadTokens)

			if len(tt.expected.Roles) == 0 {
				assert.Empty(t, result.Roles)
			} else {
				require.Len(t, result.Roles, len(tt.expected.Roles))
				for roleName, expectedRole := range tt.expected.Roles {
					actualRole, ok := result.Roles[roleName]
					require.True(t, ok, "role %q missing", roleName)
					assert.Equal(t, expectedRole.DurationMS, actualRole.DurationMS, "role %s duration", roleName)
					assert.Equal(t, expectedRole.ModelMS, actualRole.ModelMS, "role %s model time", roleName)
					assert.Equal(t, expectedRole.CommandMS, actualRole.CommandMS, "role %s command time", roleName)
					assert.Equal(t, expectedRole.VerifyMS, actualRole.VerifyMS, "role %s verify time", roleName)
					assert.InDelta(t, expectedRole.CostUSD, actualRole.CostUSD, 1e-9, "role %s cost", roleName)
					assert.Equal(t, expectedRole.HasCost, actualRole.HasCost, "role %s has_cost", roleName)
					assert.Equal(t, expectedRole.InputTokens, actualRole.InputTokens, "role %s input_tokens", roleName)
					assert.Equal(
						t,
						expectedRole.OutputTokens,
						actualRole.OutputTokens,
						"role %s output_tokens",
						roleName,
					)
					assert.Nil(t, actualRole.Roles, "nested roles must be nil on role entries")
				}
			}

			// Verify inputs' role maps were not modified after Add.
			if origARoles != nil {
				assert.Equal(t, origARoles, tt.a.Roles, "input a.Roles was modified")
			}
			if origBRoles != nil {
				assert.Equal(t, origBRoles, tt.b.Roles, "input b.Roles was modified")
			}
		})
	}
}

func TestUsageEmpty(t *testing.T) {
	t.Parallel()

	assert.True(t, orchestrate.Usage{}.Empty())
	assert.False(t, orchestrate.Usage{DurationMS: 1}.Empty())
	assert.False(t, orchestrate.Usage{ModelMS: 1}.Empty(), "model time alone is not empty")
	assert.False(t, orchestrate.Usage{CommandMS: 1}.Empty(), "command time alone is not empty")
	assert.False(t, orchestrate.Usage{VerifyMS: 1}.Empty(), "gate time alone is not empty")
	assert.False(t, orchestrate.Usage{CostUSD: 0.01, HasCost: true}.Empty())
	assert.False(t, orchestrate.Usage{HasCost: true}.Empty(), "reported zero cost is not empty")
	assert.False(t, orchestrate.Usage{InputTokens: 1}.Empty())
	assert.False(t, orchestrate.Usage{OutputTokens: 1}.Empty())
	assert.False(t, orchestrate.Usage{CacheReadTokens: 1}.Empty())
	assert.False(t, orchestrate.Usage{CacheWriteTokens: 1}.Empty(), "a cache-write-only value is not empty")
	assert.False(t, orchestrate.Usage{Roles: map[string]orchestrate.Usage{"worker": {}}}.Empty())
	assert.False(t, orchestrate.Usage{Models: map[string]orchestrate.Usage{"opus": {}}}.Empty())
}

func TestUsageRecordFillsTotalRoleAndModelOnce(t *testing.T) {
	t.Parallel()

	var usage orchestrate.Usage
	usage.Record("worker", "claude-opus", harness.Usage{
		InputTokens:      100,
		OutputTokens:     10,
		CacheReadTokens:  20,
		CacheWriteTokens: 5,
		CostUSD:          0.10,
		HasCost:          true,
		ModelMS:          6000,
		CommandMS:        3000,
	})

	assert.Equal(t, 100, usage.InputTokens)
	assert.Equal(t, 10, usage.OutputTokens)
	assert.Equal(t, 20, usage.CacheReadTokens)
	assert.Equal(t, 5, usage.CacheWriteTokens)
	assert.Equal(t, int64(6000), usage.ModelMS)
	assert.Equal(t, int64(3000), usage.CommandMS)
	assert.InDelta(t, 0.10, usage.CostUSD, 1e-9)
	assert.True(t, usage.HasCost)

	want := orchestrate.Usage{
		InputTokens: 100, OutputTokens: 10, CacheReadTokens: 20, CacheWriteTokens: 5,
		CostUSD: 0.10, HasCost: true, ModelMS: 6000, CommandMS: 3000,
	}
	require.Equal(t, want, usage.Roles["worker"], "the role entry keeps its turn time split")
	wantModel := orchestrate.Usage{
		InputTokens: 100, OutputTokens: 10, CacheReadTokens: 20, CacheWriteTokens: 5,
		CostUSD: 0.10, HasCost: true,
	}
	require.Equal(t, wantModel, usage.Models["claude-opus"], "the model entry has no time or nested breakdown")
	assert.Zero(t, usage.Models["claude-opus"].DurationMS)
}

func TestUsageRecordSplitsTwoModelsInOneTurn(t *testing.T) {
	t.Parallel()

	var usage orchestrate.Usage
	usage.Record("worker", "claude-opus", harness.Usage{
		InputTokens: 60, OutputTokens: 6, CostUSD: 0.06, HasCost: true,
	})
	usage.Record("worker", "claude-sonnet", harness.Usage{
		InputTokens: 40, OutputTokens: 4, CostUSD: 0.01, HasCost: true,
	})

	assert.Equal(t, 100, usage.InputTokens)
	assert.Equal(t, 10, usage.OutputTokens)
	assert.InDelta(t, 0.07, usage.CostUSD, 1e-9)
	require.Len(t, usage.Models, 2, "one entry per model")
	assert.Equal(t, 60, usage.Models["claude-opus"].InputTokens)
	assert.Equal(t, 40, usage.Models["claude-sonnet"].InputTokens)
	require.Contains(t, usage.Roles, "worker")
	assert.Equal(t, 100, usage.Roles["worker"].InputTokens, "the role entry stays one total")
}

func TestUsageRecordWithoutModelSkipsModelEntry(t *testing.T) {
	t.Parallel()

	var usage orchestrate.Usage
	usage.Record("worker", "", harness.Usage{InputTokens: 10})
	usage.Record("", "claude-opus", harness.Usage{InputTokens: 5})

	assert.Equal(t, 15, usage.InputTokens)
	require.Contains(t, usage.Roles, "worker")
	assert.NotContains(t, usage.Roles, "")
	assert.Len(t, usage.Models, 1)
}

func TestUsageAddMergesModelsAndCacheWrites(t *testing.T) {
	t.Parallel()

	a := orchestrate.Usage{
		CacheWriteTokens: 3,
		Models: map[string]orchestrate.Usage{
			"claude-opus": {InputTokens: 10, CostUSD: 0.10, HasCost: true},
		},
	}
	b := orchestrate.Usage{
		CacheWriteTokens: 4,
		Models: map[string]orchestrate.Usage{
			"claude-opus":   {InputTokens: 5, CostUSD: 0.05, HasCost: true},
			"claude-sonnet": {InputTokens: 7, HasCost: false},
		},
	}

	result := a.Add(b)

	assert.Equal(t, 7, result.CacheWriteTokens)
	require.Len(t, result.Models, 2)
	opus := result.Models["claude-opus"]
	assert.Equal(t, 15, opus.InputTokens)
	assert.InDelta(t, 0.15, opus.CostUSD, 1e-9)
	assert.True(t, opus.HasCost)
	assert.Equal(t, orchestrate.Usage{InputTokens: 7}, result.Models["claude-sonnet"])
	assert.Equal(t, 10, a.Models["claude-opus"].InputTokens, "Add does not mutate its inputs")
	assert.Len(t, b.Models, 2)
}

func TestUsageOldStateRoundTripsUnchanged(t *testing.T) {
	t.Parallel()

	// A state.json written before cache writes and models existed has neither
	// key. It decodes to zero values and marshals back to the same JSON.
	const old = `{"duration_ms":1000,"cost_usd":0.05,"has_cost":true,"input_tokens":100,` +
		`"output_tokens":20,"cache_read_tokens":5,"roles":{"worker":{"duration_ms":500,` +
		`"cost_usd":0.02,"has_cost":true,"input_tokens":40,"output_tokens":8}}}`
	var usage orchestrate.Usage
	require.NoError(t, json.Unmarshal([]byte(old), &usage))
	assert.Zero(t, usage.CacheWriteTokens)
	assert.Empty(t, usage.Models)
	assert.Zero(t, usage.ModelMS)
	assert.Zero(t, usage.CommandMS)
	assert.Zero(t, usage.VerifyMS)
	assert.Zero(t, usage.Roles["worker"].ModelMS)
	assert.Zero(t, usage.Roles["worker"].CommandMS)

	out, err := json.Marshal(usage)
	require.NoError(t, err)
	assert.JSONEq(t, old, string(out))
	assert.NotContains(t, string(out), "cache_write_tokens")
	assert.NotContains(t, string(out), `"models"`)
	assert.NotContains(t, string(out), "model_ms")
	assert.NotContains(t, string(out), "command_ms")
	assert.NotContains(t, string(out), "verify_ms")
}

func TestUsageFreshInput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		usage    orchestrate.Usage
		expected int
	}{
		{
			name:     "subtracts both cache kinds",
			usage:    orchestrate.Usage{InputTokens: 100, CacheReadTokens: 30, CacheWriteTokens: 20},
			expected: 50,
		},
		{
			name:     "floors at zero when cache exceeds input",
			usage:    orchestrate.Usage{InputTokens: 10, CacheReadTokens: 20, CacheWriteTokens: 5},
			expected: 0,
		},
		{
			name:     "no input is no fresh input",
			usage:    orchestrate.Usage{},
			expected: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.expected, tt.usage.FreshInput())
		})
	}
}

func TestUsageCacheHitRate(t *testing.T) {
	t.Parallel()

	rate, ok := orchestrate.Usage{InputTokens: 100, CacheReadTokens: 25}.CacheHitRate()
	require.True(t, ok)
	assert.InDelta(t, 0.25, rate, 1e-9)

	rate, ok = orchestrate.Usage{InputTokens: 100}.CacheHitRate()
	require.True(t, ok, "a zero rate with input is still a known rate")
	assert.Zero(t, rate)

	_, ok = orchestrate.Usage{}.CacheHitRate()
	assert.False(t, ok, "the rate is undefined without input")
}

func TestUsageModelsByCost(t *testing.T) {
	t.Parallel()

	usage := orchestrate.Usage{Models: map[string]orchestrate.Usage{
		"sonnet": {InputTokens: 100, HasCost: true, CostUSD: 0.05},
		"opus":   {InputTokens: 50, HasCost: true, CostUSD: 0.20},
		"haiku":  {InputTokens: 200, HasCost: true, CostUSD: 0.05},
		"zeta":   {InputTokens: 200, HasCost: true, CostUSD: 0.05},
		"old":    {InputTokens: 10, HasCost: false, CostUSD: 9.99},
	}}

	models := usage.ModelsByCost()
	require.Len(t, models, 5)
	assert.Equal(t, []string{"opus", "haiku", "zeta", "sonnet", "old"}, modelNames(models),
		"spend first, then tokens, then name; unknown spend sorts last")
	assert.Nil(t, orchestrate.Usage{}.ModelsByCost())
}

// modelNames lists model names for an ordering assertion.
func modelNames(models []orchestrate.ModelUsage) []string {
	names := make([]string, 0, len(models))
	for _, model := range models {
		names = append(names, model.Model)
	}
	return names
}

func TestUsageRoleShares(t *testing.T) {
	t.Parallel()

	usage := orchestrate.Usage{Roles: map[string]orchestrate.Usage{
		"worker":     {DurationMS: 300, HasCost: true, CostUSD: 0.30},
		"reviewer-1": {DurationMS: 100, HasCost: true, CostUSD: 0.10},
		"helper":     {DurationMS: 100, HasCost: false, CostUSD: 9.99},
	}}

	shares := usage.RoleShares()
	require.Len(t, shares, 3)
	assert.InDelta(t, 0.75, shares["worker"].Cost, 1e-9)
	assert.InDelta(t, 0.25, shares["reviewer-1"].Cost, 1e-9)
	assert.Zero(t, shares["helper"].Cost, "a role with no known cost takes no share")
	assert.InDelta(t, 0.6, shares["worker"].Time, 1e-9)
	assert.InDelta(t, 0.2, shares["reviewer-1"].Time, 1e-9)
	assert.InDelta(t, 0.2, shares["helper"].Time, 1e-9)
	assert.InDelta(t, 1, shares["worker"].Cost+shares["reviewer-1"].Cost, 1e-9)
	assert.InDelta(
		t,
		1,
		shares["worker"].Time+shares["reviewer-1"].Time+shares["helper"].Time,
		1e-9,
	)

	assert.Nil(t, orchestrate.Usage{}.RoleShares())

	zero := orchestrate.Usage{Roles: map[string]orchestrate.Usage{"worker": {}}}.RoleShares()
	assert.Zero(t, zero["worker"].Cost, "a zero denominator yields zero, not a NaN")
	assert.Zero(t, zero["worker"].Time)
}

func TestCostPerTask(t *testing.T) {
	t.Parallel()

	perTask, ok := orchestrate.CostPerTask(orchestrate.Usage{HasCost: true, CostUSD: 1.00}, 4)
	require.True(t, ok)
	assert.InDelta(t, 0.25, perTask, 1e-9)

	_, ok = orchestrate.CostPerTask(orchestrate.Usage{HasCost: false, CostUSD: 1.00}, 4)
	assert.False(t, ok, "unknown spend has no per-task cost")

	_, ok = orchestrate.CostPerTask(orchestrate.Usage{HasCost: true, CostUSD: 1.00}, 0)
	assert.False(t, ok, "no finished task has no per-task cost")
}

func TestWindowLifecycleTable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		turnDeltas    []harness.Usage
		turnDurations []time.Duration
		stepSeconds   []int
	}{
		{
			name: "task window grows with wall clock and checkpoints",
			turnDeltas: []harness.Usage{
				{InputTokens: 50, OutputTokens: 10, CostUSD: 0.02, HasCost: true},
				{InputTokens: 20, OutputTokens: 5, CostUSD: 0.01, HasCost: true},
			},
			turnDurations: []time.Duration{
				800 * time.Millisecond,
				600 * time.Millisecond,
			},
			stepSeconds: []int{2, 5, 7},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			clockTime := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
			nowFunc := func() time.Time { return clockTime }

			helper := orchestrate.NewWindowTestHelper(t.TempDir(), nowFunc)

			// Start the window.
			helper.BeginTask()

			// InFlight is non-nil and empty initially.
			require.NotNil(t, helper.InFlight())
			assert.Zero(t, helper.InFlight().DurationMS)

			// Record turns and advance time.
			for i, delta := range tt.turnDeltas {
				role := "worker"
				helper.AddRoleUsage(role, delta)
				if i < len(tt.turnDurations) {
					helper.AddRoleDuration(role, tt.turnDurations[i])
				}
			}

			// Advance clock and simulate saves.
			for _, elapsedSec := range tt.stepSeconds {
				clockTime = time.Date(2026, 11, 4, 12, 0, elapsedSec, 0, time.UTC)
				require.NoError(t, helper.Save())
				assert.Equal(t, int64(elapsedSec*1000), helper.InFlight().DurationMS,
					"in_flight duration must match elapsed wall-clock time at save")
				loaded, err := helper.LoadPersisted()
				require.NoError(t, err)
				require.NotNil(t, loaded.InFlight)
				assert.Equal(t, int64(elapsedSec*1000), loaded.InFlight.DurationMS,
					"persisted in_flight duration must match elapsed wall-clock time at save")
			}

			// Verify role duration kept its turn sum while window duration reflects wall clock.
			roleUsage := helper.InFlight().Roles["worker"]
			var expectedTurnDuration int64
			for _, d := range tt.turnDurations {
				expectedTurnDuration += d.Milliseconds()
			}
			assert.Equal(t, expectedTurnDuration, roleUsage.DurationMS, "role duration must keep turn time")

			// Close the window.
			closed := helper.CloseWindow()
			finalSeconds := tt.stepSeconds[len(tt.stepSeconds)-1]
			assert.Equal(t, int64(finalSeconds*1000), closed.DurationMS,
				"closed window duration must match wall clock time")
			assert.Nil(t, helper.InFlight(), "closing window clears InFlight")

			// Late turn after close is dropped.
			helper.AddRoleUsage("reviewer-1", harness.Usage{InputTokens: 100})
			helper.AddRoleDuration("reviewer-1", time.Second)
			assert.Nil(t, helper.InFlight(), "late turns after close do not reopen InFlight")
		})
	}

	t.Run("gate time lands in the open window and persists", func(t *testing.T) {
		t.Parallel()
		clockTime := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
		helper := orchestrate.NewWindowTestHelper(t.TempDir(), func() time.Time { return clockTime })
		helper.BeginTask()
		helper.AddVerifyDuration(2 * time.Minute)
		assert.Equal(t, int64(120000), helper.InFlight().VerifyMS,
			"gate time accumulates in the open window")

		clockTime = clockTime.Add(5 * time.Second)
		require.NoError(t, helper.Save())
		loaded, err := helper.LoadPersisted()
		require.NoError(t, err)
		require.NotNil(t, loaded.InFlight)
		assert.Equal(t, int64(120000), loaded.InFlight.VerifyMS,
			"gate time persists with the in-flight window")

		closed := helper.CloseWindow()
		assert.Equal(t, int64(120000), closed.VerifyMS, "gate time survives the close")
		helper.AddVerifyDuration(time.Minute)
		assert.Nil(t, helper.InFlight(), "a gate after the close does not reopen the window")
	})

	t.Run("clear task drops open window without saving", func(t *testing.T) {
		t.Parallel()
		helper := orchestrate.NewWindowTestHelper(t.TempDir(), time.Now)
		helper.BeginTask()
		require.NotNil(t, helper.InFlight())
		helper.AddRoleUsage("worker", harness.Usage{InputTokens: 40})
		helper.ClearTask()
		assert.Nil(t, helper.InFlight(), "clearTask must reset InFlight to nil")
	})

	t.Run("save persists in-flight duration to disk", func(t *testing.T) {
		t.Parallel()
		clockTime := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
		helper := orchestrate.NewWindowTestHelper(t.TempDir(), func() time.Time { return clockTime })
		helper.BeginTask()
		helper.AddRoleUsage(
			"worker",
			harness.Usage{InputTokens: 10, OutputTokens: 2, CostUSD: 0.01, HasCost: true},
		)

		clockTime = clockTime.Add(5 * time.Second)
		require.NoError(t, helper.Save())

		loaded, err := helper.LoadPersisted()
		require.NoError(t, err)
		require.NotNil(t, loaded.InFlight)
		assert.Equal(
			t,
			int64(5000),
			loaded.InFlight.DurationMS,
			"persisted duration must reflect wall-clock time at save",
		)
	})

	t.Run("stop persists in-flight duration to disk", func(t *testing.T) {
		t.Parallel()
		clockTime := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
		helper := orchestrate.NewWindowTestHelper(t.TempDir(), func() time.Time { return clockTime })
		helper.BeginTask()
		helper.AddRoleUsage(
			"worker",
			harness.Usage{InputTokens: 10, OutputTokens: 2, CostUSD: 0.01, HasCost: true},
		)

		clockTime = clockTime.Add(4 * time.Second)
		err := helper.Stop("budget exceeded")
		require.ErrorIs(t, err, orchestrate.ErrStopped)

		loaded, err := helper.LoadPersisted()
		require.NoError(t, err)
		require.NotNil(t, loaded.InFlight)
		assert.Equal(
			t,
			int64(4000),
			loaded.InFlight.DurationMS,
			"stop must snapshot in-flight duration before saving",
		)
	})
}

func TestRunCapturesStreamUsageWithoutObserver(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	workerUsage := &harness.Usage{
		InputTokens: 100, OutputTokens: 20, CacheReadTokens: 5, CostUSD: 0.02, HasCost: true,
	}
	reviewerUsage := &harness.Usage{
		InputTokens: 40, OutputTokens: 8, CacheReadTokens: 2, CostUSD: 0.01, HasCost: true,
	}
	fake := &fakeHarness{usage: workerUsage, reviewerUsage: reviewerUsage}

	// startRun leaves Observer nil, which is the plain path a Herdr terminal
	// takes. The stream narrator must still collect worker and reviewer usage.
	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Nil(t, run.InFlight, "an approved task clears its in-flight window")

	checkpoint := usageCheckpoint(t, run, "task-1")
	assert.Equal(t, 140, checkpoint.Usage.InputTokens)
	assert.Equal(t, 28, checkpoint.Usage.OutputTokens)
	assert.Equal(t, 7, checkpoint.Usage.CacheReadTokens)
	assert.InDelta(t, 0.03, checkpoint.Usage.CostUSD, 1e-9)
	assert.True(t, checkpoint.Usage.HasCost)
	require.Contains(t, checkpoint.Usage.Roles, "worker")
	require.Contains(t, checkpoint.Usage.Roles, "reviewer-1")
	assert.Equal(t, orchestrate.Usage{
		InputTokens: 100, OutputTokens: 20, CacheReadTokens: 5, CostUSD: 0.02, HasCost: true,
	}, checkpoint.Usage.Roles["worker"])
	assert.Equal(t, orchestrate.Usage{
		InputTokens: 40, OutputTokens: 8, CacheReadTokens: 2, CostUSD: 0.01, HasCost: true,
	}, checkpoint.Usage.Roles["reviewer-1"])
}

func TestRunPersistsInFlightUsageBeforeCheckpoint(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	workerUsage := &harness.Usage{
		InputTokens: 60, OutputTokens: 12, CacheReadTokens: 3, CostUSD: 0.04, HasCost: true,
	}
	reviewerUsage := &harness.Usage{
		InputTokens: 20, OutputTokens: 4, CostUSD: 0.01, HasCost: true,
	}
	// The worker turn finishes, then the first reviewer blocks. The run stops
	// before the task checkpoints, so state.json must hold the worker's usage.
	blocking := &fakeHarness{usage: workerUsage, blockReviewerCall: 1}

	run, output, err := startRun(t, dir, cfg, blocking, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.NotNil(t, run)
	assert.NotContains(t, checkpointNames(run), "task-1", "the blocked task never checkpointed")

	stored, loadErr := orchestrate.NewStore(dir).Latest(runSlug)
	require.NoError(t, loadErr)
	require.NotNil(t, stored.InFlight, "state.json keeps the turn that already ran")
	assert.Equal(t, 60, stored.InFlight.InputTokens)
	assert.Equal(t, 12, stored.InFlight.OutputTokens)
	assert.Equal(t, 3, stored.InFlight.CacheReadTokens)
	assert.InDelta(t, 0.04, stored.InFlight.CostUSD, 1e-9)
	require.Contains(t, stored.InFlight.Roles, "worker")
	assert.Equal(t, orchestrate.Usage{
		InputTokens: 60, OutputTokens: 12, CacheReadTokens: 3, CostUSD: 0.04, HasCost: true,
	}, stored.InFlight.Roles["worker"])

	resumed := &fakeHarness{usage: workerUsage, reviewerUsage: reviewerUsage}
	done, output, err := startRun(t, dir, cfg, resumed, true)
	require.NoError(t, err, output)
	assert.Nil(t, done.InFlight, "the approved task folds in-flight usage into its checkpoint")

	checkpoint := usageCheckpoint(t, done, "task-1")
	require.Contains(t, checkpoint.Usage.Roles, "worker")
	require.Contains(t, checkpoint.Usage.Roles, "reviewer-1")
	assert.Equal(t, 60, checkpoint.Usage.Roles["worker"].InputTokens)
	assert.Equal(t, 20, checkpoint.Usage.Roles["reviewer-1"].InputTokens)
}

func TestParallelLaneUsageFoldsIntoPhaseCheckpoint(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runSequentialThenParallelDesign)
	cfg.Implement.Teams = 2
	usage := &harness.Usage{
		InputTokens: 10, OutputTokens: 2, CacheReadTokens: 1, CostUSD: 0.05, HasCost: true,
	}
	fake := &fakeHarness{skipWorkWrite: true, usage: usage}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error { return laneWork(req) }

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Nil(t, run.Group, "the group lands before the run finishes")

	for _, name := range []string{"phase-2", "phase-3"} {
		checkpoint := usageCheckpoint(t, run, name)
		assert.Equal(t, 10, checkpoint.Usage.InputTokens, name)
		assert.Equal(t, 2, checkpoint.Usage.OutputTokens, name)
		assert.Equal(t, 1, checkpoint.Usage.CacheReadTokens, name)
		assert.InDelta(t, 0.05, checkpoint.Usage.CostUSD, 1e-9, name)
		require.Contains(t, checkpoint.Usage.Roles, "worker", name)
		assert.Equal(t, orchestrate.Usage{
			InputTokens: 10, OutputTokens: 2, CacheReadTokens: 1, CostUSD: 0.05, HasCost: true,
		}, checkpoint.Usage.Roles["worker"], name)
	}
}
