package orchestrate_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func TestRunForecastSavesConflictsWithMovedBase(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{blockWorkerCall: 2}
	advanced := false
	fake.onWorker = func(f *fakeHarness, _ harness.Request) error {
		if f.workerCount() != 1 {
			return nil
		}
		require.NoError(t, fsx.WriteFile(filepath.Join(dir, "work.txt"), []byte("base change\n")))
		gitRun(t, dir, "add", "work.txt")
		gitRun(t, dir, "commit", "-q", "-m", "advance base")
		advanced = true
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.True(t, advanced, "the test moved the base")
	require.NotNil(t, run.Forecast)
	assert.Equal(t, []string{"work.txt"}, run.Forecast.Conflicts)
	assert.Equal(t, gitOutput(t, dir, "rev-parse", "HEAD"), run.Forecast.BaseTip)
	assert.Equal(t, gitOutput(t, dir, "rev-parse", "--abbrev-ref", "HEAD"), run.BaseBranch)
}

func TestRunForecastDropsDerivedConflict(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "docs", "llms.txt"),
		[]byte("# rate-limit-api\n\n- base\n"),
	))
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "seed docs")

	fake := &fakeHarness{blockWorkerCall: 2}
	fake.onWorker = func(f *fakeHarness, req harness.Request) error {
		if f.workerCount() != 1 {
			return nil
		}
		// The run and the base each rewrite the derived index, so the merge
		// conflicts in it as well as in the hand-written work.txt.
		if err := fsx.WriteFile(
			filepath.Join(req.Dir, "docs", "llms.txt"),
			[]byte("# rate-limit-api\n\n- run\n"),
		); err != nil {
			return err
		}
		if err := fsx.WriteFile(
			filepath.Join(dir, "docs", "llms.txt"),
			[]byte("# rate-limit-api\n\n- base two\n"),
		); err != nil {
			return err
		}
		if err := fsx.WriteFile(filepath.Join(dir, "work.txt"), []byte("base change\n")); err != nil {
			return err
		}
		gitRun(t, dir, "add", "-A")
		gitRun(t, dir, "commit", "-q", "-m", "advance base")
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.NotNil(t, run.Forecast)
	assert.Equal(t, []string{"work.txt"}, run.Forecast.Conflicts,
		"the derived index is regenerated, so only the hand-written conflict shows")
}

func TestRunForecastIsCleanWhenOnlyDerivedFilesConflict(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "docs", "llms.txt"),
		[]byte("# rate-limit-api\n\n- base\n"),
	))
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "seed docs")

	fake := &fakeHarness{blockWorkerCall: 2}
	fake.onWorker = func(f *fakeHarness, req harness.Request) error {
		if f.workerCount() != 1 {
			return nil
		}
		if err := fsx.WriteFile(
			filepath.Join(req.Dir, "docs", "llms.txt"),
			[]byte("# rate-limit-api\n\n- run\n"),
		); err != nil {
			return err
		}
		if err := fsx.WriteFile(
			filepath.Join(dir, "docs", "llms.txt"),
			[]byte("# rate-limit-api\n\n- base two\n"),
		); err != nil {
			return err
		}
		gitRun(t, dir, "add", "-A")
		gitRun(t, dir, "commit", "-q", "-m", "advance base")
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.NotNil(t, run.Forecast)
	assert.Empty(t, run.Forecast.Conflicts, "a derived-only forecast draws no warning")
}

func TestRunForecastIsCleanWhenBaseIsUnchanged(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)

	run, output, err := startRun(t, dir, cfg, &fakeHarness{}, false)
	require.NoError(t, err, output)
	require.NotNil(t, run.Forecast, "a checkpoint saves a forecast even when clean")
	assert.Empty(t, run.Forecast.Conflicts)
}
