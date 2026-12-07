package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// releaseTagServer answers like the GitHub latest-release endpoint and reports
// how many requests arrived.
func releaseTagServer(t *testing.T) (url string, hits *atomic.Int64) {
	t.Helper()
	count := &atomic.Int64{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		count.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"tag_name": "v0.5.0"})
	}))
	t.Cleanup(server.Close)
	return server.URL, count
}

func TestNoticeEligible(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		environ  []string
		terminal bool
		version  string
		want     bool
	}{
		"clean release on a terminal": {environ: []string{}, terminal: true, version: "v0.4.2", want: true},
		"nil environment":             {environ: nil, terminal: true, version: "v0.4.2"},
		"not a terminal":              {environ: []string{}, terminal: false, version: "v0.4.2"},
		"ci":                          {environ: []string{"CI=true"}, terminal: true, version: "v0.4.2"},
		"ci off":                      {environ: []string{"CI=false"}, terminal: true, version: "v0.4.2", want: true},
		"github actions":              {environ: []string{"GITHUB_ACTIONS=1"}, terminal: true, version: "v0.4.2"},
		"dev build":                   {environ: []string{}, terminal: true, version: "dev"},
		"pseudo version":              {environ: []string{}, terminal: true, version: "v0.0.0-20261201-abc123"},
		"dirty build":                 {environ: []string{}, terminal: true, version: "v0.4.2+dirty"},
		"empty version":               {environ: []string{}, terminal: true, version: ""},
	}
	for name, tt := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, noticeEligible(tt.environ, tt.terminal, tt.version))
		})
	}
}

// noticeCommand builds a command whose streams are a buffer, so the notice can
// be printed and read without a terminal.
func noticeCommand(t *testing.T, out *bytes.Buffer) *command {
	t.Helper()
	dir := t.TempDir()
	return &command{app: App{
		Version:    "v0.4.2",
		Stdout:     out,
		Stderr:     out,
		CachePath:  filepath.Join(dir, "cache", "models.json"),
		UserConfig: filepath.Join(dir, "no-user-config.toml"),
		Now:        func() time.Time { return time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC) },
	}}
}

func TestFinishUpgradeNotice(t *testing.T) {
	t.Parallel()
	t.Run("prints a newer release", func(t *testing.T) {
		t.Parallel()
		out := &bytes.Buffer{}
		cmd := noticeCommand(t, out)
		pending := make(chan string, 1)
		pending <- "v0.5.0"
		cmd.notice = &upgradeCheck{current: "v0.4.2", pending: pending, opts: cmd.upgradeOptions()}

		cmd.finishUpgradeNotice()

		assert.Contains(t, out.String(), "good-vibes v0.5.0 is out (you have v0.4.2).")
		assert.Contains(t, out.String(), "good-vibes update in each repo")
	})

	t.Run("falls back to the cached tag on a failed read", func(t *testing.T) {
		t.Parallel()
		out := &bytes.Buffer{}
		cmd := noticeCommand(t, out)
		pending := make(chan string, 1)
		pending <- ""
		cmd.notice = &upgradeCheck{current: "v0.4.2", latest: "v0.5.0", pending: pending, opts: cmd.upgradeOptions()}

		cmd.finishUpgradeNotice()

		assert.Contains(t, out.String(), "v0.5.0 is out")
	})

	t.Run("cached tag with no refresh due", func(t *testing.T) {
		t.Parallel()
		out := &bytes.Buffer{}
		cmd := noticeCommand(t, out)
		cmd.notice = &upgradeCheck{current: "v0.4.2", latest: "0.5.0", opts: cmd.upgradeOptions()}

		cmd.finishUpgradeNotice()

		assert.Contains(t, out.String(), "good-vibes v0.5.0 is out")
	})

	t.Run("same release is silent", func(t *testing.T) {
		t.Parallel()
		out := &bytes.Buffer{}
		cmd := noticeCommand(t, out)
		cmd.notice = &upgradeCheck{current: "v0.4.2", latest: "v0.4.2", opts: cmd.upgradeOptions()}

		cmd.finishUpgradeNotice()

		assert.Empty(t, out.String())
	})

	t.Run("a slow read is dropped after the grace", func(t *testing.T) {
		t.Parallel()
		out := &bytes.Buffer{}
		cmd := noticeCommand(t, out)
		pending := make(chan string)
		cmd.notice = &upgradeCheck{current: "v0.4.2", pending: pending, opts: cmd.upgradeOptions()}

		start := time.Now()
		cmd.finishUpgradeNotice()
		elapsed := time.Since(start)

		assert.Empty(t, out.String(), "a read past the grace adds no notice")
		assert.Less(t, elapsed, 2*noticeGrace, "the wait is bounded by the grace")
	})
}

func TestBeginUpgradeNoticeOffForBuffer(t *testing.T) {
	t.Parallel()
	cmd := noticeCommand(t, &bytes.Buffer{})
	cmd.app.Environ = []string{}

	cmd.beginUpgradeNotice()

	assert.Nil(t, cmd.notice, "a piped stream never starts a read")
}

// TestBeginUpgradeNoticeFreshCacheSkipsRead pins the skip the deleted
// upgrade-package branch tried to cover: a fresh cache starts no goroutine.
func TestBeginUpgradeNoticeFreshCacheSkipsRead(t *testing.T) {
	t.Parallel()
	url, hits := releaseTagServer(t)
	app, cachePath, _ := terminalApp(t)
	require.NoError(t, os.MkdirAll(filepath.Dir(cachePath), 0o750))
	encoded, err := json.Marshal(map[string]any{
		"checked_at": time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC),
		"latest":     "v0.5.0",
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(cachePath, encoded, 0o600))
	cmd := &command{app: app, upgradeURL: url}

	cmd.beginUpgradeNotice()

	require.NotNil(t, cmd.notice)
	assert.Nil(t, cmd.notice.pending, "a fresh cache starts no read")
	assert.Zero(t, hits.Load(), "a fresh cache makes no request")
}

// TestBeginUpgradeNoticeRefreshesThroughDefaultPath exercises the nil
// App.Latest path so upgradeOptions and latestRelease are wired to the real
// cached read, not only to the injected seam.
func TestBeginUpgradeNoticeRefreshesThroughDefaultPath(t *testing.T) {
	t.Parallel()
	url, hits := releaseTagServer(t)
	app, cachePath, _ := terminalApp(t)
	cmd := &command{app: app, upgradeURL: url}

	cmd.beginUpgradeNotice()

	require.NotNil(t, cmd.notice)
	require.NotNil(t, cmd.notice.pending, "an empty cache starts a read")
	fetched := <-cmd.notice.pending
	assert.Equal(t, "v0.5.0", fetched)
	assert.Equal(t, int64(1), hits.Load())

	// The refresh already finished, so finish prints without waiting.
	cmd.notice.pending = nil
	cmd.notice.latest = fetched
	cmd.finishUpgradeNotice()

	var stored struct {
		CheckedAt time.Time `json:"checked_at"`
		Latest    string    `json:"latest"`
	}
	encoded, err := os.ReadFile(cachePath) //nolint:gosec // cachePath is under a test temp dir
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(encoded, &stored))
	assert.Equal(t, "v0.5.0", stored.Latest, "the default read writes the cache")
	assert.False(t, stored.CheckedAt.IsZero())
}

// TestUpgradeNoticeEndToEnd drives the real hooks with /dev/null streams, which
// are character devices, so eligibility passes without a pty.
func TestUpgradeNoticeEndToEnd(t *testing.T) {
	t.Parallel()
	t.Run("a successful command records a shown notice", func(t *testing.T) {
		t.Parallel()
		app, cachePath, _ := terminalApp(t)
		app.Latest = func(context.Context) (string, error) { return "v0.5.0", nil }
		root := New(app)
		root.SetArgs([]string{"config", "show"})

		require.NoError(t, root.Execute())

		var stored struct {
			NotifiedAt time.Time `json:"notified_at"`
		}
		encoded, err := os.ReadFile(cachePath) //nolint:gosec // cachePath is under a test temp dir
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(encoded, &stored))
		assert.False(t, stored.NotifiedAt.IsZero(), "the notice showed")
	})

	t.Run("a failed command shows none", func(t *testing.T) {
		t.Parallel()
		app, cachePath, _ := terminalApp(t)
		app.Latest = func(context.Context) (string, error) { return "v0.5.0", nil }
		root := New(app)
		// status loads config cleanly, so the pre-run hook starts the notice, then
		// the command fails in its own RunE. Only the post-run hook could write the
		// cache, and cobra skips it on failure.
		root.SetArgs([]string{"status", "no-such-change"})

		require.Error(t, root.Execute())

		_, err := os.Stat(cachePath)
		assert.True(t, os.IsNotExist(err), "a failed command never records a notice")
	})

	t.Run("the config key turns it off", func(t *testing.T) {
		t.Parallel()
		app, cachePath, _ := terminalApp(t)
		dir, err := app.Getwd()
		require.NoError(t, err)
		require.NoError(
			t,
			os.WriteFile(filepath.Join(dir, "good-vibes.toml"), []byte("upgrade_notice = false\n"), 0o600),
		)
		calls := 0
		app.Latest = func(context.Context) (string, error) {
			calls++
			return "v0.5.0", nil
		}
		root := New(app)
		root.SetArgs([]string{"config", "show"})

		require.NoError(t, root.Execute())

		assert.Zero(t, calls, "an off notice reads no release")
		_, err = os.Stat(cachePath)
		assert.True(t, os.IsNotExist(err), "an off notice records nothing")
	})

	t.Run("the environment turns it off", func(t *testing.T) {
		t.Parallel()
		app, cachePath, _ := terminalApp(t)
		app.Environ = []string{"GOOD_VIBES_UPGRADE_NOTICE=false"}
		calls := 0
		app.Latest = func(context.Context) (string, error) {
			calls++
			return "v0.5.0", nil
		}
		root := New(app)
		root.SetArgs([]string{"config", "show"})

		require.NoError(t, root.Execute())

		assert.Zero(t, calls, "the env key reads no release")
		_, err := os.Stat(cachePath)
		assert.True(t, os.IsNotExist(err), "the env key records nothing")
	})

	t.Run("ineligible binaries start no read", func(t *testing.T) {
		t.Parallel()
		cases := map[string]func(*App){
			"nil environment": func(app *App) { app.Environ = nil },
			"ci":              func(app *App) { app.Environ = []string{"CI=true"} },
			"github actions":  func(app *App) { app.Environ = []string{"GITHUB_ACTIONS=true"} },
			"dev build":       func(app *App) { app.Version = "dev" },
		}
		for name, mutate := range cases {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				app, cachePath, _ := terminalApp(t)
				mutate(&app)
				calls := 0
				app.Latest = func(context.Context) (string, error) {
					calls++
					return "v0.5.0", nil
				}
				root := New(app)
				root.SetArgs([]string{"config", "show"})

				require.NoError(t, root.Execute())

				assert.Zero(t, calls, "an ineligible command reads no release")
				_, err := os.Stat(cachePath)
				assert.True(t, os.IsNotExist(err), "an ineligible command records nothing")
			})
		}
	})

	t.Run("a slow check adds no delay beyond the grace", func(t *testing.T) {
		t.Parallel()
		app, cachePath, release := terminalApp(t)
		app.Latest = func(context.Context) (string, error) {
			<-release
			return "v0.5.0", nil
		}
		root := New(app)
		root.SetArgs([]string{"config", "show"})

		start := time.Now()
		require.NoError(t, root.Execute())
		elapsed := time.Since(start)
		close(release)

		assert.Less(t, elapsed, noticeGrace+time.Second, "the command waits at most the grace")
		_, err := os.Stat(cachePath)
		assert.True(t, os.IsNotExist(err), "a dropped read shows no notice")
	})
}

// terminalApp builds an app whose streams are /dev/null, a character device,
// so the notice rules treat it as an interactive binary. release is closed by
// the caller to let a blocked injected read finish.
func terminalApp(t *testing.T) (App, string, chan struct{}) {
	t.Helper()
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = devNull.Close() })
	dir := t.TempDir()
	dirPath := filepath.Join(dir, "cache", "models.json")
	return App{
		Version:    "v0.4.2",
		Stdout:     devNull,
		Stderr:     devNull,
		Environ:    []string{},
		CachePath:  dirPath,
		UserConfig: filepath.Join(dir, "no-user-config.toml"),
		Getwd:      func() (string, error) { return dir, nil },
		Home:       func() (string, error) { return dir, nil },
		Now:        func() time.Time { return time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC) },
	}, filepath.Join(filepath.Dir(dirPath), "upgrade.json"), make(chan struct{})
}
