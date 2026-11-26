package docs_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
)

func overlapConfig() config.DocsConfig {
	cfg := testConfig()
	cfg.Types["reference"] = config.DocType{Dir: "reference"}
	cfg.Types["decision"] = config.DocType{Dir: "decisions"}
	return cfg
}

func overlapFindings(findings []docs.Finding) []docs.Finding {
	var out []docs.Finding
	for _, f := range findings {
		if f.Rule == "covers-overlap" {
			out = append(out, f)
		}
	}
	return out
}

func TestLintCoversOverlapSameType(t *testing.T) {
	t.Parallel()

	t.Run("multiple overlapping entries emit one finding", func(t *testing.T) {
		t.Parallel()
		root := newProject(t, map[string]string{
			"internal/alpha/a.go": "package alpha\n",
			"internal/beta/b.go":  "package beta\n",
			"docs/concepts/a.md": `---
id: alpha-a
title: Alpha A
type: concept
summary: Covers alpha and beta.
covers:
  - internal/alpha
  - internal/beta
---
# Alpha A
`,
			"docs/concepts/b.md": `---
id: alpha-b
title: Alpha B
type: concept
summary: Also covers alpha and beta/b.go.
covers:
  - internal/alpha
  - internal/beta/b.go
---
# Alpha B
`,
		})

		findings := overlapFindings(scan(t, root).Lint(overlapConfig(), docs.LintOptions{}))
		require.Len(t, findings, 1, "multiple overlapping entries on the same doc pair emit one finding")
		assert.Equal(t, "docs/concepts/b.md", findings[0].Rel)
		assert.Equal(t, docs.SeverityWarn, findings[0].Severity)
		assert.Contains(t, findings[0].Message, "docs/concepts/a.md")
	})

	t.Run("nested-only covers overlap emits finding", func(t *testing.T) {
		t.Parallel()
		root := newProject(t, map[string]string{
			"internal/beta/b.go": "package beta\n",
			"docs/concepts/a.md": `---
id: beta-a
title: Beta A
type: concept
summary: Covers beta directory.
covers:
  - internal/beta
---
# Beta A
`,
			"docs/concepts/b.md": `---
id: beta-b
title: Beta B
type: concept
summary: Covers file inside beta.
covers:
  - internal/beta/b.go
---
# Beta B
`,
		})

		findings := overlapFindings(scan(t, root).Lint(overlapConfig(), docs.LintOptions{}))
		require.Len(t, findings, 1)
		assert.Equal(t, "docs/concepts/b.md", findings[0].Rel)
		assert.Equal(t, docs.SeverityWarn, findings[0].Severity)
		assert.Contains(t, findings[0].Message, "docs/concepts/a.md")
	})

	t.Run("related does not suppress same-type overlap", func(t *testing.T) {
		t.Parallel()
		root := newProject(t, map[string]string{
			"internal/alpha/a.go": "package alpha\n",
			"docs/concepts/a.md": `---
id: alpha-a
title: Alpha A
type: concept
summary: Covers alpha.
covers:
  - internal/alpha
related:
  - alpha-b
---
# Alpha A
`,
			"docs/concepts/b.md": `---
id: alpha-b
title: Alpha B
type: concept
summary: Also covers alpha.
covers:
  - internal/alpha
related:
  - alpha-a
---
# Alpha B
`,
		})

		findings := overlapFindings(scan(t, root).Lint(overlapConfig(), docs.LintOptions{}))
		require.Len(t, findings, 1)
		assert.Equal(t, "docs/concepts/b.md", findings[0].Rel)
		assert.Equal(t, docs.SeverityWarn, findings[0].Severity)
		assert.Contains(t, findings[0].Message, "docs/concepts/a.md")
	})
}

func TestLintCoversOverlapCrossType(t *testing.T) {
	t.Parallel()
	const refDoc = `---
id: ref-alpha
title: Alpha Ref
type: reference
summary: Reference for alpha.
covers:
  - internal/alpha
---
# Alpha Ref
`
	const conceptUnlinked = `---
id: concept-alpha
title: Alpha Concept
type: concept
summary: Concept for alpha.
covers:
  - internal/alpha
---
# Alpha Concept
`
	const conceptLinked = `---
id: concept-alpha
title: Alpha Concept
type: concept
summary: Concept for alpha.
covers:
  - internal/alpha
related:
  - ref-alpha
---
# Alpha Concept
`

	t.Run("unlinked cross-type emits finding", func(t *testing.T) {
		t.Parallel()
		root := newProject(t, map[string]string{
			"internal/alpha/a.go":     "package alpha\n",
			"docs/concepts/alpha.md":  conceptUnlinked,
			"docs/reference/alpha.md": refDoc,
		})
		findings := overlapFindings(scan(t, root).Lint(overlapConfig(), docs.LintOptions{}))
		require.Len(t, findings, 1)
		assert.Equal(t, "docs/reference/alpha.md", findings[0].Rel)
		assert.Equal(t, docs.SeverityWarn, findings[0].Severity)
		assert.Contains(t, findings[0].Message, "related")
	})

	t.Run("earlier doc linking later doc stays silent", func(t *testing.T) {
		t.Parallel()
		root := newProject(t, map[string]string{
			"internal/alpha/a.go":     "package alpha\n",
			"docs/concepts/alpha.md":  conceptLinked,
			"docs/reference/alpha.md": refDoc,
		})
		findings := overlapFindings(scan(t, root).Lint(overlapConfig(), docs.LintOptions{}))
		assert.Empty(t, findings)
	})

	t.Run("later doc linking earlier doc stays silent", func(t *testing.T) {
		t.Parallel()
		const refLinked = `---
id: ref-alpha
title: Alpha Ref
type: reference
summary: Reference for alpha.
covers:
  - internal/alpha
related:
  - concept-alpha
---
# Alpha Ref
`
		root := newProject(t, map[string]string{
			"internal/alpha/a.go":     "package alpha\n",
			"docs/concepts/alpha.md":  conceptUnlinked,
			"docs/reference/alpha.md": refLinked,
		})
		findings := overlapFindings(scan(t, root).Lint(overlapConfig(), docs.LintOptions{}))
		assert.Empty(t, findings)
	})
}

func TestLintCoversOverlapDecisionExcluded(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"internal/alpha/a.go": "package alpha\n",
		"docs/concepts/alpha.md": `---
id: concept-alpha
title: Alpha Concept
type: concept
summary: Concept for alpha.
covers:
  - internal/alpha
---
# Alpha Concept
`,
		"docs/decisions/adr.md": `---
id: adr-1
title: Use Alpha
type: decision
summary: Use alpha.
covers:
  - internal/alpha
---
# Use Alpha
`,
	})
	findings := overlapFindings(scan(t, root).Lint(overlapConfig(), docs.LintOptions{}))
	assert.Empty(t, findings)
}

func TestLintCoversOverlapSeverities(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"internal/alpha/a.go": "package alpha\n",
		"docs/concepts/a.md": `---
id: a
title: A
type: concept
summary: One concept.
covers:
  - internal/alpha
---
# A
`,
		"docs/concepts/b.md": `---
id: b
title: B
type: concept
summary: Two concept.
covers:
  - internal/alpha
---
# B
`,
	})

	offCfg := overlapConfig()
	offCfg.Lint.CoversOverlap = "off"
	assert.Empty(t, overlapFindings(scan(t, root).Lint(offCfg, docs.LintOptions{})))

	errCfg := overlapConfig()
	errCfg.Lint.CoversOverlap = "error"
	findings := overlapFindings(scan(t, root).Lint(errCfg, docs.LintOptions{}))
	require.Len(t, findings, 1)
	assert.Equal(t, docs.SeverityError, findings[0].Severity)
}
