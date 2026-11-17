package orchestrate

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/good-vibes/internal/docs"
)

func TestMergeImpactDocsUnionsAndSorts(t *testing.T) {
	t.Parallel()
	got := mergeImpactDocs(
		[]string{"docs/b.md", "docs/a.md"},
		[]docs.ImpactDoc{{Rel: "docs/c.md"}, {Rel: "docs/a.md"}},
	)
	assert.Equal(t, []string{"docs/a.md", "docs/b.md", "docs/c.md"}, got)
}

func TestDocChecksRecordsUpdatedAndReasons(t *testing.T) {
	t.Parallel()
	impact := []string{"docs/a.md", "docs/b.md", "docs/c.md"}
	changed := []string{"docs/a.md", "internal/x.go"}
	verdicts := []GateVerdict{
		{Reviewer: "top", Docs: []DocVerdict{
			{Path: "docs/b.md", Reason: "rule unchanged"},
			{Path: "docs/c.md", Stale: true, Reason: "wrong"},
		}},
		{Reviewer: "second", Docs: []DocVerdict{
			{Path: "docs/b.md", Reason: "no key changed"},
		}},
	}

	got := docChecks(impact, changed, verdicts)
	assert.Equal(t, []DocCheck{
		{Path: "docs/a.md", Updated: true},
		{Path: "docs/b.md", Reasons: []string{"rule unchanged (top)", "no key changed (second)"}},
		{Path: "docs/c.md"},
	}, got, "an edited doc is updated, a still-true doc keeps its reasons, and a stale one is not judged")
}

func TestGateVerdictsSavesDocVerdicts(t *testing.T) {
	t.Parallel()
	got := gateVerdicts([]Verdict{{
		Reviewer: "top",
		Approved: true,
		Docs:     []DocVerdict{{Path: "docs/a.md", Reason: "rule unchanged"}},
	}})
	assert.Equal(t, []DocVerdict{{Path: "docs/a.md", Reason: "rule unchanged"}}, got[0].Docs)
}
