package cli_test

import (
	"os"
	"path"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/review"
)

// standardsRepo commits the given files in the harness project.
func standardsRepo(t *testing.T, h *harness, files map[string]string) {
	t.Helper()
	h.git("init", "-q")
	h.git("config", "user.email", "test@example.com")
	h.git("config", "user.name", "Test")
	for rel, body := range files {
		require.NoError(t, os.MkdirAll(h.path(path.Dir(rel)), 0o750), "make the folder for %s", rel)
		require.NoError(t, os.WriteFile(h.path(rel), []byte(body), 0o600))
	}
	h.git("add", "-A")
	h.git("-c", "commit.gpgsign=false", "commit", "-q", "-m", "base")
}

func TestStandardsListsTheStackForPaths(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	standardsRepo(t, h, map[string]string{
		"REVIEW.md":                 "Root rule.\n",
		"internal/a/REVIEW.md":      "A rule.\n",
		"internal/a/deep/REVIEW.md": "Deep rule.\n",
		"internal/b/REVIEW.md":      "B rule.\n",
		"internal/a/turn.go":        "package a\n",
	})

	out := h.mustRun("standards", "internal/a/turn.go")

	assert.Contains(t, out, "review standards for internal/a/turn.go (base: HEAD ")
	assert.Contains(t, out, "1. built-in standards")
	assert.Contains(t, out, "embedded")
	assert.Contains(t, out, "REVIEW.md")
	assert.Contains(t, out, "internal/a/REVIEW.md")
	assert.Contains(t, out, "matches internal/a/turn.go")
	assert.NotContains(t, out, "internal/b/REVIEW.md", "a file outside the reviewed folder does not apply")
	assert.NotContains(t, out, "internal/a/deep/REVIEW.md", "a child folder's file does not cover its parent")
	assert.NotContains(t, out, "Root rule.", "the default table lists sources, not bodies")
	assert.Contains(t, out, "1 lines", "a one-line source reports one line")
}

func TestStandardsWithNoPathsListsEveryNestedFolder(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	standardsRepo(t, h, map[string]string{
		"REVIEW.md":            "Root rule.\n",
		"internal/a/REVIEW.md": "A rule.\n",
		"internal/b/REVIEW.md": "B rule.\n",
	})

	out := h.mustRun("standards")

	assert.Contains(t, out, "review standards (base: HEAD ")
	assert.Contains(t, out, "applies to internal/a/")
	assert.Contains(t, out, "applies to internal/b/")
}

func TestStandardsFullPrintsEachBody(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	standardsRepo(t, h, map[string]string{
		"REVIEW.md":            "Root rule.\n",
		"internal/a/REVIEW.md": "A rule.\n",
	})

	out := h.mustRun("standards", "--full")

	assert.Contains(t, out, "## built-in standards (embedded, ")
	assert.Contains(t, out, "## REVIEW.md (HEAD, 1 lines)")
	assert.Contains(t, out, "Root rule.")
	assert.Contains(t, out, "## internal/a/REVIEW.md (HEAD, 1 lines)")
	assert.Contains(t, out, "A rule.")
}

func TestStandardsRevReadsAnotherRevision(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.git("init", "-q")
	h.git("config", "user.email", "test@example.com")
	h.git("config", "user.name", "Test")
	require.NoError(t, os.WriteFile(h.path("REVIEW.md"), []byte("First rule.\n"), 0o600))
	h.git("add", "-A")
	h.git("-c", "commit.gpgsign=false", "commit", "-q", "-m", "first")
	require.NoError(t, os.WriteFile(h.path("REVIEW.md"), []byte("Second rule.\n"), 0o600))
	h.git("add", "-A")
	h.git("-c", "commit.gpgsign=false", "commit", "-q", "-m", "second")

	out := h.mustRun("standards", "--rev", "HEAD~1", "--full")

	assert.Contains(t, out, "First rule.")
	assert.NotContains(t, out, "Second rule.")
}

func TestStandardsWriteCopiesTheBuiltin(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	out := h.mustRun("standards", "--write", "docs/standards.md")
	assert.Contains(t, out, "wrote docs/standards.md")

	body, err := os.ReadFile(h.path("docs/standards.md"))
	require.NoError(t, err)
	assert.Equal(t, review.Builtin()+"\n", string(body))

	err = h.run("standards", "--write", "docs/standards.md")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")

	h.mustRun("standards", "--write", "docs/standards.md", "--force")
}

func TestStandardsNamesTheLayerThatAddedTheBuiltin(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, os.WriteFile(
		h.path("no-user-config.toml"),
		[]byte("[implement]\nreview_context = [\"@default\"]\n"),
		0o600,
	))

	out := h.mustRun("standards")

	assert.Contains(t, out, "embedded (via @default in user:")
}

func TestStandardsWithNoCommitsStillShowsTheBuiltin(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.git("init", "-q")

	out := h.mustRun("standards")

	assert.Contains(t, out, "review standards\n")
	assert.Contains(t, out, "built-in standards")
}

func TestStandardsRejectsForceWithoutWrite(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	err := h.run("standards", "--force")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--force needs --write")
}
