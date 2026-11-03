package herdr_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/herdr"
)

// recorder captures herdr argument lists.
type recorder struct {
	calls [][]string
	err   error
}

func (r *recorder) run(args ...string) error {
	r.calls = append(r.calls, args)
	return r.err
}

// event is a run in phase 2, task 3, round 1.
func event() herdr.Event {
	return herdr.Event{
		Change: "rate-limit-api", Run: "20261028-120000", Mode: "balanced",
		Phase: 2, PhaseName: "Storage", Task: 3, TaskText: "Add the store",
		Round: 1, MaxRounds: 2,
	}
}

func newReporter(t *testing.T, environ []string) (*herdr.Reporter, *recorder) {
	t.Helper()
	rec := &recorder{}
	return herdr.New(herdr.Options{Environ: environ, Command: rec.run}), rec
}

func TestDisabledOutsideHerdr(t *testing.T) {
	t.Parallel()
	cases := map[string][]string{
		"no env":      {},
		"not herdr":   {"HERDR_ENV=0", "HERDR_PANE_ID=w1:p1"},
		"no pane id":  {"HERDR_ENV=1"},
		"empty pane":  {"HERDR_ENV=1", "HERDR_PANE_ID="},
		"other value": {"HERDR_ENV=true", "HERDR_PANE_ID=w1:p1"},
		"desktop app": {"HERDR_ENV=1", "HERDR_PANE_ID=w1:p1", "HC_TERMINAL_ID=t16"},
	}
	for name, environ := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			reporter, rec := newReporter(t, environ)
			reporter.Progress(event())
			reporter.Stopped(event(), "boom")
			reporter.Done(event())
			assert.Empty(t, rec.calls)
		})
	}
}

func TestProgressReportsPaneMetadata(t *testing.T) {
	t.Parallel()
	reporter, rec := newReporter(t, []string{"HERDR_ENV=1", "HERDR_PANE_ID=w1:p1"})

	reporter.Progress(event())

	require.Len(t, rec.calls, 2)
	assert.Contains(t, rec.calls[0], "--clear-state-labels")
	args := rec.calls[1]
	assert.Equal(t, []string{"pane", "report-metadata", "w1:p1"}, args[:3])
	assert.Contains(t, args, "--source")
	assert.Contains(t, args, "good-vibes")
	assert.Contains(t, args, "gv rate-limit-api")
	assert.Contains(t, args, "working=p2 t3 r1")
	assert.Contains(t, args, "change=rate-limit-api")
	assert.Contains(t, args, "run=20261028-120000")
	assert.Contains(t, args, "mode=balanced")
	assert.Contains(t, args, "task=3")
}

func TestProgressBeforeFirstTask(t *testing.T) {
	t.Parallel()
	reporter, rec := newReporter(t, []string{"HERDR_ENV=1", "HERDR_PANE_ID=w1:p1"})

	reporter.Progress(herdr.Event{Change: "demo", Run: "1"})

	require.Len(t, rec.calls, 2)
	assert.Contains(t, rec.calls[1], "working=starting")
}

func TestStoppedReportsAndNotifies(t *testing.T) {
	t.Parallel()
	reporter, rec := newReporter(t, []string{"HERDR_ENV=1", "HERDR_PANE_ID=w1:p1"})

	reporter.Stopped(event(), "max rounds (3) reached for task 4:\nfix the tests")

	require.Len(t, rec.calls, 3)
	assert.Contains(t, rec.calls[0], "--clear-state-labels")
	report := rec.calls[1]
	assert.Contains(t, report, "blocked=max rounds (3) reached for task 4: fix the tests")

	notification := rec.calls[2]
	assert.Equal(t, []string{"notification", "show", "good-vibes: rate-limit-api stopped"}, notification[:3])
	assert.Contains(t, notification, "--body")
	assert.Contains(t, notification, "max rounds (3) reached for task 4: fix the tests")
	assert.Contains(t, notification, "--sound")
	assert.Contains(t, notification, "request")
}

func TestDoneMarksComplete(t *testing.T) {
	t.Parallel()
	reporter, rec := newReporter(t, []string{"HERDR_ENV=1", "HERDR_PANE_ID=w1:p1"})

	reporter.Done(event())

	require.Len(t, rec.calls, 2)
	assert.Contains(t, rec.calls[0], "--clear-state-labels")
	assert.Contains(t, rec.calls[1], "done=complete")
}

func TestLongTextFitsMetadataLimit(t *testing.T) {
	t.Parallel()
	reporter, rec := newReporter(t, []string{"HERDR_ENV=1", "HERDR_PANE_ID=w1:p1"})

	reporter.Stopped(event(), strings.Repeat("long reason ", 20))

	require.Len(t, rec.calls, 3)
	for _, args := range rec.calls {
		for i, arg := range args {
			if i+1 >= len(args) {
				continue
			}
			switch arg {
			case "--title", "--state-label", "--body":
				assert.LessOrEqual(t, len([]rune(args[i+1])), 80, "%s value is too long", arg)
			}
		}
	}
}

func TestFailureWarnsOnce(t *testing.T) {
	t.Parallel()
	rec := &recorder{err: errors.New("herdr is not running")}
	var stderr strings.Builder
	reporter := herdr.New(herdr.Options{
		Environ: []string{"HERDR_ENV=1", "HERDR_PANE_ID=w1:p1"},
		Command: rec.run,
		Stderr:  &stderr,
	})

	reporter.Progress(event())
	reporter.Progress(event())
	reporter.Done(event())

	assert.Equal(t, 1, strings.Count(stderr.String(), "warning: herdr report failed"))
	assert.Len(t, rec.calls, 6)
}

func TestNeverSetsAndClearsStateLabelsTogether(t *testing.T) {
	t.Parallel()
	reporter, rec := newReporter(t, []string{"HERDR_ENV=1", "HERDR_PANE_ID=w1:p1"})

	reporter.Progress(event())
	reporter.Stopped(event(), "boom")
	reporter.Done(event())

	for _, args := range rec.calls {
		clears := false
		sets := false
		for _, arg := range args {
			clears = clears || arg == "--clear-state-labels"
			sets = sets || arg == "--state-label"
		}
		assert.False(t, clears && sets, "Herdr rejects one call that clears and sets state labels: %v", args)
	}
}
