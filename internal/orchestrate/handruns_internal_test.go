package orchestrate

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/harness"
)

// finalRaceCheck is the configured check the hand-run tests match against.
func finalRaceCheck() config.VerifyConfig {
	return config.VerifyConfig{Checks: []config.CheckConfig{{
		Name: "race",
		Run:  "go test -race ./...",
	}}}
}

// TestLaneHandRunsSaveOnlyFromWorkerTurns saves one family-matched command from
// a worker turn, ignores every other role, and keeps it in the run record.
func TestLaneHandRunsSaveOnlyFromWorkerTurns(t *testing.T) {
	t.Parallel()
	l := usageLane(t, &eventCollector{})
	l.r.run.Slug = "rate-limit-api"
	l.r.opts.Config.Implement.Final.Verify = finalRaceCheck()
	commands := []harness.CommandRun{{
		Command:    "go test -race ./internal/orchestrate/ -count=1",
		DurationMS: 61000,
	}}

	l.addCommands("reviewer", commands)
	assert.Empty(t, l.cur().HandRuns, "a reviewer turn saves no hand run")

	l.addCommands("worker", commands)
	require.Len(t, l.cur().HandRuns, 1)
	assert.Equal(t, "race", l.cur().HandRuns[0].Check)
	assert.Equal(t, []string{"-count=1"}, l.cur().HandRuns[0].Extra)
	assert.False(t, l.cur().HandRuns[0].Exact, "a family match names a narrower command")

	stored, err := l.r.runs.Load("run-1")
	require.NoError(t, err)
	require.Len(t, stored.HandRuns, 1, "the turn save keeps the nudge")
}

// TestLaneTakeHandRunsClearsAndResumeRenders checks that a prompt consumes the
// nudge, the next prompt carries none, and a resume between turns reads the
// saved cursor.
func TestLaneTakeHandRunsClearsAndResumeRenders(t *testing.T) {
	t.Parallel()
	l := usageLane(t, &eventCollector{})
	l.r.run.Slug = "rate-limit-api"
	l.r.opts.Config.Implement.Final.Verify = finalRaceCheck()
	l.addCommands("worker", []harness.CommandRun{{
		Command:    "go test -race ./internal/orchestrate/",
		DurationMS: 61000,
	}})
	require.Len(t, l.cur().HandRuns, 1)

	stored, err := l.r.runs.Load("run-1")
	require.NoError(t, err)
	resumed := &runner{opts: l.r.opts, run: stored, runs: l.r.runs}
	resumed.display = newDisplay(resumed.opts)
	resumed.seq = newRunLane(resumed, l.worktree, nil)

	runs := l.takeHandRuns()
	require.Len(t, runs, 1)
	assert.Empty(t, l.cur().HandRuns, "the prompt clears the nudge")
	assert.Empty(t, l.takeHandRuns(), "the next prompt carries none")

	resumedRuns := resumed.seq.takeHandRuns()
	require.Len(t, resumedRuns, 1, "a resume between turns still renders the saved nudge")
	assert.Equal(t, "race", resumedRuns[0].Check)
}

// TestLaneHandRunsStayInTheirOwnLane keeps a parallel lane's nudge out of the
// run lane and every sibling lane.
func TestLaneHandRunsStayInTheirOwnLane(t *testing.T) {
	t.Parallel()
	l := usageLane(t, &eventCollector{})
	l.r.run.Slug = "rate-limit-api"
	l.r.opts.Config.Implement.Final.Verify = finalRaceCheck()
	l.r.run.Group = &GroupState{Lanes: []LaneState{{}, {}}}
	state := &l.r.run.Group.Lanes[1]
	group := &lane{
		r:     l.r,
		store: &groupProgress{r: l.r, index: 1, state: state},
		scope: laneScope{number: 2},
	}

	group.addCommands("worker", []harness.CommandRun{{
		Command:    "go test -race ./internal/gate/",
		DurationMS: 61000,
	}})

	require.Len(t, state.HandRuns, 1, "the group lane saves its own turn")
	assert.Empty(t, l.cur().HandRuns, "the run lane sees nothing")
	assert.Empty(t, l.r.run.Group.Lanes[0].HandRuns, "a sibling lane sees nothing")
	require.Len(t, group.takeHandRuns(), 1)
	assert.Empty(t, l.takeHandRuns(), "the run lane still carries none")
}
