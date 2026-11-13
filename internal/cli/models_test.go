package cli_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/discover"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/pricing"
	"github.com/kalverra/good-vibes/internal/quality"
)

func TestModelsCommand(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[harness.agy.tiers]
mid = "agy-mid"

[harness.claude.tiers]
top = "opus"
`)))
	h.discover = func(context.Context, discover.Options) ([]discover.HarnessInfo, error) {
		return []discover.HarnessInfo{
			{Name: "agy", Installed: false},
			{Name: "claude", Installed: true, Models: []string{"sonnet", "opus"}},
			{Name: "generic", Installed: false},
			{Name: "opencode", Installed: true, Models: []string{"gpt-5"}},
		}, nil
	}

	out := h.mustRun("models")
	assert.Contains(t, out, "agy  not installed", "a configured harness is marked, not hidden")
	assert.Contains(t, out, "claude  installed")
	assert.NotContains(t, out, "opus (top)", "the tier alias is not printed")
	assert.Less(t, strings.Index(out, "  opus\n"), strings.Index(out, "  sonnet\n"),
		"configured tiers stay pinned first")
	assert.Contains(t, out, "opencode  installed")
	assert.Contains(t, out, "gpt-5")
	assert.NotContains(t, out, "generic")
}

func TestModelsCommandShowsPrices(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.discover = func(context.Context, discover.Options) ([]discover.HarnessInfo, error) {
		return []discover.HarnessInfo{
			{Name: "opencode", Installed: true, Models: []string{"openai/gpt-5"}},
		}, nil
	}
	h.prices = func(context.Context, pricing.Options) (*pricing.Catalog, error) {
		return pricing.New(map[string]map[string]pricing.Price{
			"openai": {"gpt-5": {Input: 1.25, Output: 10}},
		}), nil
	}

	out := h.mustRun("models")
	assert.Contains(t, out, "openai/gpt-5  $1.25/$10.00")
}

func TestModelsCommandShowsQuality(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.discover = func(context.Context, discover.Options) ([]discover.HarnessInfo, error) {
		return []discover.HarnessInfo{
			{Name: "opencode", Installed: true, Models: []string{"openai/gpt-5"}},
		}, nil
	}
	h.quality = func(context.Context, quality.Options) (*quality.Catalog, error) {
		return quality.New([]quality.Score{{
			Name:    "GPT-5",
			Slug:    "gpt-5",
			Creator: "openai",
			Evaluations: map[string]float64{
				"artificial_analysis_intelligence_index": 60,
			},
			OutputTokensPerSecond: new(120.0),
			Price:                 &quality.Price{Input: 1.5, Output: 6},
		}}), nil
	}

	out := h.mustRun("models", "--set", "quality.api_key=secret")
	assert.Contains(t, out, "openai/gpt-5  IQ 60 · 120 t/s  AA list $1.50/$6.00")
	assert.Contains(t, out, quality.Attribution)
}

func TestModelsCommandQualityFailureKeepsCatalog(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.discover = func(context.Context, discover.Options) ([]discover.HarnessInfo, error) {
		return []discover.HarnessInfo{{Name: "claude", Installed: true}}, nil
	}
	h.quality = func(context.Context, quality.Options) (*quality.Catalog, error) {
		return nil, errors.New("boom")
	}

	out := h.mustRun("models", "--set", "quality.api_key=secret")
	assert.Contains(t, out, "quality unavailable: boom")
	assert.Contains(t, out, "claude  installed", "the catalog still prints")
}

func TestModelsCommandWithoutKeySkipsQuality(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	requests := 0
	h.quality = func(context.Context, quality.Options) (*quality.Catalog, error) {
		requests++
		return quality.New(nil), nil
	}

	out := h.mustRun("models")
	assert.Zero(t, requests, "no key makes no quality request")
	assert.NotContains(t, out, quality.Attribution)
}

func TestModelsCommandFallsBackWhenDiscoveryFails(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.discover = func(context.Context, discover.Options) ([]discover.HarnessInfo, error) {
		return nil, errors.New("boom")
	}

	out := h.mustRun("models")
	assert.Contains(t, out, "discovery unavailable: boom")
	assert.Contains(t, out, "claude  unknown", "the config-only catalog still prints")
}

func TestModelsCommandRefreshFlag(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	calls := 0
	h.discover = func(context.Context, discover.Options) ([]discover.HarnessInfo, error) {
		calls++
		return []discover.HarnessInfo{{Name: "claude", Installed: true}}, nil
	}

	h.mustRun("models", "--refresh")
	assert.Equal(t, 1, calls)
}
