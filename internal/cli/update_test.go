package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/managed"
	"github.com/kalverra/good-vibes/internal/templates"
)

// renderedSkill returns the bytes init and update write for a step, stamp and
// all. The test harness reports version 0.1.0.
func renderedSkill(t *testing.T, step string) string {
	t.Helper()
	content, err := templates.Render(templates.SkillFile(step), templates.Data{})
	require.NoError(t, err)
	return string(managed.Stamp(content, "0.1.0"))
}

// TestInitLeavesCopiesCurrent checks the stamps init writes match the binary
// that wrote them, so a fresh repo reports no drift.
func TestInitLeavesCopiesCurrent(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	report, err := managed.Inspect(h.dir, h.version)
	require.NoError(t, err)

	require.NotEmpty(t, report.Results)
	for _, res := range report.Results {
		assert.Equal(t, managed.Current, res.State, res.Copy.Path)
	}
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
		"lefthook.yml":    "pre-commit:\n  commands:\n    good-vibes:\n      run: good-vibes check --fast\n",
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

// TestUpdatePrintsHookNoticeForFilesWithoutFix checks each manager file that
// runs the check but not the fix gets one line, and the file stays as it was.
func TestUpdatePrintsHookNoticeForFilesWithoutFix(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		path    string
		manager string
		content string
	}{
		{
			name:    "lefthook",
			path:    "lefthook.yml",
			manager: templates.HookLefthook,
			content: "pre-commit:\n  commands:\n    good-vibes:\n      run: good-vibes check --fast\n",
		},
		{
			name:    "dot lefthook",
			path:    ".lefthook.yml",
			manager: templates.HookLefthook,
			content: "pre-commit:\n  commands:\n    good-vibes:\n      run: good-vibes check --fast\n",
		},
		{
			name:    "pre-commit",
			path:    ".pre-commit-config.yaml",
			manager: templates.HookPreCommit,
			content: "repos:\n  - repo: local\n    hooks:\n" +
				"      - id: good-vibes-fast\n        entry: good-vibes check --fast\n",
		},
		{
			name:    "husky",
			path:    ".husky/pre-commit",
			manager: templates.HookHusky,
			content: "good-vibes check --fast\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.mustRun("init")
			require.NoError(t, fsx.WriteFile(h.path(tc.path), []byte(tc.content)))

			out := h.mustRun("update")

			want := tc.path + " runs good-vibes check but not good-vibes fix; " +
				"run good-vibes hooks print " + tc.manager + " and merge the new snippet"
			assert.Contains(t, out, want)
			got, err := os.ReadFile(h.path(tc.path))
			require.NoError(t, err)
			assert.Equal(t, tc.content, string(got), "update leaves the hook file alone")
		})
	}
}

// TestUpdateSkipsHookNoticeWhenFixIsPresent checks a managed hook file needs no
// notice and no edit.
func TestUpdateSkipsHookNoticeWhenFixIsPresent(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	file, ok := templates.HookFile(templates.HookLefthook)
	require.True(t, ok)
	content, err := templates.Render(file, templates.Data{})
	require.NoError(t, err)
	require.NoError(t, fsx.WriteFile(h.path("lefthook.yml"), content))

	out := h.mustRun("update")

	assert.NotContains(t, out, "runs good-vibes check but not good-vibes fix")
	got, err := os.ReadFile(h.path("lefthook.yml"))
	require.NoError(t, err)
	assert.Equal(t, string(content), string(got))
}

// TestUpdateSkipsHookNoticeWithoutManagerFile checks a repo with no hook file
// gets no notice.
func TestUpdateSkipsHookNoticeWithoutManagerFile(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	out := h.mustRun("update")

	assert.NotContains(t, out, "runs good-vibes check but not good-vibes fix")
	assert.NotContains(t, out, "good-vibes hooks print")
}

// TestUpdateSkipsHookNoticeForForeignManagerFile checks a hook file that never
// mentions good-vibes gets no notice and no edit.
func TestUpdateSkipsHookNoticeForForeignManagerFile(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	content := "pre-commit:\n  commands:\n    test:\n      run: go test ./...\n"
	require.NoError(t, fsx.WriteFile(h.path("lefthook.yml"), []byte(content)))

	out := h.mustRun("update")

	assert.NotContains(t, out, "runs good-vibes check but not good-vibes fix")
	got, err := os.ReadFile(h.path("lefthook.yml"))
	require.NoError(t, err)
	assert.Equal(t, content, string(got))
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

// TestUpdateStampsMatchingUnstampedCopies checks update adds this binary's
// stamp to a copy whose body already matches, so the repo records a version
// without rewriting the text. A stamped copy keeps its stamp when the body is
// unchanged.
func TestUpdateStampsMatchingUnstampedCopies(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	raw, err := templates.Render(templates.SkillFile("propose"), templates.Data{})
	require.NoError(t, err)
	skillPath := h.path(".agents", "skills", "gv-propose", "SKILL.md")
	require.NoError(t, fsx.WriteFile(skillPath, raw))

	rendered, err := templates.Render(templates.TemplateAgents, templates.Data{})
	require.NoError(t, err)
	agentsPath := h.path("AGENTS.md")
	agents := "# Agents\n\n<!-- good-vibes:begin -->\n" +
		"<!-- Managed by `good-vibes init`. Edits inside this block are overwritten. -->\n\n" +
		strings.TrimSpace(string(rendered)) + "\n<!-- good-vibes:end -->\n"
	require.NoError(t, fsx.WriteFile(agentsPath, []byte(agents)))

	out := h.mustRun("update")

	assert.Contains(t, out, "updated  .agents/skills/gv-propose/SKILL.md")
	assert.Contains(t, out, "updated  AGENTS.md")
	got, err := os.ReadFile(skillPath) //nolint:gosec // test temp path
	require.NoError(t, err)
	assert.Equal(t, renderedSkill(t, "propose"), string(got), "a matching body gains a stamp")
	got, err = os.ReadFile(agentsPath) //nolint:gosec // test temp path
	require.NoError(t, err)
	assert.Contains(t, string(got), "<!-- Managed by good-vibes v0.1.0.")
	assert.Contains(t, string(got), strings.TrimSpace(string(rendered)))

	again := h.mustRun("update")
	assert.Contains(t, again, "unchanged .agents/skills/gv-propose/SKILL.md")
	assert.Contains(t, again, "unchanged AGENTS.md")
	assert.NotContains(t, again, "updated ")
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

// TestUpdateRefusesNewerCopies checks update will not downgrade a repo stamped
// by a newer release, and that --allow-downgrade replaces the copy.
func TestUpdateRefusesNewerCopies(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	path := h.path(".agents", "skills", "gv-propose", "SKILL.md")
	content, err := templates.Render(templates.SkillFile("propose"), templates.Data{})
	require.NoError(t, err)
	newer := managed.Stamp(append(content, []byte("newer rule\n")...), "9.0.0")
	require.NoError(t, fsx.WriteFile(path, newer))

	err = h.run("update")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "repo copies were written by v9.0.0")
	assert.Contains(t, err.Error(), "newer than this binary (v0.1.0)")
	assert.Contains(t, err.Error(), "--allow-downgrade")
	got, err := os.ReadFile(path) //nolint:gosec // test temp path
	require.NoError(t, err)
	assert.Equal(t, string(newer), string(got), "a refused update writes nothing")

	out := h.mustRun("update", "--allow-downgrade")

	assert.Contains(t, out, "updated  .agents/skills/gv-propose/SKILL.md")
	got, err = os.ReadFile(path) //nolint:gosec // test temp path
	require.NoError(t, err)
	assert.Equal(t, renderedSkill(t, "propose"), string(got))
}

// TestUpdateProceedsWhenDirectionIsUnknownOrLocal checks a local edit or a
// non-semver stamp does not block a refresh, because the newer side is unknown
// or the edit is not a release that should be preserved.
func TestUpdateProceedsWhenDirectionIsUnknownOrLocal(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		stamp string
	}{
		{name: "edited", stamp: "0.1.0"},
		{name: "differs", stamp: "dev"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.mustRun("init")
			path := h.path(".agents", "skills", "gv-propose", "SKILL.md")
			content, err := templates.Render(templates.SkillFile("propose"), templates.Data{})
			require.NoError(t, err)
			edited := managed.Stamp(append(content, []byte("local rule\n")...), tc.stamp)
			require.NoError(t, fsx.WriteFile(path, edited))

			out := h.mustRun("update")

			assert.Contains(t, out, "updated  .agents/skills/gv-propose/SKILL.md")
			got, err := os.ReadFile(path) //nolint:gosec // test temp path
			require.NoError(t, err)
			assert.Equal(t, renderedSkill(t, "propose"), string(got))
		})
	}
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
