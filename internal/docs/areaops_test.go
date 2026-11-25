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
)

// areaStatusProject writes ADRs that cover every status bucket: two areas,
// one replaced ADR, an empty area, an undeclared area, and an unsorted ADR.
func areaStatusProject(t *testing.T) string {
	t.Helper()
	cfg := areaConfig()
	cfg.Areas["docs"] = config.Area{Summary: "The living docs tree."}
	return newProject(t, map[string]string{
		"docs/decisions/base.md": adr("adr-base", "area: herdr\n"),
		"docs/decisions/next.md": adr("adr-next", "area: herdr\nreplaces: [adr-base]\n"),
		"docs/decisions/run.md":  adr("adr-run", "area: runs\n"),
		"docs/decisions/tool.md": adr("adr-tool", "area: tools\n"),
		"docs/decisions/lone.md": adr("adr-lone", ""),
	})
}

func TestAreaStatus(t *testing.T) {
	t.Parallel()
	root := areaStatusProject(t)
	cfg := areaConfig()
	cfg.Areas["docs"] = config.Area{Summary: "The living docs tree."}

	status := scanWith(t, root, cfg).AreaStatus()

	assert.Equal(t, []docs.AreaCount{
		{Name: "docs", Summary: "The living docs tree.", Live: 0, Replaced: 0},
		{Name: "herdr", Summary: "The Herdr desktop app and its core.", Live: 1, Replaced: 1},
		{Name: "runs", Summary: "Orchestrated runs and their worktrees.", Live: 1, Replaced: 0},
	}, status.Areas)
	assert.Equal(t, []string{"adr-lone"}, status.Unsorted)
	assert.Equal(t, []docs.UndeclaredArea{{Name: "tools", IDs: []string{"adr-tool"}}}, status.Undeclared)
}

func TestAreaStatusWithNoDeclaredAreas(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/decisions/tool.md": adr("adr-tool", "area: tools\n"),
		"docs/decisions/lone.md": adr("adr-lone", ""),
	})

	status := scanWith(t, root, decisionConfig()).AreaStatus()

	assert.Empty(t, status.Areas)
	assert.Equal(t, []string{"adr-lone"}, status.Unsorted)
	assert.Equal(t, []docs.UndeclaredArea{{Name: "tools", IDs: []string{"adr-tool"}}}, status.Undeclared)
}

func TestAreaStatusFlagsOverCap(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/decisions/a.md": adr("adr-a", "area: herdr\n"),
		"docs/decisions/b.md": adr("adr-b", "area: herdr\n"),
		"docs/decisions/c.md": adr("adr-c", "area: herdr\nreplaces: [adr-a]\n"),
		"docs/decisions/d.md": adr("adr-d", "area: runs\n"),
	})
	cfg := areaConfig()
	cfg.Lint.AreaMaxLive = 1

	status := scanWith(t, root, cfg).AreaStatus()

	require.Len(t, status.Areas, 2)
	assert.Equal(t, docs.AreaCount{
		Name: "herdr", Summary: "The Herdr desktop app and its core.", Live: 2, Replaced: 1, OverCap: true,
	}, status.Areas[0])
	assert.False(t, status.Areas[1].OverCap, "an area at the cap is not over it")
}

func TestSetAreaRewritesOnlyTheAreaLine(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/decisions/base.md": adr("adr-base", "area: herdr\ncovers: [internal/docs]\ntags: [cli, docs]\n"),
	})
	before := readTestFile(t, filepath.Join(root, "docs", "decisions", "base.md"))

	written, err := scanWith(t, root, areaConfig()).SetArea("runs", []string{"adr-base"})
	require.NoError(t, err)
	assert.Equal(t, []string{"docs/decisions/base.md"}, written)

	after := readTestFile(t, filepath.Join(root, "docs", "decisions", "base.md"))
	want := string(before)
	want = replaceOnce(t, want, "area: herdr", "area: runs")
	assert.Equal(t, want, string(after))
}

func TestSetAreaInsertsAMissingArea(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/decisions/lone.md": adr("adr-lone", ""),
	})

	written, err := scanWith(t, root, areaConfig()).SetArea("herdr", []string{"adr-lone"})
	require.NoError(t, err)
	assert.Equal(t, []string{"docs/decisions/lone.md"}, written)

	doc, err := docs.Load(filepath.Join(root, "docs", "decisions", "lone.md"))
	require.NoError(t, err)
	assert.Equal(t, "herdr", doc.Meta.Area)
	assert.Contains(t, doc.Body, "## Decision")
}

func TestSetAreaChecksEveryIDBeforeWriting(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		ids  []string
		want string
	}{
		{name: "missing id", ids: []string{"adr-base", "adr-gone"}, want: `doc "adr-gone" not found`},
		{name: "living doc", ids: []string{"adr-base", "other-live"}, want: `doc "other-live" is not a decision`},
		{name: "blank id", ids: []string{"adr-base", ""}, want: "adr id must not be empty"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := newProject(t, map[string]string{
				"docs/decisions/base.md": adr("adr-base", "area: herdr\n"),
				"docs/concepts/live.md":  conceptDoc("other-live", ""),
			})
			before := readTestFile(t, filepath.Join(root, "docs", "decisions", "base.md"))

			written, err := scanWith(t, root, areaConfig()).SetArea("runs", tc.ids)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
			assert.Empty(t, written)

			after := readTestFile(t, filepath.Join(root, "docs", "decisions", "base.md"))
			assert.Equal(t, string(before), string(after), "a bad id writes nothing")
		})
	}
}

func TestSetAreaRequiresADeclaredTarget(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/decisions/base.md": adr("adr-base", "area: herdr\n"),
	})

	_, err := scanWith(t, root, areaConfig()).SetArea("tools", []string{"adr-base"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `area "tools" is not declared in docs.areas`)
	assert.Contains(t, err.Error(), "declared areas: herdr, runs")
}

func TestSetAreaRepeatedIDWritesOnce(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/decisions/base.md": adr("adr-base", "area: herdr\n"),
	})

	written, err := scanWith(t, root, areaConfig()).SetArea("runs", []string{"adr-base", "adr-base"})
	require.NoError(t, err)
	assert.Equal(t, []string{"docs/decisions/base.md"}, written)
}

func TestSetAreaNoChangeWritesNothing(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/decisions/base.md": adr("adr-base", "area: herdr\n"),
	})

	written, err := scanWith(t, root, areaConfig()).SetArea("herdr", []string{"adr-base"})
	require.NoError(t, err)
	assert.Empty(t, written)
}

func TestRenameAreaMovesEveryADRAndMerges(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/decisions/base.md": adr("adr-base", "area: tools\ncovers: [internal/docs]\n"),
		"docs/decisions/next.md": adr("adr-next", "area: tools\n"),
		"docs/decisions/run.md":  adr("adr-run", "area: runs\n"),
	})
	cfg := areaConfig()
	baseBefore := readTestFile(t, filepath.Join(root, "docs", "decisions", "base.md"))
	nextBefore := readTestFile(t, filepath.Join(root, "docs", "decisions", "next.md"))

	written, err := scanWith(t, root, cfg).RenameArea("tools", "runs")
	require.NoError(t, err)
	assert.Equal(t, []string{"docs/decisions/base.md", "docs/decisions/next.md"}, written)

	baseAfter := readTestFile(t, filepath.Join(root, "docs", "decisions", "base.md"))
	assert.Equal(t, replaceOnce(t, string(baseBefore), "area: tools", "area: runs"), string(baseAfter))

	nextAfter := readTestFile(t, filepath.Join(root, "docs", "decisions", "next.md"))
	assert.Equal(t, replaceOnce(t, string(nextBefore), "area: tools", "area: runs"), string(nextAfter))

	run, err := docs.Load(filepath.Join(root, "docs", "decisions", "run.md"))
	require.NoError(t, err)
	assert.Equal(t, "runs", run.Meta.Area, "an ADR already in the target area is untouched")
}

func TestRenameAreaRefusesAnUndeclaredTarget(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/decisions/base.md": adr("adr-base", "area: herdr\n"),
	})
	before := readTestFile(t, filepath.Join(root, "docs", "decisions", "base.md"))

	written, err := scanWith(t, root, areaConfig()).RenameArea("herdr", "tools")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `area "tools" is not declared in docs.areas`)
	assert.Empty(t, written)

	after := readTestFile(t, filepath.Join(root, "docs", "decisions", "base.md"))
	assert.Equal(t, string(before), string(after))
}

func TestRenameAreaWithNoMatches(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/decisions/base.md": adr("adr-base", "area: herdr\n"),
	})

	written, err := scanWith(t, root, areaConfig()).RenameArea("tools", "runs")
	require.NoError(t, err)
	assert.Empty(t, written)
}

func TestRenameAreaRejectsTheSameName(t *testing.T) {
	t.Parallel()
	root := newProject(t, map[string]string{
		"docs/decisions/base.md": adr("adr-base", "area: herdr\n"),
	})

	_, err := scanWith(t, root, areaConfig()).RenameArea("herdr", "herdr")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "old and new area are both")
}

// readTestFile reads a file the test wrote at a fixed test path.
func readTestFile(t *testing.T, path string) []byte {
	t.Helper()
	content, err := os.ReadFile(path) //nolint:gosec // fixed test path
	require.NoError(t, err)
	return content
}

// replaceOnce swaps one string and fails the test when it is not present once.
func replaceOnce(t *testing.T, text, old, replacement string) string {
	t.Helper()
	require.Equal(t, 1, strings.Count(text, old), "want one %q in the doc", old)
	return strings.Replace(text, old, replacement, 1)
}
