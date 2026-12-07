package review_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/review"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

func TestResolvePath(t *testing.T) {
	project := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	path, err := review.ResolvePath(project, "docs/standards.md")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(project, "docs", "standards.md"), path)

	path, err = review.ResolvePath(project, "/tmp/standards.md")
	require.NoError(t, err)
	assert.Equal(t, "/tmp/standards.md", path)

	path, err = review.ResolvePath(project, "~/standards.md")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, "standards.md"), path)

	path, err = review.ResolvePath(project, "~")
	require.NoError(t, err)
	assert.Equal(t, home, path)

	_, err = review.ResolvePath(project, "  ")
	require.Error(t, err)
}

func TestBuiltinIsTheEmbeddedStandards(t *testing.T) {
	t.Parallel()
	body := review.Builtin()
	assert.Contains(t, body, "# Coding standards")
	assert.Contains(t, body, "`REVIEW.md` rules win")
	assert.Contains(t, body, "Deep modules")
	assert.NotContains(t, body, "---\nname:", "the built-in body has no front matter")
}

func TestLoadDefaultResolvesTheBuiltin(t *testing.T) {
	t.Parallel()
	stack, err := review.Load(t.TempDir(), []string{review.Default})
	require.NoError(t, err)

	require.Len(t, stack.Standards, 1)
	assert.Equal(t, "built-in standards", stack.Standards[0].Label)
	assert.Equal(t, "embedded", stack.Standards[0].Origin)
	assert.Equal(t, review.Builtin(), stack.Standards[0].Body)
	assert.Equal(t, review.Builtin(), stack.Stable())
}

func TestLoadReadsFilesInOrder(t *testing.T) {
	project := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	write(t, filepath.Join(project, "docs/standards.md"), "First rule.\n")
	write(t, filepath.Join(home, "skills/coding/SKILL.md"),
		"---\nname: coding-standards\ndescription: Universal rules.\n---\n\nSecond rule.\n")

	stack, err := review.Load(project, []string{"docs/standards.md", "~/skills/coding/SKILL.md"})
	require.NoError(t, err)

	require.Len(t, stack.Standards, 2)
	assert.Equal(t, "docs/standards.md", stack.Standards[0].Label)
	assert.Equal(t, "First rule.", stack.Standards[0].Body)
	assert.Equal(t, "~/skills/coding/SKILL.md", stack.Standards[1].Label)
	assert.Equal(t, "Second rule.", stack.Standards[1].Body, "front matter is dropped and the body is trimmed")
	assert.Equal(t, "First rule.\n\nSecond rule.", stack.Stable())
}

func TestLoadMixesBuiltinAndFiles(t *testing.T) {
	t.Parallel()
	project := t.TempDir()
	write(t, filepath.Join(project, "extra.md"), "Extra rule.\n")

	stack, err := review.Load(project, []string{review.Default, "extra.md"})
	require.NoError(t, err)

	require.Len(t, stack.Standards, 2)
	assert.Equal(t, review.Builtin(), stack.Standards[0].Body)
	assert.Equal(t, "Extra rule.", stack.Standards[1].Body)
	assert.True(t, strings.HasPrefix(stack.Stable(), "# Coding standards"))
	assert.True(t, strings.HasSuffix(stack.Stable(), "Extra rule."))
}

func TestLoadSkipsEmptyFiles(t *testing.T) {
	t.Parallel()
	project := t.TempDir()
	write(t, filepath.Join(project, "empty.md"), "---\nname: empty\n---\n")

	stack, err := review.Load(project, []string{"empty.md"})
	require.NoError(t, err)
	assert.Empty(t, stack.Standards)
	assert.Empty(t, stack.Stable())
}

func TestLoadNamesAMissingFile(t *testing.T) {
	t.Parallel()
	_, err := review.Load(t.TempDir(), []string{"docs/missing.md"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `"docs/missing.md"`)
}

func TestLoadRejectsUnknownReservedEntry(t *testing.T) {
	t.Parallel()
	_, err := review.Load(t.TempDir(), []string{"@unknown"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `"@unknown"`)
}

func TestLoadWithNoEntries(t *testing.T) {
	t.Parallel()
	stack, err := review.Load(t.TempDir(), nil)
	require.NoError(t, err)
	assert.Empty(t, stack.Standards)
	assert.Empty(t, stack.Stable())
}

func TestStableIncludesRoot(t *testing.T) {
	t.Parallel()
	stack := review.Stack{
		Standards: []review.Source{{Body: "Standards."}},
		Root:      &review.Source{Body: "Root rules."},
		Nested:    []review.Source{{Body: "Nested rules."}},
	}
	assert.Equal(t, "Standards.\n\nRoot rules.", stack.Stable(),
		"nested files depend on the diff, so Stable leaves them out")
}
