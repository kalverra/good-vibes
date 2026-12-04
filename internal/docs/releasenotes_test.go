package docs_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/docs"
)

// adrDoc returns ADR front matter and a one-line body, with every field the
// tests care about.
func adrDoc(id, title, summary, area, closed, breaking string, replaces ...string) []byte {
	body := "---\nid: " + id + "\ntitle: " + title + "\ntype: decision\nsummary: " + summary + "\n"
	if area != "" {
		body += "area: " + area + "\n"
	}
	if closed != "" {
		body += "closed: " + closed + "\n"
	}
	if breaking != "" {
		body += "breaking: " + breaking + "\n"
	}
	if len(replaces) > 0 {
		body += "replaces: [" + join(replaces) + "]\n"
	}
	return []byte(body + "---\n\n# " + title + "\n\n## Decision\n\n" + summary + "\n")
}

func join(values []string) string {
	return strings.Join(values, ", ")
}

func TestPlanReleaseFlatAndNestedAgree(t *testing.T) {
	t.Parallel()
	newer := adrDoc("adr-newer", "Newer", "A newer decision.", "docs", "2026-02-01", "")
	older := adrDoc("adr-older", "Older", "An older decision.", "agents", "2026-01-01", "")
	flat := map[string][]byte{
		"docs/decisions/newer.md": newer,
		"docs/decisions/older.md": older,
	}
	nested := map[string][]byte{
		"docs/decisions/docs/newer.md":      newer,
		"docs/decisions/agents/older.md":    older,
		"docs/decisions/replaced/skipme.md": adrDoc("adr-skipme", "Skip", "Old.", "docs", "2025-01-01", ""),
		"docs/decisions/areas/docs.txt":     []byte("not an ADR"),
	}
	from := map[string]bool{"skipme": true}

	gotFlat := docs.PlanRelease(from, flat, []string{"agents", "docs"})
	gotNested := docs.PlanRelease(from, nested, []string{"agents", "docs"})

	assert.Equal(t, gotFlat.Breaking, gotNested.Breaking)
	link := func(string) string { return "" }
	assert.Equal(t, gotFlat.Markdown(link), gotNested.Markdown(link))
	assert.Equal(t, gotFlat.Areas[0].Name, gotNested.Areas[0].Name)
	assert.Equal(t, gotFlat.Areas[1].Name, gotNested.Areas[1].Name)
	require.Len(t, gotNested.Areas, 2)
	assert.Equal(t, "agents", gotNested.Areas[0].Name, "declared order, not path order")
	assert.Equal(t, "docs", gotNested.Areas[1].Name)
}

func TestPlanReleaseMovedSlugIsNotNew(t *testing.T) {
	t.Parallel()
	files := map[string][]byte{
		"docs/decisions/docs/moved.md": adrDoc("adr-moved", "Moved", "Moved file.", "docs", "2026-01-01", ""),
	}
	notes := docs.PlanRelease(map[string]bool{"moved": true}, files, []string{"docs"})
	assert.Empty(t, notes.Areas)
	assert.Contains(t, notes.Markdown(nil), "No changes closed in this release.")
}

func TestPlanReleaseBreakingPrintsOnce(t *testing.T) {
	t.Parallel()
	files := map[string][]byte{
		"docs/decisions/boom.md": adrDoc("adr-boom", "Boom", "Break it.", "docs", "2026-01-01", "Run the migration."),
		"docs/decisions/calm.md": adrDoc("adr-calm", "Calm", "Stay calm.", "docs", "2026-01-02", ""),
	}
	notes := docs.PlanRelease(nil, files, []string{"docs"})
	require.Len(t, notes.Breaking, 1)
	require.Len(t, notes.Areas, 1)
	require.Len(t, notes.Areas[0].Entries, 1)
	assert.Equal(t, "adr-calm", notes.Areas[0].Entries[0].Doc.Meta.ID)

	body := notes.Markdown(func(rel string) string { return rel })
	assert.Equal(t,
		"## Breaking changes\n\n"+
			"- **Boom** - Run the migration. ([ADR](docs/decisions/boom.md))\n\n"+
			"## docs\n\n"+
			"- **Calm** - Stay calm. ([ADR](docs/decisions/calm.md))\n",
		body)
	assert.NotContains(t, body, "Break it.", "the breaking note replaces the summary")
}

func TestPlanReleaseReplacesResolvesAndSkipsMissing(t *testing.T) {
	t.Parallel()
	files := map[string][]byte{
		"docs/decisions/new.md": adrDoc(
			"adr-new",
			"New",
			"Supersede.",
			"docs",
			"2026-01-02",
			"",
			"adr-old",
			"adr-gone",
		),
		"docs/decisions/old.md": adrDoc("adr-old", "Old", "History.", "docs", "2025-01-01", ""),
	}
	notes := docs.PlanRelease(map[string]bool{"old": true}, files, []string{"docs"})
	require.Len(t, notes.Areas, 1)
	require.Len(t, notes.Areas[0].Entries, 1)
	require.Len(t, notes.Areas[0].Entries[0].Replaced, 1)
	assert.Equal(t, "adr-old", notes.Areas[0].Entries[0].Replaced[0].Meta.ID)

	body := notes.Markdown(func(rel string) string { return rel })
	assert.Contains(t, body, "  - Replaces: [Old](docs/decisions/old.md)\n")
}

func TestPlanReleaseOtherAreaLast(t *testing.T) {
	t.Parallel()
	files := map[string][]byte{
		"docs/decisions/unsorted.md": adrDoc("adr-u", "Unsorted", "No area.", "", "2026-01-01", ""),
		"docs/decisions/unknown.md":  adrDoc("adr-x", "Unknown", "Bad area.", "bogus", "2026-01-02", ""),
		"docs/decisions/declared.md": adrDoc("adr-d", "Declared", "Good area.", "docs", "2026-01-03", ""),
	}
	notes := docs.PlanRelease(nil, files, []string{"docs"})
	require.Len(t, notes.Areas, 2)
	assert.Equal(t, "docs", notes.Areas[0].Name)
	require.Len(t, notes.Areas[0].Entries, 1)
	assert.Equal(t, "Declared", notes.Areas[0].Entries[0].Doc.Meta.Title)
	assert.Empty(t, notes.Areas[1].Name, "unsorted and undeclared share the Other bucket")
	require.Len(t, notes.Areas[1].Entries, 2)
	assert.Contains(t, notes.Markdown(nil), "## Other\n")
}

func TestPlanReleaseMalformedFileWarns(t *testing.T) {
	t.Parallel()
	files := map[string][]byte{
		"docs/decisions/bad.md":  []byte("no front matter\n"),
		"docs/decisions/good.md": adrDoc("adr-good", "Good", "Fine.", "docs", "2026-01-01", ""),
	}
	notes := docs.PlanRelease(nil, files, []string{"docs"})
	require.Len(t, notes.Warnings, 1)
	assert.Contains(t, notes.Warnings[0], "docs/decisions/bad.md")
	require.Len(t, notes.Areas, 1, "one bad file does not hide the rest")
}

func TestPlanReleaseEmptyRange(t *testing.T) {
	t.Parallel()
	notes := docs.PlanRelease(map[string]bool{"a": true}, map[string][]byte{}, nil)
	assert.Equal(t, "No changes closed in this release.\n", notes.Markdown(nil))
}

func TestPlanReleaseSortsByClosedThenSlug(t *testing.T) {
	t.Parallel()
	files := map[string][]byte{
		"docs/decisions/b.md": adrDoc("adr-b", "B", "B.", "docs", "2026-01-02", ""),
		"docs/decisions/a.md": adrDoc("adr-a", "A", "A.", "docs", "2026-01-02", ""),
		"docs/decisions/c.md": adrDoc("adr-c", "C", "C.", "docs", "2026-01-01", ""),
	}
	notes := docs.PlanRelease(nil, files, []string{"docs"})
	require.Len(t, notes.Areas, 1)
	ids := make([]string, 0, 3)
	for _, entry := range notes.Areas[0].Entries {
		ids = append(ids, entry.Doc.Meta.ID)
	}
	assert.Equal(t, []string{"adr-c", "adr-a", "adr-b"}, ids)
}

func TestParseDocIsStrict(t *testing.T) {
	t.Parallel()
	_, err := docs.ParseDoc("docs/decisions/bad.md", []byte("---\nid: x\ntitle: X\ntype: decision\nunknown: y\n---\n"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "parse front matter")
}
