package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/templates"
)

// renderedSkill returns the embedded bytes for a step.
func renderedSkill(t *testing.T, step string) string {
	t.Helper()
	content, err := templates.Render(templates.SkillFile(step), templates.Data{})
	require.NoError(t, err)
	return string(content)
}

// TestUpdateRefreshesOnlyManagedFiles checks update replaces the managed agent
// block and stale repo skills while leaving every project-owned byte alone.
func TestUpdateRefreshesOnlyManagedFiles(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	owned := map[string]string{
		"good-vibes.toml": "# our config\n",
		"rumdl.toml":      "# our lint config\n",
		"ARCHITECTURE.md": "our architecture\n",
		"GLOSSARY.md":     "our glossary\n",
		"docs/notes.md":   "our notes\n",
		"custom.txt":      "our scratch file\n",
		".gitignore":      "our ignore rules\n",
	}
	for path, content := range owned {
		require.NoError(t, fsx.WriteFile(h.path(path), []byte(content)))
	}
	agents := "Our project rules.\n\n<!-- good-vibes:begin -->\nSTALE BLOCK\n" +
		"<!-- good-vibes:end -->\n\nMore project rules.\n"
	require.NoError(t, fsx.WriteFile(h.path("AGENTS.md"), []byte(agents)))
	require.NoError(t, fsx.WriteFile(
		h.path(".agents", "skills", "gv-propose", "SKILL.md"), []byte("hand edited propose\n")))
	require.NoError(t, fsx.WriteFile(
		h.path(".agents", "skills", "gv-design", "SKILL.md"), []byte("hand edited design\n")))

	out := h.mustRun("update")

	assert.Contains(t, out, "updated  AGENTS.md")
	assert.Contains(t, out, "updated  .agents/skills/gv-propose/SKILL.md")
	assert.Contains(t, out, "updated  .agents/skills/gv-design/SKILL.md")
	assert.NotContains(t, out, "good-vibes.toml", "update never writes the project config")
	assert.NotContains(t, out, "rumdl.toml", "update never writes the lint config")
	assert.NotContains(t, out, "ARCHITECTURE.md", "update never writes high-level docs")
	assert.NotContains(t, out, "GLOSSARY.md", "update never writes high-level docs")
	assert.NotContains(t, out, "custom.txt")
	assert.NotContains(t, out, ".gitignore")

	for path, content := range owned {
		got, err := os.ReadFile(h.path(path))
		require.NoError(t, err)
		assert.Equal(t, content, string(got), path+" must survive update")
	}

	got, err := os.ReadFile(h.path("AGENTS.md"))
	require.NoError(t, err)
	text := string(got)
	assert.True(t, strings.HasPrefix(text, "Our project rules.\n\n"))
	assert.True(t, strings.HasSuffix(text, "\n\nMore project rules.\n"))
	assert.NotContains(t, text, "STALE BLOCK")
	assert.Equal(t, 1, strings.Count(text, "<!-- good-vibes:begin -->"))
	assert.Contains(t, text, "### The Flow")

	for _, step := range []string{"propose", "design"} {
		got, err := os.ReadFile(h.path(".agents", "skills", templates.SkillName(step), "SKILL.md"))
		require.NoError(t, err)
		assert.Equal(t, renderedSkill(t, step), string(got), "update replaces the edited skill")
	}
}

// TestUpdateMigratesLegacySkillsToLatest checks an old bare skill is moved and
// then refreshed to the embedded text, edits and all.
func TestUpdateMigratesLegacySkillsToLatest(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	old := oldSkillText(t, "propose") + "\nOur old rule: ask first.\n"
	writeOldSkill(t, h, "propose", old)
	linkOldSkill(t, h, "propose")

	out := h.mustRun("update", "--harness", "claude")

	assert.Contains(t, out, "moved    .agents/skills/propose -> .agents/skills/gv-propose")
	assert.NoDirExists(t, h.path(".agents", "skills", "propose"))
	assert.NoDirExists(t, h.path(".claude", "skills", "propose"))
	got, err := os.ReadFile(h.path(".agents", "skills", "gv-propose", "SKILL.md"))
	require.NoError(t, err)
	assert.Equal(t, renderedSkill(t, "propose"), string(got),
		"update replaces the preserved prose with the latest skill")
	assert.NotContains(t, string(got), "Our old rule")
	target, err := os.Readlink(h.path(".claude", "skills", "gv-propose"))
	require.NoError(t, err)
	assert.Equal(t, filepath.Join("..", "..", ".agents", "skills", "gv-propose"), target)
}

// TestUpdateRelinksSelectedHarness checks --harness replaces a stale harness
// entry with a link to the refreshed repo skill.
func TestUpdateRelinksSelectedHarness(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init", "--harness", "claude")
	require.NoError(t, os.Remove(h.path(".claude", "skills", "gv-propose")))
	require.NoError(t, fsx.WriteFile(h.path(".claude", "skills", "gv-propose"), []byte("not a link\n")))
	require.NoError(t, fsx.WriteFile(
		h.path(".agents", "skills", "gv-propose", "SKILL.md"), []byte("stale\n")))

	out := h.mustRun("update", "--harness", "claude")

	assert.Contains(t, out, "linked   .claude/skills/gv-propose")
	got, err := os.ReadFile(h.path(".agents", "skills", "gv-propose", "SKILL.md"))
	require.NoError(t, err)
	assert.Equal(t, renderedSkill(t, "propose"), string(got))
	target, err := os.Readlink(h.path(".claude", "skills", "gv-propose"))
	require.NoError(t, err)
	assert.Equal(t, filepath.Join("..", "..", ".agents", "skills", "gv-propose"), target)
	got, err = os.ReadFile(h.path(".claude", "skills", "gv-propose", "SKILL.md"))
	require.NoError(t, err)
	assert.Equal(t, renderedSkill(t, "propose"), string(got),
		"the link resolves to the refreshed skill")
}

// TestUpdateCreatesNoHarnessFolderWithoutFlag checks update manages no harness
// folder unless --harness asks for one.
func TestUpdateCreatesNoHarnessFolderWithoutFlag(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	out := h.mustRun("update")

	assert.Contains(t, out, "unchanged AGENTS.md")
	assert.NoDirExists(t, h.path(".claude"))
}

// TestUpdateSecondRunIsUnchanged checks repeated updates report equal content
// instead of rewriting it.
func TestUpdateSecondRunIsUnchanged(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	require.NoError(t, fsx.WriteFile(
		h.path(".agents", "skills", "gv-propose", "SKILL.md"), []byte("stale\n")))
	h.mustRun("update")

	out := h.mustRun("update")

	assert.Contains(t, out, "unchanged AGENTS.md")
	for _, step := range templates.SkillNames() {
		assert.Contains(t, out,
			"unchanged .agents/skills/"+templates.SkillName(step)+"/SKILL.md")
	}
	assert.NotContains(t, out, "updated ")
	assert.NotContains(t, out, "created ")
}

// TestInitAndUpdateInstallAreasSkill checks the areas skill lands with init and
// comes back with update after someone deletes it.
func TestInitAndUpdateInstallAreasSkill(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	path := h.path(".agents", "skills", "gv-areas", "SKILL.md")
	got, err := os.ReadFile(path) //nolint:gosec // test temp path
	require.NoError(t, err)
	assert.Equal(t, renderedSkill(t, "areas"), string(got))

	require.NoError(t, os.RemoveAll(h.path(".agents", "skills", "gv-areas")))
	out := h.mustRun("update")

	assert.Contains(t, out, "created  .agents/skills/gv-areas/SKILL.md")
	got, err = os.ReadFile(path) //nolint:gosec // test temp path
	require.NoError(t, err)
	assert.Equal(t, renderedSkill(t, "areas"), string(got))
}

// TestUpdateCreatesMissingSkill checks a deleted repo skill comes back.
func TestUpdateCreatesMissingSkill(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	require.NoError(t, os.RemoveAll(h.path(".agents", "skills", "gv-docs")))

	out := h.mustRun("update")

	assert.Contains(t, out, "created  .agents/skills/gv-docs/SKILL.md")
	got, err := os.ReadFile(h.path(".agents", "skills", "gv-docs", "SKILL.md"))
	require.NoError(t, err)
	assert.Equal(t, renderedSkill(t, "docs"), string(got))
}

// TestUpdateRejectsUnknownHarnessBeforeWriting checks a bad flag fails before
// any file changes.
func TestUpdateRejectsUnknownHarnessBeforeWriting(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	err := h.run("update", "--harness", "jules")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported harness")
	assert.NoFileExists(t, h.path("AGENTS.md"))
	assert.NoDirExists(t, h.path(".agents"))
}

// TestUpdateReturnsSkillReadError checks a file that cannot be read stops
// update with the skill path in the error.
func TestUpdateReturnsSkillReadError(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	require.NoError(t, os.Remove(h.path(".agents", "skills", "gv-propose", "SKILL.md")))
	require.NoError(t, os.Mkdir(h.path(".agents", "skills", "gv-propose", "SKILL.md"), 0o750))

	err := h.run("update")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "read .agents/skills/gv-propose/SKILL.md")
}
