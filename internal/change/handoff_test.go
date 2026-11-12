package change_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/markdown"
)

func TestLatestHandoffMissing(t *testing.T) {
	t.Parallel()
	store := change.NewStore(t.TempDir())
	c, err := store.Create("rate-limit-api", []byte(proposalText))
	require.NoError(t, err)

	handoff, err := c.LatestHandoff()
	require.NoError(t, err)
	assert.Nil(t, handoff)

	writeHandoff(t, c, "notes.md", "not a handoff")
	handoff, err = c.LatestHandoff()
	require.NoError(t, err)
	assert.Nil(t, handoff)
}

func TestLatestHandoffUsesPhaseNumber(t *testing.T) {
	t.Parallel()
	store := change.NewStore(t.TempDir())
	c, err := store.Create("rate-limit-api", []byte(proposalText))
	require.NoError(t, err)
	writeHandoff(t, c, "phase-1.md", "first")
	writeHandoff(t, c, "phase-10.md", "tenth")
	writeHandoff(t, c, "phase-2.md", "second")

	handoff, err := c.LatestHandoff()
	require.NoError(t, err)
	require.NotNil(t, handoff)
	assert.Equal(t, 10, handoff.Phase)
	assert.Equal(t, "phase-10.md", handoff.Name)
	assert.Equal(t, "tenth", handoff.Body)
	assert.Equal(t, filepath.Join(c.HandoffsDir(), "phase-10.md"), handoff.Path)
}

func TestHandoffSectionReturnsDone(t *testing.T) {
	t.Parallel()
	body := "# Phase 1: Storage\n\n## Done\n\nAdded storage.\n\n## Next\n\nKeep going.\n"

	done, ok := change.HandoffSection(body, "Done")
	require.True(t, ok)
	assert.Equal(t, "Added storage.", done)

	_, ok = change.HandoffSection(body, "Missing")
	assert.False(t, ok)

	empty, ok := change.HandoffSection("# Phase 1\n\n## Done\n\n## Next\n\nLater.\n", "Done")
	require.True(t, ok)
	assert.Empty(t, empty)
}

func TestForwardHandoffKeepsForwardSections(t *testing.T) {
	t.Parallel()
	body := "# Handoff: Phase 1\n\n## Done\n\nAdded storage.\n\n## Deviations\n\nUsed a map.\n\n" +
		"### Why\n\nSimpler.\n\n## Open issues\n\nNone.\n\n## Files touched\n\n- `store.go`\n\n" +
		"## Next-phase notes\n\nWire the API.\n\n## Run log\n\n- Verify: passed\n"

	got := change.ForwardHandoff(body)
	assert.Equal(t, "## Deviations\n\nUsed a map.\n\n### Why\n\nSimpler.\n\n## Open issues\n\nNone.\n\n"+
		"## Next-phase notes\n\nWire the API.", got)
	for _, dropped := range []string{"Added storage", "store.go", "Run log"} {
		assert.NotContains(t, got, dropped)
	}

	assert.Empty(t, change.ForwardHandoff("# Phase 1\n\n## Done\n\nThe worker did not write a handoff.\n"))
}

func TestTrimDesignDropsTodo(t *testing.T) {
	t.Parallel()
	body := "# Design\n\n## Approach\n\nCount.\n\n## TODO\n\n### Phase 1: Store\n\n- [ ] Task\n\n" +
		"### Phase 2: API\n\n- [ ] Later\n"
	assert.Equal(t, "# Design\n\n## Approach\n\nCount.\n", change.TrimDesign(body))
	assert.Equal(t, "# Design\n", change.TrimDesign("# Design\n"))
}

func TestLatestHandoffIgnoresNotesFolder(t *testing.T) {
	t.Parallel()
	store := change.NewStore(t.TempDir())
	c, err := store.Create("rate-limit-api", []byte(proposalText))
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(c.HandoffsDir(), "notes"), c.NotesDir())

	writeHandoff(t, c, filepath.Join(change.NotesDir, "task-1.md"), "# Task 1\n\n## Done\n\nNotes.\n")
	handoff, err := c.LatestHandoff()
	require.NoError(t, err)
	assert.Nil(t, handoff, "a task note is not a phase handoff")

	writeHandoff(t, c, "phase-1.md", "first")
	handoff, err = c.LatestHandoff()
	require.NoError(t, err)
	require.NotNil(t, handoff)
	assert.Equal(t, "first", handoff.Body)
}

func TestCheckTaskNoteRequiresDone(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		want string
	}{
		{name: "missing file", body: "", want: "missing"},
		{name: "blank file", body: "  \n", want: "missing"},
		{name: "no done", body: "# Task 1\n\n## Deviations\n\nNone.\n", want: "no Done section"},
		{name: "empty done", body: "# Task 1\n\n## Done\n\n## Deviations\n\nNone.\n", want: "empty Done"},
		{name: "none counts", body: "# Task 1\n\n## Done\n\nNone.\n", want: ""},
		{name: "content", body: "# Task 1\n\n## Done\n\n- Added the store.\n", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := change.CheckTaskNote(tt.body)
			if tt.want == "" {
				assert.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestAssembleHandoffBuildsEverySection(t *testing.T) {
	t.Parallel()
	phase := change.Phase{Number: 2, Name: "API"}
	notes := []change.TaskNote{
		{
			Global: 3,
			Text:   "Add the store",
			Note: "# Task 3\n\n## Done\n\n- Added the store.\n\n## Deviations\n\nUsed a map.\n\n" +
				"## Open issues\n\nNone.\n\n## Next-phase notes\n\nWire the API.\n",
		},
		{Global: 4, Text: "Docs: none (test)"},
		{
			Text: "Phase review fix",
			Fix:  true,
			Note: "# Phase 2 fix\n\n## Done\n\n- Closed the gap.\n\n## Deviations\n\nNone.\n\n" +
				"## Open issues\n\nWatch the limit.\n\n## Next-phase notes\n\nNone.\n",
		},
	}
	runLog := "\n## Run log\n\n- Mode: careful\n"

	got := change.AssembleHandoff(phase, notes, []string{"internal/store.go"}, runLog)

	assert.Contains(t, got, "# Phase 2: API")
	done, ok := markdown.Section(got, "Done")
	require.True(t, ok, got)
	assert.Contains(t, done, "### Task 3: Add the store")
	assert.Contains(t, done, "- Added the store.")
	assert.Contains(t, done, "### Task 4: Docs: none (test)")
	assert.Contains(t, done, "No worker turn.")
	assert.Contains(t, done, "### Phase review fix")
	assert.Contains(t, done, "- Closed the gap.")
	assert.Less(t, strings.Index(done, "Task 3"), strings.Index(done, "Task 4"),
		"done keeps the phase's task order")

	deviations, ok := markdown.SectionBody(got, "Deviations")
	require.True(t, ok, got)
	assert.Contains(t, deviations, "### Task 3")
	assert.Contains(t, deviations, "Used a map.")
	assert.NotContains(t, deviations, "None.", "a None. deviation adds no entry")

	issues, ok := markdown.SectionBody(got, "Open issues")
	require.True(t, ok, got)
	assert.Contains(t, issues, "### Phase review fix")
	assert.Contains(t, issues, "Watch the limit.")

	next, ok := markdown.SectionBody(got, "Next-phase notes")
	require.True(t, ok, got)
	assert.Contains(t, next, "Wire the API.")

	files, ok := markdown.SectionBody(got, "Files touched")
	require.True(t, ok, got)
	assert.Equal(t, "- `internal/store.go`", files)
	assert.Contains(t, got, "## Run log")
	assert.Contains(t, got, "- Mode: careful")
}

func TestAssembleHandoffEmptySections(t *testing.T) {
	t.Parallel()
	phase := change.Phase{Number: 1, Name: "Storage"}
	notes := []change.TaskNote{{Global: 1, Text: "Old task"}}

	got := change.AssembleHandoff(phase, notes, nil, "")

	assert.Contains(t, got, "### Task 1: Old task")
	for _, heading := range []string{"Deviations", "Open issues", "Next-phase notes"} {
		body, ok := change.HandoffSection(got, heading)
		require.True(t, ok, got)
		assert.Equal(t, "None.", body, heading)
	}
	files, ok := change.HandoffSection(got, "Files touched")
	require.True(t, ok, got)
	assert.Equal(t, "None.", files)
	assert.NotContains(t, got, "## Run log")
}

func TestNoteNames(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "task-12.md", change.TaskNoteName(12))
	assert.Equal(t, "phase-3-fix.md", change.PhaseFixNoteName(3))
}

// writeHandoff writes one file into the change's handoff folder.
func writeHandoff(t *testing.T, c *change.Change, name, body string) {
	t.Helper()
	writeFile(t, filepath.Join(c.HandoffsDir(), name), body)
}
