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

// oldSkillText renders a skill the way an older init wrote it: the bare step in
// the name field and everything else unchanged.
func oldSkillText(t *testing.T, step string) string {
	t.Helper()
	content, err := templates.Render(templates.SkillFile(step), templates.Data{})
	require.NoError(t, err)
	old := strings.Replace(string(content), "name: "+templates.SkillName(step), "name: "+step, 1)
	require.NotEqual(t, string(content), old, "fixture needs an unprefixed name")
	return old
}

// writeOldSkill writes a bare .agents/skills/<step>/SKILL.md fixture.
func writeOldSkill(t *testing.T, h *harness, step, content string) {
	t.Helper()
	require.NoError(t, fsx.WriteFile(h.path(".agents", "skills", step, "SKILL.md"), []byte(content)))
}

// linkOldSkill writes the relative .claude/skills/<step> symlink an older init
// made.
func linkOldSkill(t *testing.T, h *harness, step string) {
	t.Helper()
	link := h.path(".claude", "skills", step)
	require.NoError(t, fsx.MkdirAll(filepath.Dir(link)))
	target := filepath.Join("..", "..", ".agents", "skills", step)
	require.NoError(t, os.Symlink(target, link))
}

// oldStubText is the stub an older `skills install` wrote.
func oldStubText(t *testing.T, step string) string {
	t.Helper()
	return "---\nname: " + templates.LegacyStubName(step) + "\ndescription: an old stub\n---\n\n" +
		templates.StubMarker + "\n\nRun `good-vibes guide " + step + "` and follow its output.\n"
}

// TestInitMigratesLegacySkills lays out a repo the old way, with a bare folder
// and symlink per embedded skill, and checks init leaves only the gv- names. A
// hand-edited skill survives the move.
func TestInitMigratesLegacySkills(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	for _, step := range templates.SkillNames() {
		writeOldSkill(t, h, step, oldSkillText(t, step))
		linkOldSkill(t, h, step)
	}
	edited := oldSkillText(t, "propose") + "\nOur own rule: ask first.\n"
	require.NoError(t, fsx.WriteFile(h.path(".agents/skills/propose/SKILL.md"), []byte(edited)))

	out := h.mustRun("init", "--harness", "claude")

	assert.Contains(t, out, "moved    .agents/skills/propose -> .agents/skills/gv-propose")
	for _, step := range templates.SkillNames() {
		assert.NoDirExists(t, h.path(".agents", "skills", step), "the bare folder is gone")
		content, err := os.ReadFile(h.path(".agents", "skills", templates.SkillName(step), "SKILL.md"))
		require.NoError(t, err)
		assert.Contains(t, string(content), "name: "+templates.SkillName(step))
		assert.NoDirExists(t, h.path(".claude", "skills", step), "the bare link is gone")
		target, err := os.Readlink(h.path(".claude", "skills", templates.SkillName(step)))
		require.NoError(t, err)
		assert.Equal(t,
			filepath.Join("..", "..", ".agents", "skills", templates.SkillName(step)),
			target,
			"the new link points at the moved folder")
	}
	content, err := os.ReadFile(h.path(".agents/skills/gv-propose/SKILL.md"))
	require.NoError(t, err)
	assert.Contains(t, string(content), "Our own rule: ask first.", "a hand edit survives the move")
}

// TestInitRemovesOnlyIdenticalCopiedLinks checks a copied harness folder goes
// only when it matches the moved skill byte for byte. Anything else is left and
// the new link is still written.
func TestInitRemovesOnlyIdenticalCopiedLinks(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	for _, step := range templates.SkillNames() {
		writeOldSkill(t, h, step, oldSkillText(t, step))
	}
	require.NoError(t, fsx.WriteFile(
		h.path(".claude/skills/propose/SKILL.md"), []byte(oldSkillText(t, "propose"))))
	require.NoError(t, fsx.WriteFile(
		h.path(".claude/skills/design/SKILL.md"), []byte("# Our own design copy\n")))

	out := h.mustRun("init", "--harness", "claude")

	assert.NoDirExists(t, h.path(".claude/skills/propose"), "the identical copy is replaced")
	assert.DirExists(t, h.path(".claude/skills/design"), "a copy good-vibes did not write stays")
	assert.Contains(t, out, "left     .claude/skills/design (not the skill good-vibes moved)")
	assert.FileExists(t, h.path(".claude/skills/gv-design/SKILL.md"), "the new link is written anyway")
}

// TestInitLeavesForeignLegacySkill checks a bare folder whose name field is not
// the step stays, and the new embedded skill is written beside it.
func TestInitLeavesForeignLegacySkill(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	foreign := "---\nname: my-design\ndescription: someone else's skill\n---\n\n# Mine\n"
	writeOldSkill(t, h, "design", foreign)

	out := h.mustRun("init")

	assert.Contains(t, out, "left     .agents/skills/design (not a good-vibes skill)")
	content, err := os.ReadFile(h.path(".agents/skills/design/SKILL.md"))
	require.NoError(t, err)
	assert.Equal(t, foreign, string(content))
	assert.FileExists(t, h.path(".agents/skills/gv-design/SKILL.md"))
}

// TestInitWarnsWhenBothSkillNamesExist checks nothing is deleted when the old
// and new folders are both there.
func TestInitWarnsWhenBothSkillNamesExist(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	old := oldSkillText(t, "propose")
	writeOldSkill(t, h, "propose", old)
	newer := "---\nname: gv-propose\ndescription: ours now\n---\n\n# New\n"
	require.NoError(t, fsx.WriteFile(h.path(".agents/skills/gv-propose/SKILL.md"), []byte(newer)))

	out := h.mustRun("init")

	assert.Contains(t, out,
		"warning  .agents/skills/propose and .agents/skills/gv-propose both exist; left both")
	content, err := os.ReadFile(h.path(".agents/skills/propose/SKILL.md"))
	require.NoError(t, err)
	assert.Equal(t, old, string(content), "the old folder is untouched")
	content, err = os.ReadFile(h.path(".agents/skills/gv-propose/SKILL.md"))
	require.NoError(t, err)
	assert.Equal(t, newer, string(content), "the new folder is untouched")
}

// TestInitMigrationIsIdempotent checks a second run finds nothing to move and
// reports the skills as skipped.
func TestInitMigrationIsIdempotent(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	for _, step := range templates.SkillNames() {
		writeOldSkill(t, h, step, oldSkillText(t, step))
		linkOldSkill(t, h, step)
	}
	h.mustRun("init", "--harness", "claude")

	out := h.mustRun("init", "--harness", "claude")

	assert.NotContains(t, out, "moved")
	assert.NotContains(t, out, "removed")
	assert.NotContains(t, out, "warning")
	assert.NotContains(t, out, "left")
	for _, step := range templates.SkillNames() {
		assert.Contains(t, out,
			"skipped  .agents/skills/"+templates.SkillName(step)+"/SKILL.md (exists)")
		assert.NoDirExists(t, h.path(".agents", "skills", step))
	}
}

// TestSkillsInstallMigratesLegacyStubs checks a marked good-vibes-<step> stub
// is removed before the gv-<step> stub is written, and an unmarked one stays.
func TestSkillsInstallMigratesLegacyStubs(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	legacy := h.homePath(".claude", "skills", templates.LegacyStubName("propose"), "SKILL.md")
	require.NoError(t, fsx.WriteFile(legacy, []byte(oldStubText(t, "propose"))))
	foreign := h.homePath(".claude", "skills", templates.LegacyStubName("design"), "SKILL.md")
	require.NoError(t, fsx.WriteFile(foreign, []byte("# Our own design\n")))

	out := h.mustRun("skills", "install", "--harness", "claude")

	assert.Contains(t, out, "removed  ~/.claude/skills/good-vibes-propose/SKILL.md (old name)")
	assert.NoDirExists(t, h.homePath(".claude", "skills", "good-vibes-propose"))
	assert.FileExists(t, h.homePath(".claude", "skills", "gv-propose", "SKILL.md"))
	assert.Contains(t, out,
		"skipped  ~/.claude/skills/good-vibes-design/SKILL.md (not managed by good-vibes)")
	assert.FileExists(t, foreign, "an unmarked old stub stays")
	assert.FileExists(t, h.homePath(".claude", "skills", "gv-design", "SKILL.md"))
}

// TestSkillsRemoveMigratesLegacyStubs checks remove deletes both old and new
// marked stubs, and leaves an unmarked old one.
func TestSkillsRemoveMigratesLegacyStubs(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("skills", "install", "--harness", "claude")
	legacy := h.homePath(".claude", "skills", templates.LegacyStubName("propose"), "SKILL.md")
	require.NoError(t, fsx.WriteFile(legacy, []byte(oldStubText(t, "propose"))))
	foreign := h.homePath(".claude", "skills", templates.LegacyStubName("close"), "SKILL.md")
	require.NoError(t, fsx.WriteFile(foreign, []byte("# Our own close\n")))

	out := h.mustRun("skills", "remove", "--harness", "claude")

	assert.Contains(t, out, "removed  ~/.claude/skills/good-vibes-propose/SKILL.md (old name)")
	assert.NoDirExists(t, h.homePath(".claude", "skills", "good-vibes-propose"))
	assert.NoFileExists(t, h.homePath(".claude", "skills", "gv-propose", "SKILL.md"))
	assert.NoDirExists(t, h.homePath(".claude", "skills", "gv-propose"))
	assert.Contains(t, out,
		"skipped  ~/.claude/skills/good-vibes-close/SKILL.md (not managed by good-vibes)")
	assert.FileExists(t, foreign, "an unmarked old stub stays")
	assert.NoFileExists(t, h.homePath(".claude", "skills", "gv-design", "SKILL.md"))
}
