package orchestrate_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/orchestrate"
)

var fixedNow = time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)

// newStore returns a store with a movable clock.
func newStore(t *testing.T) (*orchestrate.Store, *time.Time) {
	t.Helper()
	clock := fixedNow
	store := orchestrate.NewStore(t.TempDir())
	store.Now = func() time.Time { return clock }
	return store, &clock
}

func TestRunRoundTrip(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)

	run, err := store.New("rate-limit-api", "balanced", fixedNow)
	require.NoError(t, err)
	assert.Equal(t, "20261028-120000-rate-limit-api", run.ID)
	assert.Equal(t, orchestrate.Running, run.Status)
	assert.Equal(t, 1, run.Phase)
	assert.FileExists(t, store.Path(run.ID))

	run.Phase = 2
	run.Task = 3
	run.Branch = "gv/rate-limit-api"
	run.Roster = []orchestrate.PhaseLineup{{
		Phase:     2,
		PhaseName: "API",
		Worker:    orchestrate.Role{Harness: "claude", Model: "opus"},
		Reviewers: []orchestrate.Role{{Harness: "opencode", Tier: "top"}},
	}}
	run.Checkpoints = append(run.Checkpoints, orchestrate.Checkpoint{
		Name: "task-3", Ref: "refs/good-vibes/rate-limit-api/task-3", Task: 3, Phase: 2,
		DurationMS: 302000, CostUSD: 0.42, HasCost: true,
	})
	require.NoError(t, store.Save(run))

	loaded, err := store.Load(run.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, loaded.Phase)
	assert.Equal(t, "gv/rate-limit-api", loaded.Branch)
	require.Len(t, loaded.Roster, 1)
	assert.Equal(t, "API", loaded.Roster[0].PhaseName)
	assert.Equal(t, "opus", loaded.Roster[0].Worker.Model)
	assert.Equal(t, "top", loaded.Roster[0].Reviewers[0].Tier)
	require.Len(t, loaded.Checkpoints, 1)
	assert.Equal(t, "task-3", loaded.Checkpoints[0].Name)
	assert.Equal(t, int64(302000), loaded.Checkpoints[0].DurationMS)
	assert.InDelta(t, 0.42, loaded.Checkpoints[0].CostUSD, 0.0001)
	assert.True(t, loaded.Checkpoints[0].HasCost)
	assert.Equal(t, "2026-10-28T12:00:00Z", loaded.Updated)
}

func TestNewAvoidsCollisions(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)

	first, err := store.New("rate-limit-api", "simple", fixedNow)
	require.NoError(t, err)
	second, err := store.New("rate-limit-api", "simple", fixedNow)
	require.NoError(t, err)

	assert.Equal(t, first.ID+"-2", second.ID)
	assert.DirExists(t, store.Dir(first.ID))
	assert.DirExists(t, store.Dir(second.ID))
}

func TestLatestAndActive(t *testing.T) {
	t.Parallel()
	store, clock := newStore(t)

	older, err := store.New("rate-limit-api", "simple", fixedNow)
	require.NoError(t, err)
	older.Status = orchestrate.Stopped
	require.NoError(t, store.Save(older))

	*clock = fixedNow.Add(time.Minute)
	newer, err := store.New("rate-limit-api", "balanced", *clock)
	require.NoError(t, err)
	other, err := store.New("other-change", "intense", *clock)
	require.NoError(t, err)
	assert.NotEqual(t, newer.ID, other.ID)

	latest, err := store.Latest("rate-limit-api")
	require.NoError(t, err)
	assert.Equal(t, newer.ID, latest.ID)

	active, ok, err := store.Active("rate-limit-api")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, newer.ID, active.ID)

	newer.Status = orchestrate.Done
	require.NoError(t, store.Save(newer))
	active, ok, err = store.Active("rate-limit-api")
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Nil(t, active)

	unfinished, ok, err := store.Unfinished("rate-limit-api")
	require.NoError(t, err)
	assert.False(t, ok, "a done run leaves nothing unfinished")
	assert.Nil(t, unfinished)

	active, ok, err = store.Active("never-ran")
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Nil(t, active)

	older.Status = orchestrate.Stopped
	require.NoError(t, store.Save(older))
	newer.Status = orchestrate.Stopped
	require.NoError(t, store.Save(newer))
	unfinished, ok, err = store.Unfinished("rate-limit-api")
	require.NoError(t, err)
	assert.True(t, ok, "a stopped run is still unfinished")
	assert.Equal(t, newer.ID, unfinished.ID)
	active, ok, err = store.Active("rate-limit-api")
	require.NoError(t, err)
	assert.False(t, ok, "a stopped run is not active")
	assert.Nil(t, active)
	assert.Nil(t, active)
}

func TestLatestReportsNoRun(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)

	_, err := store.Latest("rate-limit-api")
	require.ErrorIs(t, err, orchestrate.ErrNoRun)
	assert.Contains(t, err.Error(), "rate-limit-api")
}

func TestRunsFiltersBySlug(t *testing.T) {
	t.Parallel()
	store, clock := newStore(t)
	older, err := store.New("rate-limit-api", "simple", *clock)
	require.NoError(t, err)
	*clock = fixedNow.Add(time.Minute)
	newer, err := store.New("rate-limit-api", "balanced", *clock)
	require.NoError(t, err)
	_, err = store.New("other-change", "intense", *clock)
	require.NoError(t, err)

	runs, err := store.Runs("rate-limit-api")
	require.NoError(t, err)
	require.Len(t, runs, 2)
	assert.Equal(t, older.ID, runs[0].ID)
	assert.Equal(t, newer.ID, runs[1].ID)
}

func TestFindSelectsOneRun(t *testing.T) {
	t.Parallel()
	store, clock := newStore(t)
	older, err := store.New("rate-limit-api", "simple", *clock)
	require.NoError(t, err)
	*clock = fixedNow.Add(time.Minute)
	newer, err := store.New("rate-limit-api", "balanced", *clock)
	require.NoError(t, err)
	other, err := store.New("other-change", "intense", *clock)
	require.NoError(t, err)

	found, err := store.Find("rate-limit-api", older.ID)
	require.NoError(t, err)
	assert.Equal(t, older.ID, found.ID)

	_, err = store.Find("rate-limit-api", "20260101-000000-gone")
	require.Error(t, err)
	require.NotErrorIs(t, err, orchestrate.ErrNoRun)
	assert.Contains(t, err.Error(), older.ID)
	assert.Contains(t, err.Error(), newer.ID)

	_, err = store.Find("rate-limit-api", other.ID)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "belongs to")

	_, err = store.Find("rate-limit-api", "../escape")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid run id")
}

func TestFindReportsNoRun(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)

	_, err := store.Find("rate-limit-api", "20260101-000000-gone")
	require.ErrorIs(t, err, orchestrate.ErrNoRun)
	assert.Contains(t, err.Error(), "rate-limit-api")
}

func TestCorruptStateFails(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	require.NoError(t, os.MkdirAll(filepath.Join(store.Root, "broken"), 0o750))
	require.NoError(t, os.WriteFile(
		filepath.Join(store.Root, "broken", "state.json"), []byte("{not json"), 0o600,
	))

	_, err := store.Load("broken")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "parse run")

	_, err = store.Latest("broken")
	require.Error(t, err)
}

func TestNewRejectsUnsafeSlug(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)

	_, err := store.New("../escape", "simple", fixedNow)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid run slug")
}

func TestMissingRunsFolderIsEmpty(t *testing.T) {
	t.Parallel()
	store := orchestrate.NewStore(filepath.Join(t.TempDir(), "absent"))

	runs, err := store.Latest("rate-limit-api")
	require.ErrorIs(t, err, orchestrate.ErrNoRun)
	assert.Nil(t, runs)
}
