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

func TestParseTodoJoinsWrappedTasks(t *testing.T) {
	t.Parallel()
	body := "## TODO\n\n### Phase 1: One\n" +
		"- [ ] Add the rate limit middleware that counts each request\n" +
		"      by key and rejects the burst above the configured budget\n" +
		"      before the handler runs\n" +
		"- [ ] Docs: none (internal only)\n"

	todo, err := change.ParseTodo(body)
	require.NoError(t, err)
	require.Len(t, todo.Phases, 1)
	require.Len(t, todo.Phases[0].Tasks, 2)

	task := todo.Phases[0].Tasks[0]
	assert.Equal(t, "Add the rate limit middleware that counts each request by key and rejects the burst above "+
		"the configured budget before the handler runs", task.Text)
	assert.Equal(t, 4, task.Line, "the checkbox line anchors the task")
	assert.False(t, task.Done)
	assert.Empty(t, todo.Validate())
}

func TestParseTodoStopsContinuation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		body  string
		tasks []string
	}{
		{
			name:  "blank line",
			body:  "## TODO\n\n### Phase 1: One\n- [ ] first\n\n      stray\n- [ ] Docs: none (n/a)\n",
			tasks: []string{"first", "Docs: none (n/a)"},
		},
		{
			name: "heading",
			body: "## TODO\n\n### Phase 1: One\n- [ ] first\n      continued\n" +
				"### Phase 2: Two\n- [ ] Docs: none (n/a)\n",
			tasks: []string{"first continued", "Docs: none (n/a)"},
		},
		{
			name: "checkbox",
			body: "## TODO\n\n### Phase 1: One\n- [ ] first\n      continued\n" +
				"      - [ ] second\n- [ ] Docs: none (n/a)\n",
			tasks: []string{"first continued", "second", "Docs: none (n/a)"},
		},
		{
			name: "fence",
			body: "## TODO\n\n### Phase 1: One\n- [ ] first\n      continued\n  ```\n      after\n  ```\n" +
				"      later\n- [ ] Docs: none (n/a)\n",
			tasks: []string{"first continued", "Docs: none (n/a)"},
		},
		{
			name:  "dedented line",
			body:  "## TODO\n\n### Phase 1: One\n- [ ] first\n      continued\nstray\n      later\n- [ ] Docs: none (n/a)\n",
			tasks: []string{"first continued", "Docs: none (n/a)"},
		},
		{
			name:  "tab indent",
			body:  "## TODO\n\n### Phase 1: One\n- [ ] first\n\tcontinued\n- [ ] Docs: none (n/a)\n",
			tasks: []string{"first continued", "Docs: none (n/a)"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			todo, err := change.ParseTodo(tt.body)
			require.NoError(t, err)
			var got []string
			for _, phase := range todo.Phases {
				for _, task := range phase.Tasks {
					got = append(got, task.Text)
				}
			}
			assert.Equal(t, tt.tasks, got)
		})
	}
}

func TestParseTodoParallelGroup(t *testing.T) {
	t.Parallel()
	body := "# Design\n\n## TODO\n\n" +
		"### Phase 1: Foundation\n- [ ] Add the shared registry\n- [ ] Docs: none (internal only)\n\n" +
		"### Phase 2: Export command\nParallel: surfaces\n- [ ] Add the export command\n" +
		"- [ ] Docs: none (internal only)\n\n" +
		"### Phase 3: Dashboard panel\nParallel: surfaces\n- [ ] Add the dashboard panel\n" +
		"- [ ] Docs: none (internal only)\n\n" +
		"### Phase 4: Final wiring\n- [ ] Wire them together\n- [ ] Docs: none (internal only)\n"

	todo, err := change.ParseTodo(body)
	require.NoError(t, err)
	require.Len(t, todo.Phases, 4)
	assert.Empty(t, todo.Phases[0].Group)
	assert.Equal(t, "surfaces", todo.Phases[1].Group)
	assert.Equal(t, "surfaces", todo.Phases[2].Group)
	assert.Empty(t, todo.Phases[3].Group)

	groups := todo.Groups()
	require.Len(t, groups, 1)
	assert.Equal(t, "surfaces", groups[0].Name)
	require.Len(t, groups[0].Phases, 2)
	assert.Equal(t, 2, groups[0].Phases[0].Number)
	assert.Equal(t, 3, groups[0].Phases[1].Number)
	assert.Equal(t, "Phase 2: Export command", groups[0].Phases[0].Name)

	assert.Empty(t, todo.Validate())
}

func TestParseTodoParallelAfterTasksIsProse(t *testing.T) {
	t.Parallel()
	body := "## TODO\n\n### Phase 1: One\n- [ ] task\nParallel: late\n- [ ] Docs: none (n/a)\n"

	todo, err := change.ParseTodo(body)
	require.NoError(t, err)
	require.Len(t, todo.Phases, 1)
	assert.Empty(t, todo.Phases[0].Group)
	assert.Empty(t, todo.Groups())
}

func TestParseTodoParallelWithoutNameIsProse(t *testing.T) {
	t.Parallel()
	body := "## TODO\n\n### Phase 1: One\nParallel:\n- [ ] task\n- [ ] Docs: none (n/a)\n"

	todo, err := change.ParseTodo(body)
	require.NoError(t, err)
	require.Len(t, todo.Phases, 1)
	assert.Empty(t, todo.Phases[0].Group)
}

func TestParseTodoEffort(t *testing.T) {
	t.Parallel()
	body := "# Design\n\n## TODO\n\nEffort: Hard (rewrites the run loop)\n\n" +
		"### Phase 1: Easy work\nEffort: easy\n- [ ] task\n- [ ] Docs: none (n/a)\n\n" +
		"### Phase 2: Parallel first\nParallel: surfaces\nEffort: MEDIUM (the API changes)\n" +
		"- [ ] task\n- [ ] Docs: none (n/a)\n\n" +
		"### Phase 3: Effort first\nEffort: hard (parser tax)\nParallel: surfaces\n" +
		"- [ ] task\n- [ ] Docs: none (n/a)\n\n" +
		"### Phase 4: Inherits\n- [ ] task\n- [ ] Docs: none (n/a)\n"

	todo, err := change.ParseTodo(body)
	require.NoError(t, err)
	require.Len(t, todo.Phases, 4)

	assert.Equal(t, change.EffortHard, todo.Effort)
	assert.Equal(t, "(rewrites the run loop)", todo.EffortReason)
	assert.Equal(t, 5, todo.EffortLine)

	first := todo.Phases[0]
	assert.Equal(t, change.EffortEasy, first.Effort)
	assert.Empty(t, first.EffortReason)
	assert.Equal(t, 8, first.EffortLine)

	second := todo.Phases[1]
	assert.Equal(t, "surfaces", second.Group)
	assert.Equal(t, change.EffortMedium, second.Effort)
	assert.Equal(t, "(the API changes)", second.EffortReason)

	third := todo.Phases[2]
	assert.Equal(t, "surfaces", third.Group)
	assert.Equal(t, change.EffortHard, third.Effort)
	assert.Equal(t, "(parser tax)", third.EffortReason)

	assert.Equal(t, change.EffortEasy, todo.PhaseEffort(first))
	assert.Equal(t, change.EffortHard, todo.PhaseEffort(todo.Phases[3]))

	assert.Empty(t, todo.Validate())
}

func TestParseTodoEffortAfterTasksIsProse(t *testing.T) {
	t.Parallel()
	body := "## TODO\n\n### Phase 1: One\n- [ ] task\nEffort: hard (too late)\n- [ ] Docs: none (n/a)\n"

	todo, err := change.ParseTodo(body)
	require.NoError(t, err)
	require.Len(t, todo.Phases, 1)
	assert.Empty(t, todo.Phases[0].Effort)
	assert.Empty(t, todo.Phases[0].EffortReason)
}

func TestParseTodoEffortWithoutLevelIsProse(t *testing.T) {
	t.Parallel()
	body := "## TODO\n\nEffort:\n\n### Phase 1: One\nEffort:\n- [ ] task\n- [ ] Docs: none (n/a)\n"

	todo, err := change.ParseTodo(body)
	require.NoError(t, err)
	require.Len(t, todo.Phases, 1)
	assert.Empty(t, todo.Effort)
	assert.Empty(t, todo.Phases[0].Effort)
}

func TestParseTodoKeepsBadEffortRaw(t *testing.T) {
	t.Parallel()
	body := "## TODO\n\nEffort: extreme (too much)\n\n" +
		"### Phase 1: One\nEffort: EPIC (also too much)\n- [ ] task\n- [ ] Docs: none (n/a)\n"

	todo, err := change.ParseTodo(body)
	require.NoError(t, err)
	assert.Equal(t, change.Effort("extreme"), todo.Effort)
	assert.Equal(t, "(too much)", todo.EffortReason)
	assert.Equal(t, change.Effort("EPIC"), todo.Phases[0].Effort)
	assert.Equal(t, "(also too much)", todo.Phases[0].EffortReason)
}

func TestEffectiveEffort(t *testing.T) {
	t.Parallel()
	meta := change.Meta{Effort: change.EffortEasy}

	assert.Equal(t, change.EffortEasy, change.EffectiveEffort(nil, meta), "a missing design falls back")
	assert.Equal(t, change.EffortEasy, change.EffectiveEffort(&change.Todo{}, meta), "an unrated design falls back")
	assert.Equal(t, change.EffortHard,
		change.EffectiveEffort(&change.Todo{Effort: change.EffortHard}, meta), "the design replaces the proposal")
}

func TestParseTodoRatings(t *testing.T) {
	t.Parallel()
	body := "# Design\n\n## TODO\n\n" +
		"### Phase 1: Low complexity, high risk\n" +
		"Complexity: low (mechanical rename)\n" +
		"Risk: HIGH (public feed contract)\n" +
		"- [ ] task\n" +
		"- [ ] Docs: none (n/a)\n\n" +
		"### Phase 2: Parallel and risk first\n" +
		"Parallel: surfaces\n" +
		"Risk: medium\n" +
		"Complexity: MEDIUM (touches parser)\n" +
		"- [ ] task\n" +
		"- [ ] Docs: none (n/a)\n\n" +
		"### Phase 3: Unrated phase\n" +
		"Parallel: surfaces\n" +
		"- [ ] task\n" +
		"- [ ] Docs: none (n/a)\n"

	todo, err := change.ParseTodo(body)
	require.NoError(t, err)
	require.Len(t, todo.Phases, 3)
	assert.Empty(t, todo.DesignRatingLines)

	p1 := todo.Phases[0]
	assert.Equal(t, change.LevelLow, p1.Complexity)
	assert.Equal(t, "(mechanical rename)", p1.ComplexityReason)
	assert.Equal(t, 6, p1.ComplexityLine)
	assert.Equal(t, change.LevelHigh, p1.Risk)
	assert.Equal(t, "(public feed contract)", p1.RiskReason)
	assert.Equal(t, 7, p1.RiskLine)
	assert.Equal(t, change.Ratings{Complexity: change.LevelLow, Risk: change.LevelHigh}, p1.Ratings())

	p2 := todo.Phases[1]
	assert.Equal(t, "surfaces", p2.Group)
	assert.Equal(t, change.LevelMedium, p2.Complexity)
	assert.Equal(t, "(touches parser)", p2.ComplexityReason)
	assert.Equal(t, change.LevelMedium, p2.Risk)
	assert.Empty(t, p2.RiskReason)

	p3 := todo.Phases[2]
	assert.Empty(t, p3.Complexity)
	assert.Empty(t, p3.Risk)
	assert.Equal(t, change.Ratings{}, p3.Ratings(), "unrated phases do not inherit")

	assert.Equal(t, change.Ratings{
		Complexity: change.LevelMedium,
		Risk:       change.LevelHigh,
	}, todo.MaxRatings())
}

func TestParseTodoRatingsEdgeCases(t *testing.T) {
	t.Parallel()
	body := "## TODO\n\n" +
		"Complexity: high (design-level not allowed)\n" +
		"Risk: medium (also design-level)\n\n" +
		"### Phase 1: One\n" +
		"Complexity:\n" +
		"Risk:\n" +
		"- [ ] task\n" +
		"Complexity: high (after task is prose)\n" +
		"Risk: high (after task is prose)\n" +
		"- [ ] Docs: none (n/a)\n\n" +
		"### Phase 2: Bad raw\n" +
		"Complexity: extreme (too much)\n" +
		"Risk: EPIC (also too much)\n" +
		"- [ ] task\n" +
		"- [ ] Docs: none (n/a)\n"

	todo, err := change.ParseTodo(body)
	require.NoError(t, err)
	assert.Equal(t, []int{3, 4}, todo.DesignRatingLines)

	assert.Empty(t, todo.Phases[0].Complexity)
	assert.Empty(t, todo.Phases[0].Risk)

	assert.Equal(t, change.Level("extreme"), todo.Phases[1].Complexity)
	assert.Equal(t, "(too much)", todo.Phases[1].ComplexityReason)
	assert.Equal(t, change.Level("EPIC"), todo.Phases[1].Risk)
	assert.Equal(t, "(also too much)", todo.Phases[1].RiskReason)
}

func TestEffectiveRatings(t *testing.T) {
	t.Parallel()
	meta := change.Meta{Complexity: change.LevelLow, Risk: change.LevelMedium}

	assert.Equal(t, change.Ratings{Complexity: change.LevelLow, Risk: change.LevelMedium},
		change.EffectiveRatings(nil, meta), "missing design falls back to proposal")
	assert.Equal(t, change.Ratings{Complexity: change.LevelLow, Risk: change.LevelMedium},
		change.EffectiveRatings(&change.Todo{}, meta), "unrated design falls back to proposal")

	partial := &change.Todo{
		Phases: []change.Phase{
			{Complexity: change.LevelHigh},
		},
	}
	assert.Equal(t, change.Ratings{Complexity: change.LevelHigh, Risk: change.LevelMedium},
		change.EffectiveRatings(partial, meta), "falls back per axis only when no phase rated that axis")

	both := &change.Todo{
		Phases: []change.Phase{
			{Complexity: change.LevelMedium, Risk: change.LevelLow},
			{Complexity: change.LevelLow, Risk: change.LevelHigh},
		},
	}
	assert.Equal(t, change.Ratings{Complexity: change.LevelMedium, Risk: change.LevelHigh},
		change.EffectiveRatings(both, meta), "picks max per axis across phases")
}

func TestTodoGroups(t *testing.T) {
	t.Parallel()
	body := "## TODO\n\n" +
		"### Phase 1: One\nParallel: alpha\n- [ ] task\n- [ ] Docs: none (n/a)\n\n" +
		"### Phase 2: Two\nParallel: alpha\n- [ ] task\n- [ ] Docs: none (n/a)\n\n" +
		"### Phase 3: Three\nParallel: beta\n- [ ] task\n- [ ] Docs: none (n/a)\n\n" +
		"### Phase 4: Four\nParallel: beta\n- [ ] task\n- [ ] Docs: none (n/a)\n"

	todo, err := change.ParseTodo(body)
	require.NoError(t, err)
	groups := todo.Groups()
	require.Len(t, groups, 2)
	assert.Equal(t, "alpha", groups[0].Name)
	assert.Equal(t, 1, groups[0].Phases[0].Number)
	assert.Equal(t, 2, groups[0].Phases[1].Number)
	assert.Equal(t, "beta", groups[1].Name)
	assert.Equal(t, 3, groups[1].Phases[0].Number)
	assert.Equal(t, 4, groups[1].Phases[1].Number)
	assert.Empty(t, todo.Validate())
}

func TestTodoValidateParallelGroups(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		body     string
		contains string
	}{
		{
			name: "one phase group",
			body: "## TODO\n\n### Phase 1: One\nParallel: alpha\n- [ ] task\n- [ ] Docs: none (n/a)\n\n" +
				"### Phase 2: Two\n- [ ] task\n- [ ] Docs: none (n/a)\n",
			contains: "needs at least two phases",
		},
		{
			name: "split group",
			body: "## TODO\n\n### Phase 1: One\nParallel: alpha\n- [ ] task\n- [ ] Docs: none (n/a)\n\n" +
				"### Phase 2: Two\n- [ ] task\n- [ ] Docs: none (n/a)\n\n" +
				"### Phase 3: Three\nParallel: alpha\n- [ ] task\n- [ ] Docs: none (n/a)\n",
			contains: "not next to each other",
		},
		{
			name: "reused group name",
			body: "## TODO\n\n### Phase 1: One\nParallel: alpha\n- [ ] task\n- [ ] Docs: none (n/a)\n\n" +
				"### Phase 2: Two\nParallel: alpha\n- [ ] task\n- [ ] Docs: none (n/a)\n\n" +
				"### Phase 3: Three\n- [ ] task\n- [ ] Docs: none (n/a)\n\n" +
				"### Phase 4: Four\nParallel: alpha\n- [ ] task\n- [ ] Docs: none (n/a)\n\n" +
				"### Phase 5: Five\nParallel: alpha\n- [ ] task\n- [ ] Docs: none (n/a)\n",
			contains: "not next to each other",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			todo, err := change.ParseTodo(tt.body)
			require.NoError(t, err)
			problems := todo.Validate()
			require.Len(t, problems, 1, "one mistake reports one problem")
			assert.Contains(t, problems[0], tt.contains)
		})
	}
}

func TestTodoValidateParallelGroupsAreOptional(t *testing.T) {
	t.Parallel()
	body := "## TODO\n\n### Phase 1: One\n- [ ] task\n- [ ] Docs: none (n/a)\n\n" +
		"### Phase 2: Two\n- [ ] task\n- [ ] Docs: none (n/a)\n"

	todo, err := change.ParseTodo(body)
	require.NoError(t, err)
	assert.Empty(t, todo.Groups())
	assert.Empty(t, todo.Validate())
}

func TestSetTaskDoneOnWrappedTask(t *testing.T) {
	t.Parallel()
	body := "## TODO\n\n### Phase 1: One\n" +
		"- [ ] Add the rate limit middleware that counts each request\n" +
		"      by key and rejects the burst\n" +
		"- [ ] Docs: none (n/a)\n"
	text := "Add the rate limit middleware that counts each request by key and rejects the burst"

	updated, found, err := change.SetTaskDone(body, 1, text, true)
	require.NoError(t, err)
	require.True(t, found)
	assert.Contains(t, updated,
		"- [x] Add the rate limit middleware that counts each request\n      by key and rejects the burst")

	todo, err := change.ParseTodo(updated)
	require.NoError(t, err)
	assert.True(t, todo.Phases[0].Tasks[0].Done)

	reverted, found, err := change.SetTaskDone(updated, 1, text, false)
	require.NoError(t, err)
	require.True(t, found)
	assert.Contains(t, reverted, "- [ ] Add the rate limit middleware that counts each request")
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

func TestTodoValidateDocsTaskIsOptional(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
	}{
		{
			name: "phase with a docs task",
			body: "## TODO\n\n### Phase 1: One\n- [ ] task\n- [ ] Docs: update docs/reference/api.md\n",
		},
		{
			name: "phase without a docs task",
			body: "## TODO\n\n### Phase 1: One\n- [ ] task\n",
		},
		{
			name: "mixed phases",
			body: "## TODO\n\n### Phase 1: One\n- [ ] task\n\n" +
				"### Phase 2: Two\n- [ ] task\n- [ ] Docs: none (internal only)\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			todo, err := change.ParseTodo(tt.body)
			require.NoError(t, err)
			assert.Empty(t, todo.Validate())
		})
	}
}

func TestTaskIsDocsNone(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		text string
		want bool
	}{
		{name: "none with reason", text: "Docs: none (internal only)", want: true},
		{name: "none without reason", text: "Docs: none", want: false},
		{name: "docs update", text: "Docs: update docs/reference/api.md", want: false},
		{name: "wrapped none", text: "Docs: none (the parser joined this task\nacross lines)", want: true},
		{name: "case insensitive", text: "docs: NONE (n/a)", want: true},
		{name: "leading space", text: "  Docs: none (n/a)  ", want: true},
		{name: "not a docs task", text: "Add the limit middleware", want: false},
		{name: "empty", text: "", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			task := change.Task{Text: tt.text}
			assert.Equal(t, tt.want, task.IsDocsNone())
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
