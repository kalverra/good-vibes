package cli_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/managed"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/templates"
)

// TestUninstallDryRunListsInitFiles checks every class init writes appears in
// the plan and that a dry run changes nothing.
func TestUninstallDryRunListsInitFiles(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init", "--harness", "claude")

	before := snapshotTree(t, h.dir)
	out := h.mustRun("uninstall", "--dry-run")
	after := snapshotTree(t, h.dir)

	assert.Equal(t, before, after, "a dry run must not write")
	for _, want := range []string{
		"good-vibes.toml",
		"rumdl.toml",
		"REVIEW.md",
		"ARCHITECTURE.md",
		"GLOSSARY.md",
		".agents/skills/gv-propose",
		".agents/skills/gv-configure",
		".claude/skills/gv-propose",
		"changes/.gitkeep",
		"docs/.gitkeep",
		"docs/runbooks/.gitkeep",
		"AGENTS.md (managed block",
		".rumdl_cache/",
		".good-vibes/",
		"good-vibes.local.toml",
	} {
		assert.Contains(t, out, want)
	}
	assert.Contains(t, out, "dry run: nothing was changed")
}

// TestUninstallDryRunAfterUpdate checks update's refreshed skills and links are
// still recognized as managed.
func TestUninstallDryRunAfterUpdate(t *testing.T) {
	t.Parallel()
	t.Run("after init", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		h.mustRun("init", "--harness", "claude")
		h.mustRun("update", "--harness", "claude")

		out := h.mustRun("uninstall", "--dry-run")

		assert.Contains(t, out, ".agents/skills/gv-propose")
		assert.Contains(t, out, ".claude/skills/gv-propose")
	})

	t.Run("update alone", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		h.mustRun("update", "--harness", "claude")

		out := h.mustRun("uninstall", "--dry-run")

		assert.Contains(t, out, ".agents/skills/gv-propose")
		assert.Contains(t, out, ".claude/skills/gv-propose")
		assert.Contains(t, out, "AGENTS.md (managed block")
		assert.NotContains(t, out, "good-vibes.toml")
	})
}

// TestUninstallDryRunSite checks every starter file and ignore entry is found.
func TestUninstallDryRunSite(t *testing.T) {
	t.Parallel()
	for _, site := range []string{"hugo", "mkdocs"} {
		t.Run(site, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.mustRun("init", "--site", site)

			out := h.mustRun("uninstall", "--dry-run")

			files, err := templates.SiteFiles(site)
			require.NoError(t, err)
			for _, file := range files {
				assert.Contains(t, out, file)
			}
			starter, ok := templates.LookupSite(site)
			require.True(t, ok)
			for _, entry := range starter.Ignore {
				assert.Contains(t, out, entry)
			}
		})
	}
}

// TestUninstallDryRunKeepsEditedFiles checks an edited config is asked about and
// a filled-in high-level doc is kept.
func TestUninstallDryRunKeepsEditedFiles(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	appendFile(t, h.path("good-vibes.toml"), "\n# local choice\n")
	appendFile(t, h.path("rumdl.toml"), "\n# local choice\n")
	appendFile(t, h.path("ARCHITECTURE.md"), "\nOur API is a queue.\n")

	out := h.mustRun("uninstall", "--dry-run")

	assert.Contains(t, out, "ask:")
	assert.Contains(t, out, "good-vibes.toml (edited; kept unless you say yes)")
	assert.Contains(t, out, "rumdl.toml (edited; kept unless you say yes)")
	assert.Contains(t, out, "ARCHITECTURE.md (has person text)")
	assert.FileExists(t, h.path("good-vibes.toml"))
}

// TestUninstallConfigMatchesAcrossVersions checks an untouched config is
// removed whatever release wrote its min_version, and an edit elsewhere still
// asks.
func TestUninstallConfigMatchesAcrossVersions(t *testing.T) {
	t.Parallel()
	t.Run("commented example from a pre-floor init", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		h.mustRun("init")
		want, err := templates.Render(templates.TemplateConfig, templates.Data{})
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(h.path("good-vibes.toml"), want, 0o600))

		out := h.mustRun("uninstall", "--dry-run")

		assert.Contains(t, out, "good-vibes.toml (matches the embedded config)")
		assert.NotContains(t, out, "good-vibes.toml (edited; kept unless you say yes)")
	})

	t.Run("floor from another minor", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		h.version = "v0.4.2"
		h.mustRun("init")
		content, err := os.ReadFile(h.path("good-vibes.toml"))
		require.NoError(t, err)
		assert.Contains(t, string(content), `min_version = "0.4.0"`)

		h.version = "v0.5.1"
		out := h.mustRun("uninstall", "--dry-run")

		assert.Contains(t, out, "good-vibes.toml (matches the embedded config)")
		assert.NotContains(t, out, "good-vibes.toml (edited; kept unless you say yes)")
	})

	t.Run("hand-raised floor still matches", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		h.mustRun("init")
		content, err := os.ReadFile(h.path("good-vibes.toml"))
		require.NoError(t, err)
		raised := strings.Replace(string(content), `min_version = "0.1.0"`, `min_version = "0.4.0"`, 1)
		writeFile(t, h.path("good-vibes.toml"), raised)

		h.version = "v0.6.0"
		out := h.mustRun("uninstall", "--dry-run")

		assert.Contains(t, out, "good-vibes.toml (matches the embedded config)")
		assert.NotContains(t, out, "good-vibes.toml (edited; kept unless you say yes)")
	})

	t.Run("other edit still asks", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		h.mustRun("init")
		appendFile(t, h.path("good-vibes.toml"), "\n# local choice\n")

		out := h.mustRun("uninstall", "--dry-run")

		assert.Contains(t, out, "good-vibes.toml (edited; kept unless you say yes)")
		assert.NotContains(t, out, "good-vibes.toml (matches the embedded config)")
	})
}

// TestUninstallDryRunKeepsForeignClaudeFiles checks person files under .claude
// are neither removed nor listed as ours.
func TestUninstallDryRunKeepsForeignClaudeFiles(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init", "--harness", "claude")

	require.NoError(t, os.Remove(h.path(".claude", "skills", "gv-propose")))
	require.NoError(t, os.MkdirAll(h.path(".claude", "skills", "other"), 0o750))
	writeFile(t, h.path(".claude", "skills", "other", "SKILL.md"), "# Other\n")
	writeFile(t, h.path(".claude", "settings.json"), "{}\n")

	out := h.mustRun("uninstall", "--dry-run")

	assert.NotContains(t, out, ".claude/skills/other")
	assert.NotContains(t, out, ".claude/settings.json")
	assert.Contains(t, out, ".claude/skills/gv-design")
}

// TestUninstallDryRunKeepsDirectoryLevelSkillsLink checks a .claude/skills
// symlink is named instead of being treated as per-skill links.
func TestUninstallDryRunKeepsDirectoryLevelSkillsLink(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, os.MkdirAll(h.path(".agents", "skills"), 0o750))
	require.NoError(t, os.MkdirAll(h.path(".claude"), 0o750))
	require.NoError(t, os.Symlink(filepath.Join("..", ".agents", "skills"), h.path(".claude", "skills")))
	h.mustRun("init", "--harness", "claude", "--force")

	out := h.mustRun("uninstall", "--dry-run")

	assert.Contains(t, out, ".claude/skills (directory-level symlink a person made)")
	assert.NotContains(t, out, ".claude/skills/gv-")
}

// TestUninstallDryRunFindsManagedBlocks checks both managed-block files are
// found by marker and an incomplete block is kept with an explanation.
func TestUninstallDryRunFindsManagedBlocks(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	writeFile(t, h.path("AGENTS.md"), "# My agents\n\nKeep this rule.\n")
	h.mustRun("init")
	block := managed.WrapBlock(managed.Stamp([]byte("block body"), "0.1.0"))
	writeFile(t, h.path("CLAUDE.md"), "# Claude\n\n"+string(block))

	out := h.mustRun("uninstall", "--dry-run")

	assert.Contains(t, out, "AGENTS.md (managed block")
	assert.Contains(t, out, "CLAUDE.md (managed block")

	t.Run("incomplete block", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		h.mustRun("init")
		writeFile(t, h.path("AGENTS.md"), "# Agents\n\n"+managed.AgentsBlockBegin+"\n")

		out := h.mustRun("uninstall", "--dry-run")

		assert.Contains(t, out, "incomplete good-vibes block")
		assert.Contains(t, out, ".agents/skills/gv-propose", "the rest of the plan still applies")
	})
}

// TestUninstallDryRunKeepsLiveIgnoreEntries checks an ignored path that still
// exists keeps its entry.
func TestUninstallDryRunKeepsLiveIgnoreEntries(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	require.NoError(t, os.MkdirAll(h.path(".good-vibes", "runs"), 0o750))
	require.NoError(t, os.MkdirAll(h.path(".rumdl_cache"), 0o750))
	writeFile(t, h.path("good-vibes.local.toml"), "")

	out := h.mustRun("uninstall", "--dry-run")

	assert.Contains(t, out, "still covers .good-vibes")
	assert.Contains(t, out, "still covers good-vibes.local.toml")
	assert.Contains(t, out, "still covers .rumdl_cache")
}

// TestUninstallRefusesActiveRun checks a running run blocks uninstall and
// nothing is written.
func TestUninstallRefusesActiveRun(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	run, err := orchestrate.NewStore(h.dir).New("busy-change", "", fixedNow)
	require.NoError(t, err)

	err = h.run("uninstall", "--dry-run")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "busy-change")
	assert.Contains(t, err.Error(), run.ID)
	assert.Contains(t, err.Error(), "good-vibes status busy-change")
	assert.FileExists(t, h.path("good-vibes.toml"))
}

// TestUninstallDryRunNothingToRemove checks a clean repo reports the empty plan.
func TestUninstallDryRunNothingToRemove(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	out := h.mustRun("uninstall", "--dry-run")

	assert.Contains(t, out, "nothing to remove")
}

// TestUninstallDryRunCustomLayout checks .gitkeep markers are found in the
// configured changes and docs folders.
func TestUninstallDryRunCustomLayout(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	sets := []string{"--set", "change.dir=work", "--set", "docs.root=manual"}
	h.mustRun(append([]string{"init"}, sets...)...)

	out := h.mustRun(append([]string{"uninstall", "--dry-run"}, sets...)...)

	assert.Contains(t, out, "work/.gitkeep")
	assert.Contains(t, out, "manual/.gitkeep")
	assert.Contains(t, out, "manual/runbooks/.gitkeep")
}

// TestUninstallRoundTrip checks a repo init wrote is cleaned of every file
// init owns, with and without a site starter.
func TestUninstallRoundTrip(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		args   []string
		update bool
	}{
		{name: "no site", args: nil},
		{name: "hugo", args: []string{"--site", "hugo"}},
		{name: "mkdocs", args: []string{"--site", "mkdocs"}},
		{name: "harness", args: []string{"--harness", "claude"}},
		{name: "after update", args: []string{"--harness", "claude"}, update: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.mustRun(append([]string{"init"}, tt.args...)...)
			if tt.update {
				h.mustRun("update", "--harness", "claude")
			}

			h.mustRun("uninstall", "--yes")

			assert.Empty(t, snapshotTree(t, h.dir))
		})
	}
}

// TestUninstallPreservesExistingRepoFiles checks person text around the managed
// block and .gitignore entries survives byte for byte.
func TestUninstallPreservesExistingRepoFiles(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	agents := "# My agents\n\nKeep this rule.\n"
	claude := "# Claude\n\nUse short answers.\n"
	ignore := "# local ignores\n*.log\nbuild/\n"
	writeFile(t, h.path("AGENTS.md"), agents)
	writeFile(t, h.path("CLAUDE.md"), claude)
	writeFile(t, h.path(".gitignore"), ignore)

	h.mustRun("init")

	// A sibling change points CLAUDE.md at the same managed block init writes
	// in AGENTS.md. Uninstall must strip only the block.
	block := managed.WrapBlock(managed.Stamp([]byte("block body"), "0.1.0"))
	writeFile(t, h.path("CLAUDE.md"), claude+"\n"+string(block))

	out := h.mustRun("uninstall", "--yes")

	assert.Contains(t, out, "AGENTS.md (removed managed block)")
	assert.Contains(t, out, "CLAUDE.md (removed managed block)")
	assert.Contains(t, out, ".gitignore (dropped")
	for path, want := range map[string]string{
		"AGENTS.md":  agents,
		"CLAUDE.md":  claude,
		".gitignore": ignore,
	} {
		got, err := os.ReadFile(h.path(path))
		require.NoError(t, err, path)
		assert.Equal(t, want, string(got), path)
	}
	assert.NoDirExists(t, h.path(".agents"))
	assert.NoFileExists(t, h.path("good-vibes.toml"))
}

// TestUninstallRemovesBlockOnlyFile checks a file that holds only the managed
// block is removed rather than left empty.
func TestUninstallRemovesBlockOnlyFile(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	block := managed.WrapBlock(managed.Stamp([]byte("block body"), "0.1.0"))
	writeFile(t, h.path("CLAUDE.md"), string(block))

	h.mustRun("uninstall", "--yes")

	assert.NoFileExists(t, h.path("CLAUDE.md"))
}

// TestUninstallKeepsIncompleteBlock checks a file with one marker is reported
// and left alone while the rest of the plan still applies.
func TestUninstallKeepsIncompleteBlock(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	incomplete := "# Agents\n\n" + managed.AgentsBlockBegin + "\n"
	writeFile(t, h.path("AGENTS.md"), incomplete)

	out := h.mustRun("uninstall", "--yes")

	assert.Contains(t, out, "incomplete good-vibes block")
	content, err := os.ReadFile(h.path("AGENTS.md"))
	require.NoError(t, err)
	assert.Equal(t, incomplete, string(content))
	assert.NoDirExists(t, h.path(".agents"))
}

// TestUninstallKeepsRuntimeIgnoreEntry checks .good-vibes/ stays and keeps its
// ignore entry, while the rumdl section with no path left goes.
func TestUninstallKeepsRuntimeIgnoreEntry(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	writeFile(t, h.path(".good-vibes", "runs", "run.json"), "{}\n")

	h.mustRun("uninstall", "--yes")

	assert.DirExists(t, h.path(".good-vibes"))
	content, err := os.ReadFile(h.path(".gitignore"))
	require.NoError(t, err)
	ignore := string(content)
	assert.Contains(t, ignore, "# good-vibes runtime state")
	assert.Contains(t, ignore, ".good-vibes/")
	assert.NotContains(t, ignore, "good-vibes.local.toml")
	assert.NotContains(t, ignore, "# rumdl cache")
	assert.NotContains(t, ignore, ".rumdl_cache/")
}

// TestUninstallAsksBeforeEditedFile checks a no keeps an edited config and a
// yes removes it. A matched file is still removed after the confirm.
func TestUninstallAsksBeforeEditedFile(t *testing.T) {
	t.Parallel()
	t.Run("no keeps", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		h.mustRun("init")
		appendFile(t, h.path("good-vibes.toml"), "\n# local choice\n")
		appendFile(t, h.path("rumdl.toml"), "\n# local choice\n")
		h.ask = func(question string) (bool, error) {
			return !strings.HasPrefix(question, "Remove edited"), nil
		}

		out := h.mustRun("uninstall")

		assert.NotContains(t, out, "removed  good-vibes.toml")
		assert.FileExists(t, h.path("good-vibes.toml"))
		assert.FileExists(t, h.path("rumdl.toml"))
		assert.NoFileExists(t, h.path("ARCHITECTURE.md"), "matched files still go")
	})

	t.Run("yes removes", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		h.mustRun("init")
		appendFile(t, h.path("good-vibes.toml"), "\n# local choice\n")
		h.ask = func(string) (bool, error) { return true, nil }

		h.mustRun("uninstall")

		assert.NoFileExists(t, h.path("good-vibes.toml"))
	})
}

// TestUninstallYesKeepsEditedFiles checks --yes removes matched files but never
// an edited one.
func TestUninstallYesKeepsEditedFiles(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	appendFile(t, h.path("good-vibes.toml"), "\n# local choice\n")
	appendFile(t, h.path("rumdl.toml"), "\n# local choice\n")

	h.mustRun("uninstall", "--yes")

	assert.FileExists(t, h.path("good-vibes.toml"))
	assert.FileExists(t, h.path("rumdl.toml"))
	assert.NoFileExists(t, h.path("ARCHITECTURE.md"))
}

// TestUninstallKeepsPersonContent checks a filled doc, an ADR, and an active
// change folder survive with their folders.
func TestUninstallKeepsPersonContent(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	appendFile(t, h.path("ARCHITECTURE.md"), "\nOur API is a queue.\n")
	writeFile(t, h.path("docs", "decisions", "adr-1.md"), "# One decision\n")
	writeFile(t, h.path("changes", "rate-limit", "proposal.md"), "# Why\n")

	out := h.mustRun("uninstall", "--yes")

	assert.Contains(t, out, "ARCHITECTURE.md (has person text)")
	assert.Contains(t, out, "holds 1 doc(s)")
	assert.Contains(t, out, "holds 1 active change(s)")
	assert.FileExists(t, h.path("ARCHITECTURE.md"))
	assert.FileExists(t, h.path("docs", "decisions", "adr-1.md"))
	assert.FileExists(t, h.path("changes", "rate-limit", "proposal.md"))
	assert.NoFileExists(t, h.path("GLOSSARY.md"))
}

// TestUninstallKeepsForeignClaudeFiles checks person files under .claude keep
// the folder alive after the managed links go.
func TestUninstallKeepsForeignClaudeFiles(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init", "--harness", "claude")
	writeFile(t, h.path(".claude", "skills", "other", "SKILL.md"), "# Other\n")
	writeFile(t, h.path(".claude", "settings.json"), "{}\n")

	h.mustRun("uninstall", "--yes")

	assert.NoFileExists(t, h.path(".claude", "skills", "gv-propose"))
	assert.NoFileExists(t, h.path(".agents"))
	assert.FileExists(t, h.path(".claude", "skills", "other", "SKILL.md"))
	assert.FileExists(t, h.path(".claude", "settings.json"))
}

// TestUninstallRefusesWithoutTerminal checks a plan with no TTY and no --yes
// writes nothing.
func TestUninstallRefusesWithoutTerminal(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	err := h.run("uninstall")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "pass --yes or --dry-run")
	assert.FileExists(t, h.path("good-vibes.toml"))
	assert.DirExists(t, h.path(".agents"))
}

// TestUninstallCancelWritesNothing checks declining the confirm leaves every
// path alone and exits non-zero.
func TestUninstallCancelWritesNothing(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	before := snapshotTree(t, h.dir)
	h.ask = func(string) (bool, error) { return false, nil }

	err := h.run("uninstall")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "cancelled")
	assert.Equal(t, before, snapshotTree(t, h.dir))
}

// TestUninstallRerunIsIdempotent checks a second run removes nothing and
// leaves the tree unchanged.
func TestUninstallRerunIsIdempotent(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init", "--harness", "claude")
	h.mustRun("uninstall", "--yes")
	before := snapshotTree(t, h.dir)

	out := h.mustRun("uninstall", "--yes")

	assert.Equal(t, before, snapshotTree(t, h.dir))
	assert.NotContains(t, out, "removed  ")
	assert.Contains(t, out, "nothing to remove")
}

// TestUninstallAllDryRun checks --all lists repo runtime state, user stubs, and
// user config and cache without writing anything.
func TestUninstallAllDryRun(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.git("init", "-q", "-b", "main")
	h.mustRun("init", "--harness", "claude")
	h.mustRun("skills", "install", "--harness", "claude")
	writeFile(t, h.path(".good-vibes", "runs", "run.json"), "{}\n")
	writeFile(t, h.homePath(".config", "good-vibes", "config.toml"), "theme = \"dark\"\n")
	writeFile(t, h.homePath(".cache", "good-vibes", "models.json"), "{}\n")

	repoBefore := snapshotTree(t, h.dir)
	homeBefore := snapshotTree(t, h.home)
	out := h.mustRun("uninstall", "--all", "--dry-run")

	assert.Equal(t, repoBefore, snapshotTree(t, h.dir), "a dry run must not write the repo")
	assert.Equal(t, homeBefore, snapshotTree(t, h.home), "a dry run must not write the home folder")
	assert.Contains(t, out, ".good-vibes/")
	assert.Contains(t, out, "managed skill stub")
	assert.Contains(t, out, "~/.config/good-vibes/")
	assert.Contains(t, out, "~/.cache/good-vibes/")
	assert.Contains(t, out, "brew uninstall good-vibes")
	assert.Contains(t, out, `rm "$(command -v good-vibes)"`)
	assert.Contains(t, out, "mise uninstall good-vibes")
	assert.Contains(t, out, "dry run: nothing was changed")
}

// TestUninstallAllRemovesRepoAndUserState checks --all clears the repo and the
// managed user state while leaving a foreign stub in place.
func TestUninstallAllRemovesRepoAndUserState(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.git("init", "-q", "-b", "main")
	h.mustRun("init", "--harness", "claude")
	h.mustRun("skills", "install", "--harness", "claude")
	writeFile(t, h.homePath(".claude", "skills", "gv-propose", "SKILL.md"), "# Mine\n")
	writeFile(t, h.path(".good-vibes", "runs", "run.json"), "{}\n")
	writeFile(t, h.homePath(".config", "good-vibes", "config.toml"), "theme = \"dark\"\n")
	writeFile(t, h.homePath(".cache", "good-vibes", "models.json"), "{}\n")

	out := h.mustRun("uninstall", "--all", "--yes")

	for _, path := range []string{
		"good-vibes.toml", "rumdl.toml", "AGENTS.md", "ARCHITECTURE.md",
		"GLOSSARY.md", ".gitignore", ".good-vibes", ".agents", ".claude",
		"changes", "docs",
	} {
		assert.NoFileExists(t, h.path(path), path)
	}
	stub, err := os.ReadFile(h.homePath(".claude", "skills", "gv-propose", "SKILL.md"))
	require.NoError(t, err)
	assert.Equal(t, "# Mine\n", string(stub), "a foreign stub stays")
	assert.NoFileExists(t, h.homePath(".claude", "skills", "gv-design", "SKILL.md"))
	assert.NoDirExists(t, h.homePath(".config", "good-vibes"))
	assert.NoDirExists(t, h.homePath(".cache", "good-vibes"))
	assert.Contains(t, out, "~/.claude/skills/gv-propose/SKILL.md (not managed by good-vibes)")
	assert.Contains(t, out, "to remove the good-vibes binary:")
}

// TestUninstallAllUnregistersWorktrees checks a stopped run worktree is
// unregistered before .good-vibes/ is deleted.
func TestUninstallAllUnregistersWorktrees(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init", "--harness", "claude")
	h.git("init", "-q", "-b", "main")
	h.git("config", "user.email", "test@example.com")
	h.git("config", "user.name", "Test")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")
	worktreeDir := h.path(".good-vibes", "worktrees", "rate-limit-api")
	_, err := gitx.New(h.dir).EnsureWorktree(worktreeDir, "gv/rate-limit-api", "")
	require.NoError(t, err)

	out := h.mustRun("uninstall", "--all", "--yes")

	assert.Contains(t, out, "unregistered .good-vibes/worktrees/rate-limit-api")
	assert.NoDirExists(t, worktreeDir)
	assert.NoDirExists(t, h.path(".good-vibes"))
	assert.NotContains(t, h.gitOutput("worktree", "list", "--porcelain"), worktreeDir)
}

// TestUninstallAllOutsideRepo checks --all outside a git repo cleans only the
// user state and leaves the working folder alone.
func TestUninstallAllOutsideRepo(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("skills", "install", "--harness", "claude")
	writeFile(t, h.homePath(".config", "good-vibes", "config.toml"), "theme = \"dark\"\n")
	writeFile(t, h.homePath(".cache", "good-vibes", "models.json"), "{}\n")
	writeFile(t, h.path("notes.md"), "# Keep me\n")

	out := h.mustRun("uninstall", "--all", "--yes")

	assert.FileExists(t, h.path("notes.md"), "the repo plan is skipped outside a repo")
	assert.NoFileExists(t, h.homePath(".claude", "skills", "gv-propose", "SKILL.md"))
	assert.NoDirExists(t, h.homePath(".config", "good-vibes"))
	assert.NoDirExists(t, h.homePath(".cache", "good-vibes"))
	assert.NotContains(t, out, "git status")
	assert.Contains(t, out, "to remove the good-vibes binary:")
}

// snapshotTree records each file's bytes and each symlink's target under root.
func snapshotTree(t *testing.T, root string) map[string]string {
	t.Helper()
	snapshot := map[string]string{}
	require.NoError(t, filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			snapshot[rel] = "link:" + target
			return nil
		}
		content, err := os.ReadFile(path) //nolint:gosec // test fixture
		if err != nil {
			return err
		}
		snapshot[rel] = string(content)
		return nil
	}))
	return snapshot
}

// writeFile writes a test fixture, creating parent folders.
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600)) //nolint:gosec // test fixture
}

// appendFile adds text to an existing fixture.
func appendFile(t *testing.T, path, content string) {
	t.Helper()
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600) //nolint:gosec // test fixture
	require.NoError(t, err)
	_, err = file.WriteString(content)
	require.NoError(t, err)
	require.NoError(t, file.Close())
}
