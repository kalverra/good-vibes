package quality_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/quality"
)

const fixture = `{
  "tier": "free",
  "intelligence_index_version": 5,
  "pagination": {"page": 1, "page_size": 200, "total_pages": 1, "has_more": false},
  "data": [
    {
      "id": "one",
      "name": "GLM-5.3 (Max)",
      "slug": "glm-5-3",
      "model_creator": {"id": "z", "name": "Z AI", "slug": "z-ai"},
      "evaluations": {
        "artificial_analysis_intelligence_index": 31.7,
        "artificial_analysis_coding_index": null,
        "artificial_analysis_engineering_index": 37.6,
        "artificial_analysis_legal_index": 35.8,
        "future_index": 88.0
      },
      "pricing": {
        "price_1m_input_tokens": 1.4,
        "price_1m_output_tokens": 4.4,
        "price_1m_cache_hit_tokens": 0.26,
        "price_1m_cache_write_tokens": null
      },
      "performance": {
        "median_output_tokens_per_second": 80.07,
        "median_time_to_first_token_seconds": 2.22
      },
      "median_output_tokens_per_second": 11.11,
      "median_time_to_first_token_seconds": 9.99
    },
    {
      "id": "two",
      "name": "Claude Sonnet 4.5",
      "slug": "claude-sonnet-4-5",
      "model_creator": {"name": "Anthropic", "slug": "anthropic"},
      "evaluations": {"artificial_analysis_intelligence_index": 55.0}
    },
    {
      "id": "three",
      "name": "Shared Model",
      "slug": "shared-model",
      "model_creator": {"name": "Maker A", "slug": "maker-a"},
      "evaluations": {"artificial_analysis_intelligence_index": 40.0}
    },
    {
      "id": "four",
      "name": "Shared Model",
      "slug": "shared-model",
      "model_creator": {"name": "OpenAI", "slug": "openai"},
      "evaluations": {"artificial_analysis_intelligence_index": 60.0}
    },
    {
      "id": "five",
      "name": "No Data",
      "slug": "no-data",
      "model_creator": {"name": "Nobody", "slug": "nobody"},
      "evaluations": {"artificial_analysis_coding_index": null}
    }
  ]
}`

func TestScoreMatching(t *testing.T) {
	t.Parallel()
	catalog := parseFixture(t)

	tests := []struct {
		name    string
		harness string
		model   string
		wantID  string
		ok      bool
	}{
		{
			name:    "provider path and p for decimal",
			harness: "opencode",
			model:   "fireworks-ai/accounts/fireworks/models/glm-5p3",
			wantID:  "one",
			ok:      true,
		},
		{
			name:    "provider-prefixed dotted id",
			harness: "opencode",
			model:   "z-ai/glm-5.3",
			wantID:  "one",
			ok:      true,
		},
		{
			name:    "routing suffix",
			harness: "opencode",
			model:   "z-ai/glm-5p3:free",
			wantID:  "one",
			ok:      true,
		},
		{
			name:    "harness home provider",
			harness: "claude",
			model:   "claude-sonnet-4-5",
			wantID:  "two",
			ok:      true,
		},
		{
			name:    "name match",
			harness: "opencode",
			model:   "anthropic/claude-sonnet-4.5",
			wantID:  "two",
			ok:      true,
		},
		{
			name:    "ambiguous without provider",
			harness: "opencode",
			model:   "shared-model",
		},
		{
			name:    "ambiguous reseller",
			harness: "opencode",
			model:   "fireworks-ai/shared-model",
		},
		{
			name:    "creator tie-break",
			harness: "opencode",
			model:   "openai/shared-model",
			wantID:  "four",
			ok:      true,
		},
		{
			name:    "creator tie-break other maker",
			harness: "opencode",
			model:   "maker-a/shared-model",
			wantID:  "three",
			ok:      true,
		},
		{name: "unknown", harness: "opencode", model: "openai/gpt-5"},
		{name: "blank", harness: "opencode", model: ""},
		{name: "custom", harness: "opencode", model: "custom"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			score, ok := catalog.Score(test.harness, test.model)
			assert.Equal(t, test.ok, ok)
			assert.Equal(t, test.wantID, score.ID)
		})
	}
}

func TestScoreFormatting(t *testing.T) {
	t.Parallel()
	catalog := parseFixture(t)
	score, ok := catalog.Score("opencode", "glm-5p3")
	require.True(t, ok)

	assert.Equal(t, "IQ 31.7 · 80 t/s", score.Compact())
	assert.Equal(t, "IQ 31.7", score.IntelligenceLabel())
	assert.Equal(t, "80 t/s", score.SpeedLabel())
	assert.Equal(t, "Intelligence 31.7 · 80 tok/s · TTFT 2.2s", score.Detail())
	assert.Equal(t, "legal 35.8 · engineering 37.6", score.CapabilityLine())
	value, ok := score.Intelligence()
	require.True(t, ok)
	assert.InDelta(t, 31.7, value, 0.0001)

	price, ok := score.Price, score.Price != nil
	require.True(t, ok)
	assert.Equal(t, "$1.40/$4.40", price.Compact())
	assert.Equal(t, "$1.40 in · $4.40 out per 1M · cache read $0.26", price.Detail())

	future, ok := score.Evaluations["future_index"]
	assert.True(t, ok, "unknown evaluation keys are kept")
	assert.InDelta(t, 88.0, future, 0.0001)
}

func TestScoreWithoutIndex(t *testing.T) {
	t.Parallel()
	score := quality.Score{
		Name:                  "Speed Only",
		Slug:                  "speed-only",
		OutputTokensPerSecond: new(42.4),
	}
	assert.Equal(t, "42 t/s", score.Compact())
	assert.Empty(t, score.IntelligenceLabel())
	assert.Equal(t, "42 t/s", score.SpeedLabel())
	assert.Equal(t, "42 tok/s", score.Detail())
	assert.Empty(t, score.CapabilityLine())
}

func TestFetchFollowsPaginationAndSendsKey(t *testing.T) {
	t.Parallel()
	var keys []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		keys = append(keys, r.Header.Get("X-Api-Key"))
		assert.Equal(t, "200", r.URL.Query().Get("page_size"))
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("page") == "1" {
			_, _ = w.Write([]byte(`{
				"pagination": {"page": 1, "has_more": true},
				"data": [{"id": "page-one", "name": "First", "slug": "first",
					"model_creator": {"slug": "maker"},
					"evaluations": {"artificial_analysis_intelligence_index": 10}}]
			}`))
			return
		}
		_, _ = w.Write([]byte(`{
			"pagination": {"page": 2, "has_more": false},
			"data": [{"id": "page-two", "name": "Second", "slug": "second",
				"model_creator": {"slug": "maker"},
				"evaluations": {"artificial_analysis_intelligence_index": 20}}]
		}`))
	}))
	defer server.Close()

	catalog, err := quality.Refresh(context.Background(), quality.Options{
		APIKey:    "secret",
		URL:       server.URL + "/models",
		Client:    server.Client(),
		CachePath: filepath.Join(t.TempDir(), "quality.json"),
	})
	require.NoError(t, err)
	assert.Equal(t, 2, catalog.Len())
	assert.Equal(t, []string{"secret", "secret"}, keys)

	first, ok := catalog.Score("opencode", "maker/first")
	require.True(t, ok)
	assert.Equal(t, "page-one", first.ID)
	second, ok := catalog.Score("opencode", "maker/second")
	require.True(t, ok)
	assert.Equal(t, "page-two", second.ID)
}

func TestRefreshRejectsBadKey(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	_, err := quality.Refresh(context.Background(), quality.Options{
		APIKey:    "wrong",
		URL:       server.URL,
		Client:    server.Client(),
		CachePath: filepath.Join(t.TempDir(), "quality.json"),
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "rejected the API key")
}

func TestEmptyKeyTurnsSourceOff(t *testing.T) {
	t.Parallel()
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		requests++
	}))
	defer server.Close()

	catalog, err := quality.Discover(context.Background(), quality.Options{
		URL:       server.URL,
		Client:    server.Client(),
		CachePath: filepath.Join(t.TempDir(), "quality.json"),
	})
	require.NoError(t, err)
	assert.Nil(t, catalog)
	assert.Zero(t, requests)
}

func TestCacheRoundTrip(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "quality.json")
	server := fixtureServer(t)
	defer server.Close()

	_, err := quality.Refresh(context.Background(), quality.Options{
		APIKey:    "secret",
		CachePath: path,
		URL:       server.URL,
		Client:    server.Client(),
		Now:       func() time.Time { return now },
	})
	require.NoError(t, err)

	data, err := os.ReadFile(path) //nolint:gosec // path comes from t.TempDir
	require.NoError(t, err)
	assert.NotContains(t, string(data), "secret", "the key is never cached")

	cached, fresh := quality.Cached(quality.Options{
		APIKey:    "secret",
		CachePath: path,
		Now:       func() time.Time { return now.Add(time.Hour) },
	})
	require.NotNil(t, cached)
	assert.True(t, fresh)
	score, ok := cached.Score("opencode", "glm-5p3")
	require.True(t, ok)
	assert.Equal(t, "one", score.ID)

	_, fresh = quality.Cached(quality.Options{
		APIKey:    "secret",
		CachePath: path,
		Now:       func() time.Time { return now.Add(25 * time.Hour) },
	})
	assert.False(t, fresh, "a cache older than the TTL is not fresh")
}

func TestCachedRejectsCorruptFile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "quality.json")
	require.NoError(t, os.WriteFile(path, []byte("{not json"), 0o600))

	catalog, fresh := quality.Cached(quality.Options{APIKey: "secret", CachePath: path})
	assert.Nil(t, catalog)
	assert.False(t, fresh)
}

func TestDiscoverUsesFreshCacheWithoutNetwork(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "quality.json")
	server := fixtureServer(t)
	_, err := quality.Refresh(context.Background(), quality.Options{
		APIKey:    "secret",
		CachePath: path,
		URL:       server.URL,
		Client:    server.Client(),
		Now:       func() time.Time { return now },
	})
	require.NoError(t, err)
	server.Close()

	catalog, err := quality.Discover(context.Background(), quality.Options{
		APIKey:    "secret",
		CachePath: path,
		URL:       "http://127.0.0.1:1/unreachable",
		Now:       func() time.Time { return now.Add(time.Hour) },
		Timeout:   time.Second,
	})
	require.NoError(t, err)
	require.NotNil(t, catalog)
	_, ok := catalog.Score("opencode", "glm-5p3")
	assert.True(t, ok)
}

func TestDiscoverFallsBackToStaleCache(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "quality.json")
	server := fixtureServer(t)
	_, err := quality.Refresh(context.Background(), quality.Options{
		APIKey:    "secret",
		CachePath: path,
		URL:       server.URL,
		Client:    server.Client(),
		Now:       func() time.Time { return now },
	})
	require.NoError(t, err)
	server.Close()

	catalog, err := quality.Discover(context.Background(), quality.Options{
		APIKey:    "secret",
		CachePath: path,
		URL:       server.URL,
		Client:    &http.Client{},
		Now:       func() time.Time { return now.Add(25 * time.Hour) },
		Timeout:   time.Second,
	})
	require.Error(t, err, "the refresh failure is reported")
	require.NotNil(t, catalog, "stale scores are still usable")
}

// parseFixture parses the shared JSON fixture.
func parseFixture(t *testing.T) *quality.Catalog {
	t.Helper()
	catalog, err := quality.Parse(strings.NewReader(fixture))
	require.NoError(t, err)
	return catalog
}

// fixtureServer serves the shared fixture.
func fixtureServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(fixture))
	}))
}
