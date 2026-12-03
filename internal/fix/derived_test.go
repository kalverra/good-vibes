package fix_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fix"
)

func TestIsDerived(t *testing.T) {
	t.Parallel()
	cfg := fixConfig()
	cfg.Docs.Nav = "site/nav.json"
	cases := []struct {
		name string
		rel  string
		want bool
	}{
		{"main map", "docs/llms.txt", true},
		{"type map", "docs/decisions/llms.txt", true},
		{"nested map", "docs/reference/deep/llms.txt", true},
		{"area map", "docs/decisions/areas/runs.txt", true},
		{"area map at the root", "docs/areas/runs.txt", true},
		{"configured nav", "site/nav.json", true},
		{"cleaned path", "docs/../docs/llms.txt", true},
		{"hand-written doc", "docs/decisions/runs/adr.md", false},
		{"markdown map name", "docs/llms.md", false},
		{"text outside areas", "docs/notes.txt", false},
		{"area map that is not text", "docs/decisions/areas/runs.md", false},
		{"unconfigured nav", "docs/nav.json", false},
		{"map outside the docs root", "llms.txt", false},
		{"parent escape", "../docs/llms.txt", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, fix.IsDerived(cfg.Docs, tc.rel))
		})
	}

	custom := config.DocsConfig{
		Root: "handbook",
		Nav:  "handbook/nav.json",
	}
	assert.True(t, fix.IsDerived(custom, "handbook/llms.txt"))
	assert.False(t, fix.IsDerived(custom, "docs/llms.txt"))
}

func TestDerivedRewritesTheConflictedIndex(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cfg := fixConfig()
	cfg.Docs.Nav = "docs/nav.json"
	writeFiles(t, root, map[string]string{
		"docs/concepts/alpha.md": `---
id: alpha
title: Alpha
type: concept
summary: The first doc.
---

# Alpha

Body.
`,
		"docs/concepts/beta.md": `---
id: beta
title: Beta
type: concept
summary: The second doc.
---

# Beta

Body.
`,
		"docs/llms.txt": "<<<<<<< ours\n- Alpha\n=======\n- Beta\n>>>>>>> theirs\n",
		"docs/nav.json": `{"groups": "conflicted"}`,
	})

	written, err := fix.Derived(t.Context(), root, cfg)
	require.NoError(t, err)
	assert.Contains(t, written, "docs/llms.txt")
	assert.Contains(t, written, "docs/nav.json")

	index := readFile(t, filepath.Join(root, "docs", "llms.txt"))
	assert.Contains(t, index, "[Alpha](concepts/alpha.md)")
	assert.Contains(t, index, "[Beta](concepts/beta.md)")
	assert.NotContains(t, index, "<<<<<<<")
	nav := readFile(t, filepath.Join(root, "docs", "nav.json"))
	assert.Contains(t, nav, `"title": "Alpha"`)
	assert.NotContains(t, nav, "conflicted")

	second, err := fix.Derived(t.Context(), root, cfg)
	require.NoError(t, err)
	assert.Empty(t, second, "a second run writes nothing")
}

func TestDerivedSkipsAProjectWithoutAnIndex(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cfg := fixConfig()
	writeFiles(t, root, map[string]string{
		"docs/concepts/alpha.md": `---
id: alpha
title: Alpha
type: concept
summary: The only doc.
---

# Alpha

Body.
`,
	})

	written, err := fix.Derived(t.Context(), root, cfg)
	require.NoError(t, err)
	assert.Empty(t, written)
	assert.NoFileExists(t, filepath.Join(root, "docs", "llms.txt"))
}
