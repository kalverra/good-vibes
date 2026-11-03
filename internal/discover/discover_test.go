package discover_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/discover"
	"github.com/kalverra/good-vibes/internal/harness"
)

// now is the fixed clock every test uses.
var now = time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)

// fakeAdapter is a harness that lists the models the test gives it.
type fakeAdapter struct {
	name   string
	models []string
	err    error
}

func (f fakeAdapter) Name() string { return f.name }

func (f fakeAdapter) Run(context.Context, harness.Request) (harness.Result, error) {
	return harness.Result{}, nil
}

func (f fakeAdapter) Models(context.Context) ([]string, error) {
	return f.models, f.err
}

// silentAdapter is a harness with no model list.
type silentAdapter struct{ name string }

func (s silentAdapter) Name() string { return s.name }

func (s silentAdapter) Run(context.Context, harness.Request) (harness.Result, error) {
	return harness.Result{}, nil
}

// testOptions returns options with a temp cache and injected PATH and adapters.
func testOptions(t *testing.T, installed map[string]bool) discover.Options {
	t.Helper()
	return discover.Options{
		CachePath: filepath.Join(t.TempDir(), "models.json"),
		Now:       func() time.Time { return now },
		LookPath: func(name string) (string, error) {
			if installed[name] {
				return "/bin/" + name, nil
			}
			return "", os.ErrNotExist
		},
		Lookup: func(name string, _ harness.Options) (harness.Adapter, error) {
			return fakeAdapter{name: name, models: []string{name + "-model"}}, nil
		},
	}
}

func TestRefreshFindsInstalledHarnesses(t *testing.T) {
	t.Parallel()
	opts := testOptions(t, map[string]bool{"claude": true})

	infos, err := discover.Refresh(context.Background(), opts)
	require.NoError(t, err)
	byName := index(infos)
	assert.True(t, byName["claude"].Installed)
	assert.Equal(t, []string{"claude-model"}, byName["claude"].Models)
	assert.False(t, byName["opencode"].Installed)
	assert.False(t, byName["generic"].Installed, "generic has no command, so there is nothing to probe")
}

func TestGenericProbesItsConfiguredCommand(t *testing.T) {
	t.Parallel()
	opts := testOptions(t, map[string]bool{"my-agent": true})
	opts.Config.Harness = map[string]config.HarnessConfig{
		"generic": {Command: []string{"my-agent", "{prompt}"}},
	}

	infos, err := discover.Refresh(context.Background(), opts)
	require.NoError(t, err)
	assert.True(t, index(infos)["generic"].Installed)
}

func TestDiscoverUsesFreshCache(t *testing.T) {
	t.Parallel()
	opts := testOptions(t, nil)
	writeCache(t, opts.CachePath, now.Add(-time.Hour), []discover.HarnessInfo{
		{Name: "claude", Installed: true, Models: []string{"cached-model"}},
	})
	opts.LookPath = func(string) (string, error) {
		t.Fatal("a fresh cache must not probe PATH")
		return "", nil
	}

	infos, err := discover.Discover(context.Background(), opts)
	require.NoError(t, err)
	assert.Equal(t, []discover.HarnessInfo{
		{Name: "claude", Installed: true, Models: []string{"cached-model"}},
	}, infos)
}

func TestDiscoverRefreshesStaleCache(t *testing.T) {
	t.Parallel()
	opts := testOptions(t, map[string]bool{"claude": true})
	writeCache(t, opts.CachePath, now.Add(-25*time.Hour), []discover.HarnessInfo{
		{Name: "claude", Installed: true, Models: []string{"old-model"}},
	})

	infos, err := discover.Discover(context.Background(), opts)
	require.NoError(t, err)
	assert.Equal(t, []string{"claude-model"}, index(infos)["claude"].Models)

	fresh, ok := discover.Cached(opts)
	require.True(t, ok)
	assert.Equal(t, []string{"claude-model"}, index(fresh)["claude"].Models)
}

func TestDiscoverTreatsCorruptCacheAsMiss(t *testing.T) {
	t.Parallel()
	opts := testOptions(t, map[string]bool{"claude": true})
	require.NoError(t, os.WriteFile(opts.CachePath, []byte("{not json"), 0o600))

	infos, err := discover.Discover(context.Background(), opts)
	require.NoError(t, err)
	assert.Equal(t, []string{"claude-model"}, index(infos)["claude"].Models)
}

func TestCachedWithoutFileIsAMiss(t *testing.T) {
	t.Parallel()
	opts := testOptions(t, nil)
	infos, fresh := discover.Cached(opts)
	assert.Nil(t, infos)
	assert.False(t, fresh)
}

func TestRefreshFailsWhenEveryDiscovererFails(t *testing.T) {
	t.Parallel()
	opts := testOptions(t, map[string]bool{"claude": true, "opencode": true})
	opts.Lookup = func(name string, _ harness.Options) (harness.Adapter, error) {
		return fakeAdapter{name: name, err: errors.New("boom")}, nil
	}

	_, err := discover.Refresh(context.Background(), opts)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "claude models")

	_, ok := discover.Cached(opts)
	assert.False(t, ok, "a total failure must not be cached")
}

func TestRefreshKeepsHarnessWithoutDiscoverer(t *testing.T) {
	t.Parallel()
	opts := testOptions(t, map[string]bool{"agy": true})
	opts.Lookup = func(name string, _ harness.Options) (harness.Adapter, error) {
		return silentAdapter{name: name}, nil
	}

	infos, err := discover.Refresh(context.Background(), opts)
	require.NoError(t, err)
	info := index(infos)["agy"]
	assert.True(t, info.Installed)
	assert.Empty(t, info.Models)
}

// index turns a discovery result into a lookup by harness name.
func index(infos []discover.HarnessInfo) map[string]discover.HarnessInfo {
	out := make(map[string]discover.HarnessInfo, len(infos))
	for _, info := range infos {
		out[info.Name] = info
	}
	return out
}

// writeCache stores a discovery result with a chosen fetch time.
func writeCache(t *testing.T, path string, fetched time.Time, infos []discover.HarnessInfo) {
	t.Helper()
	data, err := json.Marshal(struct {
		Version   int                    `json:"version"`
		FetchedAt time.Time              `json:"fetched_at"`
		Harnesses []discover.HarnessInfo `json:"harnesses"`
	}{Version: discover.CacheVersion, FetchedAt: fetched, Harnesses: infos})
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, data, 0o600))
}

func TestDiscoverTreatsOldCacheVersionAsMiss(t *testing.T) {
	t.Parallel()
	opts := testOptions(t, map[string]bool{"claude": true})
	data, err := json.Marshal(struct {
		Version   int                    `json:"version"`
		FetchedAt time.Time              `json:"fetched_at"`
		Harnesses []discover.HarnessInfo `json:"harnesses"`
	}{
		Version:   discover.CacheVersion - 1,
		FetchedAt: now.Add(-time.Hour),
		Harnesses: []discover.HarnessInfo{
			{Name: "claude", Installed: true, Models: []string{"claude-sonnet-4-5"}},
		},
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(opts.CachePath, data, 0o600))

	infos, err := discover.Discover(context.Background(), opts)
	require.NoError(t, err)
	assert.Equal(t, []string{"claude-model"}, index(infos)["claude"].Models)
}

func TestRefreshDoesNotCacheCanceledDiscovery(t *testing.T) {
	t.Parallel()
	opts := testOptions(t, map[string]bool{"claude": true})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := discover.Refresh(ctx, opts)
	require.ErrorIs(t, err, context.Canceled)

	_, ok := discover.Cached(opts)
	assert.False(t, ok, "a stopped discovery must not be cached")
}

func TestCachedEmptyIsAMiss(t *testing.T) {
	t.Parallel()
	opts := testOptions(t, nil)
	writeCache(t, opts.CachePath, now, nil)

	infos, fresh := discover.Cached(opts)
	assert.Nil(t, infos)
	assert.False(t, fresh)
}
