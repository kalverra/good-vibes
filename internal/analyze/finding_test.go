package analyze

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func findingRun() *orchestrate.Run {
	return &orchestrate.Run{ID: "20261101-090000-run", Slug: "change"}
}

func taskMeta() reviewMeta {
	return reviewMeta{name: "review-t1-a1-1.md", scope: scopeTask, phase: 1, task: 1, round: 1, reviewer: 1}
}

func TestParseCurrentFinding(t *testing.T) {
	t.Parallel()

	finding := parseFinding(
		"[Correctness] internal/api/server.go:42 — Handler ignores a write error. Fix: return the error.",
		"", taskMeta(), findingRun(), "claude@sonnet", "2026-11-01T09:40:00Z",
	)

	assert.Equal(t, "Correctness", finding.Category)
	assert.Equal(t, "internal/api/server.go", finding.Path)
	assert.Equal(t, 42, finding.Line)
	assert.Equal(t, "Handler ignores a write error.", finding.Rule)
	assert.Equal(t, "return the error.", finding.Fix)
	assert.True(t, finding.tokens["handler"])
	assert.False(t, finding.tokens["the"])
}

// TestParseReviewerPromptExample keeps the finding grammar tied to the reviewer
// prompt. A prompt edit that changes the example shape fails here instead of
// silently emptying the analysis.
func TestParseReviewerPromptExample(t *testing.T) {
	t.Parallel()

	content, err := os.ReadFile(filepath.Join("..", "orchestrate", "prompts", "reviewer.md"))
	require.NoError(t, err)
	_, after, ok := strings.Cut(string(content), "## Bad")
	require.True(t, ok, "the reviewer prompt keeps a ## Bad section")

	example := ""
	for line := range strings.SplitSeq(after, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "- ") {
			example = strings.TrimSpace(trimmed[2:])
			break
		}
	}
	require.NotEmpty(t, example, "the reviewer prompt keeps a ## Bad example bullet")

	finding := parseFinding(example, "", taskMeta(), findingRun(), "claude@sonnet", "")
	assert.Equal(t, "Category", finding.Category)
	assert.Equal(t, "path/to/file.go", finding.Path)
	assert.Equal(t, 42, finding.Line)
	assert.Equal(t, "Violated rule or defect.", finding.Rule)
	assert.Equal(t, "concrete change to make.", finding.Fix)
}

func TestParseCurrentFindingWithoutPath(t *testing.T) {
	t.Parallel()

	finding := parseFinding(
		"[Docs] The guide is stale. Fix: rewrite the stale section.",
		"", taskMeta(), findingRun(), "claude@sonnet", "",
	)

	assert.Equal(t, "Docs", finding.Category)
	assert.Empty(t, finding.Path)
	assert.Zero(t, finding.Line)
	assert.Equal(t, "The guide is stale.", finding.Rule)
	assert.Equal(t, "rewrite the stale section.", finding.Fix)
}

func TestParseCurrentFindingRuleWithDash(t *testing.T) {
	t.Parallel()

	finding := parseFinding(
		"[Docs] The guide — still true — names the old command. Fix: update it.",
		"", taskMeta(), findingRun(), "claude@sonnet", "",
	)

	assert.Empty(t, finding.Path, "a sentence before a dash is not a path")
	assert.Equal(t, "The guide — still true — names the old command.", finding.Rule)
}

func TestParseLegacyFinding(t *testing.T) {
	t.Parallel()

	finding := parseFinding(
		"**Correctness** in `internal/herdr/install.go:37` (`isGenerated`): the generated file is included. Fix: add it.",
		"blocker",
		taskMeta(),
		findingRun(),
		"opencode:top",
		"",
	)

	assert.Equal(t, "blocker", finding.Category)
	assert.Equal(t, "internal/herdr/install.go", finding.Path)
	assert.Equal(t, 37, finding.Line)
	assert.Equal(
		t,
		"**Correctness** in `internal/herdr/install.go:37` (`isGenerated`): the generated file is included.",
		finding.Rule,
	)
	assert.Equal(t, "add it.", finding.Fix)
}

func TestParseReviewName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		want reviewMeta
		ok   bool
	}{
		{"review-t1-a2-1.md", reviewMeta{scope: scopeTask, task: 1, round: 2, reviewer: 1}, true},
		{"review-p3-r2-1.md", reviewMeta{scope: scopePhase, phase: 3, round: 2, reviewer: 1}, true},
		{"review-p2-t3-r1.md", reviewMeta{scope: scopeTask, phase: 2, task: 3, round: 1}, true},
		{"handoff-p2-1.md", reviewMeta{scope: scopeHandoff, phase: 2, reviewer: 1}, true},
		{"final-review-2.md", reviewMeta{scope: scopeFinal, reviewer: 2}, true},
		{"final-review-r1-1.md", reviewMeta{scope: scopeFinal, round: 1, reviewer: 1}, true},
		{"final-review-r10-2.md", reviewMeta{scope: scopeFinal, round: 10, reviewer: 2}, true},
		{"final-docs-r1.md", reviewMeta{scope: scopeFinal, round: 1}, true},
		{"final-docs-r10.md", reviewMeta{scope: scopeFinal, round: 10}, true},
		{"final-review-r1-1-docs.md", reviewMeta{}, false},
		{"final-docs-r1-docs.md", reviewMeta{}, false},
		{"final-docs-r1.log", reviewMeta{}, false},
		{"final-docs-r1.prompt.md", reviewMeta{}, false},
		{"review-t1-a1-1.prompt.md", reviewMeta{}, false},
		{"review-t1-a1-1.log", reviewMeta{}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, ok := parseReviewName(test.name)
			assert.Equal(t, test.ok, ok)
			if test.ok {
				assert.Equal(t, test.want, got)
			}
		})
	}
}

func TestLegacyLabelsWrapped(t *testing.T) {
	t.Parallel()

	content := []byte(`---
verdict: changes
reviewer: opencode:top
---

## Findings

- blocker: the handler drops the error when the body is empty and
  the caller cannot tell. Fix: return it.
`)
	labels := legacyLabels(content)
	key := "the handler drops the error when the body is empty and the caller cannot tell. Fix: return it."
	assert.Equal(t, "blocker", labels[key])
}

func TestNormalizeRule(t *testing.T) {
	t.Parallel()

	tokens := normalizeRule("The `coreHost.prompt` call at internal/runner/core.go:197-200 drops 3 errors.")
	assert.True(t, tokens["<id>"], "a backticked identifier becomes a placeholder")
	assert.True(t, tokens["<path>"], "a path becomes a placeholder")
	assert.True(t, tokens["<n>"], "a number becomes a placeholder")
	assert.True(t, tokens["drop"])
	assert.False(t, tokens["the"])
	assert.NotContains(t, strings.Join(keys(tokens), " "), "corehost")
}

func TestNormalizeRuleKeepsWordsWhenOnlyPlaceholders(t *testing.T) {
	t.Parallel()

	tokens := normalizeRule("`internal/herdr/install.go:37` `isGenerated`")
	assert.True(t, tokens["internal"] || tokens["install"] || tokens["generated"],
		"a rule of only identifiers keeps words instead of collapsing to placeholders")
}

// keys returns a token set's keys for assertions that do not care about order.
func keys(set map[string]bool) []string {
	result := make([]string, 0, len(set))
	for key := range set {
		result = append(result, key)
	}
	return result
}
