package pricing_test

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

	"github.com/kalverra/good-vibes/internal/pricing"
)

const fixture = `{
  "anthropic": {
    "models": {
      "claude-sonnet-4-5": {
        "name": "Claude Sonnet 4.5",
        "cost": {"input": 3, "output": 15, "cache_read": 0.3, "cache_write": 3.75}
      },
      "claude-opus-4-1": {"name": "Claude Opus 4.1"}
    }
  },
  "fireworks-ai": {
    "models": {
      "accounts/fireworks/models/glm-5p3": {
        "name": "GLM 5.3",
        "cost": {"input": 1.4, "output": 4.4, "cache_read": 0.26},
        "experimental": {
          "modes": {
            "priority": {"cost": {"input": 1.75, "output": 5.5, "cache_read": 0.325}}
          }
        }
      },
      "accounts/fireworks/models/glm-5-flash": {
        "cost": {"input": 0.15, "output": 0.5}
      }
    }
  },
  "openai": {
    "models": {
      "gpt-4.1": {
        "cost": {"input": 2, "output": 8},
        "experimental": {
          "modes": {
            "fast": {"cost": {"input": 3.5, "output": 14}}
          }
        }
      },
      "gpt-4o": {"cost": {"input": 2.5, "output": 10}}
    }
  },
  "github-copilot": {
    "models": {
      "claude-haiku-4.5": {"cost": {"input": 1, "output": 5}}
    }
  },
  "reseller-a": {"models": {"shared-model": {"cost": {"input": 9, "output": 9}}}},
  "reseller-b": {"models": {"shared-model": {"cost": {"input": 8, "output": 8}}}}
}`

func TestParseAPIPrices(t *testing.T) {
	t.Parallel()
	catalog, err := parseFixture()
	require.NoError(t, err)

	tests := []struct {
		name    string
		harness string
		model   string
		want    pricing.Price
		ok      bool
	}{
		{
			name:    "explicit provider",
			harness: "opencode",
			model:   "fireworks-ai/accounts/fireworks/models/glm-5p3",
			want:    pricing.Price{Input: 1.4, Output: 4.4, CacheRead: 0.26},
			ok:      true,
		},
		{
			name:    "mode suffix",
			harness: "opencode",
			model:   "fireworks-ai/accounts/fireworks/models/glm-5p3-priority",
			want:    pricing.Price{Input: 1.75, Output: 5.5, CacheRead: 0.325, Mode: "priority"},
			ok:      true,
		},
		{
			name:    "harness provider",
			harness: "claude",
			model:   "claude-sonnet-4-5",
			want:    pricing.Price{Input: 3, Output: 15, CacheRead: 0.3, CacheWrite: 3.75, CacheWrite1h: 6},
			ok:      true,
		},
		{
			name:    "copilot model",
			harness: "opencode",
			model:   "github-copilot/claude-haiku-4.5",
			want:    pricing.Price{Input: 1, Output: 5},
			ok:      true,
		},
		{
			name:    "fast mode",
			harness: "opencode",
			model:   "openai/gpt-4.1-fast",
			want:    pricing.Price{Input: 3.5, Output: 14, Mode: "fast"},
			ok:      true,
		},
		{
			name:    "unique bare id",
			harness: "",
			model:   "claude-sonnet-4-5",
			want:    pricing.Price{Input: 3, Output: 15, CacheRead: 0.3, CacheWrite: 3.75, CacheWrite1h: 6},
			ok:      true,
		},
		{name: "missing cost", harness: "claude", model: "claude-opus-4-1"},
		{name: "unknown model", harness: "opencode", model: "openai/unknown"},
		{name: "ambiguous bare id", harness: "opencode", model: "shared-model"},
		{name: "missing mode price", harness: "opencode", model: "openai/gpt-4o-fast"},

		// An explicit provider must not borrow another provider's price.
		{name: "missing provider entry", harness: "opencode", model: "openai/glm-5p3"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, ok := catalog.Price(test.harness, test.model)
			assert.Equal(t, test.ok, ok)
			assert.Equal(t, test.want, got)
		})
	}
}

func TestParseAPINames(t *testing.T) {
	t.Parallel()
	catalog, err := parseFixture()
	require.NoError(t, err)

	tests := []struct {
		name    string
		harness string
		model   string
		want    string
		ok      bool
	}{
		{
			name:    "explicit provider",
			harness: "opencode",
			model:   "fireworks-ai/accounts/fireworks/models/glm-5p3",
			want:    "GLM 5.3",
			ok:      true,
		},
		{
			name:    "mode suffix uses the base name",
			harness: "opencode",
			model:   "fireworks-ai/accounts/fireworks/models/glm-5p3-priority",
			want:    "GLM 5.3",
			ok:      true,
		},
		{
			name:    "harness provider",
			harness: "claude",
			model:   "claude-sonnet-4-5",
			want:    "Claude Sonnet 4.5",
			ok:      true,
		},
		{
			name:    "unique bare id",
			harness: "",
			model:   "claude-sonnet-4-5",
			want:    "Claude Sonnet 4.5",
			ok:      true,
		},
		{name: "unnamed provider model", harness: "opencode", model: "github-copilot/claude-haiku-4.5"},
		{name: "unknown model", harness: "opencode", model: "openai/unknown"},
		{name: "ambiguous bare id", harness: "opencode", model: "shared-model"},
		{name: "missing provider entry", harness: "opencode", model: "openai/glm-5p3"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, ok := catalog.Name(test.harness, test.model)
			assert.Equal(t, test.ok, ok)
			assert.Equal(t, test.want, got)
		})
	}
}

func TestPriceFormatting(t *testing.T) {
	t.Parallel()
	price := pricing.Price{
		Input: 1.4, Output: 4.4, CacheRead: 0.125, CacheWrite: 0.35, Mode: "priority",
	}
	assert.Equal(t, "$1.40/$4.40", price.Compact())
	assert.Equal(t, ""+
		"$1.40 in · $4.40 out per 1M · cache read $0.125 · cache write $0.35 · priority pricing",
		price.Detail())

	subCent := pricing.Price{Input: 0.00245, Output: 0}
	assert.Equal(t, "$0.00245/$0.00", subCent.Compact())
}

func TestPriceEstimate(t *testing.T) {
	t.Parallel()

	t.Run("all four rates", func(t *testing.T) {
		t.Parallel()
		price := pricing.Price{Input: 3, Output: 15, CacheRead: 0.3, CacheWrite: 3.75}
		got := price.Estimate(pricing.Tokens{
			Input: 1_000_000, CacheRead: 200_000, CacheWrite: 100_000, Output: 50_000,
		})
		assert.InDelta(t, 3.285, got, 1e-9)
	})

	t.Run("zero cache rates fall back to input", func(t *testing.T) {
		t.Parallel()
		price := pricing.Price{Input: 2, Output: 8}
		got := price.Estimate(pricing.Tokens{Input: 1_000_000, CacheRead: 400_000, Output: 100_000})
		assert.InDelta(t, 2.8, got, 1e-9)
	})

	t.Run("cache reads larger than input clamp fresh input to zero", func(t *testing.T) {
		t.Parallel()
		price := pricing.Price{Input: 3, Output: 15, CacheRead: 0.3}
		got := price.Estimate(pricing.Tokens{Input: 100_000, CacheRead: 300_000})
		assert.InDelta(t, 0.09, got, 1e-9)
	})

	t.Run("1-hour writes price at their own rate", func(t *testing.T) {
		t.Parallel()
		price := pricing.Price{Input: 4, CacheWrite: 5, CacheWrite1h: 8}
		got := price.Estimate(pricing.Tokens{Input: 3_000, CacheWrite: 3_000, CacheWrite1h: 1_000})
		assert.InDelta(t, 0.018, got, 1e-9, "$0.008 at 1h plus $0.010 at 5m")
	})

	t.Run("no 1-hour rate falls back to the write rate", func(t *testing.T) {
		t.Parallel()
		price := pricing.Price{Input: 3, CacheWrite: 3.75}
		got := price.Estimate(pricing.Tokens{Input: 2_000, CacheWrite: 2_000, CacheWrite1h: 1_000})
		assert.InDelta(t, 0.0075, got, 1e-9)
	})
}

func TestPriceDerivesAnthropicCacheWrite1h(t *testing.T) {
	t.Parallel()
	catalog := pricing.New(map[string]map[string]pricing.Price{
		"anthropic": {
			"claude-derived": {Input: 4, Output: 20, CacheWrite: 5},
			"claude-explicit": {
				Input: 4, Output: 20, CacheWrite: 5, CacheWrite1h: 9,
			},
		},
		"openrouter": {
			"claude-resold": {Input: 4, Output: 20, CacheWrite: 5},
		},
	})

	derived, ok := catalog.Price("claude", "claude-derived")
	require.True(t, ok)
	assert.InDelta(t, 8.0, derived.CacheWrite1h, 1e-9, "Anthropic 1-hour writes cost 2x input")

	explicit, ok := catalog.Price("claude", "claude-explicit")
	require.True(t, ok)
	assert.InDelta(t, 9.0, explicit.CacheWrite1h, 1e-9, "a catalog rate wins over the derivation")

	resold, ok := catalog.Price("opencode", "openrouter/claude-resold")
	require.True(t, ok)
	assert.Zero(t, resold.CacheWrite1h, "another provider keeps the write-rate fallback")
}

func TestCacheRoundTrip(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "pricing.json")
	server := fixtureServer(t, nil)
	defer server.Close()

	_, err := pricing.Refresh(context.Background(), pricing.Options{
		CachePath: path,
		URL:       server.URL,
		Client:    server.Client(),
		Now:       func() time.Time { return now },
	})
	require.NoError(t, err)

	cached, fresh := pricing.Cached(pricing.Options{
		CachePath: path,
		Now:       func() time.Time { return now.Add(time.Hour) },
	})
	require.NotNil(t, cached)
	assert.True(t, fresh)
	price, ok := cached.Price("claude", "claude-sonnet-4-5")
	require.True(t, ok)
	assert.InDelta(t, 3.0, price.Input, 0.0001)

	_, fresh = pricing.Cached(pricing.Options{
		CachePath: path,
		Now:       func() time.Time { return now.Add(25 * time.Hour) },
	})
	assert.False(t, fresh, "a cache older than the TTL is not fresh")
}

func TestCachedRejectsCorruptFile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "pricing.json")
	require.NoError(t, os.WriteFile(path, []byte("{not json"), 0o600))

	catalog, fresh := pricing.Cached(pricing.Options{CachePath: path})
	assert.Nil(t, catalog)
	assert.False(t, fresh)
}

func TestDiscoverUsesFreshCacheWithoutNetwork(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "pricing.json")
	server := fixtureServer(t, nil)
	_, err := pricing.Refresh(context.Background(), pricing.Options{
		CachePath: path,
		URL:       server.URL,
		Client:    server.Client(),
		Now:       func() time.Time { return now },
	})
	require.NoError(t, err)
	server.Close()

	catalog, err := pricing.Discover(context.Background(), pricing.Options{
		CachePath: path,
		URL:       "http://127.0.0.1:1/unreachable",
		Now:       func() time.Time { return now.Add(time.Hour) },
		Timeout:   time.Second,
	})
	require.NoError(t, err)
	require.NotNil(t, catalog)
	_, ok := catalog.Price("openai", "gpt-4.1")
	assert.True(t, ok)
}

func TestDiscoverFallsBackToStaleCache(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "pricing.json")
	server := fixtureServer(t, nil)
	_, err := pricing.Refresh(context.Background(), pricing.Options{
		CachePath: path,
		URL:       server.URL,
		Client:    server.Client(),
		Now:       func() time.Time { return now },
	})
	require.NoError(t, err)
	server.Close()

	catalog, err := pricing.Discover(context.Background(), pricing.Options{
		CachePath: path,
		URL:       server.URL,
		Client:    &http.Client{},
		Now:       func() time.Time { return now.Add(25 * time.Hour) },
		Timeout:   time.Second,
	})
	require.Error(t, err, "the refresh failure is reported")
	require.NotNil(t, catalog, "stale prices are still usable")
}

// parseFixture parses the shared JSON fixture.
func parseFixture() (*pricing.Catalog, error) {
	return pricing.Parse(strings.NewReader(fixture))
}

// fixtureServer serves the shared fixture. A nil handler uses the fixture.
func fixtureServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	if handler == nil {
		handler = func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(fixture))
		}
	}
	return httptest.NewServer(handler)
}
