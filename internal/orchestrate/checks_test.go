package orchestrate_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func TestCheckRowsRoundTrip(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	run, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	run.Checks = []orchestrate.CheckState{
		{
			Name:       "lint",
			State:      orchestrate.CheckPassed,
			StartedAt:  "2026-10-28T12:00:00Z",
			DurationMS: 2000,
			Log:        "verify-p1-t1-a1.log",
		},
		{
			Name:  "test",
			State: orchestrate.CheckFailed,
			Tail:  "--- FAIL: TestThing\nmain_test.go:5: boom",
			Log:   "verify-p1-t1-a1.log",
		},
		{Name: "build", State: orchestrate.CheckQueued},
	}
	run.Gate = &orchestrate.GateState{
		Stage: orchestrate.GateStageFix,
		Checks: []orchestrate.CheckState{
			{Name: "final", State: orchestrate.CheckSkipped, Log: "verify-final-a1.log"},
		},
	}
	require.NoError(t, store.Save(run))

	loaded, err := store.Load(run.ID)
	require.NoError(t, err)
	assert.Equal(t, run.Checks, loaded.Checks)
	require.NotNil(t, loaded.Gate)
	assert.Equal(t, run.Gate.Checks, loaded.Gate.Checks)
}

func TestCheckLine(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 10, 28, 12, 0, 12, 0, time.UTC)

	checks := []orchestrate.CheckState{
		{Name: "lint", State: orchestrate.CheckPassed, DurationMS: 2000},
		{Name: "test", State: orchestrate.CheckRunning, StartedAt: "2026-10-28T12:00:00Z"},
		{Name: "build", State: orchestrate.CheckQueued},
	}
	assert.Equal(t, "lint ✓ 2s · test ● 12s · build ○", orchestrate.CheckLine(checks, now))

	ended := []orchestrate.CheckState{
		{Name: "lint", State: orchestrate.CheckFailed, DurationMS: 3200},
		{Name: "docs", State: orchestrate.CheckSkipped},
	}
	assert.Equal(t, "lint ✗ 3s · docs –", orchestrate.CheckLine(ended, now))
	assert.Empty(t, orchestrate.CheckLine(nil, now))

	// A running row with no clock or no start time shows no elapsed time
	// rather than a wrong one.
	assert.Equal(t, "test ●", orchestrate.CheckLine(
		[]orchestrate.CheckState{{Name: "test", State: orchestrate.CheckRunning}},
		time.Time{},
	))
}

func TestRunRecordsTaskCheckRows(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Verify = config.VerifyConfig{MaxFails: 5, Checks: []config.CheckConfig{
		{Name: "lint", Run: "true"},
		{Name: "test", Run: "echo done"},
	}}
	fake := &fakeHarness{}
	observer := &recordingObserver{}

	run, output, err := startRunWithObserver(t, dir, cfg, fake, observer)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	require.Len(t, run.Checks, 2, "the cursor keeps the last verify's rows")
	assert.Equal(t, "lint", run.Checks[0].Name)
	assert.Equal(t, orchestrate.CheckPassed, run.Checks[0].State)
	assert.Equal(t, "test", run.Checks[1].Name)
	assert.Equal(t, orchestrate.CheckPassed, run.Checks[1].State)
	assert.NotEmpty(t, run.Checks[0].StartedAt, "a row records when its check started")
	assert.Equal(t, run.Checks[0].Log, run.Checks[1].Log)
	assert.Contains(t, run.Checks[0].Log, "verify-p")

	var sawRunning, sawDone bool
	for _, event := range observer.snapshot() {
		if event.Kind != orchestrate.EventCheck {
			continue
		}
		require.Len(t, event.Checks, 2)
		assert.Equal(t, "lint", event.Checks[0].Name)
		if event.Checks[0].State == orchestrate.CheckRunning {
			assert.Equal(t, orchestrate.CheckQueued, event.Checks[1].State,
				"a serial gate reports the next check queued")
			sawRunning = true
		}
		if event.Checks[0].State == orchestrate.CheckPassed &&
			event.Checks[1].State == orchestrate.CheckPassed {
			sawDone = true
		}
	}
	assert.True(t, sawRunning, "EventCheck reports a check as it starts")
	assert.True(t, sawDone, "EventCheck reports the finished rows")
}

func TestRunSettlesChecksBeforeVerifyDone(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Verify = config.VerifyConfig{MaxFails: 5, Parallel: true, Checks: []config.CheckConfig{
		{Name: "lint", Run: "true"},
		{Name: "test", Run: "echo done"},
	}}
	fake := &fakeHarness{}
	observer := &recordingObserver{}

	run, output, err := startRunWithObserver(t, dir, cfg, fake, observer)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	// Parallel checks report progress from their own goroutines, so an older
	// copy can arrive last. The settle event before verify-done restates the
	// rows the gate ended on, whatever order the reports arrived in.
	events := observer.snapshot()
	lastCheck, lastVerify := -1, -1
	for i, event := range events {
		switch event.Kind {
		case orchestrate.EventCheck:
			if event.Lane == 0 {
				lastCheck = i
			}
		case orchestrate.EventVerifyDone:
			lastVerify = i
		}
	}
	require.NotEqual(t, -1, lastCheck, "the run reports check rows")
	require.NotEqual(t, -1, lastVerify, "the run reports verify-done")
	assert.Less(t, lastCheck, lastVerify, "the settled rows arrive before verify-done")
	require.Len(t, events[lastCheck].Checks, 2)
	for _, check := range events[lastCheck].Checks {
		assert.Equal(t, orchestrate.CheckPassed, check.State,
			"the last check event holds the settled rows, not a running one")
	}
}

func TestRunRecordsFinalGateCheckRows(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Verify = gateConfig("true", "false")
	cfg.Implement.Final.Verify.MaxFails = 1
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.NotNil(t, run.Gate)
	require.Len(t, run.Gate.Checks, 2, "the final gate keeps its own rows")
	assert.Equal(t, "check-1", run.Gate.Checks[0].Name)
	assert.Equal(t, orchestrate.CheckPassed, run.Gate.Checks[0].State)
	assert.Equal(t, "check-2", run.Gate.Checks[1].Name)
	assert.Equal(t, orchestrate.CheckFailed, run.Gate.Checks[1].State)
	assert.Contains(t, run.Gate.Checks[1].Tail, "exit status")
	assert.Equal(t, run.Gate.Checks[0].Log, run.Gate.Checks[1].Log)
	assert.Contains(t, run.Gate.Checks[0].Log, "verify-final-a")
}
