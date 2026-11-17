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

// impactFixture is a project where two living docs cover code, one doc covers
// nothing, and an ADR carries a covers entry it must never act on.
func impactFixture(t *testing.T) docs.Scan {
	t.Helper()
	cfg := testConfig()
	cfg.Types["decision"] = config.DocType{Dir: "decisions", RequiredSections: []string{"Context", "Decision"}}
	root := newProject(t, map[string]string{
		"internal/docs/lint.go":     "package docs\n",
		"internal/docs/names.go":    "package docs\n",
		"internal/docsx/other.go":   "package docsx\n",
		"internal/config/config.go": "package config\n",
		"docs/concepts/living-docs.md": `---
id: living-docs
title: Living docs
type: concept
summary: The docs.
covers: [internal/docs, internal/config/config.go]
---
# Living docs
`,
		"docs/reference/config.md": `---
id: config
title: Config
type: concept
summary: The config.
covers: [internal/config]
---
# Config
`,
		"docs/concepts/unmapped.md": `---
id: unmapped
title: Unmapped
type: concept
summary: Covers nothing.
---
# Unmapped
`,
		"docs/decisions/old-choice.md": `---
id: old-choice
title: Old choice
type: decision
summary: History.
covers: [internal/docs]
---
# Old choice

## Context

A choice.

## Decision

It stands.
`,
	})
	return scanWith(t, root, cfg)
}

func TestImpact(t *testing.T) {
	t.Parallel()
	scan := impactFixture(t)

	tests := []struct {
		name    string
		changed []string
		want    []docs.ImpactDoc
	}{
		{
			name:    "nothing changed",
			changed: nil,
			want:    nil,
		},
		{
			name:    "path under a covered dir",
			changed: []string{"internal/docs/lint.go"},
			want: []docs.ImpactDoc{{
				Rel:     "docs/concepts/living-docs.md",
				Entries: []string{"internal/docs"},
				Changed: []string{"internal/docs/lint.go"},
			}},
		},
		{
			name:    "covered file",
			changed: []string{"internal/config/config.go"},
			want: []docs.ImpactDoc{
				{
					Rel:     "docs/concepts/living-docs.md",
					Entries: []string{"internal/config/config.go"},
					Changed: []string{"internal/config/config.go"},
				},
				{
					Rel:     "docs/reference/config.md",
					Entries: []string{"internal/config"},
					Changed: []string{"internal/config/config.go"},
				},
			},
		},
		{
			name:    "entry itself",
			changed: []string{"internal/docs"},
			want: []docs.ImpactDoc{{
				Rel:     "docs/concepts/living-docs.md",
				Entries: []string{"internal/docs"},
				Changed: []string{"internal/docs"},
			}},
		},
		{
			name:    "deleted path under an entry",
			changed: []string{"internal/docs/gone.go"},
			want: []docs.ImpactDoc{{
				Rel:     "docs/concepts/living-docs.md",
				Entries: []string{"internal/docs"},
				Changed: []string{"internal/docs/gone.go"},
			}},
		},
		{
			name:    "shared prefix is a different tree",
			changed: []string{"internal/docsx/other.go"},
			want:    nil,
		},
		{
			name:    "the diff edited the doc",
			changed: []string{"docs/concepts/living-docs.md", "internal/docs/lint.go"},
			want:    nil,
		},
		{
			name:    "order does not depend on input order",
			changed: []string{"internal/docs/names.go", "internal/config/config.go"},
			want: []docs.ImpactDoc{
				{
					Rel:     "docs/concepts/living-docs.md",
					Entries: []string{"internal/docs", "internal/config/config.go"},
					Changed: []string{"internal/config/config.go", "internal/docs/names.go"},
				},
				{
					Rel:     "docs/reference/config.md",
					Entries: []string{"internal/config"},
					Changed: []string{"internal/config/config.go"},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, scan.Impact(tt.changed))
		})
	}
}

func TestImpactCleansEntries(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"internal/docs/lint.go": "package docs\n",
		"docs/concepts/living-docs.md": `---
id: living-docs
title: Living docs
type: concept
summary: The docs.
covers: ["internal//docs/", "internal/docs"]
---
# Living docs
`,
	})

	impact := scan(t, root).Impact([]string{"internal/docs/lint.go"})
	require.Len(t, impact, 1)
	assert.Equal(t, []string{"internal/docs"}, impact[0].Entries, "entries are cleaned and deduplicated")
	assert.Equal(t, []string{"internal/docs/lint.go"}, impact[0].Changed)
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
