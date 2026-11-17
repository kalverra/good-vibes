package docs_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
)

// coversFindings keeps only the covers rule, so a fixture's other findings do
// not hide what the test checks.
func coversFindings(findings []docs.Finding) []docs.Finding {
	var out []docs.Finding
	for _, finding := range findings {
		if finding.Rule == "covers" {
			out = append(out, finding)
		}
	}
	return out
}

func TestLoadCovers(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"internal/docs/lint.go": "package docs\n",
		"docs/concepts/living-docs.md": `---
id: living-docs
title: Living docs
type: concept
summary: The docs.
covers: [internal/docs, internal/docs/lint.go]
---
# Living docs
`,
	})

	doc, err := scan(t, root).Find("living-docs")
	require.NoError(t, err)
	assert.Equal(t, []string{"internal/docs", "internal/docs/lint.go"}, doc.Meta.Covers)
	assert.Empty(t, coversFindings(scan(t, root).Lint(testConfig(), docs.LintOptions{})))
}

func TestLintCoversPlainPaths(t *testing.T) {
	t.Parallel()
	const doc = `---
id: living-docs
title: Living docs
type: concept
summary: The docs.
covers:
  - internal/docs
  - internal/docs/
  - internal/docs/*.go
  - /abs
  - ../out
  - ""
  - internal/nope
---
# Living docs
`
	root := newProject(t, map[string]string{
		"internal/docs/lint.go":        "package docs\n",
		"docs/concepts/living-docs.md": doc,
	})

	findings := coversFindings(scan(t, root).Lint(testConfig(), docs.LintOptions{
		Changed: map[string]bool{"docs/concepts/living-docs.md": true},
	}))

	require.Len(t, findings, 6)
	for _, finding := range findings {
		assert.Equal(t, docs.SeverityError, finding.Severity)
	}
	assert.Contains(t, findings[0].Message, `"internal/docs" is listed twice`)
	assert.Contains(t, findings[1].Message, "not globs")
	assert.Contains(t, findings[2].Message, "not absolute")
	assert.Contains(t, findings[3].Message, "leaves the project")
	assert.Contains(t, findings[4].Message, "empty entry")
	assert.Contains(t, findings[5].Message, `"internal/nope" does not exist`)
}

func TestLintCoversMissingSeverity(t *testing.T) {
	t.Parallel()
	const doc = `---
id: living-docs
title: Living docs
type: concept
summary: The docs.
covers: [internal/gone]
---
# Living docs
`
	files := map[string]string{"docs/concepts/living-docs.md": doc}

	tests := []struct {
		name    string
		changed map[string]bool
		want    docs.Severity
	}{
		{name: "neither changed", changed: nil, want: docs.SeverityWarn},
		{
			name:    "doc changed",
			changed: map[string]bool{"docs/concepts/living-docs.md": true},
			want:    docs.SeverityError,
		},
		{
			name:    "entry changed",
			changed: map[string]bool{"internal/gone": true},
			want:    docs.SeverityError,
		},
		{
			name:    "path under entry changed",
			changed: map[string]bool{"internal/gone/lint.go": true},
			want:    docs.SeverityError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := newProject(t, files)
			findings := coversFindings(scan(t, root).Lint(testConfig(), docs.LintOptions{Changed: tt.changed}))
			require.Len(t, findings, 1)
			assert.Equal(t, tt.want, findings[0].Severity)
		})
	}
}

func TestLintCoversRejectsDecisionDoc(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Types["decision"] = config.DocType{Dir: "decisions", RequiredSections: []string{"Context", "Decision"}}
	root := newProject(t, map[string]string{
		"internal/docs/lint.go": "package docs\n",
		"docs/decisions/use-plain-paths.md": `---
id: use-plain-paths
title: Use plain paths
type: decision
summary: Covers holds plain paths.
covers: [internal/docs]
---
# Use plain paths

## Context

A choice.

## Decision

Use plain paths.
`,
	})

	findings := coversFindings(scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{}))
	require.Len(t, findings, 1)
	assert.Contains(t, findings[0].Message, "decision doc is history")
}

func TestLintCoversAbsent(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/concepts/living-docs.md": `---
id: living-docs
title: Living docs
type: concept
summary: The docs.
---
# Living docs
`,
	})

	assert.Empty(t, coversFindings(scan(t, root).Lint(testConfig(), docs.LintOptions{})))
}
