package closing_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/closing"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
)

const prepareProposal = `---
slug: rate-limit-api
status: designed
created: 2026-10-28
---
# Rate limit the API

## Context

Clients hammer the API.

## Goals and non-goals

Add per-key limits.

## Decision

Add per-key limits.
`

const prepareDesign = "# Design\n\n## Context\n\nA.\n\n## Approach\n\nB.\n\n## Verification\n\nV.\n\n## Risks\n\nC.\n\n" +
	"## TODO\n\n### Phase 1: One\n- [x] task\n- [x] Docs: none (n/a)\n"

const prepareCloseout = "# Close-out\n\n## Overview\n\n```mermaid\nflowchart LR\n  A --> B\n```\n\n" +
	"## Consequences\n\nA.\n\n## Alternatives considered\n\nB.\n\n" +
	"## Implementation notes\n\nC.\n\n## Follow-ups\n\nD.\n"

// prepareConfig is the smallest config that gives a close an ADR folder.
func prepareConfig() config.Config {
	return config.Config{
		Change: config.ChangeConfig{Dir: "changes", BranchPrefix: "change/"},
		Docs: config.DocsConfig{
			Root: "docs",
			Types: map[string]config.DocType{
				"decision": {Dir: "decisions"},
				"concept":  {Dir: "concepts"},
			},
		},
	}
}

// prepareProject writes one finished change into a fresh project.
func prepareProject(t *testing.T) (string, config.Config, *change.Change) {
	t.Helper()
	dir := t.TempDir()
	cfg := prepareConfig()
	store := change.NewStore(filepath.Join(dir, "changes"))
	c, err := store.Create("rate-limit-api", []byte(prepareProposal))
	require.NoError(t, err)
	require.NoError(t, fsx.WriteFile(c.DesignPath(), []byte(prepareDesign)))
	require.NoError(t, fsx.WriteFile(c.CloseoutPath(), []byte(prepareCloseout)))
	return dir, cfg, c
}

func TestPrepareTable(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		mutate func(t *testing.T, dir string, c *change.Change)
		run    *closing.RunFacts
		force  bool
		want   string
	}{
		{
			name: "ready",
		},
		{
			name: "rejected",
			mutate: func(t *testing.T, _ string, c *change.Change) {
				t.Helper()
				proposal, err := c.LoadProposal()
				require.NoError(t, err)
				proposal.Meta.Status = change.StatusRejected
				require.NoError(t, proposal.Save())
			},
			want: change.CheckRejected,
		},
		{
			name: "unfinished tasks",
			mutate: func(t *testing.T, _ string, c *change.Change) {
				t.Helper()
				require.NoError(t, fsx.WriteFile(c.DesignPath(), []byte(
					"# Design\n\n## Context\n\nA.\n\n## Approach\n\nB.\n\n## Risks\n\nC.\n\n"+
						"## TODO\n\n### Phase 1: One\n- [ ] task\n- [ ] Docs: none (n/a)\n",
				)))
			},
			want: change.CheckUnfinishedTasks,
		},
		{
			name: "open reviews",
			mutate: func(t *testing.T, _ string, c *change.Change) {
				t.Helper()
				require.NoError(t, fsx.WriteFile(c.DesignPath(), []byte(
					prepareDesign+"\n## Reviews\n\n- [ ] Final review: claude\n",
				)))
			},
			want: change.CheckOpenReviews,
		},
		{
			name: "missing close-out",
			mutate: func(t *testing.T, _ string, c *change.Change) {
				t.Helper()
				require.NoError(t, os.Remove(c.CloseoutPath()))
			},
			want: change.CheckCloseout,
		},
		{
			name: "incomplete close-out is refused under force",
			mutate: func(t *testing.T, _ string, c *change.Change) {
				t.Helper()
				require.NoError(t, fsx.WriteFile(c.CloseoutPath(), []byte(
					"# Close-out\n\n## Consequences\n\nA.\n",
				)))
			},
			force: true,
			want:  change.CheckCloseout,
		},
		{
			name: "existing ADR",
			mutate: func(t *testing.T, dir string, _ *change.Change) {
				t.Helper()
				require.NoError(t, fsx.WriteFile(
					filepath.Join(dir, "docs", "decisions", "rate-limit-api.md"),
					[]byte("# existing\n"),
				))
			},
			want: change.CheckExistingADR,
		},
		{
			name: "unfinished run",
			run:  &closing.RunFacts{ID: "run-1", Unfinished: true},
			want: closing.CheckUnfinishedRun,
		},
		{
			name:  "unfinished run is never skipped by force",
			run:   &closing.RunFacts{ID: "run-1", Unfinished: true},
			force: true,
			want:  closing.CheckUnfinishedRun,
		},
		{
			name: "final gate",
			run:  &closing.RunFacts{ID: "run-1", GateStage: "review"},
			want: closing.CheckFinalGate,
		},
		{
			name: "doc id clash",
			mutate: func(t *testing.T, dir string, _ *change.Change) {
				t.Helper()
				require.NoError(t, fsx.WriteFile(
					filepath.Join(dir, "docs", "concepts", "other.md"),
					[]byte("---\nid: adr-rate-limit-api\ntitle: Other\ntype: concept\nsummary: A doc.\n---\n# Other\n"),
				))
			},
			want: closing.CheckDocIDClash,
		},
		{
			name:  "doc id clash is never skipped by force",
			force: true,
			mutate: func(t *testing.T, dir string, _ *change.Change) {
				t.Helper()
				require.NoError(t, fsx.WriteFile(
					filepath.Join(dir, "docs", "concepts", "other.md"),
					[]byte("---\nid: adr-rate-limit-api\ntitle: Other\ntype: concept\nsummary: A doc.\n---\n# Other\n"),
				))
			},
			want: closing.CheckDocIDClash,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir, cfg, c := prepareProject(t)
			if tt.mutate != nil {
				tt.mutate(t, dir, c)
			}
			_, err := closing.Prepare(closing.Tree{Dir: dir, Config: cfg}, closing.Request{
				Slug:  c.Slug,
				Force: tt.force,
				Run:   tt.run,
			})
			if tt.want == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want+":")
			for _, other := range []string{
				change.CheckRejected,
				change.CheckArea,
				change.CheckUnfinishedTasks,
				change.CheckOpenReviews,
				change.CheckCloseout,
				change.CheckExistingADR,
				closing.CheckUnfinishedRun,
				closing.CheckFinalGate,
				closing.CheckDocIDClash,
			} {
				if other == tt.want {
					continue
				}
				assert.NotContains(t, err.Error(), other+":", "only %s refuses", tt.want)
			}
		})
	}
}

func TestPrepareForceSkipsOnlyTheForceableChecks(t *testing.T) {
	t.Parallel()
	dir, cfg, c := prepareProject(t)
	require.NoError(t, fsx.WriteFile(c.DesignPath(), []byte(
		"# Design\n\n## Context\n\nA.\n\n## Approach\n\nB.\n\n## Risks\n\nC.\n\n"+
			"## TODO\n\n### Phase 1: One\n- [ ] task\n- [ ] Docs: none (n/a)\n\n"+
			"## Reviews\n\n- [ ] Final review: claude\n",
	)))
	require.NoError(t, os.Remove(c.CloseoutPath()))
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "docs", "decisions", "rate-limit-api.md"),
		[]byte("# existing\n"),
	))
	run := &closing.RunFacts{ID: "run-1", GateStage: "review"}

	tree := closing.Tree{Dir: dir, Config: cfg}
	_, err := closing.Prepare(tree, closing.Request{Slug: c.Slug, Run: run})
	require.Error(t, err)
	for _, want := range []string{
		change.CheckUnfinishedTasks,
		change.CheckOpenReviews,
		change.CheckCloseout,
		change.CheckExistingADR,
		closing.CheckFinalGate,
	} {
		assert.Contains(t, err.Error(), want+":")
	}
	assert.NotContains(t, err.Error(), closing.CheckUnfinishedRun+":",
		"an active run is never skipped")

	_, err = closing.Prepare(tree, closing.Request{Slug: c.Slug, Run: run, Force: true})
	require.NoError(t, err)

	assert.Equal(t, []string{
		"area",
		"unfinished-tasks",
		"open-reviews",
		"missing close-out",
		"existing-ADR",
		"final-gate",
	}, closing.ForcedSkips())
}

func TestPrepareAreaCheck(t *testing.T) {
	t.Parallel()
	dir, cfg, c := prepareProject(t)
	cfg.Docs.Areas = map[string]config.Area{"tools": {Summary: "Developer tooling."}}
	tree := closing.Tree{Dir: dir, Config: cfg}

	_, err := closing.Prepare(tree, closing.Request{Slug: c.Slug})
	require.Error(t, err)
	assert.Contains(t, err.Error(), change.CheckArea+":")
	assert.Contains(t, err.Error(), "tools")

	_, err = closing.Prepare(tree, closing.Request{Slug: c.Slug, Force: true})
	require.NoError(t, err)
}

func TestApplyWritesADRInAreaFolder(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		area  string
		force bool
		want  string
	}{
		{
			name: "declared area",
			area: "api",
			want: "docs/decisions/api/rate-limit-api.md",
		},
		{
			name:  "no area is unsorted",
			force: true,
			want:  "docs/decisions/unsorted/rate-limit-api.md",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir, cfg, c := prepareProject(t)
			cfg.Docs.Areas = map[string]config.Area{"api": {Summary: "The HTTP API."}}
			if tt.area != "" {
				proposal, err := c.LoadProposal()
				require.NoError(t, err)
				proposal.Meta.Area = tt.area
				require.NoError(t, proposal.Save())
			}

			plan, err := closing.Prepare(
				closing.Tree{Dir: dir, Config: cfg},
				closing.Request{Slug: c.Slug, Force: tt.force},
			)
			require.NoError(t, err)

			result, err := plan.Apply(nil)
			require.NoError(t, err)
			assert.Equal(t, tt.want, result.ADRPath)
			assert.FileExists(t, filepath.Join(dir, filepath.FromSlash(result.ADRPath)))
		})
	}
}

func TestApplyRelocatesReplacedADRs(t *testing.T) {
	t.Parallel()
	dir, cfg, c := prepareProject(t)
	cfg.Docs.Areas = map[string]config.Area{
		"api":  {Summary: "The HTTP API."},
		"runs": {Summary: "Orchestrated runs."},
	}
	proposal, err := c.LoadProposal()
	require.NoError(t, err)
	proposal.Meta.Area = "api"
	proposal.Meta.Replaces = []string{"legacy-api"}
	require.NoError(t, proposal.Save())
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "docs", "decisions", "runs", "legacy-api.md"),
		[]byte("---\nid: adr-legacy-api\ntitle: Legacy API\ntype: decision\n"+
			"summary: The old API.\narea: runs\n---\n# Legacy API\n"),
	))
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "docs", "concepts", "live.md"),
		[]byte("---\nid: live\ntitle: Live\ntype: concept\nsummary: A living doc.\n---\n"+
			"# Live\n\nRead [legacy](../decisions/runs/legacy-api.md).\n"),
	))

	plan, err := closing.Prepare(closing.Tree{Dir: dir, Config: cfg}, closing.Request{Slug: c.Slug})
	require.NoError(t, err)
	result, err := plan.Apply(nil)
	require.NoError(t, err)

	assert.Equal(t, "docs/decisions/api/rate-limit-api.md", result.ADRPath)
	assert.Equal(t, []string{"docs/decisions/runs/replaced/legacy-api.md"}, result.Moved)
	assert.NoFileExists(t, filepath.Join(dir, "docs", "decisions", "runs", "legacy-api.md"))
	assert.FileExists(t, filepath.Join(dir, "docs", "decisions", "runs", "replaced", "legacy-api.md"))
	assert.Contains(t, result.CommitBody, "docs/decisions/runs/replaced/legacy-api.md")

	live, err := os.ReadFile(filepath.Join(dir, "docs", "concepts", "live.md")) //nolint:gosec // test fixture
	require.NoError(t, err)
	assert.Contains(t, string(live), "[legacy](../decisions/runs/replaced/legacy-api.md)")
}

func TestPrepareJoinsProblemsInTableOrder(t *testing.T) {
	t.Parallel()
	dir, cfg, c := prepareProject(t)
	proposal, err := c.LoadProposal()
	require.NoError(t, err)
	proposal.Meta.Status = change.StatusRejected
	require.NoError(t, proposal.Save())
	require.NoError(t, fsx.WriteFile(c.DesignPath(), []byte(
		"# Design\n\n## Context\n\nA.\n\n## Approach\n\nB.\n\n## Risks\n\nC.\n\n"+
			"## TODO\n\n### Phase 1: One\n- [ ] task\n- [ ] Docs: none (n/a)\n\n"+
			"## Reviews\n\n- [ ] Final review: claude\n",
	)))
	require.NoError(t, os.Remove(c.CloseoutPath()))
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "docs", "decisions", "rate-limit-api.md"),
		[]byte("# existing\n"),
	))
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "docs", "concepts", "other.md"),
		[]byte("---\nid: adr-rate-limit-api\ntitle: Other\ntype: concept\nsummary: A doc.\n---\n# Other\n"),
	))
	run := &closing.RunFacts{ID: "run-1", Unfinished: true, GateStage: "review"}

	_, err = closing.Prepare(closing.Tree{Dir: dir, Config: cfg}, closing.Request{Slug: c.Slug, Run: run})
	require.Error(t, err)

	want := []string{
		change.CheckRejected,
		change.CheckUnfinishedTasks,
		change.CheckOpenReviews,
		change.CheckCloseout,
		change.CheckExistingADR,
		closing.CheckUnfinishedRun,
		closing.CheckFinalGate,
		closing.CheckDocIDClash,
	}
	last := -1
	for _, check := range want {
		at := strings.Index(err.Error(), check+":")
		require.Greater(t, at, last, "%s must follow the check before it", check)
		last = at
	}
}

func TestApplyRefreshesExistingDocsIndex(t *testing.T) {
	t.Parallel()
	dir, cfg, c := prepareProject(t)
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "docs", "llms.txt"), []byte("stale\n")))

	plan, err := closing.Prepare(closing.Tree{Dir: dir, Config: cfg}, closing.Request{Slug: c.Slug})
	require.NoError(t, err)
	result, err := plan.Apply(nil)
	require.NoError(t, err)
	assert.Equal(t, "docs/decisions/rate-limit-api.md", result.ADRPath)
	assert.Equal(t, "changes/rate-limit-api", result.Removed)
	assert.Equal(t, "docs: close rate-limit-api into ADR", result.CommitSubject)
	assert.FileExists(t, filepath.Join(dir, "docs", "decisions", "rate-limit-api.md"))
	assert.NoDirExists(t, c.Dir)

	index, err := os.ReadFile(filepath.Join(dir, "docs", "llms.txt")) //nolint:gosec // test fixture
	require.NoError(t, err)
	assert.Contains(t, string(index), "rate-limit-api.md")
	assert.NotContains(t, string(index), "stale")

	tree := docs.NewTree(dir, cfg.Docs)
	scan, err := tree.Scan()
	require.NoError(t, err)
	assert.Empty(t, tree.StaleIndexes(scan, gitx.New(dir).ProjectName(), ""))
}

func TestApplyLeavesAProjectWithoutAnIndexAlone(t *testing.T) {
	t.Parallel()
	dir, cfg, c := prepareProject(t)

	plan, err := closing.Prepare(closing.Tree{Dir: dir, Config: cfg}, closing.Request{Slug: c.Slug})
	require.NoError(t, err)
	_, err = plan.Apply(nil)
	require.NoError(t, err)

	assert.NoFileExists(t, filepath.Join(dir, "docs", "llms.txt"))
	assert.NoFileExists(t, filepath.Join(dir, "docs", "decisions", "llms.txt"))
}

func TestPrepareFallsBackToHandoffFilesTouched(t *testing.T) {
	t.Parallel()
	dir, cfg, c := prepareProject(t)
	gitRun(t, dir, "init", "-q")
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "base")
	require.NoError(t, fsx.WriteFile(
		filepath.Join(c.HandoffsDir(), "phase-1.md"),
		[]byte("# Phase 1\n\n## Files touched\n\n- `only.go`\n"),
	))

	// An unreachable base means git cannot name the changed paths, so the ADR
	// falls back to the handoffs' Files touched.
	plan, err := closing.Prepare(closing.Tree{Dir: dir, Config: cfg}, closing.Request{
		Slug: c.Slug,
		Run:  &closing.RunFacts{Base: strings.Repeat("0", 40)},
	})
	require.NoError(t, err)
	result, err := plan.Apply(nil)
	require.NoError(t, err)

	adr, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(result.ADRPath))) //nolint:gosec // test fixture
	require.NoError(t, err)
	assert.Contains(t, string(adr), "only.go", "the handoff's Files touched fills in for a missing diff")
}

func TestPrepareDiffsHeadWhenTheRunBranchIsGone(t *testing.T) {
	t.Parallel()
	dir, cfg, c := prepareProject(t)
	gitRun(t, dir, "init", "-q")
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "base")
	base, ok, err := gitx.New(dir).RefHash("HEAD")
	require.NoError(t, err)
	require.True(t, ok)

	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "internal", "api", "limit.go"),
		[]byte("package api\n"),
	))
	require.NoError(t, fsx.WriteFile(
		filepath.Join(c.HandoffsDir(), "phase-1.md"),
		[]byte("# Phase 1\n\n## Files touched\n\n- `only.go`\n"),
	))
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "work")

	// A run branch that has been deleted still leaves the work in HEAD, so the
	// ADR keeps its diff-based touched list instead of the handoff fallback.
	plan, err := closing.Prepare(closing.Tree{Dir: dir, Config: cfg}, closing.Request{
		Slug: c.Slug,
		Run:  &closing.RunFacts{Base: base, Branch: "change/gone"},
	})
	require.NoError(t, err)
	result, err := plan.Apply(nil)
	require.NoError(t, err)

	adr, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(result.ADRPath))) //nolint:gosec // test fixture
	require.NoError(t, err)
	assert.Contains(t, string(adr), "internal/api")
	assert.NotContains(t, string(adr), "only.go", "HEAD's diff fills in for a deleted run branch")
}

func TestApplyRollsBackWhenRecordFails(t *testing.T) {
	t.Parallel()
	dir, cfg, c := prepareProject(t)
	gitRun(t, dir, "init", "-q")
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "base")

	repo := gitx.New(dir)
	worktree, err := repo.EnsureWorktree(filepath.Join(t.TempDir(), "close-wt"), "change/rate-limit-api", "")
	require.NoError(t, err)
	t.Cleanup(func() { _ = repo.RemoveWorktree(worktree.Dir) })

	tree := closing.Tree{Dir: worktree.Dir, Config: cfg, Worktree: worktree}
	plan, err := closing.Prepare(tree, closing.Request{Slug: c.Slug})
	require.NoError(t, err)
	before, err := worktree.Tree()
	require.NoError(t, err)

	_, err = plan.Apply(func(closing.Result) error { return errors.New("record failed") })
	require.Error(t, err)
	assert.Contains(t, err.Error(), "record failed")

	after, err := worktree.Tree()
	require.NoError(t, err)
	assert.Equal(t, before, after, "the worktree returns to its pre-close tree")
	assert.DirExists(t, filepath.Join(worktree.Dir, "changes", c.Slug))
	assert.NoFileExists(t, filepath.Join(worktree.Dir, "docs", "decisions", c.Slug+".md"))
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	base := []string{
		"-c", "user.name=Test",
		"-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false",
		"-c", "init.defaultBranch=main",
	}
	cmd := exec.CommandContext( //nolint:gosec // test runs fixed git arguments
		t.Context(),
		"git",
		append(base, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %s: %s", strings.Join(args, " "), out)
}
