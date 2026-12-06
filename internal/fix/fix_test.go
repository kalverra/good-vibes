package fix_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/fix"
	"github.com/kalverra/good-vibes/internal/fsx"
)

// fixConfig is a project with a decision type, an area, and one generator.
func fixConfig() config.Config {
	return config.Config{
		Change: config.ChangeConfig{Dir: "changes"},
		Docs: config.DocsConfig{
			Root: "docs",
			Lint: config.LintConfig{SummaryMax: docs.DefaultSummaryMax},
			Types: map[string]config.DocType{
				"concept":  {Dir: "concepts"},
				"decision": {Dir: "decisions"},
			},
			Areas: map[string]config.Area{
				"runs": {Summary: "Run state and recovery."},
			},
			Generated: map[string]config.Generated{
				"sample": {Run: []string{"sh", "-c", "printf 'generated body\\n'"}},
			},
		},
	}
}

const datedADR = `---
id: adr-dated
title: Dated ADR
type: decision
summary: A dated ADR with no closed field yet.
area: runs
---

# Dated ADR

## Decision

Keep the date from git history.
`

const misfiledADR = `---
id: adr-misfiled
title: Misfiled ADR
type: decision
summary: "A summary that ends with a colon:"
area: runs
closed: "2026-01-05"
---

# Misfiled ADR

## Decision

File this ADR under its declared area.
`

const regionDoc = `---
id: region
title: Region
type: concept
summary: A doc with a generated region.
---

# Region

<!-- good-vibes:generated sample -->
stale body
<!-- good-vibes:end sample -->
`

// git runs one command in dir, failing the test on error.
func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	//nolint:gosec // test helper with fixed arguments
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %s: %s", strings.Join(args, " "), out)
}

// commitAll commits the tree with a fixed author and committer date.
func commitAll(t *testing.T, dir string) {
	t.Helper()
	git(t, dir, "add", "-A")

	cmd := exec.CommandContext(t.Context(), "git", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "fixture")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE=2026-01-02T00:00:00Z", "GIT_COMMITTER_DATE=2026-01-02T00:00:00Z")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git commit: %s", out)
}

// writeFiles writes a fixture's files.
func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		require.NoError(t, fsx.WriteFile(filepath.Join(root, rel), []byte(content)))
	}
}

// stepped returns the step with this name.
func stepped(t *testing.T, steps []fix.Step, name string) fix.Step {
	t.Helper()
	for _, step := range steps {
		if step.Name == name {
			return step
		}
	}
	require.Failf(t, "missing step", "no step named %q in %+v", name, steps)
	return fix.Step{}
}

func TestRunFixesDriftAndIsIdempotent(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	git(t, root, "init", "-q")
	git(t, root, "config", "user.email", "test@example.com")
	git(t, root, "config", "user.name", "Test")
	writeFiles(t, root, map[string]string{
		"docs/decisions/runs/adr-dated.md":        datedADR,
		"docs/decisions/unsorted/adr-misfiled.md": misfiledADR,
		"docs/concepts/region.md":                 regionDoc,
		"docs/llms.txt":                           "stale index\n",
	})
	commitAll(t, root)

	cfg := fixConfig()
	before, err := docs.NewTree(root, cfg.Docs).Scan()
	require.NoError(t, err)
	decisions, ok := docs.DecisionsFor(cfg, root)
	require.True(t, ok)
	moves := before.PlanMoves(decisions, nil)
	require.Len(t, moves, 1)
	assert.Equal(t, "docs/decisions/unsorted/adr-misfiled.md", moves[0].From)
	assert.Equal(t, "docs/decisions/runs/adr-misfiled.md", moves[0].To)

	steps, err := fix.Run(t.Context(), fix.Options{ProjectDir: root, Config: cfg})
	require.NoError(t, err)

	names := make([]string, 0, len(steps))
	for _, step := range steps {
		names = append(names, step.Name)
	}
	assert.Equal(t,
		[]string{"adr-folders", "adr-summary", "adr-dates", "markdown", "checks", "generated", "index"},
		names,
	)

	folders := stepped(t, steps, "adr-folders")
	assert.Contains(t, folders.Wrote, moves[0].To)
	assert.Contains(t, folders.Wrote, moves[0].From)
	_, statErr := os.Stat(filepath.Join(root, moves[0].From))
	require.ErrorIs(t, statErr, os.ErrNotExist)
	_, statErr = os.Stat(filepath.Join(root, moves[0].To))
	require.NoError(t, statErr)

	summary := stepped(t, steps, "adr-summary")
	assert.Contains(t, summary.Wrote, moves[0].To)
	moved := readFile(t, filepath.Join(root, moves[0].To))
	assert.Contains(t, moved, "File this ADR under its declared area.")
	assert.Contains(t, moved, `closed: "2026-01-05"`)

	dates := stepped(t, steps, "adr-dates")
	assert.Contains(t, dates.Wrote, "docs/decisions/runs/adr-dated.md")
	assert.Contains(t, readFile(t, filepath.Join(root, "docs/decisions/runs/adr-dated.md")), `closed: "2026-01-02"`)

	regions := stepped(t, steps, "generated")
	assert.Contains(t, regions.Wrote, "docs/concepts/region.md")
	assert.Contains(t, readFile(t, filepath.Join(root, "docs/concepts/region.md")), "generated body")

	index := stepped(t, steps, "index")
	assert.Contains(t, index.Wrote, "docs/llms.txt")
	assert.NotContains(t, readFile(t, filepath.Join(root, "docs/llms.txt")), "stale index")

	second, err := fix.Run(t.Context(), fix.Options{ProjectDir: root, Config: cfg})
	require.NoError(t, err)
	for _, step := range second {
		assert.Empty(t, step.Wrote, "step %q wrote on a second run", step.Name)
	}
}

func TestRunFastSkipsGeneratedRegions(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cfg := fixConfig()
	writeFiles(t, root, map[string]string{
		"docs/concepts/region.md": regionDoc,
	})

	steps, err := fix.Run(t.Context(), fix.Options{ProjectDir: root, Config: cfg, Fast: true})
	require.NoError(t, err)
	assert.Equal(t, "skipped by --fast", stepped(t, steps, "generated").Note)
	assert.Contains(t, readFile(t, filepath.Join(root, "docs/concepts/region.md")), "stale body")
}

func TestRunDoesNotMoveADRsWithoutAreas(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cfg := fixConfig()
	cfg.Docs.Areas = nil
	writeFiles(t, root, map[string]string{
		"docs/decisions/old/adr-nested.md": datedADR,
	})

	steps, err := fix.Run(t.Context(), fix.Options{ProjectDir: root, Config: cfg})
	require.NoError(t, err)
	assert.Equal(t, "no docs areas declared", stepped(t, steps, "adr-folders").Note)
	assert.FileExists(t, filepath.Join(root, "docs/decisions/old/adr-nested.md"))
	assert.NoFileExists(t, filepath.Join(root, "docs/decisions/adr-nested.md"))
}

func TestRunDoesNotCreateAnIndex(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cfg := fixConfig()
	writeFiles(t, root, map[string]string{
		"docs/concepts/region.md": regionDoc,
	})

	steps, err := fix.Run(t.Context(), fix.Options{ProjectDir: root, Config: cfg})
	require.NoError(t, err)
	assert.Equal(t, "no docs index", stepped(t, steps, "index").Note)
	_, statErr := os.Stat(filepath.Join(root, "docs/llms.txt"))
	require.ErrorIs(t, statErr, os.ErrNotExist)
}

func TestRunMarkdownNotesMissingTooling(t *testing.T) {
	root := t.TempDir()
	cfg := fixConfig()
	writeFiles(t, root, map[string]string{
		"notes.md": "An unreflowed note.\n",
	})

	steps, err := fix.Run(t.Context(), fix.Options{
		ProjectDir: root,
		Config:     cfg,
		Fast:       true,
		Changed:    []string{"notes.md"},
	})
	require.NoError(t, err)
	assert.Equal(t, "no rumdl.toml", stepped(t, steps, "markdown").Note)

	writeFiles(t, root, map[string]string{
		"rumdl.toml": "[MD013]\nline-length = 120\n",
	})
	t.Setenv("PATH", t.TempDir())
	steps, err = fix.Run(t.Context(), fix.Options{
		ProjectDir: root,
		Config:     cfg,
		Fast:       true,
		Changed:    []string{"notes.md"},
	})
	require.NoError(t, err)
	assert.Equal(t, "rumdl not installed", stepped(t, steps, "markdown").Note)
	assert.Equal(t, "An unreflowed note.\n", readFile(t, filepath.Join(root, "notes.md")))
}

func TestRunFailingFixerStillWritesDerivedFiles(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cfg := fixConfig()
	cfg.Implement.Verify.Checks = []config.CheckConfig{{
		Name: "broken",
		Run:  "exit 1",
		Fix:  true,
	}}
	writeFiles(t, root, map[string]string{
		"docs/concepts/region.md": regionDoc,
	})

	steps, err := fix.Run(t.Context(), fix.Options{ProjectDir: root, Config: cfg})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "broken")

	checks := stepped(t, steps, "checks")
	assert.Contains(t, checks.Note, "broken")
	assert.Contains(t, stepped(t, steps, "generated").Wrote, "docs/concepts/region.md")
	assert.Contains(t, readFile(t, filepath.Join(root, "docs/concepts/region.md")), "generated body")
}

func TestRunIndexReadsConfiguredFixerOutput(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	git(t, root, "init", "-q")
	git(t, root, "config", "user.email", "test@example.com")
	git(t, root, "config", "user.name", "Test")
	writeFiles(t, root, map[string]string{
		"docs/concepts/alpha.md": `---
id: alpha
title: Old Title
type: concept
summary: An old summary for the index.
---

# Old Title

Body.
`,
		"fixture/alpha.md": `---
id: alpha
title: Alpha Fixed
type: concept
summary: A fixed summary for the index.
---

# Alpha Fixed

Body.
`,
		"docs/llms.txt": "stale index\n",
	})
	commitAll(t, root)

	cfg := fixConfig()
	cfg.Implement.Verify.Checks = []config.CheckConfig{{
		Name:  "rewrite",
		Run:   "cp fixture/alpha.md docs/concepts/alpha.md",
		Fix:   true,
		Paths: []string{"docs/concepts/alpha.md"},
	}}

	steps, err := fix.Run(t.Context(), fix.Options{
		ProjectDir: root,
		Config:     cfg,
		Fast:       true,
		Changed:    []string{"docs/concepts/alpha.md"},
	})
	require.NoError(t, err)

	assert.Contains(t, stepped(t, steps, "checks").Wrote, "docs/concepts/alpha.md")
	index := stepped(t, steps, "index")
	assert.Contains(t, index.Wrote, "docs/llms.txt")
	content := readFile(t, filepath.Join(root, "docs/llms.txt"))
	assert.Contains(t, content, "Alpha Fixed")
	assert.NotContains(t, content, "stale index")
}

func TestRunMarkdownSkipsChangeHandoffs(t *testing.T) {
	root := t.TempDir()
	binDir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "rumdl-args.txt")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" >> " + logPath + "\n"
	rumdlBin := filepath.Join(binDir, "rumdl")
	require.NoError(t, os.WriteFile(rumdlBin, []byte(script), 0o700)) //nolint:gosec // test fixture
	t.Setenv("PATH", binDir)

	writeFiles(t, root, map[string]string{
		"rumdl.toml":                            "[MD013]\nline-length = 120\n",
		"changes/demo/design.md":                "# Design\n",
		"changes/demo/handoffs/phase-1.md":      "# Phase 1\n\n### Task 1: " + strings.Repeat("word ", 60) + "\n",
		"changes/demo/handoffs/notes/task-1.md": "# Task 1: " + strings.Repeat("word ", 60) + "\n",
		"docs/concepts/alpha.md":                "# Alpha\n",
	})

	cfg := fixConfig()
	_, err := fix.Run(t.Context(), fix.Options{
		ProjectDir: root,
		Config:     cfg,
		Fast:       true,
		NoChecks:   true,
		Changed:    []string{"changes/demo/handoffs/phase-1.md", "docs/concepts/alpha.md"},
	})
	require.NoError(t, err)

	args := readFile(t, logPath)
	assert.Contains(t, args, "changes/demo/design.md")
	assert.Contains(t, args, "docs/concepts/alpha.md")
	assert.NotContains(t, args, "changes/demo/handoffs/phase-1.md")
	assert.NotContains(t, args, "changes/demo/handoffs/notes/task-1.md")

	require.NoError(t, os.WriteFile(logPath, nil, 0o600))
	_, err = fix.Run(t.Context(), fix.Options{
		ProjectDir: root,
		Config:     cfg,
		Fast:       true,
		NoChecks:   true,
	})
	require.NoError(t, err)

	allArgs := readFile(t, logPath)
	assert.Contains(t, allArgs, "changes/demo/design.md")
	assert.NotContains(t, allArgs, "changes/demo/handoffs/")
}

// readFile returns a file's content.
func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path) //nolint:gosec // path is a test fixture
	require.NoError(t, err)
	return string(content)
}
