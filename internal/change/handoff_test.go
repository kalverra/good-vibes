package change_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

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

func TestIsPlaceholderNote(t *testing.T) {
	t.Parallel()
	placeholder := "# Task 1: First\n\n## Done\n\n" + change.PlaceholderNoteDone +
		"\n\n## Deviations\n\nNone.\n"
	assert.True(t, change.IsPlaceholderNote(placeholder))

	realNote := "# Task 1: First\n\n## Done\n\n- Added the store.\n"
	assert.False(t, change.IsPlaceholderNote(realNote))
	assert.False(t, change.IsPlaceholderNote(""))
}

func TestEarlierTasksBriefSkipsDocsNoneAndPlaceholders(t *testing.T) {
	t.Parallel()
	notes := []change.TaskNote{
		{
			Global: 1,
			Text:   "First task",
			Note: "# Task 1\n\n## Done\n\n- Added the store.\n\n## Deviations\n\nUsed a map.\n\n" +
				"## Open issues\n\nNone.\n\n## Next-phase notes\n\nWire the API.\n",
		},
		{Global: 2, Text: "Docs: none (test)"},
		{
			Global: 3,
			Text:   "Skipped note",
			Note:   "# Task 3\n\n## Done\n\n" + change.PlaceholderNoteDone + "\n",
		},
	}

	got := change.EarlierTasksBrief(notes)

	assert.Contains(t, got, "## Earlier tasks in this phase")
	assert.Contains(t, got, "### Task 1: First task")
	assert.Contains(t, got, "- Added the store.")
	assert.Contains(t, got, "#### Deviations")
	assert.Contains(t, got, "Used a map.")
	assert.Contains(t, got, "#### Next-phase notes")
	assert.Contains(t, got, "Wire the API.")
	assert.NotContains(t, got, "#### Open issues", "a None. section adds no entry to the brief")
	assert.NotContains(t, got, "None.", "the brief agrees with the handoff about empty sections")
	assert.NotContains(t, got, "Docs: none", "Docs: none tasks have no worker turn to brief")
	assert.NotContains(t, got, "Skipped note", "placeholder notes carry no decisions")
	assert.NotContains(t, got, change.PlaceholderNoteDone)
}

func TestEarlierTasksBriefDropsOldestDoneFirst(t *testing.T) {
	t.Parallel()
	done := func(letter string) string { return strings.Repeat(letter, 2500) }
	notes := []change.TaskNote{
		briefNote(1, "First task", done("a"), "next-1"),
		briefNote(2, "Second task", done("b"), "next-2"),
		briefNote(3, "Third task", done("c"), "next-3"),
	}

	got := change.EarlierTasksBrief(notes)

	require.LessOrEqual(t, len(got), change.EarlierTasksBriefLimit)
	assert.Contains(t, got, "### Task 1: First task", "the oldest task stays with its forward notes")
	assert.NotContains(t, got, done("a"), "the oldest Done goes first")
	assert.Contains(t, got, "next-1", "the oldest task's forward notes stay")
	assert.Contains(t, got, done("b"))
	assert.Contains(t, got, done("c"))
}

func TestEarlierTasksBriefDropsOldestTasksAfterTheirDone(t *testing.T) {
	t.Parallel()
	next := func(letter string) string { return strings.Repeat(letter, 3000) }
	notes := []change.TaskNote{
		briefNote(1, "First task", "done-1", next("a")),
		briefNote(2, "Second task", "done-2", next("b")),
		briefNote(3, "Third task", "done-3", next("c")),
	}

	got := change.EarlierTasksBrief(notes)

	require.LessOrEqual(t, len(got), change.EarlierTasksBriefLimit)
	assert.NotContains(t, got, "### Task 1", "the oldest task goes after every Done is gone")
	assert.Contains(t, got, "### Task 3: Third task")
	assert.NotContains(t, got, "done-1")
	assert.NotContains(t, got, "done-2", "every Done is dropped before a whole task is")
	assert.NotContains(t, got, "done-3")
	assert.Contains(t, got, next("c"))
}

func TestParseCommitNote(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		body        string
		wantSubject string
		wantBody    string
	}{
		{
			name: "missing section",
			body: "# Task 1\n\n## Done\n\n- Added store.\n",
		},
		{
			name: "empty section",
			body: "# Task 1\n\n## Done\n\n- Added store.\n\n## Commit\n\n   \n",
		},
		{
			name:        "subject only",
			body:        "# Task 1\n\n## Commit\n\nAdd token bucket limiter\n",
			wantSubject: "Add token bucket limiter",
		},
		{
			name: "subject and multi-paragraph body",
			body: "# Task 1\n\n## Commit\n\nAdd token bucket limiter\n\n" +
				"Prevents one client from starving shared workers.\n\n" +
				"Uses per-key mutexes to avoid global contention.\n",
			wantSubject: "Add token bucket limiter",
			wantBody: "Prevents one client from starving shared workers.\n\n" +
				"Uses per-key mutexes to avoid global contention.",
		},
		{
			name:        "strips markdown markers from subject",
			body:        "# Task 1\n\n## Commit\n\n- Add token bucket limiter\n\nWhy line.\n",
			wantSubject: "Add token bucket limiter",
			wantBody:    "Why line.",
		},
		{
			name:        "strips heading and quote markers from subject",
			body:        "# Task 1\n\n## Commit\n\n> ### * Fix race in store\n\nWhy line.\n",
			wantSubject: "Fix race in store",
			wantBody:    "Why line.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			subject, body := change.ParseCommitNote(tt.body)
			assert.Equal(t, tt.wantSubject, subject)
			assert.Equal(t, tt.wantBody, body)
		})
	}
}

func TestNoteFileNames(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "final-fix.md", change.FinalFixNoteName())
	assert.Equal(t, "integrate-core-api.md", change.IntegrateNoteName("Core API"))
	assert.Equal(t, "integrate-group.md", change.IntegrateNoteName("///"))
}

func TestAssembleHandoffExcludesCommitSection(t *testing.T) {
	t.Parallel()
	phase := change.Phase{Number: 1, Name: "Store"}
	notes := []change.TaskNote{{
		Global: 1,
		Text:   "Add store",
		Note: "# Task 1\n\n## Done\n\n- Added store.\n\n" +
			"## Commit\n\nAdd store\n\nWhy this exists.\n",
	}}
	handoff := change.AssembleHandoff(phase, notes, []string{"store.go"}, "")
	assert.NotContains(t, handoff, "## Commit")
	assert.NotContains(t, handoff, "Why this exists.")
}

func TestTaskHeadingBoundsLongTasks(t *testing.T) {
	t.Parallel()

	longTask := "Add the player search endpoint and lines page handler under internal/board/search.go, " +
		"wire query filtering across player name, team, and position, update the template and route table, " +
		"and add unit tests covering empty queries, exact matches, partial matches, and pagination edge cases."
	codeBoundaryTask := "Update the search query parser and filter implementation in " +
		"`internal/board/very_long_package_path/player_search_handler_test.go` to cover edge cases."

	assert.Equal(t, "Task 1", change.TaskHeading(1, "   "))
	assert.Equal(t, "Task 2: Short task", change.TaskHeading(2, "Short task"))

	gotLong := change.TaskHeading(5, longTask)
	assert.True(t, strings.HasPrefix(gotLong, "Task 5: "))
	assert.True(t, strings.HasSuffix(gotLong, "…"))
	assert.LessOrEqual(t, utf8.RuneCountInString("### "+gotLong), 100)

	gotCode := change.TaskHeading(6, codeBoundaryTask)
	assert.LessOrEqual(t, utf8.RuneCountInString("### "+gotCode), 100)
	assert.Equal(t, 0, strings.Count(gotCode, "`")%2, "truncation never leaves an unclosed backtick")

	handoff := change.AssembleHandoff(
		change.Phase{Number: 3, Name: "Lines page"},
		[]change.TaskNote{{
			Global: 5,
			Text:   longTask,
			Note:   "# Task 5\n\n## Done\n\n- Landed.\n",
		}},
		nil,
		"",
	)
	for line := range strings.SplitSeq(handoff, "\n") {
		if strings.HasPrefix(line, "### ") {
			assert.LessOrEqual(t, utf8.RuneCountInString(line), 100, "heading line too long: %s", line)
		}
	}
}

// briefNote builds one earlier task note with the given Done and next-phase
// body.
func briefNote(global int, text, done, next string) change.TaskNote {
	return change.TaskNote{
		Global: global,
		Text:   text,
		Note: fmt.Sprintf("# Task %d\n\n## Done\n\n%s\n\n## Next-phase notes\n\n%s\n",
			global, done, next),
	}
}

// writeHandoff writes one file into the change's handoff folder.
func writeHandoff(t *testing.T, c *change.Change, name, body string) {
	t.Helper()
	writeFile(t, filepath.Join(c.HandoffsDir(), name), body)
}
