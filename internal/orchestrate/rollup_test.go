package orchestrate_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func TestRunUsageTable(t *testing.T) {
	t.Parallel()

	// Hand-built Run with a two-lane group where lane 1 has landed and lane 2 has not.
	lane1 := orchestrate.LaneState{
		Phase: 1,
		Checkpoints: []orchestrate.Checkpoint{
			{
				Name:  "task-1",
				Phase: 1,
				Task:  1,
				Usage: orchestrate.Usage{
					DurationMS:      1000,
					CostUSD:         0.10,
					HasCost:         true,
					InputTokens:     100,
					OutputTokens:    50,
					CacheReadTokens: 10,
					Roles: map[string]orchestrate.Usage{
						"worker": {DurationMS: 1000, CostUSD: 0.10, HasCost: true, InputTokens: 100, OutputTokens: 50},
					},
				},
			},
			{
				Name:  "task-2",
				Phase: 1,
				Task:  2,
				Usage: orchestrate.Usage{
					DurationMS:      1200,
					CostUSD:         0.12,
					HasCost:         true,
					InputTokens:     120,
					OutputTokens:    60,
					CacheReadTokens: 12,
					Roles: map[string]orchestrate.Usage{
						"worker": {DurationMS: 1200, CostUSD: 0.12, HasCost: true, InputTokens: 120, OutputTokens: 60},
					},
				},
			},
		},
		// Leftover InFlight on landed lane 1 must not be counted in run, phase, or task scope.
		InFlight: &orchestrate.Usage{
			DurationMS:      9999,
			CostUSD:         9.99,
			HasCost:         true,
			InputTokens:     999,
			OutputTokens:    999,
			CacheReadTokens: 99,
		},
	}

	lane2 := orchestrate.LaneState{
		Phase: 2,
		Checkpoints: []orchestrate.Checkpoint{
			{
				Name:  "task-3",
				Phase: 2,
				Task:  3,
				Usage: orchestrate.Usage{
					DurationMS:      2000,
					ModelMS:         1400,
					CommandMS:       400,
					VerifyMS:        100,
					CostUSD:         0.20,
					HasCost:         true,
					InputTokens:     200,
					OutputTokens:    100,
					CacheReadTokens: 20,
					Roles: map[string]orchestrate.Usage{
						"worker": {
							DurationMS: 2000, ModelMS: 1400, CommandMS: 400,
							CostUSD: 0.20, HasCost: true, InputTokens: 200, OutputTokens: 100,
						},
					},
				},
			},
			{
				Name:  "task-4",
				Phase: 2,
				Task:  4,
				// Checkpoint with HasCost false and nonzero CostUSD must add no cost.
				Usage: orchestrate.Usage{
					DurationMS:      2500,
					CostUSD:         100.0,
					HasCost:         false,
					InputTokens:     250,
					OutputTokens:    120,
					CacheReadTokens: 25,
				},
			},
		},
		InFlight: &orchestrate.Usage{
			DurationMS:      700,
			ModelMS:         500,
			CommandMS:       100,
			VerifyMS:        20,
			CostUSD:         0.07,
			HasCost:         true,
			InputTokens:     70,
			OutputTokens:    35,
			CacheReadTokens: 7,
			Roles: map[string]orchestrate.Usage{
				"reviewer": {
					DurationMS: 700, ModelMS: 500, CommandMS: 100,
					CostUSD: 0.07, HasCost: true, InputTokens: 70, OutputTokens: 35,
				},
			},
		},
	}

	landedPhase1 := orchestrate.Checkpoint{
		Name:  "phase-1",
		Phase: 1,
		Task:  2,
		Usage: orchestrate.Usage{
			DurationMS:      2500,
			ModelMS:         2000,
			CommandMS:       300,
			VerifyMS:        200,
			CostUSD:         0.25,
			HasCost:         true,
			InputTokens:     250,
			OutputTokens:    125,
			CacheReadTokens: 25,
			Roles: map[string]orchestrate.Usage{
				"worker": {
					DurationMS: 2500, ModelMS: 2000, CommandMS: 300,
					CostUSD: 0.25, HasCost: true, InputTokens: 250, OutputTokens: 125,
				},
			},
		},
	}

	run := &orchestrate.Run{
		Group: &orchestrate.GroupState{
			Landed: 1,
			Lanes:  []orchestrate.LaneState{lane1, lane2},
		},
		Phase:       2,
		Checkpoints: []orchestrate.Checkpoint{landedPhase1},
		InFlight: &orchestrate.Usage{
			DurationMS:      400,
			ModelMS:         300,
			CommandMS:       80,
			VerifyMS:        10,
			CostUSD:         0.04,
			HasCost:         true,
			InputTokens:     40,
			OutputTokens:    20,
			CacheReadTokens: 4,
			Roles: map[string]orchestrate.Usage{
				"integrator": {
					DurationMS: 400, ModelMS: 300, CommandMS: 80,
					CostUSD: 0.04, HasCost: true, InputTokens: 40, OutputTokens: 20,
				},
			},
		},
	}

	// Expected values:
	// Run scope = landedPhase1 (2500ms, $0.25)
	//           + lane 2 task-3 (2000ms, $0.20)
	//           + lane 2 task-4 (2500ms, $0.00 - HasCost false)
	//           + lane 2 InFlight (700ms, $0.07)
	//           + run InFlight (400ms, $0.04)
	// DurationMS: 8100, CostUSD: 0.56, HasCost: true, InTokens: 810, OutTokens: 400, Cache: 81
	expectedRunUsage := orchestrate.Usage{
		DurationMS:      8100,
		ModelMS:         4200,
		CommandMS:       880,
		VerifyMS:        330,
		CostUSD:         0.56,
		HasCost:         true,
		InputTokens:     810,
		OutputTokens:    400,
		CacheReadTokens: 81,
		Roles: map[string]orchestrate.Usage{
			"worker": {
				DurationMS: 4500, ModelMS: 3400, CommandMS: 700,
				CostUSD: 0.45, HasCost: true, InputTokens: 450, OutputTokens: 225,
			},
			"reviewer": {
				DurationMS: 700, ModelMS: 500, CommandMS: 100,
				CostUSD: 0.07, HasCost: true, InputTokens: 70, OutputTokens: 35,
			},
			"integrator": {
				DurationMS: 400, ModelMS: 300, CommandMS: 80,
				CostUSD: 0.04, HasCost: true, InputTokens: 40, OutputTokens: 20,
			},
		},
	}

	// Phase 1 scope = landed phase-1 checkpoint only (2500ms, $0.25).
	expectedPhase1Usage := landedPhase1.Usage

	// Phase 2 scope = lane 2 task-3 (2000ms, $0.20)
	//               + lane 2 task-4 (2500ms, $0.00)
	//               + lane 2 InFlight (700ms, $0.07)
	//               + run InFlight (400ms, $0.04 - belongs to run.Phase == 2)
	// DurationMS: 5600, CostUSD: 0.31, HasCost: true, InTokens: 560, OutTokens: 275, Cache: 56
	expectedPhase2Usage := orchestrate.Usage{
		DurationMS:      5600,
		ModelMS:         2200,
		CommandMS:       580,
		VerifyMS:        130,
		CostUSD:         0.31,
		HasCost:         true,
		InputTokens:     560,
		OutputTokens:    275,
		CacheReadTokens: 56,
		Roles: map[string]orchestrate.Usage{
			"worker": {
				DurationMS: 2000, ModelMS: 1400, CommandMS: 400,
				CostUSD: 0.20, HasCost: true, InputTokens: 200, OutputTokens: 100,
			},
			"reviewer": {
				DurationMS: 700, ModelMS: 500, CommandMS: 100,
				CostUSD: 0.07, HasCost: true, InputTokens: 70, OutputTokens: 35,
			},
			"integrator": {
				DurationMS: 400, ModelMS: 300, CommandMS: 80,
				CostUSD: 0.04, HasCost: true, InputTokens: 40, OutputTokens: 20,
			},
		},
	}

	// Lane 1 scope (landed) = task-1 + task-2 + lane 1 InFlight
	expectedLane1Usage := orchestrate.Usage{
		DurationMS:      12199,
		CostUSD:         10.21,
		HasCost:         true,
		InputTokens:     1219,
		OutputTokens:    1109,
		CacheReadTokens: 121,
		Roles: map[string]orchestrate.Usage{
			"worker": {DurationMS: 2200, CostUSD: 0.22, HasCost: true, InputTokens: 220, OutputTokens: 110},
		},
	}

	// Lane 2 scope (unlanded) = task-3 + task-4 + lane 2 InFlight
	expectedLane2Usage := orchestrate.Usage{
		DurationMS:      5200,
		ModelMS:         1900,
		CommandMS:       500,
		VerifyMS:        120,
		CostUSD:         0.27,
		HasCost:         true,
		InputTokens:     520,
		OutputTokens:    255,
		CacheReadTokens: 52,
		Roles: map[string]orchestrate.Usage{
			"worker": {
				DurationMS: 2000, ModelMS: 1400, CommandMS: 400,
				CostUSD: 0.20, HasCost: true, InputTokens: 200, OutputTokens: 100,
			},
			"reviewer": {
				DurationMS: 700, ModelMS: 500, CommandMS: 100,
				CostUSD: 0.07, HasCost: true, InputTokens: 70, OutputTokens: 35,
			},
		},
	}

	tests := []struct {
		name     string
		run      *orchestrate.Run
		scope    orchestrate.Scope
		expected orchestrate.Usage
	}{
		{
			name:     "run scope equals run checkpoints plus unlanded lane checkpoints and in-flight plus run in-flight",
			run:      run,
			scope:    orchestrate.RunScope(),
			expected: expectedRunUsage,
		},
		{
			name:     "phase scope for landed lane phase equals single landed phase-N checkpoint",
			run:      run,
			scope:    orchestrate.PhaseScope(1),
			expected: expectedPhase1Usage,
		},
		{
			name:     "phase scope for unlanded lane phase includes its in-flight window and run in-flight",
			run:      run,
			scope:    orchestrate.PhaseScope(2),
			expected: expectedPhase2Usage,
		},
		{
			name:     "phase scope for non-existent phase is empty",
			run:      run,
			scope:    orchestrate.PhaseScope(99),
			expected: orchestrate.Usage{},
		},
		{
			name:     "task scope for task in unlanded lane equals that task's task-N checkpoint",
			run:      run,
			scope:    orchestrate.TaskScope(3),
			expected: lane2.Checkpoints[0].Usage,
		},
		{
			name:  "task scope for task with unknown cost adds no cost",
			run:   run,
			scope: orchestrate.TaskScope(4),
			expected: orchestrate.Usage{
				DurationMS:      2500,
				CostUSD:         0.0,
				HasCost:         false,
				InputTokens:     250,
				OutputTokens:    120,
				CacheReadTokens: 25,
			},
		},
		{
			name:     "task scope for landed lane last task is empty",
			run:      run,
			scope:    orchestrate.TaskScope(2),
			expected: orchestrate.Usage{},
		},
		{
			name:     "task scope for landed lane earlier task is empty",
			run:      run,
			scope:    orchestrate.TaskScope(1),
			expected: orchestrate.Usage{},
		},
		{
			name:     "task scope for non-existent task is empty",
			run:      run,
			scope:    orchestrate.TaskScope(99),
			expected: orchestrate.Usage{},
		},
		{
			name:     "lane scope for landed lane 1 returns its own totals",
			run:      run,
			scope:    orchestrate.LaneScope(0),
			expected: expectedLane1Usage,
		},
		{
			name:     "lane scope for unlanded lane 2 returns its own totals",
			run:      run,
			scope:    orchestrate.LaneScope(1),
			expected: expectedLane2Usage,
		},
		{
			name:     "lane scope out of bounds returns empty usage",
			run:      run,
			scope:    orchestrate.LaneScope(2),
			expected: orchestrate.Usage{},
		},
		{
			name:     "lane scope negative index returns empty usage",
			run:      run,
			scope:    orchestrate.LaneScope(-1),
			expected: orchestrate.Usage{},
		},
		{
			name:     "nil run returns empty usage",
			run:      nil,
			scope:    orchestrate.RunScope(),
			expected: orchestrate.Usage{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := tt.run.Usage(tt.scope)
			assert.InDelta(t, tt.expected.CostUSD, got.CostUSD, 1e-9)
			assert.Equal(t, tt.expected.HasCost, got.HasCost)
			assert.Equal(t, tt.expected.DurationMS, got.DurationMS)
			assert.Equal(t, tt.expected.ModelMS, got.ModelMS)
			assert.Equal(t, tt.expected.CommandMS, got.CommandMS)
			assert.Equal(t, tt.expected.VerifyMS, got.VerifyMS)
			assert.Equal(t, tt.expected.InputTokens, got.InputTokens)
			assert.Equal(t, tt.expected.OutputTokens, got.OutputTokens)
			assert.Equal(t, tt.expected.CacheReadTokens, got.CacheReadTokens)
			if len(tt.expected.Roles) > 0 {
				assert.Len(t, got.Roles, len(tt.expected.Roles))
				for role, exp := range tt.expected.Roles {
					g := got.Roles[role]
					assert.InDelta(t, exp.CostUSD, g.CostUSD, 1e-9)
					assert.Equal(t, exp.HasCost, g.HasCost)
					assert.Equal(t, exp.DurationMS, g.DurationMS)
					assert.Equal(t, exp.ModelMS, g.ModelMS, "role %s model time", role)
					assert.Equal(t, exp.CommandMS, g.CommandMS, "role %s command time", role)
					assert.Equal(t, exp.InputTokens, g.InputTokens)
					assert.Equal(t, exp.OutputTokens, g.OutputTokens)
				}
			} else {
				assert.Empty(t, got.Roles)
			}
		})
	}
}

func TestRunUsageSequential(t *testing.T) {
	t.Parallel()

	run := &orchestrate.Run{
		Phase: 1,
		Checkpoints: []orchestrate.Checkpoint{
			{
				Name:  "task-1",
				Phase: 1,
				Task:  1,
				Usage: orchestrate.Usage{
					DurationMS:   1000,
					CostUSD:      0.10,
					HasCost:      true,
					InputTokens:  100,
					OutputTokens: 50,
				},
			},
			{
				Name:  "task-2",
				Phase: 1,
				Task:  2,
				Usage: orchestrate.Usage{
					DurationMS:   1500,
					CostUSD:      0.15,
					HasCost:      true,
					InputTokens:  150,
					OutputTokens: 75,
				},
			},
		},
		InFlight: &orchestrate.Usage{
			DurationMS:   500,
			CostUSD:      0.05,
			HasCost:      true,
			InputTokens:  50,
			OutputTokens: 25,
		},
	}

	t.Run("run scope sums checkpoints and in-flight", func(t *testing.T) {
		t.Parallel()
		got := run.Usage(orchestrate.RunScope())
		assert.Equal(t, int64(3000), got.DurationMS)
		assert.InDelta(t, 0.30, got.CostUSD, 1e-9)
		assert.True(t, got.HasCost)
		assert.Equal(t, 300, got.InputTokens)
		assert.Equal(t, 150, got.OutputTokens)
	})

	t.Run("phase scope sums matching checkpoints and in-flight", func(t *testing.T) {
		t.Parallel()
		got := run.Usage(orchestrate.PhaseScope(1))
		assert.Equal(t, int64(3000), got.DurationMS)
		assert.InDelta(t, 0.30, got.CostUSD, 1e-9)

		empty := run.Usage(orchestrate.PhaseScope(2))
		assert.True(t, empty.Empty())
	})

	t.Run("task scope finds individual task checkpoint", func(t *testing.T) {
		t.Parallel()
		t1 := run.Usage(orchestrate.TaskScope(1))
		assert.Equal(t, int64(1000), t1.DurationMS)
		assert.InDelta(t, 0.10, t1.CostUSD, 1e-9)

		t2 := run.Usage(orchestrate.TaskScope(2))
		assert.Equal(t, int64(1500), t2.DurationMS)
		assert.InDelta(t, 0.15, t2.CostUSD, 1e-9)

		t3 := run.Usage(orchestrate.TaskScope(3))
		assert.True(t, t3.Empty())
	})

	t.Run("lane scope on sequential run returns empty", func(t *testing.T) {
		t.Parallel()
		got := run.Usage(orchestrate.LaneScope(0))
		assert.True(t, got.Empty())
	})
}

// TestRunUsageCountsFinalGateSpend pins that a run reports gate spend no
// checkpoint holds yet, while phase scope waits for the checkpoint it folds
// into.
func TestRunUsageCountsFinalGateSpend(t *testing.T) {
	t.Parallel()

	run := &orchestrate.Run{
		Phase: 1,
		Checkpoints: []orchestrate.Checkpoint{{
			Name:  "phase-1",
			Phase: 1,
			Usage: orchestrate.Usage{CostUSD: 1.00, HasCost: true, InputTokens: 100},
		}},
		Gate: &orchestrate.GateState{
			Stage: orchestrate.GateStageReview,
			Spent: orchestrate.Usage{CostUSD: 0.50, HasCost: true, InputTokens: 50},
		},
	}

	got := run.Usage(orchestrate.RunScope())
	assert.InDelta(t, 1.50, got.CostUSD, 1e-9)
	assert.Equal(t, 150, got.InputTokens)

	phase := run.Usage(orchestrate.PhaseScope(1))
	assert.InDelta(t, 1.00, phase.CostUSD, 1e-9)
	assert.Equal(t, 100, phase.InputTokens, "phase scope leaves out the gate's uncheckpointed spend")

	run.Gate.Stage = orchestrate.GateStageApproved
	run.Gate.Spent = orchestrate.Usage{}
	assert.InDelta(t, 1.00, run.Usage(orchestrate.RunScope()).CostUSD, 1e-9,
		"an approved gate holds no spend outside a checkpoint")
}
