package gate_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/gate"
)

func TestParseLogRoundTrip(t *testing.T) {
	t.Parallel()
	result := gate.Result{Checks: []gate.CheckResult{
		{Name: "instant", Command: "true", Status: gate.Passed, Duration: 20 * time.Millisecond},
		{
			Name:     "test",
			Command:  "go test ./...",
			Status:   gate.Failed,
			Duration: 4100 * time.Millisecond,
			Output:   "--- FAIL: TestThing\n",
		},
		{Name: "docs", Command: "docs check", Status: gate.Skipped},
		{
			Name:     "lint",
			Command:  "golangci-lint run",
			Status:   gate.Passed,
			Reused:   &gate.Record{Source: "gate", FinishedAt: "2026-11-24T19:18:03Z", DurationMS: 110_000},
			Duration: time.Hour,
		},
		{Name: "slow", Command: "sleep 63", Status: gate.Passed, Duration: 63 * time.Second},
		{
			Name:     "race",
			Command:  "go test -race ./...",
			Status:   gate.Passed,
			Duration: 100 * time.Second,
			Mode:     gate.ModeFresh,
		},
		{Name: "docs", Command: "docs check", Status: gate.Passed, Duration: 2 * time.Second, Mode: gate.ModeCached},
	}}

	checks, err := gate.ParseLog(result.Log())
	require.NoError(t, err)
	assert.Equal(t, []gate.LogCheck{
		{Name: "instant", Status: gate.Passed},
		{Name: "test", Status: gate.Failed, Duration: 4100 * time.Millisecond},
		{Name: "docs", Status: gate.Skipped},
		{Name: "lint", Status: gate.Passed, Reuse: "reused from gate at 19:18:03, ran 1m50s"},
		{Name: "slow", Status: gate.Passed, Duration: 63 * time.Second},
		{Name: "race", Status: gate.Passed, Duration: 100 * time.Second, Mode: gate.ModeFresh},
		{Name: "docs", Status: gate.Passed, Duration: 2 * time.Second, Mode: gate.ModeCached},
	}, checks)
}

func TestParseLogDurationSpellings(t *testing.T) {
	t.Parallel()
	for _, duration := range []time.Duration{
		20 * time.Millisecond,
		4100 * time.Millisecond,
		63 * time.Second,
	} {
		t.Run(duration.String(), func(t *testing.T) {
			t.Parallel()
			result := gate.Result{Checks: []gate.CheckResult{{
				Name:     "check",
				Command:  "true",
				Status:   gate.Passed,
				Duration: duration,
			}}}

			checks, err := gate.ParseLog(result.Log())
			require.NoError(t, err)
			require.Len(t, checks, 1)
			if duration < 100*time.Millisecond {
				assert.Equal(t, time.Duration(0), checks[0].Duration,
					"a check faster than a tenth of a second reads as 0s")
				return
			}
			assert.Equal(t, duration, checks[0].Duration)
		})
	}
}

func TestParseLogIgnoresOutputAndLegacyLogs(t *testing.T) {
	t.Parallel()
	result := gate.Result{Checks: []gate.CheckResult{
		{
			Name:     "docs",
			Command:  "docs check",
			Status:   gate.Failed,
			Duration: 2 * time.Second,
			Output:   "readme.md:3: heading levels skip\n\n## Notes\n\n### example (not a check)\n\n",
		},
		{Name: "test", Command: "go test", Status: gate.Passed, Duration: 3 * time.Second},
	}}

	checks, err := gate.ParseLog(result.Log())
	require.NoError(t, err)
	assert.Equal(t, []gate.LogCheck{
		{Name: "docs", Status: gate.Failed, Duration: 2 * time.Second},
		{Name: "test", Status: gate.Passed, Duration: 3 * time.Second},
	}, checks, "output headings never become checks or end the section")

	legacy := "# Verify\n\nlint failed in 3.2s\n"
	checks, err = gate.ParseLog(legacy)
	require.NoError(t, err)
	assert.Empty(t, checks, "a log from before the header format yields no checks")

	empty := gate.Result{}.Log()
	checks, err = gate.ParseLog(empty)
	require.NoError(t, err)
	assert.Empty(t, checks, "a gate with no checks writes no check headers")
}

func TestParseLogRejectsUnreadableDuration(t *testing.T) {
	t.Parallel()
	log := "# Verify gate\n\n## Checks\n\n### test (passed, soon)\n\n$ true\n"

	_, err := gate.ParseLog(log)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "soon")
}
