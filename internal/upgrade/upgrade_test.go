package upgrade_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/upgrade"
)

// releaseServer answers like GitHub's latest-release endpoint and counts hits.
type releaseServer struct {
	server *httptest.Server
	mu     sync.Mutex
	tag    string
	status int
	count  int
}

// newReleaseServer starts a server that reports tag with a 200 status.
func newReleaseServer(t *testing.T) *releaseServer {
	t.Helper()
	s := &releaseServer{tag: "v0.5.0", status: http.StatusOK}
	s.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		s.mu.Lock()
		s.count++
		tag, status := s.tag, s.status
		s.mu.Unlock()
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"tag_name": tag})
	}))
	t.Cleanup(s.server.Close)
	return s
}

// set changes what the next requests answer.
func (s *releaseServer) set(tag string, status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tag = tag
	s.status = status
}

// hits reports how many requests the server answered.
func (s *releaseServer) hits() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.count
}

// url returns the server address.
func (s *releaseServer) url() string {
	return s.server.URL
}

// newOptions builds options that point at the test server and a temp cache.
func newOptions(t *testing.T, s *releaseServer, now func() time.Time) upgrade.Options {
	t.Helper()
	return upgrade.Options{
		CachePath: filepath.Join(t.TempDir(), "upgrade.json"),
		URL:       s.url(),
		Now:       now,
	}
}

func TestCachedMiss(t *testing.T) {
	t.Parallel()
	opts := upgrade.Options{
		CachePath: filepath.Join(t.TempDir(), "upgrade.json"),
		Now:       func() time.Time { return time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC) },
	}

	latest, due := upgrade.Cached(opts)

	assert.Empty(t, latest)
	assert.True(t, due)
}

func TestRefreshStoresLatest(t *testing.T) {
	t.Parallel()
	server := newReleaseServer(t)
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	opts := newOptions(t, server, func() time.Time { return now })

	latest, err := upgrade.Refresh(context.Background(), opts)
	require.NoError(t, err)
	assert.Equal(t, "v0.5.0", latest)
	assert.Equal(t, 1, server.hits())

	cached, due := upgrade.Cached(opts)
	assert.Equal(t, "v0.5.0", cached)
	assert.False(t, due)

	now = now.Add(upgrade.CacheTTL)
	_, due = upgrade.Cached(opts)
	assert.False(t, due)

	now = now.Add(time.Second)
	_, due = upgrade.Cached(opts)
	assert.True(t, due)
}

func TestRefreshNormalizesTag(t *testing.T) {
	t.Parallel()
	server := newReleaseServer(t)
	server.set("0.5.0", http.StatusOK)
	opts := newOptions(t, server, func() time.Time {
		return time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	})

	latest, err := upgrade.Refresh(context.Background(), opts)
	require.NoError(t, err)
	assert.Equal(t, "v0.5.0", latest)
}

func TestRefreshRecordsFailedAttempt(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		tag    string
		status int
	}{
		{name: "server error", tag: "v0.6.0", status: http.StatusInternalServerError},
		{name: "malformed tag", tag: "banana", status: http.StatusOK},
		{name: "prerelease tag", tag: "v0.6.0-rc.1", status: http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server := newReleaseServer(t)
			now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
			opts := newOptions(t, server, func() time.Time { return now })

			// A known-good tag first, so the failure has something to keep.
			_, err := upgrade.Refresh(context.Background(), opts)
			require.NoError(t, err)

			server.set(tt.tag, tt.status)
			latest, err := upgrade.Refresh(context.Background(), opts)
			require.Error(t, err)
			assert.Empty(t, latest)
			assert.Equal(t, 2, server.hits())

			// The attempt counts even though it failed, so no retry today.
			cached, due := upgrade.Cached(opts)
			assert.Equal(t, "v0.5.0", cached)
			assert.False(t, due)

			now = now.Add(upgrade.CacheTTL + time.Second)
			_, due = upgrade.Cached(opts)
			assert.True(t, due)
		})
	}
}

// TestRefreshRecordsAttemptBeforeFetch pins the case the CLI's grace creates: a
// short command drops the read and exits, so the attempt must already be on
// disk or every command retries.
func TestRefreshRecordsAttemptBeforeFetch(t *testing.T) {
	t.Parallel()
	block := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		<-block
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(func() {
		close(block)
		server.Close()
	})
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	opts := upgrade.Options{
		CachePath: filepath.Join(t.TempDir(), "upgrade.json"),
		URL:       server.URL,
		Now:       func() time.Time { return now },
		Timeout:   20 * time.Millisecond,
	}

	_, err := upgrade.Refresh(context.Background(), opts)
	require.Error(t, err)

	latest, due := upgrade.Cached(opts)
	assert.Empty(t, latest)
	assert.False(t, due, "a dropped read still counts as today's attempt")
}

func TestFailedFirstRefreshStillRecordsAttempt(t *testing.T) {
	t.Parallel()
	server := newReleaseServer(t)
	server.set("v0.6.0", http.StatusInternalServerError)
	opts := newOptions(t, server, func() time.Time {
		return time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	})

	_, err := upgrade.Refresh(context.Background(), opts)
	require.Error(t, err)

	cached, due := upgrade.Cached(opts)
	assert.Empty(t, cached)
	assert.False(t, due)
}

func TestCachedIgnoresCorruptAndMalformed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "upgrade.json")
	now := func() time.Time { return time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC) }
	opts := upgrade.Options{CachePath: path, Now: now}

	require.NoError(t, os.WriteFile(path, []byte("{"), 0o600))
	latest, due := upgrade.Cached(opts)
	assert.Empty(t, latest)
	assert.True(t, due)

	checked := `{"checked_at":"2026-12-07T11:00:00Z","latest":"banana"}`
	require.NoError(t, os.WriteFile(path, []byte(checked), 0o600))
	latest, due = upgrade.Cached(opts)
	assert.Empty(t, latest)
	assert.False(t, due)

	stale := `{"checked_at":"2026-12-06T11:00:00Z","latest":"banana"}`
	require.NoError(t, os.WriteFile(path, []byte(stale), 0o600))
	latest, due = upgrade.Cached(opts)
	assert.Empty(t, latest)
	assert.True(t, due)
}

func TestNotify(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		current string
		latest  string
		want    bool
	}{
		{name: "newer", current: "v0.4.2", latest: "v0.5.0", want: true},
		{name: "newer with shorthand", current: "0.4.2", latest: "0.5.0", want: true},
		{name: "same", current: "v0.5.0", latest: "v0.5.0", want: false},
		{name: "older", current: "v0.5.0", latest: "v0.4.2", want: false},
		{name: "minor bump", current: "v0.4.9", latest: "v0.5.0", want: true},
		{name: "development build", current: "dev", latest: "v0.5.0", want: false},
		{name: "empty current", current: "", latest: "v0.5.0", want: false},
		{name: "malformed latest", current: "v0.4.2", latest: "banana", want: false},
		{name: "prerelease latest", current: "v0.4.2", latest: "v0.5.0-rc.1", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			opts := upgrade.Options{
				CachePath: filepath.Join(t.TempDir(), "upgrade.json"),
				Now:       func() time.Time { return start },
			}
			assert.Equal(t, tt.want, upgrade.Notify(tt.current, tt.latest, opts))
		})
	}
}

func TestMessage(t *testing.T) {
	t.Parallel()
	const want = "good-vibes v0.5.0 is out (you have v0.4.2). " +
		"Upgrade, then run good-vibes update in each repo."
	tests := []struct {
		name    string
		current string
		latest  string
		want    string
	}{
		{name: "newer", current: "v0.4.2", latest: "v0.5.0", want: want},
		{name: "shorthand tags become canonical", current: "0.4.2", latest: "0.5.0", want: want},
		{name: "same", current: "v0.5.0", latest: "v0.5.0"},
		{name: "older", current: "v0.5.0", latest: "v0.4.2"},
		{name: "development build", current: "dev", latest: "v0.5.0"},
		{name: "malformed latest", current: "v0.4.2", latest: "banana"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, upgrade.Message(tt.current, tt.latest))
		})
	}
}

func TestNotifyOncePerDay(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	opts := upgrade.Options{
		CachePath: filepath.Join(t.TempDir(), "upgrade.json"),
		Now:       func() time.Time { return now },
	}

	assert.True(t, upgrade.Notify("v0.4.2", "v0.5.0", opts))
	assert.False(t, upgrade.Notify("v0.4.2", "v0.5.0", opts))

	now = now.Add(23*time.Hour + 59*time.Minute)
	assert.False(t, upgrade.Notify("v0.4.2", "v0.5.0", opts))

	now = now.Add(time.Minute)
	assert.True(t, upgrade.Notify("v0.4.2", "v0.5.0", opts))
}

func TestNotifyDoesNotWriteWhenSuppressed(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	opts := upgrade.Options{
		CachePath: filepath.Join(t.TempDir(), "upgrade.json"),
		Now:       func() time.Time { return now },
	}

	require.True(t, upgrade.Notify("v0.4.2", "v0.5.0", opts))
	before, err := os.ReadFile(opts.CachePath)
	require.NoError(t, err)

	assert.False(t, upgrade.Notify("v0.4.2", "v0.5.0", opts))
	after, err := os.ReadFile(opts.CachePath)
	require.NoError(t, err)
	assert.Equal(t, before, after)
}

func TestRefreshKeepsNoticeRecord(t *testing.T) {
	t.Parallel()
	server := newReleaseServer(t)
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	opts := newOptions(t, server, func() time.Time { return now })

	require.True(t, upgrade.Notify("v0.4.2", "v0.5.0", opts))

	_, err := upgrade.Refresh(context.Background(), opts)
	require.NoError(t, err)

	// The refresh must not reset the notice, or the next command nags again.
	assert.False(t, upgrade.Notify("v0.4.2", "v0.5.0", opts))
}
