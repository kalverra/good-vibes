package orchestrate

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/harness"
)

// commandResultAdapter returns shell commands in its result, the way a hosted
// turn does after reading its harness's command log.
type commandResultAdapter struct {
	commands []harness.CommandRun
}

func (commandResultAdapter) Name() string { return "fake" }

func (a commandResultAdapter) Run(context.Context, harness.Request) (harness.Result, error) {
	return harness.Result{Commands: a.commands}, nil
}

// TestLaneFoldsTurnCommandsAndGateWork runs the two seams a lane owns: a turn's
// result commands land in the run record, and a verify attempt lands its wall
// time and its check tally. A deleted call would fail here.
func TestLaneFoldsTurnCommandsAndGateWork(t *testing.T) {
	t.Parallel()
	l := usageLane(t, &eventCollector{})
	l.r.opts.Config.Implement.Verify = config.VerifyConfig{
		Checks: []config.CheckConfig{{Name: "test", Run: "printf ok"}},
	}
	base := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	l.r.opts.Now = func() time.Time { return base }
	l.beginTask()

	_, err := l.callHarness(context.Background(), turnSpec{
		role: "worker",
		spec: Role{Harness: "fake"},
		adapter: commandResultAdapter{commands: []harness.CommandRun{
			{Command: "printf ok 2>&1 | tail -20", DurationMS: 1500},
			{Command: "printf ok", DurationMS: 500},
		}},
		logName: "worker-turn.log",
	}, harness.Request{Dir: l.worktree.Dir, Prompt: "work"})
	require.NoError(t, err)
	require.Len(t, l.r.run.Commands, 1, "one normalized command")
	assert.Equal(t, "printf ok", l.r.run.Commands[0].Command)
	assert.Equal(t, 2, l.r.run.Commands[0].Count)
	assert.Equal(t, int64(2000), l.r.run.Commands[0].DurationMS)
	assert.Equal(t, "test", l.r.run.Commands[0].Check)

	// The gate's clock step is the first two reads at base and every later read
	// two minutes on, so the attempt's own duration is two minutes.
	calls := 0
	l.r.opts.Now = func() time.Time {
		calls++
		if calls <= 2 {
			return base
		}
		return base.Add(2 * time.Minute)
	}
	result := l.verifyAttempt(context.Background(), "verify.log", nil)

	require.True(t, result.Passed())
	require.NotNil(t, l.cur().InFlight)
	assert.Equal(t, (2 * time.Minute).Milliseconds(), l.cur().InFlight.VerifyMS,
		"the attempt records its wall time")
	require.Len(t, l.r.run.GateChecks, 1, "the gate's check is tallied")
	assert.Equal(t, "test", l.r.run.GateChecks[0].Name)
	assert.Equal(t, 1, l.r.run.GateChecks[0].Runs)
}
