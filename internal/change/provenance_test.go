package change_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/docshape"
)

func TestBuildDoneProvenanceGitDiffDirs(t *testing.T) {
	t.Parallel()

	scan := docs.Scan{
		Docs: []*docs.Doc{
			{
				Rel:  "docs/concepts/limits.md",
				Meta: docs.FrontMatter{ID: "limits", Type: "concept"},
			},
			{
				Rel:  "docs/decisions/old-adr.md",
				Meta: docs.FrontMatter{ID: "adr-old-adr", Type: "decision"},
			},
			{
				Rel:  "docs/reference/unidentified.md",
				Meta: docs.FrontMatter{ID: "", Type: "reference"},
			},
		},
	}

	changedPaths := []string{
		"go.mod",
		"internal/api/handler.go",
		"internal/api/middleware.go",
		"internal/store/store.go",
		"changes/rate-limit-api/design.md",
		"changes/rate-limit-api/handoffs/phase-1.md",
		".good-vibes/runs/run-1/state.json",
		"docs/concepts/limits.md",
		"docs/decisions/old-adr.md",
		"docs/reference/unidentified.md",
		"/etc/passwd",
		"../outside.go",
		"internal/{a,b}.go",
	}

	got := change.BuildDoneProvenance("changes", "docs", "rate-limit-api", scan, changedPaths, nil)
	assert.Equal(t, []string{"go.mod", "internal/api", "internal/store"}, got.Touched)
	assert.Equal(t, []string{"limits"}, got.Related)
}

func TestBuildDoneProvenanceHandoffFallback(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store := change.NewStore(filepath.Join(root, "changes"))
	ch, err := store.Create("rate-limit-api", []byte(proposalText))
	require.NoError(t, err)

	writeFile(
		t,
		filepath.Join(ch.HandoffsDir(), "phase-1.md"),
		"# Phase 1\n\n## Done\n\n- Added store.\n\n## Files touched\n\n"+
			"- `internal/store/store.go`\n"+
			"- `changes/rate-limit-api/design.md`\n"+
			"- None.\n",
	)
	writeFile(
		t,
		filepath.Join(ch.HandoffsDir(), "phase-2.md"),
		"# Phase 2\n\n**Done**\n- Updated docs.\n\n**Files touched**\n"+
			"* docs/concepts/limits.md — updated\n"+
			"- internal/api/handler.go (new)\n\n"+
			"**Next-phase notes**\nNone.\n",
	)
	// Non-phase files and subdirectories must be ignored.
	writeFile(t, filepath.Join(ch.HandoffsDir(), "notes", "phase-3.md"), "## Files touched\n\n- `ignored/file.go`\n")
	writeFile(t, filepath.Join(ch.HandoffsDir(), "extra.md"), "## Files touched\n\n- `also/ignored.go`\n")

	touchedPaths := change.HandoffFilesTouched(ch.HandoffsDir())
	scan := docs.Scan{
		Docs: []*docs.Doc{
			{
				Rel:  "docs/concepts/limits.md",
				Meta: docs.FrontMatter{ID: "limits", Type: "concept"},
			},
		},
	}

	got := change.BuildDoneProvenance("changes", "docs", "rate-limit-api", scan, touchedPaths, ch)
	assert.Equal(t, []string{"internal/api", "internal/store"}, got.Touched)
	assert.Equal(t, []string{"limits"}, got.Related)
}

func TestBuildDoneProvenanceBuildsOn(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store := change.NewStore(filepath.Join(root, "changes"))
	ch, err := store.Create("rate-limit-api", []byte(`---
slug: rate-limit-api
status: designed
created: 2026-10-28
depends_on: [base, missing, living, base]
---
# Rate limit the API

## Context

Clients hammer the API.

## Goals and non-goals

Add per-key limits.

## Decision

Add per-key limits.
`))
	require.NoError(t, err)

	scan := docs.Scan{
		Docs: []*docs.Doc{
			{
				Rel:  "docs/decisions/base.md",
				Meta: docs.FrontMatter{ID: "adr-base", Type: "decision"},
			},
			{
				Rel:  "docs/concepts/living.md",
				Meta: docs.FrontMatter{ID: "adr-living", Type: "concept"},
			},
		},
	}

	got := change.BuildDoneProvenance("changes", "docs", "rate-limit-api", scan, nil, ch)
	assert.Equal(t, []string{"adr-base"}, got.BuildsOn,
		"only an existing decision is recorded, once, in depends_on order")
}

func TestBuildDoneProvenanceDocsCheckedSummary(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store := change.NewStore(filepath.Join(root, "changes"))
	ch, err := store.Create("rate-limit-api", []byte(proposalText))
	require.NoError(t, err)

	writeFile(t, ch.SummaryPath(), "# Summary\n\n## "+docshape.SummaryDocsChecked+"\n\n"+
		"- `docs/reference/config.md` — verified defaults\n"+
		"- docs/concepts/limits.md: checked\n"+
		"- docs/decisions/rate-limit-api.md\n"+
		"- None\n",
	)

	scan := docs.Scan{
		Docs: []*docs.Doc{
			{
				Rel:  "docs/concepts/limits.md",
				Meta: docs.FrontMatter{ID: "limits", Type: "concept"},
			},
			{
				Rel:  "docs/reference/config.md",
				Meta: docs.FrontMatter{ID: "config-ref", Type: "reference"},
			},
			{
				Rel:  "docs/decisions/rate-limit-api.md",
				Meta: docs.FrontMatter{ID: "adr-rate-limit-api", Type: "decision"},
			},
		},
	}

	got := change.BuildDoneProvenance(
		"changes",
		"docs",
		"rate-limit-api",
		scan,
		[]string{"internal/api/handler.go"},
		ch,
	)
	assert.Equal(t, []string{"internal/api"}, got.Touched)
	assert.Equal(t, []string{"config-ref", "limits"}, got.Related)
}

func TestBuildDoneProvenanceDocsCheckedCloseout(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store := change.NewStore(filepath.Join(root, "changes"))
	ch, err := store.Create("rate-limit-api", []byte(proposalText))
	require.NoError(t, err)

	// A session change has no run summary; its doc verdicts live in the
	// close-out. They must reach the related list the way they reach the ADR.
	writeFile(t, ch.CloseoutPath(), "# Close-out\n\n## "+docshape.SummaryDocsChecked+"\n\n"+
		"- `docs/reference/config.md` — verified defaults\n"+
		"- docs/concepts/limits.md: checked\n",
	)

	scan := docs.Scan{
		Docs: []*docs.Doc{
			{
				Rel:  "docs/concepts/limits.md",
				Meta: docs.FrontMatter{ID: "limits", Type: "concept"},
			},
			{
				Rel:  "docs/reference/config.md",
				Meta: docs.FrontMatter{ID: "config-ref", Type: "reference"},
			},
		},
	}

	got := change.BuildDoneProvenance(
		"changes",
		"docs",
		"rate-limit-api",
		scan,
		[]string{"internal/api/handler.go"},
		ch,
	)
	assert.Equal(t, []string{"internal/api"}, got.Touched)
	assert.Equal(t, []string{"config-ref", "limits"}, got.Related,
		"a close-out-only change records its docs checked verdicts in related")
}
