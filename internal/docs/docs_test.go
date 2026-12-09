package docs_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/markdown"
)

func testConfig() config.DocsConfig {
	return config.DocsConfig{
		Root: "docs",
		Lint: config.LintConfig{
			Existing:   "warn",
			Changed:    "error",
			SummaryMax: docs.DefaultSummaryMax,
		},
		Types: map[string]config.DocType{
			"concept": {Dir: "concepts"},
			"runbook": {
				Dir:              "runbooks",
				RequiredSections: []string{"Purpose", "Steps"},
			},
		},
	}
}

// decisionConfig adds the decision type, whose docs the summary fixer repairs.
func decisionConfig() config.DocsConfig {
	cfg := testConfig()
	cfg.Types["decision"] = config.DocType{
		Dir:              "decisions",
		RequiredSections: []string{"Context", "Goals and non-goals", "Decision"},
	}
	return cfg
}

const validDoc = `---
id: deploy-api
title: Deploy the API
type: runbook
summary: How to deploy the API safely.
tags: [deploy]
---

# Deploy the API

## Purpose

Ship it.

## Steps

1. Run it.
`

// newProject writes docs into a temp project and returns its root.
func newProject(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, content := range files {
		require.NoError(t, fsx.WriteFile(filepath.Join(root, rel), []byte(content)))
	}
	return root
}

// highLevelConfig adds an architecture doc at the project root and a glossary.
func highLevelConfig() config.DocsConfig {
	cfg := testConfig()
	cfg.HighLevel = map[string]config.HighLevelDoc{
		"architecture": {
			Path:             "ARCHITECTURE.md",
			RequiredSections: []string{"Overview"},
			DiagramSections:  []string{"Overview"},
			MaxProseLines:    2,
			Guard:            config.GuardFile,
		},
		"glossary": {
			Path:          "GLOSSARY.md",
			Guard:         config.GuardEntries,
			MaxEntryWords: 60,
		},
	}
	return cfg
}

// scanWith scans a project with a specific docs config.
func scanWith(t *testing.T, root string, cfg config.DocsConfig) docs.Scan {
	t.Helper()
	got, err := docs.NewTree(root, cfg).Scan()
	require.NoError(t, err)
	return got
}

const architectureDoc = `---
id: architecture
title: Architecture
type: architecture
summary: How the parts fit.
---

# Architecture

## Overview

` + "```mermaid\nflowchart LR\n  A --> B\n```" + `

One caption.
`

func scan(t *testing.T, root string) docs.Scan {
	t.Helper()
	got, err := docs.NewTree(root, testConfig()).Scan()
	require.NoError(t, err)
	return got
}

func TestScanAndFind(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/runbooks/deploy.md": validDoc,
		"docs/concepts/flow.md": `---
id: flow
title: The flow
type: concept
summary: How a change moves.
---
# The flow
`,
		"docs/notes.txt":         "ignored",
		"docs/broken/broken.md":  "# no front matter\n",
		"internal/cli/cli.go":    "package cli\n",
		"docs/.hidden/skipme.md": "# hidden\n",
	})

	got := scan(t, root)

	require.Len(t, got.Docs, 2)
	assert.Equal(t, "docs/concepts/flow.md", got.Docs[0].Rel)
	assert.Equal(t, "concepts/flow.md", got.Docs[0].DocsRel)
	assert.Equal(t, "docs/runbooks/deploy.md", got.Docs[1].Rel)
	require.Len(t, got.Broken, 1)
	assert.Equal(t, "docs/broken/broken.md", got.Broken[0].Rel)

	doc, err := got.Find("deploy-api")
	require.NoError(t, err)
	assert.Equal(t, "Deploy the API", doc.Meta.Title)

	_, err = got.Find("missing")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestFindRejectsDuplicateIDs(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/concepts/one.md": "---\nid: same\ntitle: One\ntype: concept\nsummary: One concept.\n---\n# One\n",
		"docs/concepts/two.md": "---\nid: same\ntitle: Two\ntype: concept\nsummary: Two concept.\n---\n# Two\n",
	})

	_, err := scan(t, root).Find("same")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "is used by")
}

func TestScanSkipsNestedReviewFiles(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/concepts/flow.md":          "---\nid: flow\ntitle: Flow\ntype: concept\nsummary: One concept.\n---\n# Flow\n",
		"docs/concepts/REVIEW.md":        "# Review\n",
		"docs/concepts/deeper/REVIEW.md": "# Review\n",
		"docs/concepts/review-notes.md":  "---\nid: notes\ntitle: Notes\ntype: concept\nsummary: Review notes.\n---\n# Notes\n",
	})

	got := scan(t, root)

	require.Len(t, got.Docs, 2)
	assert.Empty(t, got.Broken, "a nested REVIEW.md is skipped, not a broken doc")
	assert.Equal(t, "docs/concepts/flow.md", got.Docs[0].Rel)
	assert.Equal(t, "docs/concepts/review-notes.md", got.Docs[1].Rel)
}

func TestScanMissingRoot(t *testing.T) {
	t.Parallel()
	got, err := docs.NewTree(t.TempDir(), testConfig()).Scan()
	require.NoError(t, err)
	assert.Empty(t, got.Docs)
	assert.Empty(t, got.Broken)
}

func TestLoadReturnsNoFrontMatterSentinel(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "plain.md")
	require.NoError(t, fsx.WriteFile(path, []byte("# No header\n")))

	_, err := docs.Load(path)
	require.ErrorIs(t, err, docs.ErrNoFrontMatter)
	assert.NotContains(t, err.Error(), path)
}

func TestLoadReturnsMalformedFrontMatterSentinel(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "broken.md")
	require.NoError(t, fsx.WriteFile(path, []byte("---\ntitle: Broken\n\n# Broken\n")))

	_, err := docs.Load(path)
	require.ErrorIs(t, err, docs.ErrMalformedFrontMatter)
	require.NotErrorIs(t, err, docs.ErrNoFrontMatter)
	assert.NotContains(t, err.Error(), path)
}

func TestLintMalformedFrontMatterDoesNotSuggestAdopt(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/notes/broken.md": "---\ntitle: Broken\n\n# Broken\n",
	})

	findings := scan(t, root).Lint(testConfig(), docs.LintOptions{})
	require.Len(t, findings, 1)
	assert.Equal(t, "front-matter", findings[0].Rule)
	assert.Contains(t, findings[0].Message, "malformed front matter")
	assert.Empty(t, findings[0].Fix)
}

func TestLintNoFrontMatterFindingNamesAdopt(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{"docs/concepts/plain.md": "# No header\n"})

	findings := scan(t, root).Lint(testConfig(), docs.LintOptions{})
	require.Len(t, findings, 1)
	assert.Equal(t, "front-matter", findings[0].Rule)
	assert.Equal(t, "no YAML front matter", findings[0].Message)
	assert.NotContains(t, findings[0].Message, root)
	assert.Equal(t, "good-vibes docs adopt", findings[0].Fix)
}

func TestLintRules(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		files   map[string]string
		rule    string
		message string
	}{
		{
			name: "missing summary",
			files: map[string]string{"docs/concepts/flow.md": `---
id: flow
title: The flow
type: concept
---
# The flow
`},
			rule:    "front-matter",
			message: "missing summary",
		},
		{
			name: "unknown type",
			files: map[string]string{"docs/concepts/flow.md": `---
id: flow
title: The flow
type: widget
summary: A flow.
---
# The flow
`},
			rule:    "type",
			message: `type "widget" is not configured`,
		},
		{
			name: "missing section",
			files: map[string]string{"docs/runbooks/deploy.md": `---
id: deploy
title: Deploy
type: runbook
summary: Deploy it.
---
# Deploy

## Purpose

Ship it.
`},
			rule:    "section",
			message: `missing "## Steps" section`,
		},
		{
			name: "retired key",
			files: map[string]string{"docs/concepts/flow.md": `---
id: flow
title: The flow
type: concept
summary: A flow.
sources: ["internal/cli/*.go"]
---
# The flow
`},
			rule:    "front-matter",
			message: "sources",
		},
		{
			name: "unknown budget key",
			files: map[string]string{"docs/concepts/flow.md": `---
id: flow
title: The flow
type: concept
summary: A flow.
budget:
  max_line: 300
  reason: A typo in the key.
---
# The flow
`},
			rule:    "front-matter",
			message: "max_line",
		},
		{
			name: "missing related doc",
			files: map[string]string{"docs/concepts/flow.md": `---
id: flow
title: The flow
type: concept
summary: A flow.
related: [missing]
---
# The flow
`},
			rule:    "related",
			message: `related doc "missing" does not exist`,
		},
		{
			name: "wrong folder for type",
			files: map[string]string{"docs/reference/flow.md": `---
id: flow
title: The flow
type: concept
summary: A flow.
---
# The flow
`},
			rule:    "type",
			message: `type "concept" belongs under docs/concepts/`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := newProject(t, tt.files)
			findings := scan(t, root).Lint(testConfig(), docs.LintOptions{
				Changed: map[string]bool{docsPath(tt.files): true},
			})
			require.NotEmpty(t, findings)
			assert.Equal(t, tt.rule, findings[0].Rule)
			assert.Contains(t, findings[0].Message, tt.message)
		})
	}
}

func TestLintSummary(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		summary string
		message string
	}{
		{
			name:    "code fence",
			summary: `"` + "```mermaid" + `"`,
			message: "summary holds a code fence",
		},
		{
			name:    "block scalar",
			summary: "|\n  One line.\n  Two lines.",
			message: "summary spans more than one line",
		},
		{
			name:    "over the cap",
			summary: `"` + strings.Repeat("a", 241) + `"`,
			message: "summary is 241 characters, max 240",
		},
		{
			name:    "at the cap",
			summary: `"` + strings.Repeat("a", 240) + `"`,
		},
		{
			name:    "trailing colon",
			summary: `"The ADRs need provenance:"`,
			message: "summary ends with a colon",
		},
		{
			name:    "numbered list marker",
			summary: `"The ADRs need provenance: 1."`,
			message: "summary ends with a list marker",
		},
		{
			name:    "lettered list marker",
			summary: `"Pick one: a."`,
			message: "summary ends with a list marker",
		},
		{
			name:    "number at the end of a sentence",
			summary: `"Cap retries at 3."`,
		},
		{
			name:    "lettered label in a sentence",
			summary: `"Plan B. Next."`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := newProject(t, map[string]string{
				"docs/concepts/flow.md": "---\nid: flow\ntitle: The flow\ntype: concept\nsummary: " +
					tt.summary + "\n---\n# The flow\n",
			})
			findings := scan(t, root).Lint(testConfig(), docs.LintOptions{
				Changed: map[string]bool{"docs/concepts/flow.md": true},
			})
			if tt.message == "" {
				assert.Empty(t, findings)
				return
			}
			require.Len(t, findings, 1)
			assert.Equal(t, "summary", findings[0].Rule)
			assert.Contains(t, findings[0].Message, tt.message)
		})
	}
}

func TestLintSummaryCapOff(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/concepts/flow.md": "---\nid: flow\ntitle: The flow\ntype: concept\nsummary: \"" +
			strings.Repeat("a", 241) + "\"\n---\n# The flow\n",
	})
	cfg := testConfig()
	cfg.Lint.SummaryMax = 0
	findings := scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{
		Changed: map[string]bool{"docs/concepts/flow.md": true},
	})
	assert.Empty(t, findings)
}

func TestLintSummaryShort(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		summary string
		min     int
		want    bool
	}{
		{name: "under the floor", summary: strings.Repeat("a", 39), min: 40, want: true},
		{name: "at the floor", summary: strings.Repeat("a", 40), min: 40, want: false},
		{name: "over the floor", summary: strings.Repeat("a", 41), min: 40, want: false},
		{name: "turned off", summary: strings.Repeat("a", 39), min: 0, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := newProject(t, map[string]string{
				"docs/concepts/flow.md": "---\nid: flow\ntitle: The flow\ntype: concept\nsummary: \"" +
					tt.summary + "\"\n---\n# The flow\n",
			})
			cfg := testConfig()
			cfg.Lint.SummaryMin = tt.min
			findings := scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{
				Changed: map[string]bool{"docs/concepts/flow.md": true},
			})
			if !tt.want {
				assert.Empty(t, findings)
				return
			}
			require.Len(t, findings, 1)
			assert.Equal(t, "summary-short", findings[0].Rule)
			assert.Equal(t, docs.SeverityWarn, findings[0].Severity)
			assert.Contains(t, findings[0].Message, "shorter than 40")
		})
	}
}

func TestLintBudgets(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		docType config.DocType
		body    string
		rule    string
		message string
	}{
		{
			name:    "lines over the cap",
			docType: config.DocType{Dir: "concepts", MaxLines: 2},
			body:    "# T\n\nOne.\n",
			rule:    "budget-lines",
			message: "3 lines, max 2 for concept docs",
		},
		{
			name:    "lines at the cap",
			docType: config.DocType{Dir: "concepts", MaxLines: 3},
			body:    "# T\n\nOne.\n",
		},
		{
			name:    "generated region body does not count",
			docType: config.DocType{Dir: "concepts", MaxLines: 3},
			body: "# T\n<!-- good-vibes:generated demo -->\n`a`\n`b`\n`c`\n" +
				"<!-- good-vibes:end demo -->\n",
		},
		{
			name:    "spans over the cap",
			docType: config.DocType{Dir: "concepts", MaxSpansPer100Lines: 60},
			body:    "# T\n\n" + strings.Repeat("`x` ", 61) + "\n",
			rule:    "budget-spans",
			message: "61 code spans per 100 lines, max 60 for concept docs",
		},
		{
			name:    "spans at the cap",
			docType: config.DocType{Dir: "concepts", MaxSpansPer100Lines: 60},
			body:    "# T\n\n" + strings.Repeat("`x` ", 60) + "\n",
		},
		{
			name:    "fence language not allowed",
			docType: config.DocType{Dir: "concepts", AllowedFences: []string{"mermaid"}},
			body:    "# T\n\n```toml\nx = 1\n```\n",
			rule:    "budget-fences",
			message: `line 10: fence language "toml" is not allowed in concept docs (allowed: mermaid)`,
		},
		{
			name:    "bare fence counts as text",
			docType: config.DocType{Dir: "concepts", AllowedFences: []string{"mermaid"}},
			body:    "# T\n\n```\nx\n```\n",
			rule:    "budget-fences",
			message: `fence language "text" is not allowed`,
		},
		{
			name:    "fence language ignores case",
			docType: config.DocType{Dir: "concepts", AllowedFences: []string{"mermaid"}},
			body:    "# T\n\n```Mermaid\ngraph TD\n```\n",
		},
		{
			name:    "generated fence is skipped",
			docType: config.DocType{Dir: "concepts", AllowedFences: []string{"mermaid"}},
			body: "# T\n<!-- good-vibes:generated demo -->\n```go\nfunc main() {}\n```\n" +
				"<!-- good-vibes:end demo -->\n",
		},
		{
			name:    "no budgets",
			docType: config.DocType{Dir: "concepts"},
			body:    "# T\n\n```toml\nx = 1\n```\n" + strings.Repeat("`x` ", 100),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := newProject(t, map[string]string{
				"docs/concepts/flow.md": "---\nid: flow\ntitle: The flow\ntype: concept\nsummary: A flow.\n---\n\n" +
					tt.body,
			})
			cfg := testConfig()
			cfg.Types["concept"] = tt.docType
			findings := scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{
				Changed: map[string]bool{"docs/concepts/flow.md": true},
			})
			if tt.rule == "" {
				assert.Empty(t, findings)
				return
			}
			require.Len(t, findings, 1)
			assert.Equal(t, tt.rule, findings[0].Rule)
			assert.Contains(t, findings[0].Message, tt.message)
		})
	}
}

func TestLintDiagrams(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		docType  config.DocType
		body     string
		rule     string
		message  string
		findings int
	}{
		{
			name:     "missing diagram section",
			docType:  config.DocType{Dir: "concepts", DiagramSections: []string{"Overview"}},
			body:     "# T\n",
			rule:     "section",
			message:  `missing "## Overview" section`,
			findings: 1,
		},
		{
			name: "required diagram section is reported once",
			docType: config.DocType{
				Dir:              "concepts",
				RequiredSections: []string{"Overview"},
				DiagramSections:  []string{"Overview"},
			},
			body:     "# T\n",
			rule:     "section",
			message:  `missing "## Overview" section`,
			findings: 1,
		},
		{
			name:     "section without a mermaid fence",
			docType:  config.DocType{Dir: "concepts", DiagramSections: []string{"Overview"}},
			body:     "# T\n\n## Overview\n\n```text\nno picture\n```\n",
			rule:     "diagram",
			message:  `section "Overview" has no mermaid diagram`,
			findings: 1,
		},
		{
			name:     "mermaid fence satisfies the section",
			docType:  config.DocType{Dir: "concepts", DiagramSections: []string{"Overview"}},
			body:     "# T\n\n## Overview\n\n```mermaid\nflowchart LR\n  A --> B\n```\n",
			findings: 0,
		},
		{
			name:     "no diagram sections requires none",
			docType:  config.DocType{Dir: "concepts"},
			body:     "# T\n\n## Overview\n\n```text\nno picture\n```\n",
			findings: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := newProject(t, map[string]string{
				"docs/concepts/flow.md": "---\nid: flow\ntitle: The flow\ntype: concept\nsummary: A flow.\n---\n\n" +
					tt.body,
			})
			cfg := testConfig()
			cfg.Types["concept"] = tt.docType
			findings := scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{
				Changed: map[string]bool{"docs/concepts/flow.md": true},
			})
			require.Len(t, findings, tt.findings)
			if tt.findings == 0 {
				return
			}
			assert.Equal(t, tt.rule, findings[0].Rule)
			assert.Contains(t, findings[0].Message, tt.message)
		})
	}
}

func TestLintBudgetOverride(t *testing.T) {
	t.Parallel()
	spanBody := "# T\n\n" + strings.Repeat("`x` ", 61) + "\n"
	tests := []struct {
		name    string
		docType config.DocType
		budget  string
		body    string
		rules   []string
		message string
	}{
		{
			name:    "override lifts the line cap",
			docType: config.DocType{Dir: "concepts", MaxLines: 2},
			budget:  "  max_lines: 4\n  reason: Four lines carry one idea.\n",
			body:    "# T\n\nOne.\nTwo.\n",
		},
		{
			name:    "override zero lifts the cap",
			docType: config.DocType{Dir: "concepts", MaxLines: 2},
			budget:  "  max_lines: 0\n  reason: A long appendix that is all prose.\n",
			body:    "# T\n\nOne.\nTwo.\n",
		},
		{
			name:    "override needs a reason",
			docType: config.DocType{Dir: "concepts", MaxLines: 2},
			budget:  "  max_lines: 4\n",
			body:    "# T\n\nOne.\nTwo.\n",
			rules:   []string{"budget-override"},
			message: "needs a reason",
		},
		{
			name:    "stale override",
			docType: config.DocType{Dir: "concepts", MaxLines: 5},
			budget:  "  max_lines: 10\n  reason: Room for a longer retelling.\n",
			body:    "# T\n\nOne.\n",
			rules:   []string{"budget-override"},
			message: "remove the override",
		},
		{
			name:    "override on an unbudgeted type is stale",
			docType: config.DocType{Dir: "concepts"},
			budget:  "  max_lines: 500\n  reason: Room to grow.\n",
			body:    "# T\n\nOne.\n",
			rules:   []string{"budget-override"},
			message: "fits its type budget",
		},
		{
			name:    "override raises the span cap",
			docType: config.DocType{Dir: "concepts", MaxSpansPer100Lines: 60},
			budget:  "  max_spans_per_100_lines: 70\n  reason: This doc names many flags.\n",
			body:    spanBody,
		},
		{
			name:    "override that is still too low fails",
			docType: config.DocType{Dir: "concepts", MaxLines: 2},
			budget:  "  max_lines: 3\n  reason: One more line.\n",
			body:    "# T\n\nOne.\nTwo.\n",
			rules:   []string{"budget-lines"},
			message: "4 lines, max 3 for concept docs",
		},
		{
			name:    "extra fence language is allowed",
			docType: config.DocType{Dir: "concepts", AllowedFences: []string{"mermaid"}},
			budget:  "  extra_fences: [toml]\n  reason: The knobs need one sample table.\n",
			body:    "# T\n\n```toml\nx = 1\n```\n",
		},
		{
			name:    "extra fence language leaves the rest checked",
			docType: config.DocType{Dir: "concepts", AllowedFences: []string{"mermaid"}},
			budget:  "  extra_fences: [toml]\n  reason: The knobs need one sample table.\n",
			body:    "# T\n\n```go\nfunc main() {}\n```\n",
			rules:   []string{"budget-fences"},
			message: `fence language "go" is not allowed in concept docs (allowed: mermaid, toml)`,
		},
		{
			name:    "extra fences do not restrict an unlimited type",
			docType: config.DocType{Dir: "concepts", MaxLines: 3},
			budget:  "  max_lines: 6\n  extra_fences: [toml]\n  reason: The knobs need one sample table.\n",
			body:    "# T\n\nOne.\n```go\nfunc main() {}\n```\n",
		},
		{
			name:    "negative cap fails the override",
			docType: config.DocType{Dir: "concepts", MaxLines: 2},
			budget:  "  max_lines: -1\n  reason: A typo.\n",
			body:    "# T\n\nOne.\nTwo.\n",
			rules:   []string{"budget-override"},
			message: "must not be negative",
		},
		{
			name:    "blank fence language fails the override",
			docType: config.DocType{Dir: "concepts", AllowedFences: []string{"mermaid"}},
			budget:  "  extra_fences: [\"\"]\n  reason: The knobs need one sample table.\n",
			body:    "# T\n\n```toml\nx = 1\n```\n",
			rules:   []string{"budget-override"},
			message: "blank language",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			header := "---\nid: flow\ntitle: The flow\ntype: concept\nsummary: A flow.\n"
			if tt.budget != "" {
				header += "budget:\n" + tt.budget
			}
			header += "---\n\n"
			root := newProject(t, map[string]string{
				"docs/concepts/flow.md": header + tt.body,
			})
			cfg := testConfig()
			cfg.Types["concept"] = tt.docType
			findings := scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{
				Changed: map[string]bool{"docs/concepts/flow.md": true},
			})
			if len(tt.rules) == 0 {
				assert.Empty(t, findings)
				return
			}
			require.Len(t, findings, len(tt.rules))
			for i, rule := range tt.rules {
				assert.Equal(t, rule, findings[i].Rule)
			}
			assert.Contains(t, findings[0].Message, tt.message)
		})
	}
}

func TestLoadGenerated(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/concepts/flow.md": `---
id: flow
title: The flow
type: concept
summary: A generated flow.
generated: true
---
# The flow
`,
	})

	doc, err := scan(t, root).Find("flow")
	require.NoError(t, err)
	assert.True(t, doc.Meta.Generated)
}

func TestLintGeneratedProse(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		want bool
	}{
		{
			name: "title and regions only",
			body: "# The flow\n\n<!-- good-vibes:generated flow -->\n## Steps\n\nOne.\n<!-- good-vibes:end flow -->\n",
		},
		{
			name: "hand-written paragraph",
			body: "# The flow\n\nSome prose.\n\n<!-- good-vibes:generated flow -->\nOne.\n<!-- good-vibes:end flow -->\n",
			want: true,
		},
		{
			name: "heading outside a region",
			body: "# The flow\n\n<!-- good-vibes:generated flow -->\nOne.\n<!-- good-vibes:end flow -->\n\n## Extra\n",
			want: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := newProject(t, map[string]string{
				"docs/concepts/flow.md": "---\nid: flow\ntitle: The flow\ntype: concept\nsummary: A generated flow.\ngenerated: true\n---\n" + tt.body,
			})
			cfg := testConfig()
			findings := scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{
				Changed: map[string]bool{"docs/concepts/flow.md": true},
			})
			var generated []docs.Finding
			for _, finding := range findings {
				if finding.Rule == "generated-prose" {
					generated = append(generated, finding)
				}
			}
			if !tt.want {
				assert.Empty(t, generated)
				return
			}
			require.Len(t, generated, 1)
			assert.Contains(t, generated[0].Message, "outside a generated region")
		})
	}
}

func TestLintGeneratedSkipsBudget(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Types["concept"] = config.DocType{
		Dir:                 "concepts",
		MaxLines:            1,
		MaxSpansPer100Lines: 1,
		AllowedFences:       []string{"mermaid"},
	}
	root := newProject(t, map[string]string{
		"docs/concepts/flow.md": `---
id: flow
title: The flow
type: concept
summary: A generated flow.
generated: true
budget:
  max_lines: 100
  reason: The generator needs room for every step.
---
# The flow

<!-- good-vibes:generated flow -->
## Steps

` + "`one` `two` `three`" + `

` + "```go\nfunc main() {}\n```" + `
<!-- good-vibes:end flow -->
`,
	})
	findings := scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{
		Changed: map[string]bool{"docs/concepts/flow.md": true},
	})
	assert.Empty(t, findings, "a generated doc skips budgets and their override")
}

func TestLoadBudgetOverride(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/concepts/flow.md": `---
id: flow
title: The flow
type: concept
summary: A flow.
budget:
  max_lines: 1150
  max_spans_per_100_lines: 70
  extra_fences: [toml, sh]
  reason: The run loop has many knobs and no reference doc yet.
---
# The flow
`,
	})

	doc, err := scan(t, root).Find("flow")
	require.NoError(t, err)
	require.NotNil(t, doc.Meta.Budget)
	assert.Equal(t, 1150, *doc.Meta.Budget.MaxLines)
	assert.Equal(t, 70, *doc.Meta.Budget.MaxSpansPer100Lines)
	assert.Equal(t, []string{"toml", "sh"}, doc.Meta.Budget.ExtraFences)
	assert.NotEmpty(t, doc.Meta.Budget.Reason)
}

// docsPath returns the single docs path in a fixture.
func docsPath(files map[string]string) string {
	for path := range files {
		return path
	}
	return ""
}

func TestLintNamePaths(t *testing.T) {
	t.Parallel()
	doc := `---
id: check-paths
title: Check paths
type: concept
summary: Paths in code spans must exist.
---
# Check paths

Existing spans: ` + "`internal/cli/cli.go`" + `, ` + "`notes.md`" + `, and ` + "`internal/cli/cli.go:42`" + `.
Anchors: ` + "`docs/reference/config.txt#keys`" + ` and ` + "`../reference/config.txt`" + `.

Skipped spans: ` + "`owner/repo`" + `, ` + "`llms.txt`" + `, ` + "`changes/<slug>/design.md`" + `,
` + "`https://x/y`" + `, ` + "`~/.config/x`" + `, ` + "`changes/rate-limit-api/proposal.md`" + `, and
` + "`.good-vibes/runs/x`" + `.

A missing path is a finding: ` + "`internal/nope.go`" + `.

<!-- a missing ` + "`commented/nope.go`" + ` is not a span -->

<!-- good-vibes:generated demo -->
` + "`generated/nope.go`" + `
<!-- good-vibes:end demo -->
`
	root := newProject(t, map[string]string{
		"internal/cli/cli.go":          "package cli\n",
		"notes.md":                     "# Notes\n",
		"docs/reference/config.txt":    "key = true\n",
		"changes/keep.txt":             "x\n",
		".good-vibes/keep.txt":         "x\n",
		"docs/concepts/check-paths.md": doc,
	})

	cfg := testConfig()
	cfg.Lint.RootDocs = "off"
	findings := scan(t, root).Lint(cfg, docs.LintOptions{
		Changed: map[string]bool{"docs/concepts/check-paths.md": true},
	})

	require.Len(t, findings, 1)
	assert.Equal(t, "names-path", findings[0].Rule)
	assert.Equal(t, docs.SeverityError, findings[0].Severity)
	assert.Contains(t, findings[0].Message, `path "internal/nope.go" does not exist`)
	assert.Contains(t, findings[0].Message, "line ")
}

func TestNameRulesUseFileLines(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Names.Vocab = map[string]config.Vocab{
		"flags": {
			Pattern: `^(--[a-z][a-z0-9-]*)`,
			List:    []string{"printf", "%s\n", "--all"},
		},
	}
	doc := `---
id: file-lines
title: File lines
type: concept
summary: Findings name the line an editor opens.
---

# File lines

A missing path: ` + "`internal/nope.go`" + `.

An unknown flag: ` + "`--nope`" + `.
`
	root := newProject(t, map[string]string{
		"internal/keep.txt":           "x\n",
		"docs/concepts/file-lines.md": doc,
	})
	changed := map[string]bool{"docs/concepts/file-lines.md": true}
	scanned := scanWith(t, root, cfg)

	require.Len(t, scanned.Docs, 1)
	assert.Equal(t, 8, scanned.Docs[0].BodyLine, "the body starts after the front matter and its blank line")

	paths := scanned.Lint(cfg, docs.LintOptions{Changed: changed})
	require.Len(t, paths, 1)
	assert.Equal(t, "names-path", paths[0].Rule)
	assert.Contains(t, paths[0].Message, "line 10: path \"internal/nope.go\" does not exist")

	vocab := scanned.LintVocab(t.Context(), cfg, docs.LintOptions{Changed: changed})
	require.Len(t, vocab, 1)
	assert.Equal(t, "names-flags", vocab[0].Rule)
	assert.Contains(t, vocab[0].Message, "line 12: name \"--nope\" is not in the flags vocabulary")
}

func TestLintFenceMarkers(t *testing.T) {
	t.Parallel()
	doc := `---
id: fence-markers
title: Fence markers
type: concept
summary: Fence markers need a reason and a fence.
---

# Fence markers

<!-- good-vibes:unchecked -->

` + "```toml\n[tools]\n```" + `

<!-- good-vibes:unchecked stray, no fence -->

Prose.

<!-- good-vibes:unchecked a mise file, not good-vibes config -->

` + "```toml\n[tools]\n```" + `
`
	root := newProject(t, map[string]string{"docs/concepts/fence-markers.md": doc})

	findings := scan(t, root).Lint(testConfig(), docs.LintOptions{
		Changed: map[string]bool{"docs/concepts/fence-markers.md": true},
	})
	require.Len(t, findings, 2)
	assert.Equal(t, "fence-marker", findings[0].Rule)
	assert.Equal(t, docs.SeverityError, findings[0].Severity)
	assert.Contains(t, findings[0].Message, "line 10: good-vibes:unchecked marker has no reason")
	assert.Equal(t, "fence-marker", findings[1].Rule)
	assert.Equal(t, docs.SeverityError, findings[1].Severity)
	assert.Contains(t, findings[1].Message, "line 16: good-vibes:unchecked marker has no fence below it")

	untouched := scan(t, root).Lint(testConfig(), docs.LintOptions{})
	require.Len(t, untouched, 2)
	assert.Equal(t, docs.SeverityWarn, untouched[0].Severity)
}

func TestLintFenceMarkerValid(t *testing.T) {
	t.Parallel()
	doc := `---
id: fence-marker-valid
title: Fence marker valid
type: concept
summary: A marker with a reason above a fence passes.
---

# Fence marker valid

<!-- good-vibes:unchecked a mise file, not good-vibes config -->

` + "```toml\n[tools]\n```" + `
`
	root := newProject(t, map[string]string{"docs/concepts/fence-marker-valid.md": doc})

	assert.Empty(t, scan(t, root).Lint(testConfig(), docs.LintOptions{
		Changed: map[string]bool{"docs/concepts/fence-marker-valid.md": true},
	}))
}

func TestLintNamePathsIgnoreAndExclude(t *testing.T) {
	t.Parallel()
	ignored := `---
id: ignored
title: Ignored
type: concept
summary: A doc the name rules skip.
---
# Ignored

A missing path: ` + "`internal/nope.go`" + `.
`
	history := `---
id: history
title: History
type: concept
summary: An old doc the name rules skip.
---
# History

A missing path: ` + "`internal/nope.go`" + `.
`
	cfg := testConfig()
	cfg.Names.PathIgnore = []string{"example/**", "work/items/**"}
	cfg.Names.Exclude = []string{"docs/concepts/history/**", "docs/concepts/ignored.md"}
	root := newProject(t, map[string]string{
		"internal/keep.txt":            "x\n",
		"example/keep.txt":             "x\n",
		"work/keep.txt":                "x\n",
		"docs/concepts/ignored.md":     ignored,
		"docs/concepts/history/old.md": history,
		"docs/concepts/ignored-path.md": `---
id: ignored-path
title: Ignored path
type: concept
summary: The path rule skips this path.
---
# Ignored path

A run-time path: ` + "`example/scratch/proposal.md`" + ` and ` + "`work/items/one/proposal.md`" + `.
`,
	})

	findings := scan(t, root).Lint(cfg, docs.LintOptions{
		ChangeDir: "work/items",
		Changed: map[string]bool{
			"docs/concepts/ignored.md":     true,
			"docs/concepts/history/old.md": true,
		},
	})

	assert.Empty(t, findings)
}

func TestLintNamePathsSeverityFollowsChangeSet(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"internal/keep.txt": "x\n",
		"docs/concepts/missing.md": `---
id: missing
title: Missing
type: concept
summary: A missing path.
---
# Missing

See ` + "`internal/nope.go`" + `.
`,
	})

	unchanged := scan(t, root).Lint(testConfig(), docs.LintOptions{})
	require.Len(t, unchanged, 1)
	assert.Equal(t, "names-path", unchanged[0].Rule)
	assert.Equal(t, docs.SeverityWarn, unchanged[0].Severity)

	changed := scan(t, root).Lint(testConfig(), docs.LintOptions{
		Changed: map[string]bool{"docs/concepts/missing.md": true},
	})
	require.Len(t, changed, 1)
	assert.Equal(t, docs.SeverityError, changed[0].Severity)
}

func TestLintVocabFindsMissingNames(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Names.Vocab = map[string]config.Vocab{
		"flags": {
			Pattern: `^(--[a-z][a-z0-9-]*)`,
			List:    []string{"printf", "%s\n", "--all", "--force"},
			Timeout: "5s",
		},
		"commands": {
			Pattern: `^good-vibes ([a-z][a-z -]*)`,
			List:    []string{"printf", "%s\n", "docs lint", "docs", "init"},
			Match:   config.VocabMatchPrefix,
		},
		"config-keys": {
			Pattern: `^((?:change|docs|tickets)\.[a-z0-9_.<>-]+)`,
			List:    []string{"printf", "%s\n", "docs.root", "tickets.<system>.fetch"},
		},
	}
	doc := `---
id: vocab
title: Vocab
type: concept
summary: A doc checked against vocabularies.
---
# Vocab

` + "`--all`" + ` and ` + "`--force`" + ` are known; ` + "`--nope`" + ` is not.

` + "`good-vibes docs lint --all`" + ` is known; ` + "`good-vibes does nope`" + ` is not.

` + "`docs.root`" + ` and ` + "`tickets.jira.fetch`" + ` are known; ` + "`docs.missing`" + ` is not.

` + "```sh\n`--fenced-nope`\n```" + `

<!-- a comment with ` + "`--commented-nope`" + ` is not a span -->

<!-- good-vibes:generated demo -->
` + "`--generated-nope`" + `
<!-- good-vibes:end demo -->
`
	root := newProject(t, map[string]string{
		"docs/concepts/vocab.md": doc,
	})

	findings := scanWith(t, root, cfg).LintVocab(t.Context(), cfg, docs.LintOptions{
		Changed: map[string]bool{"docs/concepts/vocab.md": true},
	})

	require.Len(t, findings, 3)
	assert.Equal(t, "names-flags", findings[0].Rule)
	assert.Contains(t, findings[0].Message, `name "--nope" is not in the flags vocabulary`)
	assert.Equal(t, "names-commands", findings[1].Rule)
	assert.Contains(t, findings[1].Message, `name "does nope" is not in the commands vocabulary`)
	assert.Equal(t, "names-config-keys", findings[2].Rule)
	assert.Contains(t, findings[2].Message, `name "docs.missing" is not in the config-keys vocabulary`)
	for _, finding := range findings {
		assert.Equal(t, docs.SeverityError, finding.Severity)
		assert.Contains(t, finding.Message, "line ")
	}
}

func TestLintVocabFirstPatternWins(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Names.Vocab = map[string]config.Vocab{
		"alpha": {
			Pattern: `^(--[a-z-]+)`,
			List:    []string{"printf", "%s\n", "--all"},
		},
		"beta": {
			Pattern: `^(--[a-z-]+)`,
			List:    []string{"printf", "%s\n", "--shared"},
		},
	}
	doc := `---
id: order
title: Order
type: concept
summary: Two patterns that overlap.
---
# Order

` + "`--shared`" + ` belongs to alpha, the first pattern in name order.
`
	root := newProject(t, map[string]string{"docs/concepts/order.md": doc})

	findings := scanWith(t, root, cfg).LintVocab(t.Context(), cfg, docs.LintOptions{
		Changed: map[string]bool{"docs/concepts/order.md": true},
	})

	require.Len(t, findings, 1, "the first matching vocabulary owns the span")
	assert.Equal(t, "names-alpha", findings[0].Rule)
}

func TestLintVocabListFailureIsOneFinding(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Names.Vocab = map[string]config.Vocab{
		"flags": {
			Pattern: `^(--[a-z][a-z0-9-]*)`,
			List:    []string{"sh", "-c", "echo broken-list >&2; exit 1"},
		},
	}
	doc := `---
id: broken
title: Broken
type: concept
summary: The vocabulary cannot answer.
---
# Broken

` + "`--one`" + ` and ` + "`--two`" + ` would both be checked.
`
	root := newProject(t, map[string]string{"docs/concepts/broken.md": doc})

	findings := scanWith(t, root, cfg).LintVocab(t.Context(), cfg, docs.LintOptions{
		Changed: map[string]bool{"docs/concepts/broken.md": true},
	})

	require.Len(t, findings, 1, "a failed list command is one finding, not one per span")
	assert.Equal(t, "names-flags", findings[0].Rule)
	assert.Equal(t, docs.SeverityError, findings[0].Severity)
	assert.Equal(t, filepath.Join(root, config.ProjectFile), findings[0].Path)
	assert.Contains(t, findings[0].Message, "list command failed")
	assert.Contains(t, findings[0].Message, "broken-list")
}

func TestLintVocabTimeoutIsOneFinding(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Names.Vocab = map[string]config.Vocab{
		"flags": {
			Pattern: `^(--[a-z][a-z0-9-]*)`,
			List:    []string{"sh", "-c", "sleep 5"},
			Timeout: "50ms",
		},
	}
	doc := `---
id: slow
title: Slow
type: concept
summary: The list command never answers.
---
# Slow

` + "`--one`" + ` is a span.
`
	root := newProject(t, map[string]string{"docs/concepts/slow.md": doc})

	findings := scanWith(t, root, cfg).LintVocab(t.Context(), cfg, docs.LintOptions{
		Changed: map[string]bool{"docs/concepts/slow.md": true},
	})

	require.Len(t, findings, 1)
	assert.Contains(t, findings[0].Message, "timed out after 50ms")
}

func TestLintVocabRespectsExcludeAndLintLevels(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Names.Exclude = []string{"docs/concepts/history.md"}
	cfg.Names.Vocab = map[string]config.Vocab{
		"flags": {
			Pattern: `^(--[a-z][a-z0-9-]*)`,
			List:    []string{"printf", "%s\n", "--all"},
		},
	}
	doc := `---
id: sparse
title: Sparse
type: concept
summary: A doc with one stale name.
---
# Sparse

` + "`--nope`" + ` is stale.
`
	history := strings.Replace(doc, "id: sparse", "id: history", 1)
	root := newProject(t, map[string]string{
		"docs/concepts/sparse.md":  doc,
		"docs/concepts/history.md": history,
	})

	untouched := scanWith(t, root, cfg).LintVocab(t.Context(), cfg, docs.LintOptions{})
	require.Len(t, untouched, 1, "the excluded doc is skipped")
	assert.Equal(t, "docs/concepts/sparse.md", untouched[0].Rel)
	assert.Equal(t, docs.SeverityWarn, untouched[0].Severity)

	cfg.Lint.Existing = "off"
	off := scanWith(t, root, cfg).LintVocab(t.Context(), cfg, docs.LintOptions{})
	assert.Empty(t, off)
}

func TestLintHandTables(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Names.Vocab = map[string]config.Vocab{
		"flags": {
			Pattern: `^(--[a-z][a-z0-9-]*)`,
			List:    []string{"printf", "%s\n", "--all"},
		},
		"commands": {
			Pattern: `^good-vibes ([a-z][a-z -]*)`,
			List:    []string{"printf", "%s\n", "docs lint"},
			Match:   config.VocabMatchPrefix,
		},
		"config-keys": {
			Pattern: `^((?:docs|change)\.[a-z0-9_.<>*-]+)`,
			List:    []string{"printf", "%s\n", "docs.root"},
			Match:   config.VocabMatchPrefix,
		},
	}
	path := "docs/concepts/hand-table.md"
	tests := []struct {
		name    string
		rows    []string
		exclude []string
		message string
	}{
		{
			name:    "three names fail",
			rows:    []string{"`docs.root`", "`docs.nav`", "`docs.lint.changed`"},
			message: "line 10: table lists 3 config-keys names by hand; make it a generated region",
		},
		{
			name:    "four names fail",
			rows:    []string{"`docs.root`", "`docs.nav`", "`docs.lint.changed`", "`docs.lint.existing`"},
			message: "table lists 4 config-keys names by hand",
		},
		{
			name: "two names pass",
			rows: []string{"`docs.root`", "`docs.nav`"},
		},
		{
			name: "mixed vocabularies pass",
			rows: []string{"`good-vibes docs lint`", "`good-vibes init`", "`docs.root`", "`docs.nav`"},
		},
		{
			name: "prose beside a span passes",
			rows: []string{"`docs.root` root", "`docs.nav` nav", "`docs.lint.changed` level"},
		},
		{
			name: "two spans in one cell pass",
			rows: []string{"`docs.root` or `docs.nav`", "`docs.lint.changed` or `docs.lint.existing`", "`docs.root`"},
		},
		{
			name: "an unowned name passes",
			rows: []string{"`docs.root`", "`docs.nav`", "`not-a-name`"},
		},
		{
			name:    "an excluded doc passes",
			rows:    []string{"`docs.root`", "`docs.nav`", "`docs.lint.changed`"},
			exclude: []string{path},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			docCfg := cfg
			if len(tt.exclude) > 0 {
				docCfg = testConfig()
				docCfg.Names.Vocab = cfg.Names.Vocab
				docCfg.Names.Exclude = tt.exclude
			}
			root := newProject(t, map[string]string{path: handTableDoc(tt.rows...)})
			findings := scanWith(t, root, docCfg).Lint(docCfg, docs.LintOptions{
				Changed: map[string]bool{path: true},
			})
			if tt.message == "" {
				assert.Empty(t, findings)
				return
			}
			require.Len(t, findings, 1)
			assert.Equal(t, "hand-table", findings[0].Rule)
			assert.Contains(t, findings[0].Message, tt.message)
			assert.Equal(t, docs.SeverityError, findings[0].Severity)
		})
	}
}

func TestLintHandTableGeneratedAndFenced(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Names.Vocab = map[string]config.Vocab{
		"config-keys": {
			Pattern: `^((?:docs|change)\.[a-z0-9_.<>*-]+)`,
			List:    []string{"printf", "%s\n", "docs.root"},
		},
	}
	rows := "| `docs.root` |\n| `docs.nav` |\n| `docs.lint.changed` |\n"
	doc := `---
id: hand-table
title: Hand table
type: concept
summary: A table of names.
---

# Hand table

<!-- good-vibes:generated demo -->
| Key |
|---|
` + rows + `<!-- good-vibes:end demo -->

` + "```markdown\n| Key |\n|---|\n" + rows + "```\n"
	root := newProject(t, map[string]string{"docs/concepts/hand-table.md": doc})

	findings := scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{
		Changed: map[string]bool{"docs/concepts/hand-table.md": true},
	})

	assert.Empty(t, findings, "a generated table and a fenced example are not hand-written tables")
}

func TestLintHandTableFirstPatternWins(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Names.Vocab = map[string]config.Vocab{
		"alpha": {
			Pattern: `^(docs\.[a-z.]+)`,
			List:    []string{"printf", "%s\n", "docs.root"},
		},
		"beta": {
			Pattern: `^(docs\.[a-z.]+)`,
			List:    []string{"printf", "%s\n", "docs.nav"},
		},
	}
	root := newProject(t, map[string]string{
		"docs/concepts/hand-table.md": handTableDoc("`docs.root`", "`docs.nav`", "`docs.lint.changed`"),
	})

	findings := scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{
		Changed: map[string]bool{"docs/concepts/hand-table.md": true},
	})

	require.Len(t, findings, 1)
	assert.Equal(t, "hand-table", findings[0].Rule)
	assert.Contains(t, findings[0].Message, "table lists 3 alpha names by hand")
}

// handTableDoc builds a concept doc whose body is a table with one row per
// first-column cell.
func handTableDoc(rows ...string) string {
	var body strings.Builder
	body.WriteString("---\nid: hand-table\ntitle: Hand table\ntype: concept\nsummary: A table of names.\n---\n\n")
	body.WriteString("# Hand table\n\n| Name | Meaning |\n|---|---|\n")
	for _, row := range rows {
		body.WriteString("| " + row + " | a meaning |\n")
	}
	return body.String()
}

func TestLintHandLists(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Names.Vocab = map[string]config.Vocab{
		"flags": {
			Pattern: `^(--[a-z][a-z0-9-]*)`,
			List:    []string{"printf", "%s\n", "--all"},
		},
		"config-keys": {
			Pattern: `^((?:docs|change)\.[a-z0-9_.<>*-]+)`,
			List:    []string{"printf", "%s\n", "docs.root"},
			Match:   config.VocabMatchPrefix,
		},
	}
	path := "docs/concepts/hand-list.md"
	tests := []struct {
		name    string
		items   []string
		exclude []string
		message string
	}{
		{
			name:    "three names fail",
			items:   []string{"`docs.root`", "`docs.nav`", "`docs.lint.changed`"},
			message: "line 10: list holds 3 config-keys names by hand; make it a generated region",
		},
		{
			name:    "four names fail",
			items:   []string{"`docs.root`", "`docs.nav`", "`docs.lint.changed`", "`docs.lint.existing`"},
			message: "list holds 4 config-keys names by hand",
		},
		{
			name:  "two names pass",
			items: []string{"`docs.root`", "`docs.nav`"},
		},
		{
			name:  "mixed vocabularies pass",
			items: []string{"`--all`", "`--quiet`", "`docs.root`"},
		},
		{
			name:  "prose beside a span passes",
			items: []string{"`docs.root` root", "`docs.nav` nav", "`docs.lint.changed` level"},
		},
		{
			name: "two spans in one item pass",
			items: []string{
				"`docs.root` or `docs.nav`",
				"`docs.lint.changed` or `docs.lint.existing`",
				"`docs.root`",
			},
		},
		{
			name:  "an unowned name passes",
			items: []string{"`docs.root`", "`docs.nav`", "`not-a-name`"},
		},
		{
			name:    "an excluded doc passes",
			items:   []string{"`docs.root`", "`docs.nav`", "`docs.lint.changed`"},
			exclude: []string{path},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			docCfg := cfg
			if len(tt.exclude) > 0 {
				docCfg = testConfig()
				docCfg.Names.Vocab = cfg.Names.Vocab
				docCfg.Names.Exclude = tt.exclude
			}
			root := newProject(t, map[string]string{path: handListDoc(tt.items...)})
			findings := scanWith(t, root, docCfg).Lint(docCfg, docs.LintOptions{
				Changed: map[string]bool{path: true},
			})
			if tt.message == "" {
				assert.Empty(t, findings)
				return
			}
			require.Len(t, findings, 1)
			assert.Equal(t, "hand-list", findings[0].Rule)
			assert.Contains(t, findings[0].Message, tt.message)
			assert.Equal(t, docs.SeverityError, findings[0].Severity)
		})
	}
}

func TestLintHandListGeneratedAndFenced(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Names.Vocab = map[string]config.Vocab{
		"config-keys": {
			Pattern: `^((?:docs|change)\.[a-z0-9_.<>*-]+)`,
			List:    []string{"printf", "%s\n", "docs.root"},
		},
	}
	items := "- `docs.root`\n- `docs.nav`\n- `docs.lint.changed`\n"
	doc := "---\nid: hand-list\ntitle: Hand list\ntype: concept\nsummary: A list of names.\n---\n\n## List\n\n" +
		"<!-- good-vibes:generated demo -->\n" + items + "<!-- good-vibes:end demo -->\n\n" +
		"```markdown\n" + items + "```\n"
	root := newProject(t, map[string]string{"docs/concepts/hand-list.md": doc})

	findings := scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{
		Changed: map[string]bool{"docs/concepts/hand-list.md": true},
	})

	assert.Empty(t, findings, "a generated list and a fenced example are not hand-written lists")
}

func TestLintGenerateFirst(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Types["reference"] = config.DocType{Dir: "reference", GenerateFirst: true}
	path := "docs/reference/schema.md"

	tests := []struct {
		name  string
		doc   string
		rules []string
	}{
		{
			name:  "no region warns",
			doc:   referenceDoc("", ""),
			rules: []string{"hand-reference"},
		},
		{
			name: "a region clears the warning",
			doc:  referenceDoc("", "<!-- good-vibes:generated schema -->\n| A |\n<!-- good-vibes:end schema -->\n"),
		},
		{
			name: "a generated doc clears the warning",
			doc: "---\nid: schema\ntitle: Schema\ntype: reference\nsummary: A schema.\ngenerated: true\n" +
				"---\n\n# Schema\n",
		},
		{
			name: "a handwritten reason clears the warning",
			doc:  referenceDoc("handwritten: The external service owns the shape.\n", ""),
		},
		{
			name: "a reason a region covers is reported",
			doc: referenceDoc(
				"handwritten: The external service owns the shape.\n",
				"<!-- good-vibes:generated schema -->\n| A |\n<!-- good-vibes:end schema -->\n",
			),
			rules: []string{"handwritten"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := newProject(t, map[string]string{path: tt.doc})
			findings := scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{
				Changed: map[string]bool{path: true},
			})
			if len(tt.rules) == 0 {
				assert.Empty(t, findings)
				return
			}
			require.Len(t, findings, 1)
			assert.Equal(t, tt.rules[0], findings[0].Rule)
			if tt.rules[0] == "hand-reference" {
				assert.Equal(t, docs.SeverityWarn, findings[0].Severity)
			}
		})
	}
}

func TestLintHandReferenceOnlyOnGenerateFirstTypes(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Types["reference"] = config.DocType{Dir: "reference", GenerateFirst: true}
	root := newProject(t, map[string]string{
		"docs/concepts/flow.md": "---\nid: flow\ntitle: Flow\ntype: concept\nsummary: How the flow works.\n---\n\n# Flow\n",
	})

	findings := scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{
		Changed: map[string]bool{"docs/concepts/flow.md": true},
	})

	assert.Empty(t, findings)
}

// handListDoc builds a concept doc whose body is one bullet list.
func handListDoc(items ...string) string {
	var body strings.Builder
	body.WriteString("---\nid: hand-list\ntitle: Hand list\ntype: concept\nsummary: A list of names.\n---\n\n")
	body.WriteString("## List\n\n")
	for _, item := range items {
		body.WriteString("- " + item + "\n")
	}
	return body.String()
}

// referenceDoc builds a reference doc with optional extra front matter and a
// details body, so a test can add a generated region.
func referenceDoc(extraFrontMatter, details string) string {
	if details == "" {
		details = "The schema is hand-written.\n"
	}
	return "---\nid: schema\ntitle: Schema\ntype: reference\nsummary: A schema for the API.\n" +
		extraFrontMatter + "---\n\n# Schema\n\n## Details\n\n" + details
}

func TestLintDuplicateID(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/concepts/one.md": "---\nid: same\ntitle: One\ntype: concept\nsummary: One concept.\n---\n# One\n",
		"docs/concepts/two.md": "---\nid: same\ntitle: Two\ntype: concept\nsummary: Two concept.\n---\n# Two\n",
	})

	findings := scan(t, root).Lint(testConfig(), docs.LintOptions{})

	require.Len(t, findings, 2)
	for _, finding := range findings {
		assert.Equal(t, "id", finding.Rule)
		assert.Contains(t, finding.Message, `id "same" is also used by docs/concepts/`)
	}
}

func TestLintSeverityFollowsChangeSet(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"internal/cli/cli.go": "package cli\n",
		"docs/runbooks/deploy.md": `---
id: deploy
title: Deploy
type: runbook
summary: Deploy it.
---
# Deploy

## Purpose

Ship it.
`,
	})
	tree := docs.NewTree(root, testConfig())

	unchanged := scan(t, root).Lint(testConfig(), docs.LintOptions{})
	require.Len(t, unchanged, 1)
	assert.Equal(t, docs.SeverityWarn, unchanged[0].Severity)

	changedMap := map[string]bool{"docs/runbooks/deploy.md": true}
	changed := scan(t, root).Lint(testConfig(), docs.LintOptions{Changed: changedMap})
	require.Len(t, changed, 1)
	assert.Equal(t, docs.SeverityError, changed[0].Severity)

	off := testConfig()
	off.Lint.Existing = "off"
	off.Lint.Changed = "off"
	assert.Empty(t, mustScan(t, tree).Lint(off, docs.LintOptions{Changed: changedMap}))
}

func mustScan(t *testing.T, tree *docs.Tree) docs.Scan {
	t.Helper()
	got, err := tree.Scan()
	require.NoError(t, err)
	return got
}

func TestIndexGolden(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/concepts/flow.md": `---
id: flow
title: The flow
type: concept
summary: How a change moves through good-vibes.
---
# The flow
`,
		"docs/runbooks/deploy.md": validDoc,
		"internal/cli/cli.go":     "package cli\n",
	})

	got := scan(t, root)
	assertGolden(t, "llms.txt", got.LLMSTxt("demo"))
	nav, err := got.NavJSON()
	require.NoError(t, err)
	assertGolden(t, "nav.json", nav)

	written, err := docs.NewTree(root, testConfig()).WriteIndex("demo", "docs/nav.json")
	require.NoError(t, err)
	assert.Equal(t, []string{"docs/llms.txt", "docs/nav.json"}, written)
	assert.FileExists(t, filepath.Join(root, "docs", "llms.txt"))
	assert.FileExists(t, filepath.Join(root, "docs", "nav.json"))
}

func TestWriteIndexReportsOnlyChangedFiles(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/concepts/flow.md": `---
id: flow
title: The flow
type: concept
summary: A flow.
---
# The flow
`,
	})
	tree := docs.NewTree(root, testConfig())

	written, err := tree.WriteIndex("demo", "")
	require.NoError(t, err)
	assert.Equal(t, []string{"docs/llms.txt"}, written)

	written, err = tree.WriteIndex("demo", "")
	require.NoError(t, err)
	assert.Empty(t, written, "a second run writes nothing")
}

// assertGolden compares output with a file under testdata.
func assertGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	want, err := os.ReadFile(filepath.Join("testdata", name)) //nolint:gosec // fixed testdata path
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got))
}

func TestStaleIndexes(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/concepts/flow.md": `---
id: flow
title: The flow
type: concept
summary: A flow.
---
# The flow
`,
	})
	tree := docs.NewTree(root, testConfig())

	assert.Empty(t, tree.StaleIndexes(scan(t, root), "demo", ""), "missing index is not reported")
	_, err := tree.WriteIndex("demo", "")
	require.NoError(t, err)
	assert.Empty(t, tree.StaleIndexes(scan(t, root), "demo", ""))

	require.NoError(t, fsx.WriteFile(filepath.Join(root, "docs", "concepts", "flow.md"), []byte(`---
id: flow
title: The flow
type: concept
summary: A different summary.
---
# The flow
`)))
	assert.Equal(t, []string{"docs/llms.txt"}, tree.StaleIndexes(scan(t, root), "demo", ""))
}

func TestStaleIndexesNav(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/concepts/flow.md": `---
id: flow
title: The flow
type: concept
summary: A flow.
---
# The flow
`,
	})
	tree := docs.NewTree(root, testConfig())

	assert.Equal(t,
		[]string{"docs/nav.json"},
		tree.StaleIndexes(scan(t, root), "demo", "docs/nav.json"),
		"a configured nav must exist")

	_, err := tree.WriteIndex("demo", "docs/nav.json")
	require.NoError(t, err)
	assert.Empty(t, tree.StaleIndexes(scan(t, root), "demo", "docs/nav.json"))

	require.NoError(t, fsx.WriteFile(filepath.Join(root, "docs", "concepts", "flow.md"), []byte(`---
id: flow
title: The flow
type: concept
summary: Another summary.
---
# The flow
`)))
	stale := tree.StaleIndexes(scan(t, root), "demo", "docs/nav.json")
	assert.Contains(t, stale, "docs/llms.txt")
	assert.Contains(t, stale, "docs/nav.json")
}

func TestMapsSeparateOwnMap(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/concepts/flow.md": `---
id: flow
title: The flow
type: concept
summary: A flow.
---
# The flow
`,
		"docs/decisions/first.md": `---
id: first
title: First call
type: decision
summary: Pick the first path.
---
# First call
`,
		"docs/decisions/second.md": `---
id: second
title: Second call
type: decision
summary: Pick the second path.
---
# Second call
`,
	})
	cfg := testConfig()
	cfg.Types["decision"] = config.DocType{Dir: "decisions", OwnMap: true}
	got := scanWith(t, root, cfg)

	maps := got.Maps("demo")
	require.Len(t, maps, 2)
	assert.Equal(t, "llms.txt", maps[0].Rel)
	main := string(maps[0].Body)
	assert.Contains(t, main, "- [The flow](concepts/flow.md): A flow.")
	assert.Contains(t, main, "- [Decision map](decisions/llms.txt): Listed in its own map.")
	assert.NotContains(t, main, "First call")

	assert.Equal(t, "decisions/llms.txt", maps[1].Rel)
	adr := string(maps[1].Body)
	assert.Contains(t, adr, "- [First call](first.md): Pick the first path.")
	assert.Contains(t, adr, "- [Second call](second.md): Pick the second path.")
	assert.Equal(t, main, string(got.LLMSTxt("demo")))

	tree := docs.NewTree(root, cfg)
	written, err := tree.WriteIndex("demo", "")
	require.NoError(t, err)
	assert.Equal(t, []string{"docs/llms.txt", "docs/decisions/llms.txt"}, written)
	assert.Empty(t, tree.StaleIndexes(scanWith(t, root, cfg), "demo", ""))

	// Adding an ADR changes the own map and leaves the main map alone.
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "docs", "decisions", "third.md"), []byte(`---
id: third
title: Third call
type: decision
summary: Pick the third path.
---
# Third call
`)))
	changed := scanWith(t, root, cfg)
	assert.Equal(t, []string{"docs/decisions/llms.txt"}, tree.StaleIndexes(changed, "demo", ""))
	assert.Equal(t, maps[0].Body, changed.Maps("demo")[0].Body)
}

func TestStaleIndexesMissingOwnMap(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/decisions/first.md": `---
id: first
title: First call
type: decision
summary: Pick the first path.
---
# First call
`,
	})
	cfg := testConfig()
	cfg.Types["decision"] = config.DocType{Dir: "decisions", OwnMap: true}
	tree := docs.NewTree(root, cfg)

	// With no main map the project opted out, so nothing is reported.
	assert.Empty(t, tree.StaleIndexes(scanWith(t, root, cfg), "demo", ""))

	require.NoError(t, fsx.WriteFile(filepath.Join(root, "docs", "llms.txt"), []byte("stale\n")))
	stale := tree.StaleIndexes(scanWith(t, root, cfg), "demo", "")
	assert.Equal(t, []string{"docs/llms.txt", "docs/decisions/llms.txt"}, stale)
}

func TestFixSummaries(t *testing.T) {
	t.Parallel()
	const adrPath = "docs/decisions/flow.md"
	const conceptPath = "docs/concepts/flow.md"
	const before = `---
# keep this comment
id: adr-flow
title: The flow
type: decision
summary: |
  ` + "```mermaid" + `
  flowchart LR
    A --> B
  ` + "```" + `
tags: [flow]
closed: 2026-11-25
---

# The flow

## Context

Why the flow exists.

## Goals and non-goals

- One goal.

## Decision

Use the flow. It is simple.

## Consequences

The body stays put.
`
	const want = `---
# keep this comment
id: adr-flow
title: The flow
type: decision
summary: Use the flow.
tags: [flow]
closed: 2026-11-25
---

# The flow

## Context

Why the flow exists.

## Goals and non-goals

- One goal.

## Decision

Use the flow. It is simple.

## Consequences

The body stays put.
`
	const concept = `---
id: flow
title: The flow
type: concept
summary: |
  ` + "```mermaid" + `
  flowchart LR
    A --> B
  ` + "```" + `
---

# The flow
`
	root := newProject(t, map[string]string{adrPath: before, conceptPath: concept})
	cfg := decisionConfig()

	fixed, err := scanWith(t, root, cfg).FixSummaries(docs.DefaultSummaryMax)
	require.NoError(t, err)
	assert.Equal(t, []string{adrPath}, fixed, "only the ADR is rewritten")

	got, err := os.ReadFile(filepath.Join(root, adrPath)) //nolint:gosec // fixed test path
	require.NoError(t, err)
	assert.Equal(t, want, string(got), "only the summary key changes")

	untouched, err := os.ReadFile(filepath.Join(root, conceptPath)) //nolint:gosec // fixed test path
	require.NoError(t, err)
	assert.Equal(t, concept, string(untouched), "a concept doc is reported, not fixed")

	after := scanWith(t, root, cfg)
	findings := after.Lint(cfg, docs.LintOptions{
		Changed: map[string]bool{adrPath: true, conceptPath: true},
	})
	require.Len(t, findings, 1, "the concept doc keeps its summary finding")
	assert.Equal(t, conceptPath, findings[0].Rel)
	assert.Equal(t, "summary", findings[0].Rule)
	fixed, err = after.FixSummaries(docs.DefaultSummaryMax)
	require.NoError(t, err)
	assert.Empty(t, fixed, "a second fix is a no-op")
}

func TestFixSummariesFallsBackToTitle(t *testing.T) {
	t.Parallel()
	const path = "docs/decisions/flow.md"
	long := strings.Repeat("word ", 70) + "end."
	before := `---
id: adr-flow
title: The flow
type: decision
summary: '` + "```mermaid" + ` flowchart LR A --> B` + "```" + `'
closed: 2026-11-25
---

# The flow

## Context

Why.

## Goals and non-goals

- One goal.

## Decision

` + long + `
`
	root := newProject(t, map[string]string{path: before})
	cfg := decisionConfig()

	fixed, err := scanWith(t, root, cfg).FixSummaries(docs.DefaultSummaryMax)
	require.NoError(t, err)
	assert.Equal(t, []string{path}, fixed)

	got, err := os.ReadFile(filepath.Join(root, path)) //nolint:gosec // fixed test path
	require.NoError(t, err)
	assert.Contains(t, string(got), "\nsummary: The flow\n", "a sentence over the cap falls back to the title")
}

func TestRenderDecision(t *testing.T) {
	t.Parallel()
	content, err := docs.RenderDecision(docs.Decision{
		ID:    "use-toml",
		Title: "Use TOML: config files",
		Sections: []docs.Section{
			{Heading: "Why", Body: "We hand-edited YAML."},
			{Heading: "Problem", Body: "YAML indentation broke the build."},
			{Heading: "Decision", Body: "Use TOML. It is strict and small."},
		},
	})
	require.NoError(t, err)

	path := filepath.Join(t.TempDir(), "use-toml.md")
	require.NoError(t, fsx.WriteFile(path, content))
	doc, err := docs.Load(path)
	require.NoError(t, err)

	assert.Equal(t, "use-toml", doc.Meta.ID)
	assert.Equal(t, "Use TOML: config files", doc.Meta.Title)
	assert.Equal(t, "decision", doc.Meta.Type)
	assert.Equal(t, "Use TOML.", doc.Meta.Summary, "the summary is the first sentence of Decision")
	assert.Empty(t, doc.Meta.Touched)
	assert.Empty(t, doc.Meta.Related)
	assert.Equal(t, "We hand-edited YAML.", mustSection(t, doc, "Why"))
	assert.Equal(t, "Use TOML. It is strict and small.", mustSection(t, doc, "Decision"))
}

func TestRenderDecisionWithProvenance(t *testing.T) {
	t.Parallel()
	content, err := docs.RenderDecision(docs.Decision{
		ID:      "use-toml",
		Title:   "Use TOML: config files",
		Touched: []string{"internal/config", "internal/docs"},
		Related: []string{"living-docs"},
		Sections: []docs.Section{
			{Heading: "Decision", Body: "Use TOML. It is strict and small."},
		},
	})
	require.NoError(t, err)

	path := filepath.Join(t.TempDir(), "use-toml.md")
	require.NoError(t, fsx.WriteFile(path, content))
	doc, err := docs.Load(path)
	require.NoError(t, err)

	assert.Equal(t, []string{"internal/config", "internal/docs"}, doc.Meta.Touched)
	assert.Equal(t, []string{"living-docs"}, doc.Meta.Related)
}

func mustSection(t *testing.T, doc *docs.Doc, name string) string {
	t.Helper()
	section, ok := markdown.SectionBody(doc.Body, name)
	require.True(t, ok)
	return section
}

func TestFirstSentence(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "One.", docs.FirstSentence("One. Two."))
	assert.Equal(t, "One thing, with two lines.", docs.FirstSentence("One thing, with\ntwo lines."))
	assert.Equal(
		t,
		"The proposal adds provenance on ADRs: 1. Foo bar.",
		docs.FirstSentence("The proposal adds provenance on ADRs: 1. Foo bar. Next sentence."),
	)
	assert.Equal(t, "Pick one: a. Then ship.", docs.FirstSentence("Pick one: a. Then ship."))
	assert.Equal(t, "Use v1.2 here.", docs.FirstSentence("Use v1.2 here. Next."))
	assert.Equal(t, "Cap retries at 3.", docs.FirstSentence("Cap retries at 3. Next."))
	assert.Equal(t, "Plan B.", docs.FirstSentence("Plan B. Next."))
	assert.Equal(
		t,
		"Use TOML.",
		docs.FirstSentence("```mermaid\nflowchart LR\n  A --> B\n```\n\nUse TOML. It is strict."),
	)
	assert.Equal(t, "Use TOML.", docs.FirstSentence("~~~\ndiagram\n~~~\n\nUse TOML. It is strict."))
	assert.Empty(t, docs.FirstSentence("  "))
	assert.Empty(t, docs.FirstSentence("```mermaid\nflowchart LR\n  A --> B\n```"))
}

func TestRenderDecisionUsesSuppliedSummary(t *testing.T) {
	t.Parallel()
	content, err := docs.RenderDecision(docs.Decision{
		ID:      "use-toml",
		Title:   "Use TOML: config files",
		Summary: "TOML keeps the config strict and small.",
		Sections: []docs.Section{
			{Heading: "Decision", Body: "Use TOML. It is strict and small."},
		},
	})
	require.NoError(t, err)

	path := filepath.Join(t.TempDir(), "use-toml.md")
	require.NoError(t, fsx.WriteFile(path, content))
	doc, err := docs.Load(path)
	require.NoError(t, err)

	assert.Equal(t, "TOML keeps the config strict and small.", doc.Meta.Summary)
}

func TestRenderDecisionFallsBackToTitleOnBadSuppliedSummary(t *testing.T) {
	t.Parallel()
	content, err := docs.RenderDecision(docs.Decision{
		ID:      "use-toml",
		Title:   "Use TOML: config files",
		Summary: "The ADRs need provenance:",
		Sections: []docs.Section{
			{Heading: "Decision", Body: "Use TOML. It is strict and small."},
		},
	})
	require.NoError(t, err)

	path := filepath.Join(t.TempDir(), "use-toml.md")
	require.NoError(t, fsx.WriteFile(path, content))
	doc, err := docs.Load(path)
	require.NoError(t, err)

	assert.Equal(t, "Use TOML: config files", doc.Meta.Summary, "a bad supplied summary falls back to the title")
}

func TestRenderDecisionSkipsDiagramInSummary(t *testing.T) {
	t.Parallel()
	content, err := docs.RenderDecision(docs.Decision{
		ID:    "use-toml",
		Title: "Use TOML: config files",
		Sections: []docs.Section{
			{Heading: "Decision", Body: "```mermaid\nflowchart LR\n  A --> B\n```\n\nUse TOML. It is strict."},
		},
	})
	require.NoError(t, err)

	path := filepath.Join(t.TempDir(), "use-toml.md")
	require.NoError(t, fsx.WriteFile(path, content))
	doc, err := docs.Load(path)
	require.NoError(t, err)

	assert.Equal(t, "Use TOML.", doc.Meta.Summary, "the summary skips the decision diagram")
}

func TestRenderDecisionFallsBackToTitle(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("word ", 70) + "end."
	content, err := docs.RenderDecision(docs.Decision{
		ID:    "use-toml",
		Title: "Use TOML: config files",
		Sections: []docs.Section{
			{Heading: "Decision", Body: long},
		},
	})
	require.NoError(t, err)

	path := filepath.Join(t.TempDir(), "use-toml.md")
	require.NoError(t, fsx.WriteFile(path, content))
	doc, err := docs.Load(path)
	require.NoError(t, err)

	assert.Equal(t, "Use TOML: config files", doc.Meta.Summary, "a sentence over the cap falls back to the title")
}

func TestScanHighLevelDocs(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"ARCHITECTURE.md": architectureDoc,
		"docs/concepts/flow.md": `---
id: flow
title: The flow
type: concept
summary: A flow.
---
# The flow
`,
	})

	got := scanWith(t, root, highLevelConfig())

	require.Len(t, got.Docs, 2, "the missing glossary is skipped, not broken")
	require.Empty(t, got.Broken)
	require.Equal(t, "ARCHITECTURE.md", got.Docs[0].Rel)
	assert.Equal(t, "../ARCHITECTURE.md", got.Docs[0].DocsRel)
	assert.Equal(t, "architecture", got.Docs[0].Meta.Type)
	assert.Equal(t, "docs/concepts/flow.md", got.Docs[1].Rel)
}

func TestLLMSTxtListsHighLevelDocsFirst(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"ARCHITECTURE.md": architectureDoc,
		"docs/concepts/flow.md": `---
id: flow
title: The flow
type: concept
summary: A flow.
---
# The flow
`,
	})

	index := string(scanWith(t, root, highLevelConfig()).LLMSTxt("demo"))

	highLevel := strings.Index(index, "## High-level")
	concept := strings.Index(index, "## Concept")
	require.GreaterOrEqual(t, highLevel, 0)
	require.Greater(t, concept, highLevel, "high-level docs come before type groups")
	assert.Contains(t, index, "[Architecture](../ARCHITECTURE.md): How the parts fit.")
}

func TestNavJSONLeavesOutHighLevelDocs(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"ARCHITECTURE.md": architectureDoc,
		"GLOSSARY.md": `---
id: glossary
title: Glossary
type: glossary
summary: Terms as the code uses them.
---

# Glossary

## Run

One execution.
`,
		"docs/concepts/flow.md": `---
id: flow
title: The flow
type: concept
summary: A flow.
---
# The flow
`,
	})

	nav, err := scanWith(t, root, highLevelConfig()).NavJSON()
	require.NoError(t, err)

	var decoded struct {
		Groups []struct {
			Type string `json:"type"`
			Docs []struct {
				Path string `json:"path"`
			} `json:"docs"`
		} `json:"groups"`
	}
	require.NoError(t, json.Unmarshal(nav, &decoded))
	require.Len(t, decoded.Groups, 1, "only the docs-tree group is in the nav")
	assert.Equal(t, "concept", decoded.Groups[0].Type)
	require.Len(t, decoded.Groups[0].Docs, 1)
	assert.Equal(t, "concepts/flow.md", decoded.Groups[0].Docs[0].Path)
	assert.NotContains(t, string(nav), "../", "nav paths must stay inside the docs root")
}

func TestLintHighLevelShape(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		body    string
		cfg     func(*config.DocsConfig)
		rule    string
		message string
	}{
		{
			name: "missing section",
			body: `---
id: architecture
title: Architecture
type: architecture
summary: How the parts fit.
---

# Architecture

## Overview

` + "```mermaid\nflowchart LR\n  A --> B\n```" + `
`,
			cfg: func(cfg *config.DocsConfig) {
				cfg.HighLevel["architecture"] = config.HighLevelDoc{
					Path:             "ARCHITECTURE.md",
					RequiredSections: []string{"Overview", "Code map"},
					DiagramSections:  []string{"Overview"},
					Guard:            config.GuardFile,
				}
			},
			rule:    "section",
			message: `missing "## Code map" section`,
		},
		{
			name: "no diagram",
			body: `---
id: architecture
title: Architecture
type: architecture
summary: How the parts fit.
---

# Architecture

## Overview

No picture.
`,
			cfg:     func(_ *config.DocsConfig) {},
			rule:    "diagram",
			message: `section "Overview" has no mermaid diagram`,
		},
		{
			name: "prose cap",
			body: `---
id: architecture
title: Architecture
type: architecture
summary: How the parts fit.
---

# Architecture

## Overview

` + "```mermaid\nflowchart LR\n  A --> B\n```" + `

One.

Two.

Three.
`,
			cfg:     func(_ *config.DocsConfig) {},
			rule:    "prose",
			message: `section "Overview" has 3 prose lines, max 2`,
		},
		{
			name: "subsections count on their own",
			body: `---
id: architecture
title: Architecture
type: architecture
summary: How the parts fit.
---

# Architecture

## Overview

` + "```mermaid\nflowchart LR\n  A --> B\n```" + `

### Part

One.

### Other

Two.
`,
			cfg: func(_ *config.DocsConfig) {},
		},
		{
			name: "a subsection over the cap is named",
			body: `---
id: architecture
title: Architecture
type: architecture
summary: How the parts fit.
---

# Architecture

## Overview

` + "```mermaid\nflowchart LR\n  A --> B\n```" + `

### Detail

One.

Two.

Three.
`,
			cfg:     func(_ *config.DocsConfig) {},
			rule:    "prose",
			message: `section "Detail" has 3 prose lines, max 2`,
		},
		{
			name: "text before the first heading is named",
			body: `---
id: architecture
title: Architecture
type: architecture
summary: How the parts fit.
---

One.

Two.

Three.

# Architecture

## Overview

` + "```mermaid\nflowchart LR\n  A --> B\n```" + `
`,
			cfg:     func(_ *config.DocsConfig) {},
			rule:    "prose",
			message: `section "text before the first heading" has 3 prose lines, max 2`,
		},
		{
			name: "fence lines do not count",
			body: `---
id: architecture
title: Architecture
type: architecture
summary: How the parts fit.
---

# Architecture

## Overview

` + "```mermaid\nflowchart LR\n  client --> gateway\n  worker --> store\n  cache --> queue\n```" + `

One caption.
`,
			cfg: func(_ *config.DocsConfig) {},
		},
		{
			name: "zero cap is off",
			body: `---
id: architecture
title: Architecture
type: architecture
summary: How the parts fit.
---

# Architecture

## Overview

` + "```mermaid\nflowchart LR\n  A --> B\n```" + `

One.

Two.

Three.
`,
			cfg: func(cfg *config.DocsConfig) {
				doc := cfg.HighLevel["architecture"]
				doc.MaxProseLines = 0
				cfg.HighLevel["architecture"] = doc
			},
		},
		{
			name: "word cap over the limit is named",
			body: `---
id: architecture
title: Architecture
type: architecture
summary: How the parts fit.
---

# Architecture

## Overview

` + "```mermaid\nflowchart LR\n  A --> B\n```" + `

` + strings.Repeat("word ", 701) + `
`,
			cfg: func(cfg *config.DocsConfig) {
				doc := cfg.HighLevel["architecture"]
				doc.MaxProseWords = 700
				cfg.HighLevel["architecture"] = doc
			},
			rule:    "prose",
			message: "doc has 701 prose words, max 700",
		},
		{
			name: "word cap at the limit passes",
			body: `---
id: architecture
title: Architecture
type: architecture
summary: How the parts fit.
---

# Architecture

## Overview

` + "```mermaid\nflowchart LR\n  A --> B\n```" + `

` + strings.Repeat("word ", 700) + `
`,
			cfg: func(cfg *config.DocsConfig) {
				doc := cfg.HighLevel["architecture"]
				doc.MaxProseWords = 700
				cfg.HighLevel["architecture"] = doc
			},
		},
		{
			name: "zero word cap is off",
			body: `---
id: architecture
title: Architecture
type: architecture
summary: How the parts fit.
---

# Architecture

## Overview

` + "```mermaid\nflowchart LR\n  A --> B\n```" + `

` + strings.Repeat("word ", 701) + `
`,
			cfg: func(cfg *config.DocsConfig) {
				doc := cfg.HighLevel["architecture"]
				doc.MaxProseWords = 0
				cfg.HighLevel["architecture"] = doc
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := newProject(t, map[string]string{"ARCHITECTURE.md": tt.body})
			cfg := highLevelConfig()
			tt.cfg(&cfg)
			findings := scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{
				Changed: map[string]bool{"ARCHITECTURE.md": true},
			})
			if tt.rule == "" {
				assert.Empty(t, findings)
				return
			}
			require.NotEmpty(t, findings)
			assert.Equal(t, tt.rule, findings[0].Rule)
			assert.Contains(t, findings[0].Message, tt.message)
		})
	}
}

func TestLintHighLevelEntries(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"GLOSSARY.md": `---
id: glossary
title: Glossary
type: glossary
summary: The words.
---

# Glossary

## Run

One execution.

_Avoid:_ job

## run

Another meaning.

## Empty
`,
	})
	cfg := highLevelConfig()
	findings := findingsForRule(scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{
		Changed: map[string]bool{"GLOSSARY.md": true},
	}), "entries")

	require.Len(t, findings, 2)
	assert.Equal(t, "entries", findings[0].Rule)
	assert.Contains(t, findings[0].Message, `term "run" is defined twice`)
	assert.Equal(t, "entries", findings[1].Rule)
	assert.Contains(t, findings[1].Message, `term "Empty" has no definition`)
}

func TestLintHighLevelEntriesValid(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"GLOSSARY.md": `---
id: glossary
title: Glossary
type: glossary
summary: The words.
---

# Glossary

## Run

One execution.

_Avoid:_ job

## Lane

One phase's worktree.
`,
		"docs/concepts/lane.md": `---
id: lane
title: The lane
type: concept
summary: A lane runs one phase.
---

# The lane

A run happens in one lane.
`,
	})
	cfg := highLevelConfig()
	assert.Empty(t, scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{
		Changed: map[string]bool{"GLOSSARY.md": true},
	}))
}

func TestLintHighLevelEntriesLength(t *testing.T) {
	t.Parallel()
	glossaryDoc := func(definition, avoid string) string {
		return `---
id: glossary
title: Glossary
type: glossary
summary: The words.
---

# Glossary

## Hold

` + definition + `

_Avoid:_ ` + avoid + `
`
	}
	longDefinition := strings.Repeat("word ", 61)
	longAvoid := "grip handle grasp clasp hold fast"

	tests := []struct {
		name         string
		path         string
		body         string
		changed      string
		setup        func(*config.DocsConfig)
		want         int
		wantSeverity docs.Severity
		wantMessage  string
	}{
		{
			name:         "a definition over the cap warns once",
			path:         "GLOSSARY.md",
			body:         glossaryDoc(longDefinition, "grip"),
			want:         1,
			wantSeverity: docs.SeverityWarn,
			wantMessage:  `term "Hold" has 61 words, max 60`,
		},
		{
			name: "a definition at the cap passes",
			path: "GLOSSARY.md",
			body: glossaryDoc(strings.Repeat("word ", 60), "grip"),
		},
		{
			name: "the avoid line does not count",
			path: "GLOSSARY.md",
			body: glossaryDoc(strings.Repeat("word ", 60), longAvoid),
		},
		{
			name: "a zero cap turns the rule off",
			path: "GLOSSARY.md",
			body: glossaryDoc(longDefinition, "grip"),
			setup: func(cfg *config.DocsConfig) {
				doc := cfg.HighLevel["glossary"]
				doc.MaxEntryWords = 0
				cfg.HighLevel["glossary"] = doc
			},
		},
		{
			name: "a file-guarded doc never gets the rule",
			path: "ARCHITECTURE.md",
			body: strings.Replace(architectureDoc, "One caption.", longDefinition, 1),
			setup: func(cfg *config.DocsConfig) {
				doc := cfg.HighLevel["architecture"]
				doc.MaxEntryWords = 1
				cfg.HighLevel["architecture"] = doc
			},
		},
		{
			name:         "a changed doc still gets a warning, not an error",
			path:         "GLOSSARY.md",
			body:         glossaryDoc(longDefinition, "grip"),
			changed:      "error",
			want:         1,
			wantSeverity: docs.SeverityWarn,
			wantMessage:  `term "Hold" has 61 words, max 60`,
		},
		{
			name:    "a doc level of off skips the rule",
			path:    "GLOSSARY.md",
			body:    glossaryDoc(longDefinition, "grip"),
			changed: "off",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := newProject(t, map[string]string{tt.path: tt.body})
			cfg := highLevelConfig()
			if tt.setup != nil {
				tt.setup(&cfg)
			}
			if tt.changed != "" {
				cfg.Lint.Changed = tt.changed
			}
			findings := scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{
				Changed: map[string]bool{tt.path: true},
			})
			var got []docs.Finding
			for _, finding := range findings {
				if finding.Rule == "entries-length" {
					got = append(got, finding)
				}
			}
			require.Len(t, got, tt.want)
			if tt.want == 0 {
				return
			}
			assert.Equal(t, tt.wantSeverity, got[0].Severity)
			assert.Contains(t, got[0].Message, tt.wantMessage)
		})
	}
}

func TestLoadHighLevelOptionalFrontMatter(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	plainPath := filepath.Join(dir, "README.md")
	plainContent := "# Demo\n\nPlain body.\n"
	require.NoError(t, fsx.WriteFile(plainPath, []byte(plainContent)))

	plainDoc, err := docs.LoadHighLevel(plainPath, "readme")
	require.NoError(t, err)
	assert.True(t, plainDoc.NoFrontMatter)
	assert.Equal(t, "readme", plainDoc.Meta.Type)
	assert.Equal(t, plainContent, plainDoc.Body)
	assert.Equal(t, 1, plainDoc.BodyLine)

	validPath := filepath.Join(dir, "ARCHITECTURE.md")
	require.NoError(t, fsx.WriteFile(validPath, []byte(architectureDoc)))
	validDoc, err := docs.LoadHighLevel(validPath, "architecture")
	require.NoError(t, err)
	assert.False(t, validDoc.NoFrontMatter)
	assert.Equal(t, "architecture", validDoc.Meta.Type)
	assert.Greater(t, validDoc.BodyLine, 1)

	badPath := filepath.Join(dir, "BAD.md")
	require.NoError(t, fsx.WriteFile(badPath, []byte("---\nnope: true\n---\n\n# Bad\n")))
	_, err = docs.LoadHighLevel(badPath, "readme")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "parse front matter")
}

func TestFrontMatterFreeReadmeLintAndIndex(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"ARCHITECTURE.md": architectureDoc,
		"README.md":       "# Demo\n\nSee `ARCHITECTURE.md` and `docs/missing.md`.\n",
		"docs/concepts/flow.md": `---
id: flow
title: The flow
type: concept
summary: A flow.
---
# The flow
`,
	})
	cfg := highLevelConfig()
	cfg.HighLevel["readme"] = config.HighLevelDoc{
		Path:  "README.md",
		Guard: config.GuardFile,
	}

	got := scanWith(t, root, cfg)
	require.Empty(t, got.Broken)

	findings := got.Lint(cfg, docs.LintOptions{
		Changed: map[string]bool{"README.md": true},
	})
	require.Len(t, findings, 1, "only body checks should run on front-matter-free README.md")
	assert.Equal(t, "README.md", findings[0].Rel)
	assert.Equal(t, "names-path", findings[0].Rule)
	assert.Contains(t, findings[0].Message, "line 3:")
	assert.Contains(t, findings[0].Message, "docs/missing.md")

	index := string(got.LLMSTxt("demo"))
	assert.Contains(t, index, "[Architecture](../ARCHITECTURE.md): How the parts fit.")
	assert.NotContains(t, index, "README.md")
}
