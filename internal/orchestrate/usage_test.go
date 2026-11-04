package orchestrate_test

import (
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
				DurationMS: 100, CostUSD: 0.10, HasCost: true,
				InputTokens: 50, OutputTokens: 10, CacheReadTokens: 5,
			},
			b: orchestrate.Usage{
				DurationMS: 200, CostUSD: 0.20, HasCost: true,
				InputTokens: 70, OutputTokens: 20, CacheReadTokens: 10,
			},
			expected: orchestrate.Usage{
				DurationMS: 300, CostUSD: 0.30, HasCost: true,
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
						DurationMS: 100, CostUSD: 0.02, HasCost: true,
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
						DurationMS: 80, CostUSD: 0.03, HasCost: true,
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
						DurationMS: 180, CostUSD: 0.05, HasCost: true,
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
	assert.False(t, orchestrate.Usage{CostUSD: 0.01, HasCost: true}.Empty())
	assert.False(t, orchestrate.Usage{HasCost: true}.Empty(), "reported zero cost is not empty")
	assert.False(t, orchestrate.Usage{InputTokens: 1}.Empty())
	assert.False(t, orchestrate.Usage{OutputTokens: 1}.Empty())
	assert.False(t, orchestrate.Usage{CacheReadTokens: 1}.Empty())
	assert.False(t, orchestrate.Usage{Roles: map[string]orchestrate.Usage{"worker": {}}}.Empty())
}

func TestWindowLifecycleTable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		isHandoff     bool
		turnDeltas    []harness.Usage
		turnDurations []time.Duration
		stepSeconds   []int
	}{
		{
			name:      "task window grows with wall clock and checkpoints",
			isHandoff: false,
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
		{
			name:      "handoff window grows with wall clock and checkpoints",
			isHandoff: true,
			turnDeltas: []harness.Usage{
				{InputTokens: 80, OutputTokens: 15, CostUSD: 0.04, HasCost: true},
			},
			turnDurations: []time.Duration{
				1200 * time.Millisecond,
			},
			stepSeconds: []int{3, 6},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			clockTime := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
			nowFunc := func() time.Time { return clockTime }

			helper := orchestrate.NewWindowTestHelper(t.TempDir(), nowFunc)

			// Start the window.
			if tt.isHandoff {
				helper.BeginHandoff()
			} else {
				helper.BeginTask()
			}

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
