package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/discover"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/pricing"
	"github.com/kalverra/good-vibes/internal/quality"
)

func TestFamilyNamesModels(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		harness string
		model   string
		score   *quality.Score
		want    string
	}{
		{
			name:    "model name keyword",
			harness: "opencode",
			model:   "fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash",
			want:    "deepseek",
		},
		{
			name:    "creator wins over the id",
			harness: "opencode",
			model:   "mystery",
			score:   &quality.Score{Creator: "OpenAI"},
			want:    "gpt",
		},
		{
			name:    "harness is the last fallback",
			harness: "claude",
			model:   "sonnet",
			want:    "claude",
		},
		{
			name:    "unknown stays empty",
			harness: "opencode",
			model:   "mystery",
			want:    "",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, test.want, Family(test.harness, test.model, test.score))
		})
	}
}

func TestPairCandidatesKeepFavoritesAndScoredModels(t *testing.T) {
	t.Parallel()
	cfg := config.Config{
		DefaultHarness: "claude",
		Harness: map[string]config.HarnessConfig{
			"claude":   {Tiers: map[string]string{"mid": "sonnet"}},
			"opencode": {Tiers: map[string]string{"top": "gpt-5"}},
		},
	}
	discovered := []discover.HarnessInfo{
		{Name: "claude", Installed: true, Models: []string{"haiku", "mystery"}},
		{Name: "opencode", Installed: false},
	}
	prices := pricing.New(map[string]map[string]pricing.Price{
		"anthropic": {
			"haiku": {Input: 1, Output: 5},
		},
	})
	scores := quality.New([]quality.Score{
		{
			Name:        "Haiku",
			Slug:        "haiku",
			Evaluations: map[string]float64{"artificial_analysis_intelligence_index": 40},
		},
		{
			Name:        "Mystery",
			Slug:        "mystery",
			Evaluations: map[string]float64{"artificial_analysis_intelligence_index": 50},
		},
	})
	catalog := NewCatalog(cfg, discovered).WithPrices(prices).WithQuality(scores)

	candidates := catalog.PairCandidates()
	byRole := make(map[orchestrate.Role]orchestrate.PairCandidate, len(candidates))
	for _, candidate := range candidates {
		byRole[candidate.Role] = candidate
	}

	favorite, ok := byRole[orchestrate.Role{Harness: "claude", Model: "sonnet"}]
	require.True(t, ok, "a configured favorite is always a candidate")
	assert.Equal(t, "mid", favorite.Tier)
	assert.Zero(t, favorite.IQ)
	assert.Zero(t, favorite.Price)

	scored, ok := byRole[orchestrate.Role{Harness: "claude", Model: "haiku"}]
	require.True(t, ok, "a discovered model with a price and a score is a candidate")
	assert.InDelta(t, 40.0, scored.IQ, 0.001)
	assert.InDelta(t, 1*priceInputShare+5*priceOutputShare, scored.Price, 0.001)

	_, ok = byRole[orchestrate.Role{Harness: "claude", Model: "mystery"}]
	assert.False(t, ok, "a discovered model without a price is left out")

	_, ok = byRole[orchestrate.Role{Harness: "opencode", Model: "gpt-5"}]
	assert.False(t, ok, "a missing harness contributes no favorite")

	harnesses := catalog.PairHarnesses()
	assert.True(t, harnesses["claude"].Installed)
	assert.False(t, harnesses["opencode"].Installed)
}
