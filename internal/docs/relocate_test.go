package docs_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/fsx"
)

func TestPlanMoves(t *testing.T) {
	t.Parallel()

	root := newProject(t, map[string]string{
		"docs/decisions/flat.md":                adr("adr-flat", "area: herdr\n"),
		"docs/decisions/new.md":                 adr("adr-new", "area: herdr\nreplaces: [adr-old]\n"),
		"docs/decisions/old.md":                 adr("adr-old", "area: herdr\n"),
		"docs/decisions/lone.md":                adr("adr-lone", ""),
		"docs/decisions/ghost.md":               adr("adr-ghost", "area: ghost\n"),
		"docs/decisions/herdr/inplace.md":       adr("adr-inplace", "area: herdr\n"),
		"docs/decisions/herdr/replaced/old2.md": adr("adr-old2", "area: herdr\n"),
		"docs/decisions/herdr/new2.md":          adr("adr-new2", "area: herdr\nreplaces: [adr-old2]\n"),
		"docs/decisions/herdr/replaced/old3.md": adr("adr-old3", "area: herdr\n"),
		"docs/decisions/herdr/new3.md":          adr("adr-new3", "area: herdr\nreplaces: [adr-old3]\n"),
		"docs/decisions/herdr/replaced/keep.md": adr("adr-keep", "area: herdr\n"),
		"docs/decisions/herdr/new4.md":          adr("adr-new4", "area: herdr\nreplaces: [adr-keep]\n"),
	})

	cfg := areaConfig()
	scan := scanWith(t, root, cfg)
	decisions, ok := docs.DecisionsFor(config.Config{Docs: cfg}, root)
	require.True(t, ok)

	moves := scan.PlanMoves(decisions, nil)
	got := make(map[string]string, len(moves))
	for _, move := range moves {
		got[move.From] = move.To
	}
	assert.Equal(t, map[string]string{
		"docs/decisions/flat.md":  "docs/decisions/herdr/flat.md",
		"docs/decisions/new.md":   "docs/decisions/herdr/new.md",
		"docs/decisions/old.md":   "docs/decisions/herdr/replaced/old.md",
		"docs/decisions/lone.md":  "docs/decisions/unsorted/lone.md",
		"docs/decisions/ghost.md": "docs/decisions/unsorted/ghost.md",
	}, got)
	// "still" and "keep" are already in place; the replaced/ path is omitted
	// from the map because they have no move.
	for from, to := range got {
		assert.NotEqual(t, from, to, "a move must change the path")
	}

	filtered := scan.PlanMoves(decisions, []string{"adr-lone"})
	require.Len(t, filtered, 1)
	assert.Equal(t, "docs/decisions/unsorted/lone.md", filtered[0].To)
}

func TestPlanMovesFinishesPartialMove(t *testing.T) {
	t.Parallel()

	stale := strings.Join([]string{
		"---",
		"id: adr-flat",
		"title: Flat",
		"type: decision",
		"summary: A decision.",
		"area: herdr",
		"---",
		"# Flat",
		"",
		"See [the glossary](../../GLOSSARY.md).",
		"",
	}, "\n")
	placed := strings.Replace(stale, "../../GLOSSARY.md", "../../../GLOSSARY.md", 1)
	root := newProject(t, map[string]string{
		"docs/decisions/flat.md":       stale,
		"docs/decisions/herdr/flat.md": placed,
	})
	cfg := areaConfig()
	scan := scanWith(t, root, cfg)
	decisions, _ := docs.DecisionsFor(config.Config{Docs: cfg}, root)

	moves := scan.PlanMoves(decisions, nil)
	require.Len(t, moves, 1)
	assert.Equal(t, "docs/decisions/flat.md", moves[0].From)
	assert.Equal(t, "docs/decisions/herdr/flat.md", moves[0].To)

	// A placed copy with a real edit is not overwritten by the stale one.
	root = newProject(t, map[string]string{
		"docs/decisions/flat.md":       stale,
		"docs/decisions/herdr/flat.md": strings.Replace(placed, "# Flat", "# Flat edited", 1),
	})
	scan = scanWith(t, root, cfg)
	decisions, _ = docs.DecisionsFor(config.Config{Docs: cfg}, root)
	assert.Empty(t, scan.PlanMoves(decisions, nil))
}

func TestPlanMovesFlattensWithoutAreas(t *testing.T) {
	t.Parallel()

	root := newProject(t, map[string]string{
		"docs/decisions/herdr/live.md": adr("adr-live", "area: herdr\n"),
	})
	cfg := decisionConfig()
	scan := scanWith(t, root, cfg)
	decisions, ok := docs.DecisionsFor(config.Config{Docs: cfg}, root)
	require.True(t, ok)

	moves := scan.PlanMoves(decisions, nil)
	require.Len(t, moves, 1)
	assert.Equal(t, "docs/decisions/herdr/live.md", moves[0].From)
	assert.Equal(t, "docs/decisions/live.md", moves[0].To)
}

func TestRelocateRewritesLinksAndRemovesOldPath(t *testing.T) {
	t.Parallel()

	root := newProject(t, map[string]string{
		"docs/decisions/flat.md": strings.Join([]string{
			"---",
			"id: adr-flat",
			"title: Flat",
			"type: decision",
			"summary: A decision.",
			"area: herdr",
			"---",
			"# Flat",
			"",
			"See [the glossary](../../GLOSSARY.md#turn) and [the concept](../concepts/live.md).",
			"",
		}, "\n"),
		"docs/decisions/other.md": strings.Join([]string{
			"---",
			"id: adr-other",
			"title: Other",
			"type: decision",
			"summary: Another decision.",
			"area: herdr",
			"---",
			"# Other",
			"",
			"Read [flat](flat.md).",
			"",
		}, "\n"),
		"docs/concepts/live.md": strings.Join([]string{
			"---",
			"id: live",
			"title: Live",
			"type: concept",
			"summary: A living doc.",
			"---",
			"# Live",
			"",
			"Read [flat](../decisions/flat.md), not `../decisions/flat.md`.",
			"A plain mention of docs/decisions/flat.md stays.",
			"",
			"```markdown",
			"[flat](../decisions/flat.md)",
			"```",
			"",
			"[site](https://example.com/flat.md)",
			"",
		}, "\n"),
		"changes/demo/proposal.md": "Read [flat](../../docs/decisions/flat.md).\n",
		"README.md":                "Read [flat](docs/decisions/flat.md).\n",
		"GLOSSARY.md":              "# Glossary\n\n## Turn\n\nA turn.\n",
		"docs/decisions/runs/run.md": strings.Join([]string{
			"---",
			"id: adr-run",
			"title: Run",
			"type: decision",
			"summary: A run decision.",
			"area: runs",
			"---",
			"# Run",
			"",
		}, "\n"),
	})

	sources := []string{
		"docs/decisions/flat.md",
		"docs/decisions/other.md",
		"docs/concepts/live.md",
		"changes/demo/proposal.md",
		"README.md",
		"GLOSSARY.md",
		"docs/decisions/runs/run.md",
	}
	moves := []docs.Move{
		{
			ID:   "adr-flat",
			From: "docs/decisions/flat.md",
			To:   "docs/decisions/herdr/flat.md",
		},
		{
			ID:   "adr-run",
			From: "docs/decisions/runs/run.md",
			To:   "docs/decisions/herdr/run.md",
		},
	}
	oldFlat := readRel(t, root, "docs/decisions/flat.md")

	changed, err := docs.Relocate(root, sources, moves)
	require.NoError(t, err)
	assert.Contains(t, changed, "docs/decisions/herdr/flat.md")
	assert.Contains(t, changed, "docs/decisions/herdr/run.md")
	assert.Contains(t, changed, "docs/decisions/runs")

	_, err = os.Stat(filepath.Join(root, "docs", "decisions", "flat.md"))
	require.ErrorIs(t, err, os.ErrNotExist)
	_, err = os.Stat(filepath.Join(root, "docs", "decisions", "runs"))
	require.ErrorIs(t, err, os.ErrNotExist, "the folder left empty is removed")

	flat := readRel(t, root, "docs/decisions/herdr/flat.md")
	assert.Contains(t, flat, "[the glossary](../../../GLOSSARY.md#turn)")
	assert.Contains(t, flat, "[the concept](../../concepts/live.md)")

	assert.Contains(t, readRel(t, root, "docs/decisions/other.md"), "[flat](herdr/flat.md)")
	assert.Contains(t, readRel(t, root, "docs/concepts/live.md"), "[flat](../decisions/herdr/flat.md)")
	assert.Contains(t, readRel(t, root, "changes/demo/proposal.md"), "[flat](../../docs/decisions/herdr/flat.md)")
	assert.Contains(t, readRel(t, root, "README.md"), "[flat](docs/decisions/herdr/flat.md)")

	live := readRel(t, root, "docs/concepts/live.md")
	assert.Contains(t, live, "`../decisions/flat.md`")
	assert.Contains(t, live, "A plain mention of docs/decisions/flat.md stays.")
	assert.Contains(t, live, "[flat](../decisions/herdr/flat.md)")
	assert.Contains(t, live, "[site](https://example.com/flat.md)")

	// Running the same relocation again after the write finishes removing a
	// stale copy, and changes nothing else. A partial failure leaves the old
	// file untouched, so put its original bytes back and leave the new copy.
	require.NoError(t, fsx.WriteFile(
		filepath.Join(root, "docs", "decisions", "flat.md"),
		[]byte(oldFlat),
	))
	changed, err = docs.Relocate(root, sources, moves[:1])
	require.NoError(t, err)
	assert.Contains(t, changed, "docs/decisions/flat.md")
	_, err = os.Stat(filepath.Join(root, "docs", "decisions", "flat.md"))
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestRelocateLeavesLinksWithoutMoves(t *testing.T) {
	t.Parallel()

	root := newProject(t, map[string]string{
		"docs/a.md": "Read [b](b.md).\n",
		"docs/b.md": "Read [a](a.md).\n",
	})
	changed, err := docs.Relocate(root, []string{"docs/a.md", "docs/b.md"}, nil)
	require.NoError(t, err)
	assert.Empty(t, changed)
	assert.Equal(t, "Read [b](b.md).\n", readRel(t, root, "docs/a.md"))
}

func readRel(t *testing.T, root, rel string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))) //nolint:gosec // test fixture path
	require.NoError(t, err)
	return string(content)
}
