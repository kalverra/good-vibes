package docs_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
)

// anchorConfig scans a glossary high-level doc alongside the test types, so a
// link can point at a scanned target outside the docs tree.
func anchorConfig() config.DocsConfig {
	cfg := testConfig()
	cfg.Types["decision"] = config.DocType{Dir: "decisions"}
	cfg.HighLevel = map[string]config.HighLevelDoc{
		"glossary": {Path: "GLOSSARY.md"},
	}
	return cfg
}

// conceptLink returns a concept doc whose body holds the given links.
func conceptLink(links string) string {
	return `---
id: turn
title: The turn
type: concept
summary: How one model turn works.
---

# The turn

` + links + `
`
}

// adrLink returns a decision doc whose body holds the given links.
func adrLink(links string) string {
	return `---
id: adr-turn
title: The turn decision
type: decision
summary: One decision about the turn.
---

# The turn decision

## Context

The problem.

## Goals and non-goals

- A goal.

## Decision

` + links + `
`
}

func TestLintAnchorsRenamedHeading(t *testing.T) {
	t.Parallel()
	cfg := anchorConfig()
	root := newProject(t, map[string]string{
		"GLOSSARY.md":            "## Agent turn\n\nA turn is one model call.\n",
		"docs/concepts/turn.md":  conceptLink("See [turn](../../GLOSSARY.md#turn)."),
		"docs/decisions/turn.md": adrLink("See [turn](../../GLOSSARY.md#turn)."),
	})

	scanned := scanWith(t, root, cfg)
	changed := map[string]bool{
		"docs/concepts/turn.md":  true,
		"docs/decisions/turn.md": true,
	}
	findings := findingsForRule(scanned.Lint(cfg, docs.LintOptions{Changed: changed}), "anchor")
	require.Len(t, findings, 2)

	byRel := make(map[string]docs.Finding, len(findings))
	for _, finding := range findings {
		byRel[finding.Rel] = finding
	}
	concept, ok := byRel["docs/concepts/turn.md"]
	require.True(t, ok)
	assert.Equal(t, docs.SeverityError, concept.Severity, "a changed living doc errors")
	assert.Equal(
		t,
		`link "../../GLOSSARY.md#turn": GLOSSARY.md has no heading with anchor "turn"`,
		concept.Message,
	)

	adr, ok := byRel["docs/decisions/turn.md"]
	require.True(t, ok)
	assert.Equal(t, docs.SeverityWarn, adr.Severity, "a decision doc warning never fails history")

	unchanged := findingsForRule(scanned.Lint(cfg, docs.LintOptions{}), "anchor")
	require.Len(t, unchanged, 2)
	for _, finding := range unchanged {
		assert.Equal(t, docs.SeverityWarn, finding.Severity, "an untouched living doc warns")
	}
}

func TestLintAnchorsSkips(t *testing.T) {
	t.Parallel()
	cfg := anchorConfig()
	root := newProject(t, map[string]string{
		"GLOSSARY.md":    "## Turn\n",
		"docs/notes.txt": "not Markdown\n",
		"outside.md":     "## Outside\n",
		"docs/concepts/turn.md": conceptLink("[external](https://example.com#turn)\n" +
			"[bare](#turn)\n" +
			"[empty path](?x=1#turn)\n" +
			"[missing](missing.md#turn)\n" +
			"[text](../notes.txt#turn)\n" +
			"[outside](../../../outside.md#turn)\n" +
			"[code span](`[code](../../GLOSSARY.md#nope)`)\n\n" +
			"```md\n[fenced](../../GLOSSARY.md#nope)\n```\n"),
	})

	findings := findingsForRule(scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{}), "anchor")
	assert.Empty(t, findings)
}

func TestLintAnchorsOffLevel(t *testing.T) {
	t.Parallel()
	cfg := anchorConfig()
	cfg.Lint.Changed = "off"
	cfg.Lint.Existing = "off"
	root := newProject(t, map[string]string{
		"GLOSSARY.md":            "## Agent turn\n",
		"docs/concepts/turn.md":  conceptLink("See [turn](../../GLOSSARY.md#turn)."),
		"docs/decisions/turn.md": adrLink("See [turn](../../GLOSSARY.md#turn)."),
	})
	changed := map[string]bool{
		"docs/concepts/turn.md":  true,
		"docs/decisions/turn.md": true,
	}

	findings := findingsForRule(scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{Changed: changed}), "anchor")
	assert.Empty(t, findings, "the off level suppresses the rule for living and decision docs")
}

func TestLintAnchorsResolveFragments(t *testing.T) {
	t.Parallel()
	cfg := anchorConfig()
	root := newProject(t, map[string]string{
		"GLOSSARY.md": "## Usage\n\n## Usage\n\n## Cost & Stats\n\n## Turn\n",
		"docs/concepts/turn.md": conceptLink(`[second usage](../../GLOSSARY.md#usage-1)
[ampersand](../../GLOSSARY.md#cost--stats)
[encoded](../../GLOSSARY.md#cost%2D%2Dstats)
[case](../../GLOSSARY.md#Turn)
[query](../../GLOSSARY.md?x=1#turn)
[missing repeat](../../GLOSSARY.md#usage-2)
`),
	})

	findings := findingsForRule(scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{}), "anchor")
	require.Len(t, findings, 1, "only the fragment no heading produces reports")
	assert.Equal(
		t,
		`link "../../GLOSSARY.md#usage-2": GLOSSARY.md has no heading with anchor "usage-2"`,
		findings[0].Message,
	)
}

func TestLintAnchorsChecksSameFileWithPath(t *testing.T) {
	t.Parallel()
	cfg := anchorConfig()
	root := newProject(t, map[string]string{
		"GLOSSARY.md": "## Turn\n\nSee [turn](GLOSSARY.md#turn) and [gone](GLOSSARY.md#gone).\n",
	})

	findings := findingsForRule(scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{}), "anchor")
	require.Len(t, findings, 1, "a bare #turn belongs to MD051, but a path with a fragment is still checked")
	assert.Equal(t, "GLOSSARY.md", findings[0].Rel)
	assert.Equal(
		t,
		`link "GLOSSARY.md#gone": GLOSSARY.md has no heading with anchor "gone"`,
		findings[0].Message,
	)
}

func TestLintAnchorsReadsUnscannedTarget(t *testing.T) {
	t.Parallel()
	cfg := anchorConfig()
	root := newProject(t, map[string]string{
		"AGENTS.md": "## Agents\n\nRules.\n",
		// A proposal-style front matter block carries a "# summary:" comment.
		// Read as body it would look like an H1, so the splitter must drop it.
		"changes/demo/notes.md": "---\nid: notes\n# summary: A note.\n---\n\n## Real\n",
		"docs/concepts/turn.md": conceptLink(`[agents](../../AGENTS.md#agents)
[real](../../changes/demo/notes.md#real)
[front matter comment](../../changes/demo/notes.md#summary-a-note)
`),
	})

	findings := findingsForRule(scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{}), "anchor")
	require.Len(t, findings, 1, "the front matter comment is not a heading")
	assert.Equal(
		t,
		`link "../../changes/demo/notes.md#summary-a-note": changes/demo/notes.md has no heading with anchor "summary-a-note"`,
		findings[0].Message,
	)
}
