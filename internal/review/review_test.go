package review_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/gitx"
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
	stack, err := review.Load(t.TempDir(), []string{review.Default}, nil, nil, "")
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

	stack, err := review.Load(project, []string{"docs/standards.md", "~/skills/coding/SKILL.md"}, nil, nil, "")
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

	stack, err := review.Load(project, []string{review.Default, "extra.md"}, nil, nil, "")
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

	stack, err := review.Load(project, []string{"empty.md"}, nil, nil, "")
	require.NoError(t, err)
	assert.Empty(t, stack.Standards)
	assert.Empty(t, stack.Stable())
}

func TestLoadNamesAMissingFile(t *testing.T) {
	t.Parallel()
	_, err := review.Load(t.TempDir(), []string{"docs/missing.md"}, nil, nil, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `"docs/missing.md"`)
}

func TestLoadRejectsUnknownReservedEntry(t *testing.T) {
	t.Parallel()
	_, err := review.Load(t.TempDir(), []string{"@unknown"}, nil, nil, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `"@unknown"`)
}

func TestLoadWithNoEntries(t *testing.T) {
	t.Parallel()
	stack, err := review.Load(t.TempDir(), nil, nil, nil, "")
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

// reviewRepo commits files into a fresh git repo and returns it with its head.
func reviewRepo(t *testing.T, files map[string]string) (*gitx.Repo, string) {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) {
		//nolint:gosec // test helper with fixed arguments
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	git("init", "-q")
	git("config", "user.email", "test@example.com")
	git("config", "user.name", "Test")
	for name, content := range files {
		write(t, filepath.Join(dir, name), content)
	}
	git("add", "-A")
	git("-c", "commit.gpgsign=false", "commit", "-q", "-m", "fixture")
	repo := gitx.New(dir)
	require.True(t, repo.IsRepo())
	head, err := repo.Head()
	require.NoError(t, err)
	return repo, head
}

func TestLoadReadsRootAndNestedReviewFiles(t *testing.T) {
	t.Parallel()
	repo, head := reviewRepo(t, map[string]string{
		"REVIEW.md":                 "Root rules.\n",
		"internal/a/REVIEW.md":      "A rules.\n",
		"internal/a/deep/REVIEW.md": "Deep rules.\n",
		"internal/b/REVIEW.md":      "B rules.\n",
		"internal/notes.txt":        "not a review file\n",
	})

	stack, err := review.Load(t.TempDir(), []string{"@default"}, nil, repo, head)
	require.NoError(t, err)
	require.NotNil(t, stack.Root)
	assert.Equal(t, "REVIEW.md", stack.Root.Label)
	assert.Equal(t, "Root rules.", stack.Root.Body)
	assert.Equal(t, head, stack.Root.Origin)
	require.Len(t, stack.Nested, 3)
	assert.Equal(t, "internal/a/REVIEW.md", stack.Nested[0].Label)
	assert.Equal(t, "internal/b/REVIEW.md", stack.Nested[1].Label)
	assert.Equal(t, "internal/a/deep/REVIEW.md", stack.Nested[2].Label,
		"nested files sort by folder depth then path")
	assert.Equal(t, "Root rules.", stack.Root.Body)
	assert.True(t, strings.HasSuffix(stack.Stable(), "Root rules."), "the root joins the stable text")
}

func TestScopedSelectsTheFoldersThatHoldAChangedPath(t *testing.T) {
	t.Parallel()
	stack := review.Stack{
		Root: &review.Source{Label: "REVIEW.md", Body: "Root."},
		Nested: []review.Source{
			{Label: "internal/REVIEW.md", Body: "Internal."},
			{Label: "internal/a/REVIEW.md", Body: "A."},
			{Label: "internal/b/REVIEW.md", Body: "B."},
		},
	}

	scoped := stack.Scoped([]string{"internal/a/x.go"})
	require.Len(t, scoped, 2)
	assert.Equal(t, "internal/REVIEW.md", scoped[0].Label)
	assert.Equal(t, "internal/a/REVIEW.md", scoped[1].Label)
	assert.NotContains(t, labels(scoped), "internal/b/REVIEW.md")
	assert.NotContains(t, labels(scoped), "REVIEW.md", "the root lives in Stable")

	scoped = stack.Scoped([]string{"internal/b/old.go", "internal/a/deep/new.go"})
	assert.Equal(t, []string{"internal/REVIEW.md", "internal/a/REVIEW.md", "internal/b/REVIEW.md"}, labels(scoped),
		"both sides of a rename and a deleted path select their folders")
}

func labels(sources []review.Source) []string {
	names := make([]string, 0, len(sources))
	for _, source := range sources {
		names = append(names, source.Label)
	}
	return names
}

func TestLoadReadsReviewFilesFromTheRevisionNotTheWorktree(t *testing.T) {
	t.Parallel()
	repo, head := reviewRepo(t, map[string]string{
		"REVIEW.md": "Base rule.\n",
	})
	write(t, filepath.Join(repo.Dir, "REVIEW.md"), "Worktree rule.\n")

	stack, err := review.Load(t.TempDir(), nil, nil, repo, head)
	require.NoError(t, err)
	require.NotNil(t, stack.Root)
	assert.Equal(t, "Base rule.", stack.Root.Body)
}

func TestLoadWarnsOnALongReviewFile(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("rule\n", review.ReviewFileLineLimit+1)
	repo, head := reviewRepo(t, map[string]string{
		"internal/a/REVIEW.md": long,
	})

	stack, err := review.Load(t.TempDir(), nil, nil, repo, head)
	require.NoError(t, err)
	require.Len(t, stack.Nested, 1)
	require.Len(t, stack.Warnings, 1)
	assert.Contains(t, stack.Warnings[0], "internal/a/REVIEW.md")
	assert.Contains(t, stack.Warnings[0], "still apply")
}

func TestRulesBlockHeadsEachFile(t *testing.T) {
	t.Parallel()
	block := review.RulesBlock([]review.Source{
		{Label: "internal/REVIEW.md", Body: "Internal rule."},
		{Label: "internal/a/REVIEW.md", Body: "A rule."},
	})
	assert.Equal(t, "### internal/REVIEW.md\n\nInternal rule.\n\n### internal/a/REVIEW.md\n\nA rule.", block)
}
