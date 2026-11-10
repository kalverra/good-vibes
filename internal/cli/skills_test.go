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

// TestSkillsInstallWritesStubs covers the missing-file state: five managed
// stubs land under the harness folder and never in the project.
func TestSkillsInstallWritesStubs(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	out := h.mustRun("skills", "install", "--harness", "claude")

	require.Len(t, templates.SkillNames(), 5)
	for _, skill := range templates.SkillNames() {
		path := h.homePath(".claude", "skills", templates.StubName(skill), "SKILL.md")
		assert.FileExists(t, path)
		content, err := os.ReadFile(path) //nolint:gosec // test temp home
		require.NoError(t, err)
		assert.Contains(t, string(content), templates.StubMarker)
		want, err := templates.StubSkill(skill)
		require.NoError(t, err)
		assert.Equal(t, string(want), string(content))
	}
	assert.Contains(t, out, "created  ~/.claude/skills/good-vibes-propose/SKILL.md")

	for _, dir := range []string{".claude", ".agents", ".config", ".gemini"} {
		assert.NoDirExists(t, h.path(dir), "nothing may land in the project dir")
	}
}

// TestSkillsInstallSecondRunUnchanged checks the managed-file state: a rerun
// only refreshes descriptions and reports the files as unchanged.
func TestSkillsInstallSecondRunUnchanged(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("skills", "install", "--harness", "claude")

	out := h.mustRun("skills", "install", "--harness", "claude")

	assert.Equal(t, len(templates.SkillNames()), strings.Count(out, "unchanged "))
	assert.NotContains(t, out, "created")
}

// TestSkillsInstallSkipsForeign checks a file without the marker is left
// alone, and --force replaces it.
func TestSkillsInstallSkipsForeign(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	foreign := h.homePath(".claude", "skills", "good-vibes-propose", "SKILL.md")
	require.NoError(t, fsx.WriteFile(foreign, []byte("# My own propose\n")))

	out := h.mustRun("skills", "install", "--harness", "claude")
	assert.Contains(t, out, "skipped  ~/.claude/skills/good-vibes-propose/SKILL.md (not managed by good-vibes)")
	content, err := os.ReadFile(foreign) //nolint:gosec // test temp home
	require.NoError(t, err)
	assert.Equal(t, "# My own propose\n", string(content))
	assert.FileExists(t, h.homePath(".claude", "skills", "good-vibes-design", "SKILL.md"),
		"a foreign file does not stop the other stubs")

	out = h.mustRun("skills", "install", "--harness", "claude", "--force")
	assert.Contains(t, out, "replaced ~/.claude/skills/good-vibes-propose/SKILL.md (not managed)")
	content, err = os.ReadFile(foreign) //nolint:gosec // test temp home
	require.NoError(t, err)
	assert.Contains(t, string(content), templates.StubMarker)
	assert.NotContains(t, string(content), "My own propose")
}

// TestSkillsInstallRefreshesManaged checks a managed stub with old text is
// rewritten instead of skipped.
func TestSkillsInstallRefreshesManaged(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	stale := h.homePath(".claude", "skills", "good-vibes-propose", "SKILL.md")
	require.NoError(t, fsx.WriteFile(stale, []byte("---\nname: good-vibes-propose\n---\n\n"+templates.StubMarker+"\n")))

	out := h.mustRun("skills", "install", "--harness", "claude")

	assert.Contains(t, out, "updated  ~/.claude/skills/good-vibes-propose/SKILL.md")
	content, err := os.ReadFile(stale) //nolint:gosec // test temp home
	require.NoError(t, err)
	want, err := templates.StubSkill("propose")
	require.NoError(t, err)
	assert.Equal(t, string(want), string(content))
}

// TestSkillsRemoveDeletesOnlyManaged checks remove deletes managed stubs,
// prunes their folders, and leaves a foreign file.
func TestSkillsRemoveDeletesOnlyManaged(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("skills", "install", "--harness", "claude")
	foreign := h.homePath(".claude", "skills", "good-vibes-propose", "SKILL.md")
	require.NoError(t, fsx.WriteFile(foreign, []byte("# My own propose\n")))

	out := h.mustRun("skills", "remove", "--harness", "claude")

	assert.Contains(t, out, "skipped  ~/.claude/skills/good-vibes-propose/SKILL.md (not managed by good-vibes)")
	assert.FileExists(t, foreign)
	for _, skill := range templates.SkillNames() {
		if skill == "propose" {
			continue
		}
		path := h.homePath(".claude", "skills", templates.StubName(skill), "SKILL.md")
		assert.NoFileExists(t, path)
		assert.NoDirExists(t, filepath.Dir(path), "the empty stub folder is pruned")
	}
}

// TestSkillsRemoveWhenAbsent checks remove succeeds when nothing was installed.
func TestSkillsRemoveWhenAbsent(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	out := h.mustRun("skills", "remove", "--harness", "claude")

	assert.Empty(t, out)
}

// TestSkillsDirWritesGivenFolder checks --dir is the harness-agnostic escape
// hatch.
func TestSkillsDirWritesGivenFolder(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	custom := filepath.Join(h.home, "custom-skills")

	out := h.mustRun("skills", "install", "--dir", custom)

	assert.Contains(t, out, filepath.Join(custom, "good-vibes-propose", "SKILL.md"))
	assert.FileExists(t, filepath.Join(custom, "good-vibes-propose", "SKILL.md"))
	assert.NoDirExists(t, h.path(".claude"))

	out = h.mustRun("skills", "remove", "--dir", custom)
	assert.Contains(t, out, "removed  "+filepath.Join(custom, "good-vibes-propose", "SKILL.md"))
	assert.NoDirExists(t, filepath.Join(custom, "good-vibes-propose"))
}

// TestSkillsInstallDefaultsToExistingHarnessFolders checks no --harness means
// every harness whose user folder already exists.
func TestSkillsInstallDefaultsToExistingHarnessFolders(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.MkdirAll(h.homePath(".claude", "skills")))
	require.NoError(t, fsx.MkdirAll(h.homePath(".config", "opencode", "skills")))

	h.mustRun("skills", "install")

	assert.FileExists(t, h.homePath(".claude", "skills", "good-vibes-propose", "SKILL.md"))
	assert.FileExists(t, h.homePath(".config", "opencode", "skills", "good-vibes-propose", "SKILL.md"))
	assert.NoDirExists(t, h.homePath(".gemini"), "a harness folder that does not exist is skipped")
	assert.NoDirExists(t, h.homePath(".agents"), "a harness folder that does not exist is skipped")
}

// TestSkillsInstallWithoutHarnessFolders checks the command explains how to
// pick a folder instead of silently writing nowhere.
func TestSkillsInstallWithoutHarnessFolders(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	err := h.run("skills", "install")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no harness skill folders found")
	assert.Contains(t, err.Error(), "--harness")
	assert.Contains(t, err.Error(), "--dir")
}

// TestSkillsRejectsUnknownHarness checks an unknown name fails and lists the
// supported harnesses.
func TestSkillsRejectsUnknownHarness(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	err := h.run("skills", "install", "--harness", "jules")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `unknown harness "jules"`)
	for _, name := range []string{"agy", "claude", "codex", "opencode"} {
		assert.Contains(t, err.Error(), name)
	}
}

// TestSkillsRejectsBothTargets checks --harness and --dir cannot disagree.
func TestSkillsRejectsBothTargets(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	err := h.run("skills", "install", "--harness", "claude", "--dir", h.home)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "either --harness or --dir")
}
