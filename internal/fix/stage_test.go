package fix_test

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/fix"
	"github.com/kalverra/good-vibes/internal/fsx"
)

// dirtyRegionDoc is a second doc with a generated region, so a test can hold
// one clean write and one with an unstaged edit side by side.
const dirtyRegionDoc = `---
id: dirty
title: Dirty
type: concept
summary: A doc with a generated region and an unstaged edit.
---

# Dirty

<!-- good-vibes:generated sample -->
stale body
<!-- good-vibes:end sample -->
`

// newGitFixture returns a repo whose files are committed.
func newGitFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	git(t, root, "init", "-q")
	git(t, root, "config", "user.email", "test@example.com")
	git(t, root, "config", "user.name", "Test")
	writeFiles(t, root, files)
	commitAll(t, root)
	return root
}

func TestStagerStagesCleanWritesAndLeavesUnstagedEdits(t *testing.T) {
	t.Parallel()
	root := newGitFixture(t, map[string]string{
		"docs/concepts/region.md": regionDoc,
		"docs/concepts/dirty.md":  dirtyRegionDoc,
		"docs/llms.txt":           "stale index\n",
	})
	// Stage a clean edit: the worktree and the index agree before the run.
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "docs/concepts/region.md"),
		[]byte(regionDoc+"\nA staged note.\n")))
	git(t, root, "add", "docs/concepts/region.md")
	// Leave an unstaged edit on the other doc.
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "docs/concepts/dirty.md"),
		[]byte(dirtyRegionDoc+"\nA hand edit.\n")))

	stager, err := fix.NewStager(root, fixConfig().Docs)
	require.NoError(t, err)
	steps, err := fix.Run(t.Context(), fix.Options{ProjectDir: root, Config: fixConfig()})
	require.NoError(t, err)

	left, err := stager.Stage(steps)
	require.NoError(t, err)
	assert.Equal(t, []string{"docs/concepts/dirty.md"}, left)

	staged := gitOutput(t, root, "diff", "--cached", "--name-only")
	assert.Contains(t, staged, "docs/concepts/region.md", "a clean write is staged")
	assert.Contains(t, staged, "docs/llms.txt", "a derived file is staged")
	assert.NotContains(t, staged, "docs/concepts/dirty.md")

	unstaged := gitOutput(t, root, "diff", "--name-only")
	assert.Contains(t, unstaged, "docs/concepts/dirty.md", "the hand edit stays in the worktree")
}

func TestStagerStagesBothSidesOfACleanMove(t *testing.T) {
	t.Parallel()
	root := newGitFixture(t, map[string]string{
		"docs/decisions/unsorted/adr-misfiled.md": misfiledADR,
	})

	stager, err := fix.NewStager(root, fixConfig().Docs)
	require.NoError(t, err)
	steps, err := fix.Run(t.Context(), fix.Options{ProjectDir: root, Config: fixConfig()})
	require.NoError(t, err)

	left, err := stager.Stage(steps)
	require.NoError(t, err)
	assert.Empty(t, left)

	staged := gitOutput(t, root, "diff", "--cached", "--name-status")
	assert.Contains(t, staged, "docs/decisions/unsorted/adr-misfiled.md", "the old path's removal is staged")
	assert.Contains(t, staged, "docs/decisions/runs/adr-misfiled.md", "the new path is staged")
	assert.Empty(t, gitOutput(t, root, "diff", "--name-only"), "the move leaves no unstaged edit")
}

func TestStagerLeavesBothSidesOfAnUnstagedMove(t *testing.T) {
	t.Parallel()
	root := newGitFixture(t, map[string]string{
		"docs/decisions/unsorted/adr-misfiled.md": misfiledADR,
	})
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "docs/decisions/unsorted/adr-misfiled.md"),
		[]byte(misfiledADR+"\nA hand edit.\n")))

	stager, err := fix.NewStager(root, fixConfig().Docs)
	require.NoError(t, err)
	steps, err := fix.Run(t.Context(), fix.Options{ProjectDir: root, Config: fixConfig()})
	require.NoError(t, err)

	left, err := stager.Stage(steps)
	require.NoError(t, err)
	assert.Equal(t, []string{
		"docs/decisions/runs/adr-misfiled.md",
		"docs/decisions/unsorted/adr-misfiled.md",
	}, left)
	assert.Empty(t, gitOutput(t, root, "diff", "--cached", "--name-only"),
		"a move that carries an unstaged edit stages nothing")
}

// gitOutput runs git and returns its trimmed output.
func gitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	//nolint:gosec // test helper with fixed git arguments
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %s: %s", strings.Join(args, " "), out)
	return strings.TrimSpace(string(out))
}
