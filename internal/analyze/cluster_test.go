package analyze

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func clusterThresholds() Thresholds {
	return Thresholds{
		MinCount:      defaultMinCount,
		MinRuns:       defaultMinRuns,
		SameCategory:  sameCategoryJaccard,
		CrossCategory: crossCategoryJaccard,
		ClusterLimit:  defaultClusterLimit,
		QuoteLimit:    quoteLimit,
	}
}

func currentFinding(text string, meta reviewMeta) Finding {
	return parseFinding(text, "", meta, findingRun(), "claude@sonnet", "")
}

func TestClusterIgnoresPathAndLine(t *testing.T) {
	t.Parallel()

	first := currentFinding(
		"[Correctness] internal/api/server.go:42 — Handler ignores a write error. Fix: return it.",
		taskMeta(),
	)
	secondMeta := taskMeta()
	secondMeta.name = "review-t2-a1-1.md"
	secondMeta.task = 2
	second := currentFinding(
		"[Correctness] internal/api/client.go:9 — Handler ignores a write error. Fix: return it.",
		secondMeta,
	)

	clusters := buildClusters([]Finding{first, second}, clusterThresholds(), false)
	require.Len(t, clusters, 1)
	assert.Equal(t, 2, clusters[0].Count)
}

func TestClusterKeepsDifferentRulesApart(t *testing.T) {
	t.Parallel()

	first := currentFinding("[Correctness] Handler ignores a write error. Fix: return it.", taskMeta())
	second := currentFinding("[Docs] The guide names an old command. Fix: update it.", taskMeta())

	clusters := buildClusters([]Finding{first, second}, clusterThresholds(), false)
	assert.Len(t, clusters, 2)
}

func TestClusterCategoryThreshold(t *testing.T) {
	t.Parallel()

	first := currentFinding("[Correctness] alpha beta gamma delta. Fix: one.", taskMeta())
	secondSame := currentFinding("[Correctness] alpha beta gamma epsilon. Fix: two.", taskMeta())
	same := buildClusters([]Finding{first, secondSame}, clusterThresholds(), false)
	require.Len(t, same, 1, "same-category findings join at the lower threshold")

	secondOther := currentFinding("[Tests] alpha beta gamma epsilon. Fix: two.", taskMeta())
	other := buildClusters([]Finding{first, secondOther}, clusterThresholds(), false)
	assert.Len(t, other, 2, "cross-category findings need the higher threshold")
}

func TestClusterResultDoesNotDependOnOrder(t *testing.T) {
	t.Parallel()

	first := currentFinding("[Correctness] Handler ignores a write error. Fix: return it.", taskMeta())
	second := currentFinding("[Correctness] Handler ignores a read error. Fix: return it.", taskMeta())
	third := currentFinding("[Docs] The guide names an old command. Fix: update it.", taskMeta())

	forward := buildClusters([]Finding{first, second, third}, clusterThresholds(), false)
	reversed := buildClusters([]Finding{third, second, first}, clusterThresholds(), false)

	require.Len(t, forward, len(reversed))
	for i := range forward {
		assert.Equal(t, forward[i].ID, reversed[i].ID)
		assert.Equal(t, forward[i].Name, reversed[i].Name)
		assert.Equal(t, forward[i].Count, reversed[i].Count)
	}
}

func TestClusterTieBreaksAreStable(t *testing.T) {
	t.Parallel()

	// Both findings normalize to the same three named terms plus one different
	// placeholder, so they keep the same cluster name and counts but sit on
	// opposite sides of the cross-category threshold. The shortened ids must not
	// depend on map order.
	first := parseFinding(
		"[Correctness] alpha beta gamma internal/api/server.go. Fix: one.",
		"", taskMeta(), findingRun(), "claude@sonnet", "2026-11-01T09:40:00Z",
	)
	second := parseFinding(
		"[Docs] alpha beta gamma `coreHost.prompt`. Fix: two.",
		"", taskMeta(), findingRun(), "claude@sonnet", "2026-11-01T09:40:00Z",
	)

	want := buildClusters([]Finding{first, second}, clusterThresholds(), false)
	require.Len(t, want, 2)
	assert.Equal(t, want[0].Name, want[1].Name, "the tie case needs two clusters with the same name")

	for range 20 {
		got := buildClusters([]Finding{second, first}, clusterThresholds(), false)
		require.Len(t, got, 2)
		for i := range want {
			assert.Equal(t, want[i].ID, got[i].ID)
			assert.Equal(t, want[i].members[0].Rule, got[i].members[0].Rule)
		}
	}
}

func TestClusterRecurrenceAndRepeat(t *testing.T) {
	t.Parallel()

	firstMeta := taskMeta()
	firstMeta.name = "review-t1-a1-1.md"
	firstMeta.round = 1
	first := currentFinding("[Correctness] Handler ignores a write error. Fix: return it.", firstMeta)

	secondMeta := taskMeta()
	secondMeta.name = "review-t1-a2-1.md"
	secondMeta.round = 2
	second := currentFinding(
		"[Correctness] Handler ignores a write error when the body is empty. Fix: return it.",
		secondMeta,
	)

	otherRun := taskMeta()
	otherRun.name = "review-t1-a1-1.md"
	third := parseFinding("[Correctness] Handler ignores a write error. Fix: return it.", "", otherRun,
		&orchestrate.Run{ID: "20261102-090000-other", Slug: "other"}, "opencode:top", "")

	clusters := buildClusters([]Finding{first, second, third}, clusterThresholds(), false)
	require.Len(t, clusters, 1)
	assert.True(t, clusters[0].Recurring, "three findings across two runs is recurring")
	assert.Equal(t, 1, clusters[0].RepeatedNextRound, "the round-1 finding came back in round 2")
}

func TestClusterFinalRoundsRepeat(t *testing.T) {
	t.Parallel()

	firstMeta := reviewMeta{name: "final-review-r1-1.md", scope: scopeFinal, round: 1, reviewer: 1}
	first := currentFinding("[Correctness] Handler ignores a write error. Fix: return it.", firstMeta)

	secondMeta := reviewMeta{name: "final-review-r2-1.md", scope: scopeFinal, round: 2, reviewer: 1}
	second := currentFinding(
		"[Correctness] Handler ignores a write error when the body is empty. Fix: return it.",
		secondMeta,
	)

	legacy := currentFinding(
		"[Correctness] Handler ignores a write error. Fix: return it.",
		reviewMeta{name: "final-review-1.md", scope: scopeFinal, reviewer: 1},
	)

	clusters := buildClusters([]Finding{first, second, legacy}, clusterThresholds(), false)
	require.Len(t, clusters, 1)
	assert.Equal(t, 1, clusters[0].RepeatedNextRound, "a final round-1 finding that came back in round 2 repeats")
}
