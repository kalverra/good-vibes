package orchestrate

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
)

func TestPlanForKeepsEveryPhaseAndTask(t *testing.T) {
	t.Parallel()
	todo := &change.Todo{Phases: []change.Phase{
		{
			Number: 1,
			Name:   "Storage",
			Tasks: []change.Task{
				{Text: "Add the table", Done: true},
				{Text: "Docs: reference", Done: true},
			},
		},
		{
			Number: 2,
			Name:   "API",
			Tasks: []change.Task{
				{Text: "Serve the row"},
			},
		},
	}}

	plan := planFor(todo, nil, nil)

	require.Len(t, plan, 2)
	assert.Equal(t, 1, plan[0].Number)
	assert.Equal(t, "Storage", plan[0].Name)
	require.Len(t, plan[0].Tasks, 2)
	assert.True(t, plan[0].Tasks[0].Done)
	assert.Equal(t, "Serve the row", plan[1].Tasks[0].Text)
	assert.False(t, plan[1].Tasks[0].Done)
}

func TestPlanForCopiesSavedTotals(t *testing.T) {
	t.Parallel()
	todo := &change.Todo{Phases: []change.Phase{
		{
			Number: 1,
			Name:   "Storage",
			Tasks: []change.Task{
				{Text: "Add the table", Done: true},
				{Text: "Docs: reference", Done: true},
			},
		},
		{
			Number: 2,
			Name:   "API",
			Tasks:  []change.Task{{Text: "Serve the row"}},
		},
	}}
	checkpoints := []Checkpoint{
		{Phase: 1, Task: 1, Usage: Usage{DurationMS: 62000, CostUSD: 0.25, HasCost: true}},
		{Phase: 1, Task: 2, Usage: Usage{DurationMS: 1000}},
		{Phase: 9, Task: 3, Usage: Usage{DurationMS: 9999, CostUSD: 9, HasCost: true}},
	}

	plan := planFor(todo, checkpoints, nil)

	assert.Equal(t, 62*time.Second, plan[0].Tasks[0].Duration)
	assert.InDelta(t, 0.25, plan[0].Tasks[0].CostUSD, 0.0001)
	assert.True(t, plan[0].Tasks[0].HasCost)
	assert.Equal(t, time.Second, plan[0].Tasks[1].Duration)
	assert.False(t, plan[0].Tasks[1].HasCost)
	assert.Zero(t, plan[1].Tasks[0].Duration, "a checkpoint for another phase does not attach")
}

func TestPlanForReturnsNilWithoutATodo(t *testing.T) {
	t.Parallel()
	assert.Nil(t, planFor(nil, nil, nil))
}

func TestPlanForMarksUnlandedLaneTasksDone(t *testing.T) {
	t.Parallel()
	todo := &change.Todo{Phases: []change.Phase{
		{Number: 1, Name: "Storage", Group: "surfaces", Tasks: []change.Task{{Text: "Add the table"}}},
		{Number: 2, Name: "API", Group: "surfaces", Tasks: []change.Task{{Text: "Serve the row"}}},
	}}
	run := &Run{Group: &GroupState{Lanes: []LaneState{
		{Phase: 1, Checkpoints: []Checkpoint{{Phase: 1, Task: 1, Usage: Usage{DurationMS: 3000}}}},
		{Phase: 2},
	}}}

	plan := planFor(todo, nil, run.LaneApproved())

	assert.True(t, plan[0].Tasks[0].Done, "a lane's approved task shows done before it lands")
	assert.Equal(t, 3*time.Second, plan[0].Tasks[0].Duration)
	assert.False(t, plan[1].Tasks[0].Done)
}

func TestLaneApprovedSkipsLandedLanes(t *testing.T) {
	t.Parallel()
	run := &Run{Group: &GroupState{Landed: 1, Lanes: []LaneState{
		{Checkpoints: []Checkpoint{{Task: 1}}},
		{Checkpoints: []Checkpoint{{Task: 2}}},
	}}}

	approved := run.LaneApproved()

	assert.NotContains(t, approved, 1, "a landed lane already ticked the run design")
	assert.Contains(t, approved, 2)
	assert.Empty(t, (&Run{}).LaneApproved())
}
