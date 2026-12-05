package docs_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/docs"
)

func TestAdoptWritesGuessedFrontMatter(t *testing.T) {
	t.Parallel()
	original := "# Setup\n\nInstall the service before it starts.\n"
	root := newProject(t, map[string]string{
		"docs/setup.md":           original,
		"docs/runbooks/deploy.md": "# Deploy\n\nShip the build.\n",
		"docs/concepts/kept.md": `---
id: kept
title: Kept
type: concept
summary: Already carries front matter.
---

# Kept
`,
	})
	cfg := testConfig()
	scan := scanWith(t, root, cfg)

	adopted, _, err := scan.Adopt(cfg, nil, true)
	require.NoError(t, err)
	require.Len(t, adopted, 2)

	byRel := make(map[string]docs.Adopted, len(adopted))
	for _, entry := range adopted {
		byRel[entry.Rel] = entry
	}
	setup := byRel["docs/setup.md"]
	assert.Equal(t, "setup", setup.ID)
	assert.Equal(t, "Setup", setup.Title)
	assert.Equal(t, "guide", setup.Type)
	assert.Equal(t, "default", setup.TypeReason)
	assert.Equal(t, "Install the service before it starts.", setup.Summary)

	deploy := byRel["docs/runbooks/deploy.md"]
	assert.Equal(t, "deploy", deploy.ID)
	assert.Equal(t, "runbook", deploy.Type)
	assert.Equal(t, "folder", deploy.TypeReason)

	loaded, err := docs.Load(filepath.Join(root, "docs/setup.md"))
	require.NoError(t, err)
	assert.Equal(t, original, loaded.Body, "adopt only prepends a header")

	loaded, err = docs.Load(filepath.Join(root, "docs/runbooks/deploy.md"))
	require.NoError(t, err)
	assert.Equal(t, "# Deploy\n\nShip the build.\n", loaded.Body)

	tree := docs.NewTree(root, cfg)
	next, err := tree.Scan()
	require.NoError(t, err)
	second, _, err := next.Adopt(cfg, nil, true)
	require.NoError(t, err)
	assert.Empty(t, second, "a second run adopts nothing")

	_, err = tree.WriteIndex("project", "")
	require.NoError(t, err)
	index, err := os.ReadFile(filepath.Join(root, "docs", "llms.txt")) //nolint:gosec // test fixture path
	require.NoError(t, err)
	assert.Contains(t, string(index), "Setup", "the adopted doc loads and joins the index")
}

func TestAdoptDryRunWritesNothing(t *testing.T) {
	t.Parallel()
	original := "# Setup\n\nInstall it.\n"
	root := newProject(t, map[string]string{"docs/setup.md": original})
	cfg := testConfig()
	scan := scanWith(t, root, cfg)

	adopted, _, err := scan.Adopt(cfg, nil, false)
	require.NoError(t, err)
	require.Len(t, adopted, 1)

	content, err := os.ReadFile(filepath.Join(root, "docs/setup.md")) //nolint:gosec // test fixture path
	require.NoError(t, err)
	assert.Equal(t, original, string(content))
}

func TestAdoptHandlesBOMFrontMatter(t *testing.T) {
	t.Parallel()
	valid := "\uFEFF---\nid: bom\ntitle: Bom\ntype: concept\nsummary: A BOM-prefixed doc.\n---\n\n# Bom\n"
	malformed := "\uFEFF---\ntitle: Broken\n\n# Broken\n"
	root := newProject(t, map[string]string{
		"docs/concepts/bom.md": valid,
		"docs/notes/broken.md": malformed,
	})
	cfg := testConfig()
	scan := scanWith(t, root, cfg)

	adopted, skipped, err := scan.Adopt(cfg, nil, true)
	require.NoError(t, err)
	assert.Empty(t, adopted, "a BOM-prefixed header already has front matter")
	require.Len(t, skipped, 1)
	assert.Equal(t, "docs/notes/broken.md", skipped[0].Rel)
	assert.Equal(t, "malformed front matter, fix by hand", skipped[0].Reason)

	loaded, err := docs.Load(filepath.Join(root, "docs/concepts/bom.md"))
	require.NoError(t, err)
	assert.Equal(t, "bom", loaded.Meta.ID)

	content, err := os.ReadFile(filepath.Join(root, "docs/notes/broken.md")) //nolint:gosec // test fixture path
	require.NoError(t, err)
	assert.Equal(t, malformed, string(content), "a malformed BOM block is left for a person to fix")
}

func TestAdoptReportsMalformedFrontMatter(t *testing.T) {
	t.Parallel()
	original := "---\ntitle: Broken\n\n# Broken\n"
	root := newProject(t, map[string]string{"docs/notes/broken.md": original})
	cfg := testConfig()
	scan := scanWith(t, root, cfg)

	adopted, skipped, err := scan.Adopt(cfg, nil, true)
	require.NoError(t, err)
	assert.Empty(t, adopted)
	require.Len(t, skipped, 1)
	assert.Equal(t, "docs/notes/broken.md", skipped[0].Rel)
	assert.Equal(t, "malformed front matter, fix by hand", skipped[0].Reason)

	content, err := os.ReadFile(filepath.Join(root, "docs/notes/broken.md")) //nolint:gosec // test fixture path
	require.NoError(t, err)
	assert.Equal(t, original, string(content), "a malformed block is left for a person to fix")
}

func TestAdoptDistinctIDsFromParentFolders(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/a/setup.md": "# A Setup\n\nOne.\n",
		"docs/b/setup.md": "# B Setup\n\nTwo.\n",
	})
	cfg := testConfig()
	scan := scanWith(t, root, cfg)

	adopted, _, err := scan.Adopt(cfg, nil, true)
	require.NoError(t, err)
	require.Len(t, adopted, 2)
	assert.NotEqual(t, adopted[0].ID, adopted[1].ID)
	assert.Equal(t, "setup", adopted[0].ID)
	assert.Equal(t, "b-setup", adopted[1].ID, "a clash prefixes the parent folder")
}

func TestAdoptUsesKeywordAndPaths(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/notes/runbook-backup.md": "# Backup runbook\n\nBack up the database.\n",
		"docs/notes/untouched.md":      "# Untouched\n\nLeave this one alone.\n",
	})
	cfg := testConfig()
	scan := scanWith(t, root, cfg)

	adopted, _, err := scan.Adopt(cfg, []string{"docs/notes/runbook-backup.md"}, true)
	require.NoError(t, err)
	require.Len(t, adopted, 1)
	assert.Equal(t, "runbook-backup", adopted[0].ID)
	assert.Equal(t, "runbook", adopted[0].Type)
	assert.Equal(t, "keyword", adopted[0].TypeReason)

	content, err := os.ReadFile(filepath.Join(root, "docs/notes/untouched.md")) //nolint:gosec // test fixture path
	require.NoError(t, err)
	assert.NotContains(t, string(content), "---", "a path skips every other doc")
}

func TestAdoptNeverGuessesDecision(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/decisions/old.md": "# Old note\n\nThis is not an ADR.\n",
	})
	cfg := decisionConfig()
	scan := scanWith(t, root, cfg)

	adopted, _, err := scan.Adopt(cfg, nil, true)
	require.NoError(t, err)
	require.Len(t, adopted, 1)
	assert.Equal(t, "guide", adopted[0].Type)
	assert.Equal(t, "default", adopted[0].TypeReason)
}

func TestAdoptRejectsPathOutsideDocsRoot(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{"README.md": "# Readme\n\nText.\n"})
	cfg := testConfig()
	scan := scanWith(t, root, cfg)

	_, _, err := scan.Adopt(cfg, []string{"README.md"}, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "outside the docs root")
}
