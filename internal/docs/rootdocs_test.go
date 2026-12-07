package docs_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/fsx"
)

func rootDocFindings(findings []docs.Finding) []docs.Finding {
	var out []docs.Finding
	for _, f := range findings {
		if f.Rule == "root-doc" {
			out = append(out, f)
		}
	}
	return out
}

func TestLintRootDocsStrayAndStandardMeta(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"SCORING.md":         "# Scoring\n",
		"AGENTS.md":          "# Agents\n",
		"CLAUDE.md":          "# Claude\n",
		"CONTRIBUTING.md":    "# Contributing\n",
		"CHANGELOG.md":       "# Changelog\n",
		"CODE_OF_CONDUCT.md": "# Code of Conduct\n",
		"SECURITY.md":        "# Security\n",
		"license.md":         "# License\n",
		"REVIEW.md":          "# Review\n",
		"NOTES.txt":          "not markdown\n",
		"docs/concepts/a.md": "---\nid: a\ntitle: A\ntype: concept\nsummary: One concept.\n---\n# A\n",
	})
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "subdir.md", "keep.txt"), []byte("dir\n")))

	findings := rootDocFindings(scan(t, root).Lint(testConfig(), docs.LintOptions{}))
	require.Len(t, findings, 1)
	assert.Equal(t, "SCORING.md", findings[0].Rel)
	assert.Equal(t, docs.SeverityWarn, findings[0].Severity)
	assert.Contains(t, findings[0].Message, "docs.lint.root_doc_ignore")
}

func TestLintRootDocsHighLevelAndIgnore(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.HighLevel = map[string]config.HighLevelDoc{
		"readme":       {Path: "README.md"},
		"architecture": {Path: "ARCHITECTURE.md"},
		"glossary":     {Path: "GLOSSARY.md"},
		"custom":       {Path: "CUSTOM.md"},
	}
	cfg.Lint.RootDocIgnore = []string{"TODO-*.md"}

	root := newProject(t, map[string]string{
		"README.md":       "# Readme\n",
		"ARCHITECTURE.md": "# Architecture\n",
		"GLOSSARY.md":     "# Glossary\n",
		"CUSTOM.md":       "# Custom\n",
		"TODO-next.md":    "# Todo\n",
		"STRAY.md":        "# Stray\n",
	})

	findings := rootDocFindings(scan(t, root).Lint(cfg, docs.LintOptions{}))
	require.Len(t, findings, 1)
	assert.Equal(t, "STRAY.md", findings[0].Rel)
}

func TestLintRootDocsSeverities(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"SCORING.md": "# Scoring\n",
	})

	offCfg := testConfig()
	offCfg.Lint.RootDocs = "off"
	assert.Empty(t, rootDocFindings(scan(t, root).Lint(offCfg, docs.LintOptions{})))

	errCfg := testConfig()
	errCfg.Lint.RootDocs = "error"
	findings := rootDocFindings(scan(t, root).Lint(errCfg, docs.LintOptions{}))
	require.Len(t, findings, 1)
	assert.Equal(t, docs.SeverityError, findings[0].Severity)
}
