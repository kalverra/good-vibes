package orchestrate

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/fsx"
)

func TestResolvePromptPath(t *testing.T) {
	project := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	path, err := resolvePromptPath(project, "docs/standards.md")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(project, "docs", "standards.md"), path)

	path, err = resolvePromptPath(project, "/tmp/standards.md")
	require.NoError(t, err)
	assert.Equal(t, "/tmp/standards.md", path)

	path, err = resolvePromptPath(project, "~/standards.md")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, "standards.md"), path)

	path, err = resolvePromptPath(project, "~")
	require.NoError(t, err)
	assert.Equal(t, home, path)

	_, err = resolvePromptPath(project, "  ")
	require.Error(t, err)
}

func TestLoadReviewContext(t *testing.T) {
	project := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	require.NoError(t, fsx.WriteFile(filepath.Join(project, "docs", "project.md"), []byte(`
# Project rules

Prefer small interfaces.
`)))
	require.NoError(t, fsx.WriteFile(filepath.Join(home, "universal.md"), []byte(`---
name: coding-standards
description: Universal rules.
---

# Universal rules

Name the rule in every finding.
`)))

	context, err := loadReviewContext(project, []string{"docs/project.md", "~/universal.md"})
	require.NoError(t, err)
	want := "# Project rules\n\nPrefer small interfaces.\n\n" +
		"# Universal rules\n\nName the rule in every finding."
	assert.Equal(t, want, context)
	assert.NotContains(t, context, "name: coding-standards")
}

func TestLoadReviewContextNamesMissingFile(t *testing.T) {
	t.Parallel()
	_, err := loadReviewContext(t.TempDir(), []string{"docs/missing.md"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), `"docs/missing.md"`)
}

func TestLoadReviewContextEmpty(t *testing.T) {
	t.Parallel()
	context, err := loadReviewContext(t.TempDir(), nil)

	require.NoError(t, err)
	assert.Empty(t, context)
}

func TestLoadReviewContextSkipsEmptyFiles(t *testing.T) {
	t.Parallel()
	project := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(project, "empty.md"), []byte("---\nname: empty\n---\n"), 0o600))

	context, err := loadReviewContext(project, []string{"empty.md"})

	require.NoError(t, err)
	assert.Empty(t, context)
}
