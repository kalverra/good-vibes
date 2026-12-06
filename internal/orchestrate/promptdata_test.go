package orchestrate

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
