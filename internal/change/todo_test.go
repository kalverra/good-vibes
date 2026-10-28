package change_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
)

const designText = `# Design: rate limit the API

## Context

Traffic is uneven.

## TODO

### Phase 1: Storage layer
- [x] Add rate_limits migration
- [ ] Docs: update docs/reference/schema.md

### Phase 2: API
- [ ] Add the limit middleware
- [ ] Docs: none (internal only)

## Notes

- [ ] not a task, this section is not TODO
`

func TestParseTodo(t *testing.T) {
	t.Parallel()
	todo, err := change.ParseTodo(designText)
	require.NoError(t, err)
	require.Len(t, todo.Phases, 2)

	first := todo.Phases[0]
	assert.Equal(t, "Phase 1: Storage layer", first.Name)
	assert.Equal(t, 1, first.Number)
	assert.Equal(t, 9, first.Line)
	require.Len(t, first.Tasks, 2)
	assert.Equal(t, "Add rate_limits migration", first.Tasks[0].Text)
	assert.True(t, first.Tasks[0].Done)
	assert.False(t, first.Tasks[1].Done)

	second := todo.Phases[1]
	assert.Equal(t, "Phase 2: API", second.Name)
	assert.Equal(t, 2, second.Number)

	done, total := todo.Counts()
	assert.Equal(t, 1, done)
	assert.Equal(t, 4, total)

	phase, task, ok := todo.Next()
	require.True(t, ok)
	assert.Equal(t, "Phase 1: Storage layer", phase.Name)
	assert.Equal(t, "Docs: update docs/reference/schema.md", task.Text)

	assert.Empty(t, todo.Validate())
}

func TestParseTodoMissingSection(t *testing.T) {
	t.Parallel()
	_, err := change.ParseTodo("# Design\n\n## Context\n\nText.\n")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "TODO")
}

func TestParseTodoTaskOutsidePhase(t *testing.T) {
	t.Parallel()
	_, err := change.ParseTodo("## TODO\n\n- [ ] stray task\n")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "outside a phase")
}

func TestParseTodoIgnoresFences(t *testing.T) {
	t.Parallel()
	body := "## TODO\n\n### Phase 1: One\n- [ ] real task\n- [ ] Docs: none (n/a)\n\n```\n- [ ] fake\n### Phase 2: Fake\n```\n"

	todo, err := change.ParseTodo(body)
	require.NoError(t, err)
	require.Len(t, todo.Phases, 1)
	require.Len(t, todo.Phases[0].Tasks, 2)
}

func TestParseTodoHeadingEndsBlock(t *testing.T) {
	t.Parallel()
	body := "## TODO\n\n### Phase 1: One\n- [ ] task\n\n## Other\n\n- [ ] not a task\n"

	todo, err := change.ParseTodo(body)
	require.NoError(t, err)
	require.Len(t, todo.Phases, 1)
	assert.Len(t, todo.Phases[0].Tasks, 1)
}

func TestTodoValidate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		body     string
		contains string
	}{
		{
			name:     "no phases",
			body:     "## TODO\n\ntext only\n",
			contains: "no phases",
		},
		{
			name:     "phase without tasks",
			body:     "## TODO\n\n### Phase 1: One\n\n- [ ] Docs: none (n/a)\n\n### Phase 2: Empty\n",
			contains: "no tasks",
		},
		{
			name:     "missing docs task",
			body:     "## TODO\n\n### Phase 1: One\n- [ ] task\n",
			contains: `needs a "Docs:" task`,
		},
		{
			name:     "docs none without reason",
			body:     "## TODO\n\n### Phase 1: One\n- [ ] task\n- [ ] Docs: none\n",
			contains: "needs a reason",
		},
		{
			name:     "empty docs task",
			body:     "## TODO\n\n### Phase 1: One\n- [ ] task\n- [ ] Docs:\n",
			contains: "no text",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			todo, err := change.ParseTodo(tt.body)
			require.NoError(t, err)
			problems := todo.Validate()
			require.NotEmpty(t, problems)
			assert.Contains(t, problems[0], tt.contains)
		})
	}
}

func TestSetTaskDone(t *testing.T) {
	t.Parallel()
	body := "# Design\n\n## TODO\n\n### Phase 1: One\n- [ ] First\n- [ ] Docs: none (test)\n\n" +
		"### Phase 2: Two\n- [ ] Second\n- [ ] Docs: none (test)\n"

	updated, found, err := change.SetTaskDone(body, 2, "Second", true)
	require.NoError(t, err)
	require.True(t, found)
	assert.Contains(t, updated, "- [x] Second")
	assert.Contains(t, updated, "- [ ] First", "another phase is untouched")
	assert.Contains(t, updated, "- [ ] Docs: none (test)")

	reverted, found, err := change.SetTaskDone(updated, 2, "  Second  ", false)
	require.NoError(t, err)
	require.True(t, found)
	assert.Contains(t, reverted, "- [ ] Second", "text matching ignores extra whitespace")
	assert.NotContains(t, reverted, "- [x]")

	_, found, err = change.SetTaskDone(body, 1, "Second", true)
	require.NoError(t, err)
	assert.False(t, found, "a task is matched within its phase")

	unchanged, found, err := change.SetTaskDone(body, 1, "First", false)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, body, unchanged)
}

func TestRevertTicks(t *testing.T) {
	t.Parallel()
	before := "# Design\n\n## TODO\n\n### Phase 1: One\n- [x] Already done\n- [ ] Open\n"
	after := "# Design\n\n## TODO\n\n### Phase 1: One\n- [x] Already done\n- [x] Open\n"

	body, reverted, err := change.RevertTicks(before, after)
	require.NoError(t, err)
	assert.Equal(t, []string{"Open"}, reverted)
	assert.Contains(t, body, "- [x] Already done")
	assert.Contains(t, body, "- [ ] Open")

	body, reverted, err = change.RevertTicks(before, before)
	require.NoError(t, err)
	assert.Empty(t, reverted)
	assert.Equal(t, before, body)
}

func TestNormalizeTaskText(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "Add the limit middleware", change.NormalizeTaskText("  Add the   limit\nmiddleware "))
}

func TestTodoNextWhenComplete(t *testing.T) {
	t.Parallel()
	body := "## TODO\n\n### Phase 1: One\n- [x] task\n- [x] Docs: none (n/a)\n"

	todo, err := change.ParseTodo(body)
	require.NoError(t, err)
	_, _, ok := todo.Next()
	assert.False(t, ok)
}
