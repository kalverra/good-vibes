package orchestrate

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
)

// suggestCandidates builds one scored candidate per IQ with a price and a
// distinct family, so the ranking has no accidental ties.
func suggestCandidates(scores []float64) []PairCandidate {
	out := make([]PairCandidate, 0, len(scores))
	for i, score := range scores {
		out = append(out, PairCandidate{
			Role:   Role{Harness: "test", Model: string(rune('a' + i))},
			Name:   string(rune('A' + i)),
			Family: string(rune('a' + i)),
			IQ:     score,
			Price:  float64(len(scores) - i),
		})
	}
	return out
}

func TestIQFloor(t *testing.T) {
	t.Parallel()
	cands := suggestCandidates([]float64{10, 20, 30, 40, 50, 60, 70, 80, 90, 100})

	tests := []struct {
		rating string
		want   float64
	}{
		{rating: string(change.LevelLow), want: 0},
		{rating: string(change.LevelMedium), want: 50},
		{rating: string(change.LevelHigh), want: 60},
		{rating: "", want: 0},
	}
	for _, test := range tests {
		t.Run(test.rating, func(t *testing.T) {
			t.Parallel()
			assert.InDelta(t, test.want, iqFloor(cands, test.rating), 0.001)
		})
	}
}

func TestSuggestPairsRespectsTheHighFloor(t *testing.T) {
	t.Parallel()
	cands := suggestCandidates([]float64{10, 20, 30, 40, 50, 60, 70, 80, 90, 100})

	pairs := SuggestPairs(cands, string(change.LevelHigh))
	require.NotEmpty(t, pairs)
	for _, pair := range pairs {
		for _, candidate := range cands {
			if candidate.Role == pair.Worker {
				assert.GreaterOrEqual(t, candidate.IQ, highFloor(cands), "worker stays over the high floor")
			}
		}
	}
}

// highFloor is the 60th percentile of a fixed score set.
func highFloor(cands []PairCandidate) float64 {
	return iqFloor(cands, string(change.LevelHigh))
}

func TestSuggestPairsPrefersAnotherFamily(t *testing.T) {
	t.Parallel()
	worker := PairCandidate{
		Role:   Role{Harness: "test", Model: "worker"},
		Family: "alpha",
		IQ:     90,
		Price:  10,
	}
	same := PairCandidate{
		Role:   Role{Harness: "test", Model: "same"},
		Family: "alpha",
		IQ:     95,
		Price:  1,
	}
	other := PairCandidate{
		Role:   Role{Harness: "other", Model: "reviewer"},
		Family: "beta",
		IQ:     85,
		Price:  2,
	}

	got, ok := bestReviewer([]PairCandidate{worker, same, other}, worker)
	require.True(t, ok)
	assert.Equal(t, other.Role, got.Role, "a higher-scoring sibling loses to another family")

	got, ok = bestReviewer([]PairCandidate{worker, same}, worker)
	require.True(t, ok)
	assert.Equal(t, same.Role, got.Role, "the same family is the fallback")
	assert.Contains(t, reviewerReason(worker, got), "same family")
}

func TestSuggestPairsCollapsesDuplicates(t *testing.T) {
	t.Parallel()
	worker := PairCandidate{
		Role:   Role{Harness: "test", Model: "worker"},
		Family: "alpha",
		IQ:     90,
		Price:  1,
	}
	reviewer := PairCandidate{
		Role:   Role{Harness: "other", Model: "reviewer"},
		Family: "beta",
		IQ:     90,
		Price:  2,
	}

	pairs := SuggestPairs([]PairCandidate{worker, reviewer}, string(change.LevelLow))
	require.Len(t, pairs, 1, "the cheapest and strongest worker are the same pair")
	assert.Equal(t, []Role{reviewer.Role}, pairs[0].Reviewers)
}

func TestSuggestPairsRanksCheapestAndStrongestWorkers(t *testing.T) {
	t.Parallel()
	cheap := PairCandidate{
		Role:   Role{Harness: "test", Model: "cheap"},
		Family: "alpha",
		IQ:     50,
		Price:  1,
	}
	strong := PairCandidate{
		Role:   Role{Harness: "test", Model: "strong"},
		Family: "beta",
		IQ:     100,
		Price:  10,
	}
	best := PairCandidate{
		Role:   Role{Harness: "test", Model: "best"},
		Family: "gamma",
		IQ:     90,
		Price:  5,
	}
	cheapest := PairCandidate{
		Role:   Role{Harness: "test", Model: "cheapest"},
		Family: "delta",
		IQ:     60,
		Price:  2,
	}
	near := PairCandidate{
		Role:   Role{Harness: "test", Model: "near"},
		Family: "epsilon",
		IQ:     98,
		Price:  7,
	}

	pairs := SuggestPairs([]PairCandidate{cheap, strong, best, cheapest, near}, string(change.LevelLow))
	require.Len(t, pairs, suggestLimit)
	assert.Equal(t, Role{Harness: "test", Model: "cheap"}, pairs[0].Worker,
		"the cheapest worker leads")
	assert.Equal(t, []Role{{Harness: "test", Model: "strong"}}, pairs[0].Reviewers,
		"its reviewer is the strongest model that qualifies")
	assert.Equal(t, Role{Harness: "test", Model: "cheap"}, pairs[1].Worker)
	assert.Equal(t, []Role{{Harness: "test", Model: "cheapest"}}, pairs[1].Reviewers,
		"the second pair takes the cheapest qualifying reviewer")
	assert.Equal(t, Role{Harness: "test", Model: "strong"}, pairs[2].Worker,
		"the strongest worker closes the list")
	assert.Equal(t, []Role{{Harness: "test", Model: "near"}}, pairs[2].Reviewers)
}

func TestSuggestPairsFallsBackToTiers(t *testing.T) {
	t.Parallel()
	cands := []PairCandidate{
		{Role: Role{Harness: "claude", Tier: lowWorkerTier}, Tier: lowWorkerTier, Family: "claude"},
		{Role: Role{Harness: "claude", Tier: defaultWorkerTier}, Tier: defaultWorkerTier, Family: "claude"},
		{Role: Role{Harness: "claude", Tier: reviewerTier}, Tier: reviewerTier, Family: "claude"},
		{Role: Role{Harness: "codex", Tier: reviewerTier}, Tier: reviewerTier, Family: "gpt"},
	}

	pairs := SuggestPairs(cands, string(change.LevelLow))
	require.Len(t, pairs, 1)
	assert.Equal(t, Role{Harness: "claude", Tier: lowWorkerTier}, pairs[0].Worker)
	assert.Equal(t, []Role{{Harness: "codex", Tier: reviewerTier}}, pairs[0].Reviewers,
		"the top reviewer comes from another harness")
	assert.Contains(t, pairs[0].Reason, "other harness")

	pairs = SuggestPairs(cands, string(change.LevelHigh))
	require.Len(t, pairs, 1)
	assert.Equal(t, Role{Harness: "claude", Tier: defaultWorkerTier}, pairs[0].Worker)
}
