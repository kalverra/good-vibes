package cli_test

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/managed"
)

// TestInitHarnessClaudeWritesManagedBlock checks --harness claude adds a
// CLAUDE.md block that imports AGENTS.md instead of repeating it.
func TestInitHarnessClaudeWritesManagedBlock(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	out := h.mustRun("init", "--harness", "claude")

	assert.Contains(t, out, "created  CLAUDE.md")
	content, err := os.ReadFile(h.path("CLAUDE.md"))
	require.NoError(t, err)
	text := string(content)
	assert.True(t, strings.HasPrefix(text, managed.AgentsBlockBegin+"\n"))
	assert.True(t, strings.HasSuffix(text, managed.AgentsBlockEnd+"\n"))
	assert.Contains(t, text, "@AGENTS.md")
	assert.NotContains(t, text, "## good-vibes", "the block imports the instructions, it does not copy them")
	assert.Equal(t, 1, strings.Count(text, managed.AgentsBlockBegin))
}

// TestInitWithoutHarnessLeavesClaudeAlone checks the block is opt-in.
func TestInitWithoutHarnessLeavesClaudeAlone(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	out := h.mustRun("init")

	assert.NotContains(t, out, "CLAUDE.md")
	assert.NoFileExists(t, h.path("CLAUDE.md"))
}

// TestInitClaudeKeepsTextOutsideBlock checks hand-written text survives a
// refresh, even with force.
func TestInitClaudeKeepsTextOutsideBlock(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path("CLAUDE.md"), []byte("# Mine\n\nKeep this rule.\n")))

	out := h.mustRun("init", "--harness", "claude", "--force")

	assert.Contains(t, out, "updated  CLAUDE.md")
	content, err := os.ReadFile(h.path("CLAUDE.md"))
	require.NoError(t, err)
	text := string(content)
	assert.True(t, strings.HasPrefix(text, "# Mine\n\nKeep this rule.\n\n"))
	assert.Contains(t, text, "@AGENTS.md")
	assert.Equal(t, 1, strings.Count(text, managed.AgentsBlockBegin))
}

// TestInitClaudeLeavesHandImport checks a person's own @AGENTS.md line is not
// wrapped into a managed block.
func TestInitClaudeLeavesHandImport(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	original := "# Mine\n\n@AGENTS.md\n\nKeep this rule.\n"
	require.NoError(t, fsx.WriteFile(h.path("CLAUDE.md"), []byte(original)))

	out := h.mustRun("init", "--harness", "claude")

	assert.Contains(t, out, "unchanged CLAUDE.md")
	content, err := os.ReadFile(h.path("CLAUDE.md"))
	require.NoError(t, err)
	assert.Equal(t, original, string(content))
}

// TestInitClaudeSkipsSameFile checks a CLAUDE.md symlink to AGENTS.md is left as
// a link instead of being overwritten in place.
func TestInitClaudeSkipsSameFile(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path("AGENTS.md"), []byte("hand written\n")))
	if err := os.Symlink("AGENTS.md", h.path("CLAUDE.md")); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}

	out := h.mustRun("init", "--harness", "claude")

	assert.Contains(t, out, "skipped  CLAUDE.md (same file as AGENTS.md)")
	info, err := os.Lstat(h.path("CLAUDE.md"))
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&os.ModeSymlink)
}

// TestInitClaudeRejectsIncompleteBlock checks half a block names CLAUDE.md
// instead of guessing which file the markers came from.
func TestInitClaudeRejectsIncompleteBlock(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(
		h.path("CLAUDE.md"), []byte("<!-- good-vibes:begin -->\ntext\n")))

	err := h.run("init", "--harness", "claude")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "CLAUDE.md")
	assert.Contains(t, err.Error(), "incomplete good-vibes block")
}

// TestUpdateHarnessClaudeRefreshesBlock checks update replaces a stale block,
// keeps the surrounding text, and reports unchanged on a second run.
func TestUpdateHarnessClaudeRefreshesBlock(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init", "--harness", "claude")
	require.NoError(t, fsx.WriteFile(h.path("CLAUDE.md"), []byte(
		"# Mine\n\n<!-- good-vibes:begin -->\nSTALE BLOCK\n<!-- good-vibes:end -->\n\nTail rule.\n",
	)))

	out := h.mustRun("update", "--harness", "claude")

	assert.Contains(t, out, "updated  CLAUDE.md")
	content, err := os.ReadFile(h.path("CLAUDE.md"))
	require.NoError(t, err)
	text := string(content)
	assert.True(t, strings.HasPrefix(text, "# Mine\n\n"))
	assert.True(t, strings.HasSuffix(text, "\n\nTail rule.\n"))
	assert.NotContains(t, text, "STALE BLOCK")
	assert.Contains(t, text, "@AGENTS.md")

	again := h.mustRun("update", "--harness", "claude")
	assert.Contains(t, again, "unchanged CLAUDE.md")
}

// TestUpdateWithoutHarnessLeavesClaudeAlone checks update only touches the block
// when the harness flag is passed.
func TestUpdateWithoutHarnessLeavesClaudeAlone(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init", "--harness", "claude")
	before, err := os.ReadFile(h.path("CLAUDE.md"))
	require.NoError(t, err)

	out := h.mustRun("update")

	assert.NotContains(t, out, "CLAUDE.md")
	after, err := os.ReadFile(h.path("CLAUDE.md"))
	require.NoError(t, err)
	assert.Equal(t, string(before), string(after))
}

// TestUpdateHarnessClaudeCreatesMissingBlock checks update creates CLAUDE.md
// when a repo adopts the flag after init.
func TestUpdateHarnessClaudeCreatesMissingBlock(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	require.NoFileExists(t, h.path("CLAUDE.md"))

	out := h.mustRun("update", "--harness", "claude")

	assert.Contains(t, out, "created  CLAUDE.md")
	assert.FileExists(t, h.path("CLAUDE.md"))
}
