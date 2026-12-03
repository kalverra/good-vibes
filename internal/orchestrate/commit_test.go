package orchestrate_test

import (
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/closing"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/provenance"
)

// checkpointRun is a run with two phases and three tasks.
func checkpointRun() *orchestrate.Run {
	return &orchestrate.Run{
		Slug: "rate-limit-api",
		Checkpoints: []orchestrate.Checkpoint{
			{Name: "task-1", Phase: 1, PhaseName: "Storage", Task: 1, Tree: "t1", Message: "Add the table"},
			{Name: "task-2", Phase: 1, PhaseName: "Storage", Task: 2, Tree: "t2", Message: "Add the index"},
			{Name: "task-3", Phase: 2, PhaseName: "API", Task: 3, Tree: "t3", Message: "Add the handler"},
		},
	}
}

func TestCommitPlansPerTask(t *testing.T) {
	t.Parallel()
	plans, err := orchestrate.CommitPlans(checkpointRun(), orchestrate.PerTask, nil)
	require.NoError(t, err)
	require.Len(t, plans, 3)

	assert.Equal(t, []string{"t1", "t2", "t3"}, []string{plans[0].Tree, plans[1].Tree, plans[2].Tree})
	assert.Contains(t, plans[0].Message, "Add the table")
	assert.Contains(t, plans[0].Message, "Change: rate-limit-api")
	assert.Contains(t, plans[0].Message, "Phase: 1 (Storage)")
	assert.Contains(t, plans[0].Message, "Task: 1 (Add the table)")
	assert.NotContains(t, plans[0].Message, "ADR:")
	assert.NotContains(t, plans[0].Message, "Ticket:")
}

func TestCommitPlansPerPhase(t *testing.T) {
	t.Parallel()
	plans, err := orchestrate.CommitPlans(checkpointRun(), orchestrate.PerPhase, nil)
	require.NoError(t, err)
	require.Len(t, plans, 2)

	assert.Equal(t, "t2", plans[0].Tree, "a phase uses its last checkpoint tree")
	assert.Equal(t, "t3", plans[1].Tree)
	assert.Equal(t, "Storage", strings.Split(plans[0].Message, "\n")[0])
	assert.Contains(t, plans[0].Message, "- Add the table")
	assert.Contains(t, plans[0].Message, "- Add the index")
	assert.Contains(t, plans[0].Message, "Phase: 1 (Storage)")
	assert.Contains(t, plans[0].Message, "Task: 1 (Add the table)\nTask: 2 (Add the index)")
	assert.Equal(t, "API", strings.Split(plans[1].Message, "\n")[0])
	assert.Contains(t, plans[1].Message, "- Add the handler")
	assert.Contains(t, plans[1].Message, "Phase: 2 (API)")
	assert.Contains(t, plans[1].Message, "Task: 3 (Add the handler)")
}

func TestCommitPlansTaskTrailers(t *testing.T) {
	t.Parallel()
	long := "Rewrite `internal/orchestrate/commit.go` so every task commit records the task text that produced it and stays readable in logs."
	run := &orchestrate.Run{
		Slug: "commit-provenance",
		Checkpoints: []orchestrate.Checkpoint{
			{Name: "task-1", Phase: 1, PhaseName: "Formatter", Task: 1, Tree: "t1", Message: long},
			{
				Name: "task-2", Phase: 1, PhaseName: "Formatter", Task: 2, Tree: "t2",
				Message: "Add the table. Then relax the schema.",
			},
			{Name: "task-3", Phase: 1, PhaseName: "Formatter", Task: 0, Tree: "t3", Message: "Legacy task"},
		},
	}

	taskPlans, err := orchestrate.CommitPlans(run, orchestrate.PerTask, nil)
	require.NoError(t, err)
	require.Len(t, taskPlans, 3)

	first := provenance.Parse(taskPlans[0].Message).Tasks
	require.Len(t, first, 1)
	assert.Equal(t, 1, first[0].Number)
	assert.NotContains(t, first[0].Text, "`")
	assert.LessOrEqual(t, utf8.RuneCountInString(first[0].Text), 60)
	assert.True(t, strings.HasSuffix(first[0].Text, "..."))

	second := provenance.Parse(taskPlans[1].Message).Tasks
	require.Len(t, second, 1)
	assert.Equal(t, provenance.Task{Number: 2, Text: "Add the table"}, second[0])

	assert.Empty(t, provenance.Parse(taskPlans[2].Message).Tasks,
		"a checkpoint without a task number writes no Task trailer")

	phasePlans, err := orchestrate.CommitPlans(run, orchestrate.PerPhase, nil)
	require.NoError(t, err)
	require.Len(t, phasePlans, 1)
	assert.Equal(t,
		[]provenance.Task{first[0], second[0]},
		provenance.Parse(phasePlans[0].Message).Tasks,
	)

	squashPlans, err := orchestrate.CommitPlans(run, orchestrate.PerSquash, nil)
	require.NoError(t, err)
	require.Len(t, squashPlans, 1)
	assert.Equal(t,
		[]provenance.Task{first[0], second[0]},
		provenance.Parse(squashPlans[0].Message).Tasks,
	)
}

// finalCheckpointRun adds the final gate's checkpoint to the sample run.
func finalCheckpointRun() *orchestrate.Run {
	run := checkpointRun()
	run.Checkpoints = append(run.Checkpoints, orchestrate.Checkpoint{
		Name: "final", Phase: 2, PhaseName: "API", Final: true,
		Tree: "tf", Message: "Final gate fixes",
	})
	return run
}

func TestCommitPlansFinalCheckpointPerTask(t *testing.T) {
	t.Parallel()
	plans, err := orchestrate.CommitPlans(finalCheckpointRun(), orchestrate.PerTask, nil)
	require.NoError(t, err)
	require.Len(t, plans, 4)

	last := plans[len(plans)-1]
	assert.Equal(t, "tf", last.Tree)
	assert.Contains(t, last.Message, "Address final gate findings for rate-limit-api")
	assert.Contains(t, last.Message, "Change: rate-limit-api")
	assert.NotContains(t, last.Message, "Phase:",
		"the final gate is not a phase task")
	assert.NotContains(t, last.Message, "Task:")
}

func TestCommitPlansFinalCheckpointPerPhase(t *testing.T) {
	t.Parallel()
	plans, err := orchestrate.CommitPlans(finalCheckpointRun(), orchestrate.PerPhase, nil)
	require.NoError(t, err)
	require.Len(t, plans, 3)

	phase := plans[1]
	assert.Equal(t, "t3", phase.Tree)
	assert.Equal(t, "API", strings.Split(phase.Message, "\n")[0])
	assert.Contains(t, phase.Message, "Phase: 2 (API)")
	assert.NotContains(t, phase.Message, "Address final gate findings")

	last := plans[2]
	assert.Equal(t, "tf", last.Tree)
	assert.Contains(t, last.Message, "Address final gate findings for rate-limit-api")
	assert.NotContains(t, last.Message, "Phase:")
	assert.NotContains(t, last.Message, "Task:")
}

func TestCommitPlansFinalCheckpointSquash(t *testing.T) {
	t.Parallel()
	plans, err := orchestrate.CommitPlans(finalCheckpointRun(), orchestrate.PerSquash, nil)
	require.NoError(t, err)
	require.Len(t, plans, 1)

	assert.Equal(t, "tf", plans[0].Tree)
	assert.Contains(t, plans[0].Message, "Address final gate findings for rate-limit-api")
	assert.NotContains(t, plans[0].Message, "\nPhase:")
}

func TestCommitPlansSquash(t *testing.T) {
	t.Parallel()
	plans, err := orchestrate.CommitPlans(checkpointRun(), orchestrate.PerSquash, nil)
	require.NoError(t, err)
	require.Len(t, plans, 1)

	assert.Equal(t, "t3", plans[0].Tree)
	assert.Contains(t, plans[0].Message, "Complete rate-limit-api")
	assert.Contains(t, plans[0].Message, "Phase 1: Storage")
	assert.Contains(t, plans[0].Message, "Phase 2: API")
	assert.Contains(
		t,
		plans[0].Message,
		"Task: 1 (Add the table)\nTask: 2 (Add the index)\nTask: 3 (Add the handler)",
	)
	assert.NotContains(t, plans[0].Message, "\nPhase:")
}

func TestCommitPlansErrors(t *testing.T) {
	t.Parallel()
	_, err := orchestrate.CommitPlans(nil, orchestrate.PerTask, nil)
	require.Error(t, err)

	_, err = orchestrate.CommitPlans(&orchestrate.Run{Slug: "x"}, orchestrate.PerTask, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no checkpoints")

	_, err = orchestrate.CommitPlans(checkpointRun(), "weekly", nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown commit grouping")

	outOfOrder := checkpointRun()
	outOfOrder.Checkpoints[2].Phase = 0
	_, err = orchestrate.CommitPlans(outOfOrder, orchestrate.PerPhase, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "out of order")
}

func TestCommitPlansSubjectNormalizationAndWrapping(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name        string
		subject     string
		body        string
		wantSubject string
	}{
		{
			name:        "strips backticks trailing period and capitalizes",
			subject:     "  add `RateLimiter` to `internal/api`.\n",
			wantSubject: "Add RateLimiter to internal/api",
		},
		{
			name:        "preserves conventional commits prefix",
			subject:     "feat(api): add token bucket limiter;",
			wantSubject: "feat(api): add token bucket limiter",
		},
		{
			name:        "normalizes type case and keeps description case",
			subject:     "Feat(api): Add token bucket limiter.",
			wantSubject: "feat(api): Add token bucket limiter",
		},
		{
			name:        "keeps a breaking marker",
			subject:     "fix(api)!: drop the legacy endpoint",
			wantSubject: "fix(api)!: drop the legacy endpoint",
		},
		{
			name:        "unknown prefix is capitalized prose",
			subject:     "wip: add token bucket limiter",
			wantSubject: "Wip: add token bucket limiter",
		},
		{
			name:        "truncates long subject at word boundary <= 72 runes",
			subject:     "Implement per-key sliding window rate limiting across all authenticated HTTP endpoints in the gateway",
			wantSubject: "Implement per-key sliding window rate limiting across all...",
		},
		{
			name:        "hard-cuts single unbroken token exceeding 72 runes",
			subject:     strings.Repeat("a", 80),
			wantSubject: "A" + strings.Repeat("a", 68) + "...",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			run := &orchestrate.Run{
				Slug:    "rate-limit-api",
				ADRPath: "docs/decisions/rate-limit-api.md",
				Tickets: []string{"ENG-42", "ENG-42", "OPS-7"},
				Checkpoints: []orchestrate.Checkpoint{{
					Name:          "task-1",
					Phase:         1,
					PhaseName:     "Phase 1: Phase 1: Storage",
					Task:          1,
					Tree:          "t1",
					Message:       "fallback",
					CommitSubject: tc.subject,
					CommitBody:    tc.body,
				}},
			}
			plans, err := orchestrate.CommitPlans(run, orchestrate.PerTask, nil)
			require.NoError(t, err)
			require.Len(t, plans, 1)

			lines := strings.Split(plans[0].Message, "\n")
			assert.Equal(t, tc.wantSubject, lines[0])
			assert.LessOrEqual(t, utf8.RuneCountInString(lines[0]), 72)
			assert.Contains(t, plans[0].Message, "Change: rate-limit-api\n")
			assert.Contains(t, plans[0].Message, "ADR: docs/decisions/rate-limit-api.md\n")
			assert.Contains(t, plans[0].Message, "Phase: 1 (Storage)\n")
			assert.NotContains(t, plans[0].Message, "Phase 1: Phase 1:")
			assert.Equal(t, 1, strings.Count(plans[0].Message, "Ticket: ENG-42\n"))
			assert.Equal(t, 1, strings.Count(plans[0].Message, "Ticket: OPS-7\n"))
		})
	}
}

func TestCommitPlansTypedSubjectCapsDescription(t *testing.T) {
	t.Parallel()
	run := &orchestrate.Run{
		Slug: "rate-limit-api",
		Checkpoints: []orchestrate.Checkpoint{{
			Name:      "task-1",
			Phase:     1,
			PhaseName: "Storage",
			Task:      1,
			Tree:      "t1",
			Message:   "fallback",
			CommitSubject: "feat(api)!: add a per-key sliding window rate limiter " +
				"to every authenticated gateway endpoint in the service",
		}},
	}
	plans, err := orchestrate.CommitPlans(run, orchestrate.PerTask, nil)
	require.NoError(t, err)
	require.Len(t, plans, 1)

	subject, _, _ := strings.Cut(plans[0].Message, "\n")
	assert.True(t, strings.HasPrefix(subject, "feat(api)!: "), subject)
	assert.Equal(t, 1, strings.Count(subject, "feat(api)!:"))
	assert.True(t, strings.HasSuffix(subject, "..."), subject)
	assert.LessOrEqual(t, utf8.RuneCountInString(subject), 72)
	assert.Greater(t, utf8.RuneCountInString(subject), len("feat(api)!: ..."))
}

func TestCommitPlansTaskTypeFromPaths(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		subject string
		paths   []string
		err     error
		want    string
	}{
		{
			name:    "untyped note typed by its test diff",
			subject: "Add the table",
			paths:   []string{"internal/store/table_test.go"},
			want:    "test: Add the table",
		},
		{
			name:    "path wins over the note's type",
			subject: "feat(api): add token bucket limiter",
			paths:   []string{"docs/guide/rate-limits.md"},
			want:    "docs(api): add token bucket limiter",
		},
		{
			name:    "revert keeps the note's type",
			subject: "revert: undo the cache removal",
			paths:   []string{"docs/guide/rate-limits.md"},
			want:    "revert: undo the cache removal",
		},
		{
			name:    "mixed paths leave the note's type",
			subject: "fix(api): handle the empty bucket",
			paths:   []string{"internal/api/bucket.go", "README.md"},
			want:    "fix(api): handle the empty bucket",
		},
		{
			name:    "a diff error leaves the note's type",
			subject: "fix(api): handle the empty bucket",
			err:     assert.AnError,
			want:    "fix(api): handle the empty bucket",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			run := &orchestrate.Run{
				Slug: "rate-limit-api",
				Base: "base",
				Checkpoints: []orchestrate.Checkpoint{{
					Name:          "task-1",
					Phase:         1,
					PhaseName:     "Storage",
					Task:          1,
					Tree:          "t1",
					Message:       "fallback",
					CommitSubject: tc.subject,
				}},
			}
			plans, err := orchestrate.CommitPlans(run, orchestrate.PerTask, func(from, to string) ([]string, error) {
				assert.Equal(t, "base", from)
				assert.Equal(t, "t1", to)
				return tc.paths, tc.err
			})
			require.NoError(t, err)
			require.Len(t, plans, 1)
			assert.Equal(t, tc.want, strings.Split(plans[0].Message, "\n")[0])
		})
	}
}

func TestCommitPlansPathsChainFromThePreviousCheckpoint(t *testing.T) {
	t.Parallel()
	run := checkpointRun()
	run.Base = "base"
	var calls [][2]string
	_, err := orchestrate.CommitPlans(run, orchestrate.PerTask, func(from, to string) ([]string, error) {
		calls = append(calls, [2]string{from, to})
		return nil, nil
	})
	require.NoError(t, err)
	assert.Equal(t, [][2]string{{"base", "t1"}, {"t1", "t2"}, {"t2", "t3"}}, calls)
}

func TestCommitPlansOneDiffErrorLeavesThatCommitUntyped(t *testing.T) {
	t.Parallel()
	run := checkpointRun()
	run.Base = "base"
	run.Checkpoints[0].CommitSubject = "Add the table"
	run.Checkpoints[1].CommitSubject = "Add the index"
	run.Checkpoints[2].CommitSubject = "Add the handler"

	plans, err := orchestrate.CommitPlans(run, orchestrate.PerTask, func(_, to string) ([]string, error) {
		if to == "t2" {
			return nil, assert.AnError
		}
		return []string{"docs/guide.md"}, nil
	})
	require.NoError(t, err)
	require.Len(t, plans, 3)
	assert.Equal(t, "docs: Add the table", strings.Split(plans[0].Message, "\n")[0])
	assert.Equal(t, "Add the index", strings.Split(plans[1].Message, "\n")[0])
	assert.Equal(t, "docs: Add the handler", strings.Split(plans[2].Message, "\n")[0])
}

func TestCommitPlansCloseAndFinalTypeFromPaths(t *testing.T) {
	t.Parallel()
	run := finalCheckpointRun()
	run.Base = "base"
	run.Checkpoints = append(run.Checkpoints, orchestrate.Checkpoint{
		Name:          "close",
		Phase:         2,
		Close:         true,
		Tree:          "tc",
		Message:       "Close the change",
		CommitSubject: "docs: close rate-limit-api into ADR",
	})

	paths := map[string][]string{
		"t1": {"internal/api/handler_test.go"},
		"tf": {"internal/orchestrate/final_test.go"},
		"tc": {"docs/decisions/rate-limit-api.md", "changes/rate-limit-api/closeout.md"},
	}
	changed := func(_, to string) ([]string, error) {
		return paths[to], nil
	}

	taskPlans, err := orchestrate.CommitPlans(run, orchestrate.PerTask, changed)
	require.NoError(t, err)
	require.Len(t, taskPlans, 5)
	assert.Equal(t, "test: Add the table", strings.Split(taskPlans[0].Message, "\n")[0])
	assert.Equal(
		t,
		"test: Address final gate findings for rate-limit-api",
		strings.Split(taskPlans[3].Message, "\n")[0],
	)
	assert.Equal(t, "docs: close rate-limit-api into ADR", strings.Split(taskPlans[4].Message, "\n")[0])

	phasePlans, err := orchestrate.CommitPlans(run, orchestrate.PerPhase, changed)
	require.NoError(t, err)
	require.Len(t, phasePlans, 4)
	assert.Equal(t, "API", strings.Split(phasePlans[1].Message, "\n")[0])
	assert.Equal(
		t,
		"test: Address final gate findings for rate-limit-api",
		strings.Split(phasePlans[2].Message, "\n")[0],
	)
	assert.Equal(t, "docs: close rate-limit-api into ADR", strings.Split(phasePlans[3].Message, "\n")[0])
}

func TestCommitPlansFinalAndCloseNoteTypeWithoutPathType(t *testing.T) {
	t.Parallel()
	run := finalCheckpointRun()
	run.Base = "base"
	run.Checkpoints[3].CommitSubject = "fix: correct the final migration"
	run.Checkpoints = append(run.Checkpoints, orchestrate.Checkpoint{
		Name:          "close",
		Phase:         2,
		Close:         true,
		Tree:          "tc",
		Message:       "Close the change",
		CommitSubject: "chore: archive the change",
	})

	plans, err := orchestrate.CommitPlans(run, orchestrate.PerTask, func(_, _ string) ([]string, error) {
		return []string{"internal/api/handler.go"}, nil
	})
	require.NoError(t, err)
	require.Len(t, plans, 5)
	assert.Equal(t, "fix: correct the final migration", strings.Split(plans[3].Message, "\n")[0])
	assert.Equal(t, "chore: archive the change", strings.Split(plans[4].Message, "\n")[0])
}

func TestCommitPlansPhaseAggregatesTypes(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		subjects []string
		bodies   []string
		paths    map[string][]string
		want     string
	}{
		{
			name:     "most significant type and shared scope",
			subjects: []string{"docs(storage): document the table", "feat(storage): add the counters table"},
			want:     "feat(storage): Storage",
		},
		{
			name:     "mixed scopes are dropped",
			subjects: []string{"fix(storage): correct the index", "feat(api): add the counters table"},
			want:     "feat: Storage",
		},
		{
			name:     "one untyped task leaves the phase untyped",
			subjects: []string{"feat(storage): add the counters table", "Add the index"},
			want:     "Storage",
		},
		{
			name:     "a breaking constituent marks the phase",
			subjects: []string{"feat(storage): add the counters table", "fix(storage): correct the index"},
			bodies:   []string{"", "BREAKING CHANGE: the old table is gone."},
			want:     "feat(storage)!: Storage",
		},
		{
			name:     "path types feed the aggregate",
			subjects: []string{"Add the table", "Add the index"},
			paths: map[string][]string{
				"t1": {"internal/store/table_test.go"},
				"t2": {"internal/store/index_test.go"},
			},
			want: "test: Storage",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			run := &orchestrate.Run{Slug: "rate-limit-api", Base: "base"}
			for i, subject := range tc.subjects {
				body := ""
				if i < len(tc.bodies) {
					body = tc.bodies[i]
				}
				run.Checkpoints = append(run.Checkpoints, orchestrate.Checkpoint{
					Name:          "task-" + strconv.Itoa(i+1),
					Phase:         1,
					PhaseName:     "Storage",
					Task:          i + 1,
					Tree:          "t" + strconv.Itoa(i+1),
					Message:       "fallback",
					CommitSubject: subject,
					CommitBody:    body,
				})
			}
			var changed orchestrate.ChangedPaths
			if tc.paths != nil {
				changed = func(_, to string) ([]string, error) {
					return tc.paths[to], nil
				}
			}
			plans, err := orchestrate.CommitPlans(run, orchestrate.PerPhase, changed)
			require.NoError(t, err)
			require.Len(t, plans, 1)
			assert.Equal(t, tc.want, strings.Split(plans[0].Message, "\n")[0])
		})
	}
}

func TestCommitPlansSquashAggregatesTasksAndFinalButNotClose(t *testing.T) {
	t.Parallel()
	t.Run("tasks and final aggregate", func(t *testing.T) {
		t.Parallel()
		run := &orchestrate.Run{
			Slug:  "rate-limit-api",
			Title: "add rate limiting to the public API",
			Checkpoints: []orchestrate.Checkpoint{
				{
					Name: "task-1", Phase: 1, PhaseName: "Storage", Task: 1, Tree: "t1",
					Message: "Add the table", CommitSubject: "docs(storage): document the table",
				},
				{
					Name: "final", Phase: 1, PhaseName: "Storage", Final: true, Tree: "tf",
					Message: "Final gate fixes", CommitSubject: "feat(storage): add the limiter",
				},
				{
					Name: "close", Phase: 1, PhaseName: "Storage", Close: true, Tree: "tc",
					Message: "Close the change", CommitSubject: "chore: archive the change",
				},
			},
		}
		plans, err := orchestrate.CommitPlans(run, orchestrate.PerSquash, nil)
		require.NoError(t, err)
		require.Len(t, plans, 1)
		assert.Equal(t, "feat(storage): Add rate limiting to the public API", strings.Split(plans[0].Message, "\n")[0])
	})

	t.Run("close does not raise the aggregate", func(t *testing.T) {
		t.Parallel()
		run := &orchestrate.Run{
			Slug:  "rate-limit-api",
			Title: "write the decision record",
			Checkpoints: []orchestrate.Checkpoint{
				{
					Name: "task-1", Phase: 1, PhaseName: "Docs", Task: 1, Tree: "t1",
					Message: "Write the doc", CommitSubject: "docs: write the decision record",
				},
				{
					Name: "close", Phase: 1, PhaseName: "Docs", Close: true, Tree: "tc",
					Message: "Close the change", CommitSubject: "feat: archive the change",
				},
			},
		}
		plans, err := orchestrate.CommitPlans(run, orchestrate.PerSquash, nil)
		require.NoError(t, err)
		require.Len(t, plans, 1)
		assert.Equal(t, "docs: Write the decision record", strings.Split(plans[0].Message, "\n")[0])
	})

	t.Run("one untyped task leaves the squash untyped", func(t *testing.T) {
		t.Parallel()
		run := &orchestrate.Run{
			Slug:  "rate-limit-api",
			Title: "add rate limiting to the public API",
			Checkpoints: []orchestrate.Checkpoint{
				{
					Name: "task-1", Phase: 1, PhaseName: "Storage", Task: 1, Tree: "t1",
					Message: "Add the table", CommitSubject: "feat(storage): add the table",
				},
				{
					Name: "task-2", Phase: 1, PhaseName: "Storage", Task: 2, Tree: "t2",
					Message: "Add the index", CommitSubject: "Add the index",
				},
			},
		}
		plans, err := orchestrate.CommitPlans(run, orchestrate.PerSquash, nil)
		require.NoError(t, err)
		require.Len(t, plans, 1)
		assert.Equal(t, "Add rate limiting to the public API", strings.Split(plans[0].Message, "\n")[0])
	})
}

func TestRunHeader(t *testing.T) {
	t.Parallel()

	t.Run("aggregates typed tasks and final but not close", func(t *testing.T) {
		t.Parallel()
		run := &orchestrate.Run{
			Slug: "rate-limit-api",
			Checkpoints: []orchestrate.Checkpoint{
				{Name: "task-1", Task: 1, CommitSubject: "docs(storage): document the table"},
				{Name: "final", Final: true, CommitSubject: "feat(storage): add the limiter"},
				{Name: "close", Close: true, CommitSubject: "chore: archive the change"},
			},
		}
		got := orchestrate.RunHeader(run, nil)
		assert.Equal(t, orchestrate.Header{
			Type:  orchestrate.CommitFeat,
			Scope: "storage",
		}, got)
	})

	t.Run("one untyped constituent leaves the header empty", func(t *testing.T) {
		t.Parallel()
		run := &orchestrate.Run{
			Slug: "rate-limit-api",
			Checkpoints: []orchestrate.Checkpoint{
				{Name: "task-1", Task: 1, CommitSubject: "feat(storage): add the table"},
				{Name: "task-2", Task: 2, CommitSubject: "Add the index"},
			},
		}
		assert.Equal(t, orchestrate.Header{}, orchestrate.RunHeader(run, nil))
	})

	t.Run("path types feed the aggregate", func(t *testing.T) {
		t.Parallel()
		run := &orchestrate.Run{
			Slug: "rate-limit-api",
			Base: "base",
			Checkpoints: []orchestrate.Checkpoint{
				{Name: "task-1", Task: 1, Tree: "t1", CommitSubject: "Add the docs"},
			},
		}
		changed := func(_, to string) ([]string, error) {
			if to == "t1" {
				return []string{"docs/guide.md"}, nil
			}
			return nil, nil
		}
		got := orchestrate.RunHeader(run, changed)
		assert.Equal(t, orchestrate.CommitDocs, got.Type)
	})

	t.Run("a breaking footer marks the header", func(t *testing.T) {
		t.Parallel()
		run := &orchestrate.Run{
			Slug: "rate-limit-api",
			Checkpoints: []orchestrate.Checkpoint{{
				Name: "task-1", Task: 1, CommitSubject: "feat: add the limiter",
				CommitBody: "BREAKING CHANGE: the old endpoint is gone.",
			}},
		}
		got := orchestrate.RunHeader(run, nil)
		assert.True(t, got.Breaking)
		assert.Equal(t, orchestrate.CommitFeat, got.Type)
	})

	t.Run("nil or empty run has no header", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, orchestrate.Header{}, orchestrate.RunHeader(nil, nil))
		assert.Equal(t, orchestrate.Header{}, orchestrate.RunHeader(&orchestrate.Run{}, nil))
	})
}

func TestCommitPlansCloseDefaultIsDocs(t *testing.T) {
	t.Parallel()
	run := &orchestrate.Run{
		Slug: "rate-limit-api",
		Checkpoints: []orchestrate.Checkpoint{{
			Name:    "close",
			Phase:   1,
			Close:   true,
			Tree:    "tc",
			Message: "Close the change",
		}},
	}
	plans, err := orchestrate.CommitPlans(run, orchestrate.PerTask, nil)
	require.NoError(t, err)
	require.Len(t, plans, 1)
	assert.Equal(t, "docs: close rate-limit-api into ADR", strings.Split(plans[0].Message, "\n")[0])
}

func TestCommitPlansCloseKeepsDocsWhenPathsDoNotClassify(t *testing.T) {
	t.Parallel()
	run := &orchestrate.Run{
		Slug: "rate-limit-api",
		Checkpoints: []orchestrate.Checkpoint{{
			Name:          "close",
			Phase:         1,
			Close:         true,
			Tree:          "tc",
			Message:       "Close the change",
			CommitSubject: "docs: close rate-limit-api into ADR",
		}},
	}
	plans, err := orchestrate.CommitPlans(run, orchestrate.PerTask, func(_, _ string) ([]string, error) {
		return []string{"internal/api/handler.go"}, nil
	})
	require.NoError(t, err)
	require.Len(t, plans, 1)
	assert.Equal(
		t,
		"docs: close rate-limit-api into ADR",
		strings.Split(plans[0].Message, "\n")[0],
		"a close diff outside the class table keeps the note's docs type",
	)
}

func TestCommitPlansBreakingChangeFooter(t *testing.T) {
	t.Parallel()
	run := &orchestrate.Run{
		Slug:    "rate-limit-api",
		ADRPath: "docs/decisions/rate-limit-api.md",
		Checkpoints: []orchestrate.Checkpoint{{
			Name:          "task-1",
			Phase:         1,
			PhaseName:     "API",
			Task:          1,
			Tree:          "t1",
			Message:       "Drop the legacy endpoint",
			CommitSubject: "feat(api): drop the legacy batch endpoint",
			CommitBody: "The old endpoint accepted unbounded batches.\n\n" +
				"BREAKING CHANGE: /v1/batch is gone; callers must use /v2/batch.\n\n" +
				"Clients should migrate before the next release.",
		}},
	}
	plans, err := orchestrate.CommitPlans(run, orchestrate.PerTask, nil)
	require.NoError(t, err)
	require.Len(t, plans, 1)
	msg := plans[0].Message

	assert.Equal(t, "feat(api)!: drop the legacy batch endpoint", strings.Split(msg, "\n")[0])
	assert.Contains(t, msg, "The old endpoint accepted unbounded batches.")
	assert.Contains(t, msg, "Clients should migrate before the next release.")
	assert.Contains(
		t,
		msg,
		"BREAKING CHANGE: /v1/batch is gone; callers must use /v2/batch.\nChange: rate-limit-api\n",
	)
	assert.Equal(t, 1, strings.Count(msg, "BREAKING CHANGE:"))
	assert.NotContains(t, msg, "BREAKING CHANGE: /v1/batch is gone; callers must use /v2/batch.\n\n",
		"the footer is not a body paragraph")
}

func TestCommitPlansBreakingChangeFooterUntypedSubject(t *testing.T) {
	t.Parallel()
	run := &orchestrate.Run{
		Slug: "rate-limit-api",
		Checkpoints: []orchestrate.Checkpoint{{
			Name:          "task-1",
			Phase:         1,
			PhaseName:     "API",
			Task:          1,
			Tree:          "t1",
			Message:       "Drop the legacy endpoint",
			CommitSubject: "Drop the legacy batch endpoint",
			CommitBody:    "BREAKING CHANGE: /v1/batch is gone.",
		}},
	}
	plans, err := orchestrate.CommitPlans(run, orchestrate.PerTask, nil)
	require.NoError(t, err)
	require.Len(t, plans, 1)

	assert.Equal(t, "Drop the legacy batch endpoint", strings.Split(plans[0].Message, "\n")[0],
		"an untyped header has no marker to set")
	assert.Contains(t, plans[0].Message, "BREAKING CHANGE: /v1/batch is gone.\nChange:")
}

func TestCommitPlansBreakingChangeFootersDeduped(t *testing.T) {
	t.Parallel()
	run := &orchestrate.Run{
		Slug: "rate-limit-api",
		Checkpoints: []orchestrate.Checkpoint{{
			Name:          "task-1",
			Phase:         1,
			PhaseName:     "Config",
			Task:          1,
			Tree:          "t1",
			Message:       "Move the config key",
			CommitSubject: "refactor(config): move the address key",
			CommitBody: "BREAKING-CHANGE: the config key moved to `server.address`\n" +
				"and the old key is ignored.\n\n" +
				"BREAKING CHANGE: the config key moved to `server.address` and the old key is ignored.",
		}},
	}
	plans, err := orchestrate.CommitPlans(run, orchestrate.PerTask, nil)
	require.NoError(t, err)
	require.Len(t, plans, 1)
	msg := plans[0].Message

	assert.Equal(t, "refactor(config)!: move the address key", strings.Split(msg, "\n")[0])
	assert.Equal(t, 1, strings.Count(msg, "BREAKING CHANGE:"))
	assert.NotContains(t, msg, "BREAKING-CHANGE:")
	assert.Contains(
		t,
		msg,
		"BREAKING CHANGE: the config key moved to `server.address` and the old key is ignored.\nChange:",
	)
}

func TestCommitPlansBreakingChangeRecapsDescription(t *testing.T) {
	t.Parallel()
	run := &orchestrate.Run{
		Slug: "rate-limit-api",
		Checkpoints: []orchestrate.Checkpoint{{
			Name:      "task-1",
			Phase:     1,
			PhaseName: "Storage",
			Task:      1,
			Tree:      "t1",
			Message:   "fallback",
			CommitSubject: "feat(api): add a per-key sliding window rate limiter to every " +
				"authenticated gateway endpoint in the service",
			CommitBody: "BREAKING CHANGE: the limiter rejects bursts.",
		}},
	}
	plans, err := orchestrate.CommitPlans(run, orchestrate.PerTask, nil)
	require.NoError(t, err)
	require.Len(t, plans, 1)

	subject, _, _ := strings.Cut(plans[0].Message, "\n")
	assert.True(t, strings.HasPrefix(subject, "feat(api)!: "), subject)
	assert.True(t, strings.HasSuffix(subject, "..."), subject)
	assert.LessOrEqual(t, utf8.RuneCountInString(subject), 72)
}

func TestCommitPlansPhaseBreakingChangesDeduped(t *testing.T) {
	t.Parallel()
	run := &orchestrate.Run{
		Slug: "rate-limit-api",
		Checkpoints: []orchestrate.Checkpoint{
			{
				Name:          "task-1",
				Phase:         1,
				PhaseName:     "Phase 1: feat(storage): add the counters table",
				Task:          1,
				Tree:          "t1",
				Message:       "Add the table",
				CommitSubject: "Add the table",
				CommitBody:    "BREAKING CHANGE: the counters table replaces the tokens table.",
			},
			{
				Name:          "task-2",
				Phase:         1,
				PhaseName:     "Phase 1: feat(storage): add the counters table",
				Task:          2,
				Tree:          "t2",
				Message:       "Add the index",
				CommitSubject: "Add the index",
				CommitBody: "BREAKING CHANGE: the counters table replaces the tokens table.\n\n" +
					"Adds the lookup index.",
			},
		},
	}
	plans, err := orchestrate.CommitPlans(run, orchestrate.PerPhase, nil)
	require.NoError(t, err)
	require.Len(t, plans, 1)
	msg := plans[0].Message

	assert.Equal(t, "feat(storage)!: add the counters table", strings.Split(msg, "\n")[0])
	assert.Equal(t, 1, strings.Count(msg, "BREAKING CHANGE:"))
	assert.Contains(t, msg, "BREAKING CHANGE: the counters table replaces the tokens table.\nChange:")
	assert.Contains(t, msg, "- Add the table")
	assert.Contains(t, msg, "- Add the index: Adds the lookup index.")
	assert.NotContains(t, msg, "- BREAKING CHANGE:", "the footer is not a bullet")
}

func TestCommitPlansSquashBreakingChangesDeduped(t *testing.T) {
	t.Parallel()
	run := &orchestrate.Run{
		Slug:    "rate-limit-api",
		Title:   "feat(api): add rate limiting to the public API",
		ADRPath: "docs/decisions/rate-limit-api.md",
		Checkpoints: []orchestrate.Checkpoint{
			{
				Name:          "task-1",
				Phase:         1,
				PhaseName:     "Storage",
				Task:          1,
				Tree:          "t1",
				Message:       "Add the table",
				CommitSubject: "Add the tokens table",
				CommitBody:    "BREAKING CHANGE: the tokens table replaces the counters table.",
			},
			{
				Name:          "task-2",
				Phase:         1,
				PhaseName:     "Storage",
				Task:          2,
				Tree:          "t2",
				Message:       "Add the index",
				CommitSubject: "Add the lookup index",
				CommitBody:    "BREAKING CHANGE: the tokens table\nreplaces the counters table.",
			},
			{
				Name:          "final",
				Phase:         1,
				PhaseName:     "Storage",
				Final:         true,
				Tree:          "tf",
				Message:       "Final gate fixes",
				CommitSubject: "Fix the migration",
				CommitBody: "BREAKING CHANGE: the tokens table replaces the counters table.\n\n" +
					"Updates the migration.",
			},
		},
	}
	plans, err := orchestrate.CommitPlans(run, orchestrate.PerSquash, nil)
	require.NoError(t, err)
	require.Len(t, plans, 1)
	msg := plans[0].Message

	assert.Equal(t, "feat(api)!: add rate limiting to the public API", strings.Split(msg, "\n")[0])
	assert.Equal(t, 1, strings.Count(msg, "BREAKING CHANGE:"))
	assert.Contains(t, msg, "BREAKING CHANGE: the tokens table replaces the counters table.\nChange:")
	assert.Contains(t, msg, "- Add the tokens table")
	assert.Contains(t, msg, "- Final gate: Fix the migration: Updates the migration.")
	assert.NotContains(t, msg, "BREAKING CHANGE: the tokens table replaces the counters table.\n\n",
		"the footer is not body prose")
}

func TestCommitPlansIgnoresBreakingTokenInCodeFence(t *testing.T) {
	t.Parallel()
	run := &orchestrate.Run{
		Slug: "rate-limit-api",
		Checkpoints: []orchestrate.Checkpoint{{
			Name:          "task-1",
			Phase:         1,
			PhaseName:     "Docs",
			Task:          1,
			Tree:          "t1",
			Message:       "Document the footer",
			CommitSubject: "Document the footer",
			CommitBody: "```text\nBREAKING CHANGE: this is an example\n```\n\n" +
				"Explains the footer token.",
		}},
	}
	plans, err := orchestrate.CommitPlans(run, orchestrate.PerTask, nil)
	require.NoError(t, err)
	require.Len(t, plans, 1)
	msg := plans[0].Message

	assert.Equal(t, "Document the footer", strings.Split(msg, "\n")[0])
	assert.Contains(t, msg, "```text\nBREAKING CHANGE: this is an example\n```")
	assert.Contains(t, msg, "Explains the footer token.")
	assert.NotContains(t, msg, "BREAKING CHANGE: this is an example\nChange:")
}

func TestCommitPlansBodyWrapping(t *testing.T) {
	t.Parallel()
	body := strings.Join([]string{
		"Clients were saturating the database connection pool during bursty traffic spikes because every request queried the backing store directly without any in-memory admission control.",
		"",
		"- Keep the token bucket state in memory so hot-path checks avoid round-trips to Postgres under load.",
		"- Emit structured metrics for https://example.com/very/long/documentation/path/that/exceeds/seventy-two/columns/easily",
		"",
		"    // Indented code block should stay unwrapped even if it is much longer than seventy-two columns here.",
		"",
		"```go",
		"// Fenced code block should also stay unwrapped even if this comment line exceeds seventy-two columns.",
		"```",
	}, "\n")

	run := &orchestrate.Run{
		Slug: "rate-limit-api",
		Checkpoints: []orchestrate.Checkpoint{{
			Name:          "task-1",
			Phase:         1,
			PhaseName:     "Storage",
			Task:          1,
			Tree:          "t1",
			Message:       "Add limiter",
			CommitSubject: "Add in-memory token bucket limiter",
			CommitBody:    body,
		}},
	}
	plans, err := orchestrate.CommitPlans(run, orchestrate.PerTask, nil)
	require.NoError(t, err)
	require.Len(t, plans, 1)

	msg := plans[0].Message
	assert.Contains(t, msg, "\n  round-trips to Postgres under load.")
	assert.Contains(t, msg, "https://example.com/very/long/documentation/path/that/exceeds/seventy-two/columns/easily")
	assert.Contains(
		t,
		msg,
		"    // Indented code block should stay unwrapped even if it is much longer than seventy-two columns here.",
	)
	assert.Contains(
		t,
		msg,
		"// Fenced code block should also stay unwrapped even if this comment line exceeds seventy-two columns.",
	)

	for line := range strings.SplitSeq(msg, "\n") {
		if strings.HasPrefix(line, "    //") ||
			strings.HasPrefix(line, "// Fenced") ||
			strings.Contains(line, "https://") {
			continue
		}
		assert.LessOrEqual(t, utf8.RuneCountInString(line), 72, "line exceeded 72 cols: %q", line)
	}
}

func TestCommitPlansFallbackOnLongMultiSentenceTodo(t *testing.T) {
	t.Parallel()
	rawTodo := "rewrite `internal/orchestrate/commit.go` so `CommitPlans` (`task`, `phase`, `squash`, and `final`) strips duplicated `Phase N:` prefixes and normalizes subjects. " +
		"Also wrap bodies at 72 columns, emit valid git trailers (`Change`, `ADR`, `Phase`, `Ticket`), and fall back deterministically when `CommitSubject` and `CommitBody` are empty."

	run := &orchestrate.Run{
		Slug: "commit-messages",
		Checkpoints: []orchestrate.Checkpoint{{
			Name:      "task-1",
			Phase:     1,
			PhaseName: "Phase 1: Phase 1: Formatter",
			Task:      1,
			Tree:      "t1",
			Message:   rawTodo,
		}},
	}
	plans, err := orchestrate.CommitPlans(run, orchestrate.PerTask, nil)
	require.NoError(t, err)
	require.Len(t, plans, 1)

	lines := strings.Split(plans[0].Message, "\n")
	assert.LessOrEqual(t, utf8.RuneCountInString(lines[0]), 72)
	assert.True(t, strings.HasPrefix(lines[0], "Rewrite internal/orchestrate/commit.go"))
	assert.NotContains(t, lines[0], "`")
	assert.True(t, strings.HasSuffix(lines[0], "..."))
	assert.Contains(t, plans[0].Message, "Phase: 1 (Formatter)\n")
	assert.Contains(t, plans[0].Message, "Also wrap bodies at 72 columns")
}

func TestCommitPlansRichMetadataAcrossGroupings(t *testing.T) {
	t.Parallel()
	run := &orchestrate.Run{
		Slug:    "commit-messages",
		Title:   "Write standard, why-focused commit messages for runs.",
		ADRPath: "docs/decisions/commit-messages.md",
		Tickets: []string{"DX-100", "DX-200"},
		Checkpoints: []orchestrate.Checkpoint{
			{
				Name:          "task-1",
				Phase:         1,
				PhaseName:     "Phase 1: Formatter",
				Task:          1,
				Tree:          "t1",
				Message:       "Legacy task label",
				CommitSubject: "Normalize commit subjects and wrap bodies",
				CommitBody:    "Keeps git log readable across terminals. Also enforces 72-column wrapping.",
			},
			{
				Name:      "task-2",
				Phase:     1,
				PhaseName: "Phase 1: Formatter",
				Task:      2,
				Tree:      "t2",
				Message:   "Add trailer tests",
			},
			{
				Name:          "final",
				Phase:         1,
				PhaseName:     "Phase 1: Formatter",
				Final:         true,
				Tree:          "tf",
				Message:       "Final gate fixes",
				CommitSubject: "Fix lint warning in trailer helper",
				CommitBody:    "Satisfies staticcheck without altering trailer output.",
			},
		},
	}

	phasePlans, err := orchestrate.CommitPlans(run, orchestrate.PerPhase, nil)
	require.NoError(t, err)
	require.Len(t, phasePlans, 2)

	assert.Equal(t, "Formatter", strings.Split(phasePlans[0].Message, "\n")[0])
	assert.Contains(t, phasePlans[0].Message, "- Normalize commit subjects and wrap bodies: Keeps git log readable")
	assert.Contains(t, phasePlans[0].Message, "- Add trailer tests")
	assert.Contains(t, phasePlans[0].Message, "Phase: 1 (Formatter)\n")
	assert.Contains(t, phasePlans[0].Message, "ADR: docs/decisions/commit-messages.md\n")
	assert.Contains(t, phasePlans[0].Message, "Ticket: DX-100\nTicket: DX-200\n")

	assert.Equal(t, "Fix lint warning in trailer helper", strings.Split(phasePlans[1].Message, "\n")[0])
	assert.Contains(t, phasePlans[1].Message, "Satisfies staticcheck without altering trailer output.")
	assert.NotContains(t, phasePlans[1].Message, "Phase:")

	squash, err := orchestrate.CommitPlans(run, orchestrate.PerSquash, nil)
	require.NoError(t, err)
	require.Len(t, squash, 1)

	assert.Equal(t, "Write standard, why-focused commit messages for runs", strings.Split(squash[0].Message, "\n")[0])
	assert.Contains(t, squash[0].Message, "Phase 1: Formatter\n- Normalize commit subjects")
	assert.Contains(t, squash[0].Message, "- Final gate: Fix lint warning in trailer helper: Satisfies staticcheck")
	assert.Contains(
		t,
		squash[0].Message,
		"Change: commit-messages\nADR: docs/decisions/commit-messages.md\n"+
			"Task: 1 (Legacy task label)\nTask: 2 (Add trailer tests)\nTicket: DX-100\nTicket: DX-200\n",
	)
	assert.NotContains(t, squash[0].Message, "\nPhase:")
}

func TestCommitPlansParallelLaneCheckpoints(t *testing.T) {
	t.Parallel()
	run := &orchestrate.Run{
		Slug:  "rate-limit-api",
		Title: "Add rate limiting to the public API",
		Checkpoints: []orchestrate.Checkpoint{
			{
				Name:          "phase-1",
				Phase:         1,
				PhaseName:     "Phase 1: Storage",
				Task:          2,
				Tree:          "t1",
				Message:       "Phase 1: Storage",
				CommitSubject: "Storage",
				CommitBody: "- Add bucket schema: Needed for durable quota tracking\n" +
					"- Add store queries: Supports atomic token updates",
			},
			{
				Name:          "phase-2",
				Phase:         2,
				PhaseName:     "Phase 2: API",
				Task:          1,
				Tree:          "t2",
				Message:       "Phase 2: API",
				CommitSubject: "API",
				CommitBody:    "- Add middleware: Enforces per-client limits",
			},
		},
	}

	taskPlans, err := orchestrate.CommitPlans(run, orchestrate.PerTask, nil)
	require.NoError(t, err)
	require.Len(t, taskPlans, 2)
	assert.Equal(t, "Storage", strings.Split(taskPlans[0].Message, "\n")[0])
	assert.Contains(t, taskPlans[0].Message, "- Add bucket schema: Needed for durable quota tracking")
	assert.Contains(t, taskPlans[0].Message, "- Add store queries: Supports atomic token updates")

	phasePlans, err := orchestrate.CommitPlans(run, orchestrate.PerPhase, nil)
	require.NoError(t, err)
	require.Len(t, phasePlans, 2)
	assert.Equal(t, "Storage", strings.Split(phasePlans[0].Message, "\n")[0])
	assert.Contains(t, phasePlans[0].Message, "- Add bucket schema: Needed for durable quota tracking")
	assert.Contains(t, phasePlans[0].Message, "- Add store queries: Supports atomic token updates")
	assert.NotContains(t, phasePlans[0].Message, "- Storage:")

	squashPlans, err := orchestrate.CommitPlans(run, orchestrate.PerSquash, nil)
	require.NoError(t, err)
	require.Len(t, squashPlans, 1)
	assert.Equal(t, "Add rate limiting to the public API", strings.Split(squashPlans[0].Message, "\n")[0])
	assert.Contains(
		t,
		squashPlans[0].Message,
		"Phase 1: Storage\n- Add bucket schema: Needed for durable quota tracking\n"+
			"- Add store queries: Supports atomic token updates",
	)
	assert.Contains(t, squashPlans[0].Message, "Phase 2: API\n- Add middleware: Enforces per-client limits")
	assert.NotContains(t, squashPlans[0].Message, "- Storage:")
	assert.NotContains(t, squashPlans[0].Message, "- API:")
}

func closeCheckpointRun() *orchestrate.Run {
	run := finalCheckpointRun()
	run.ADRPath = "docs/decisions/rate-limit-api.md"
	run.Tickets = []string{"DX-100", "DX-200"}
	run.Close = &closing.State{
		Status:  closing.CloseDone,
		ADRPath: "docs/decisions/rate-limit-api.md",
	}
	run.Checkpoints = append(run.Checkpoints, orchestrate.Checkpoint{
		Name:          "close",
		Phase:         2,
		PhaseName:     "API",
		Close:         true,
		Tree:          "tc",
		Message:       "Close rate-limit-api into ADR",
		CommitSubject: "docs: close rate-limit-api into ADR",
		CommitBody:    "Write docs/decisions/rate-limit-api.md and remove changes/rate-limit-api/.",
	})
	return run
}

func TestCommitPlansCloseCheckpoint(t *testing.T) {
	t.Parallel()

	t.Run("per task", func(t *testing.T) {
		t.Parallel()
		plans, err := orchestrate.CommitPlans(closeCheckpointRun(), orchestrate.PerTask, nil)
		require.NoError(t, err)
		require.Len(t, plans, 5)

		last := plans[len(plans)-1]
		assert.Equal(t, "tc", last.Tree)
		assert.Equal(t, "docs: close rate-limit-api into ADR", strings.Split(last.Message, "\n")[0])
		assert.Contains(t, last.Message, "Write docs/decisions/rate-limit-api.md and remove\nchanges/rate-limit-api/.")
		assert.Contains(t, last.Message, "Change: rate-limit-api\n")
		assert.Contains(t, last.Message, "ADR: docs/decisions/rate-limit-api.md\n")
		assert.Contains(t, last.Message, "Ticket: DX-100\nTicket: DX-200\n")
		assert.NotContains(t, last.Message, "Phase:")
		assert.NotContains(t, last.Message, "Task:")
	})

	t.Run("per phase", func(t *testing.T) {
		t.Parallel()
		plans, err := orchestrate.CommitPlans(closeCheckpointRun(), orchestrate.PerPhase, nil)
		require.NoError(t, err)
		require.Len(t, plans, 4)

		assert.Equal(t, "t3", plans[1].Tree)
		assert.Equal(t, "tf", plans[2].Tree)

		last := plans[3]
		assert.Equal(t, "tc", last.Tree)
		assert.Equal(t, "docs: close rate-limit-api into ADR", strings.Split(last.Message, "\n")[0])
		assert.Contains(t, last.Message, "Write docs/decisions/rate-limit-api.md and remove\nchanges/rate-limit-api/.")
		assert.Contains(t, last.Message, "Change: rate-limit-api\n")
		assert.Contains(t, last.Message, "ADR: docs/decisions/rate-limit-api.md\n")
		assert.Contains(t, last.Message, "Ticket: DX-100\nTicket: DX-200\n")
		assert.NotContains(t, last.Message, "Phase:")
		assert.NotContains(t, last.Message, "Task:")
	})

	t.Run("per squash", func(t *testing.T) {
		t.Parallel()
		plans, err := orchestrate.CommitPlans(closeCheckpointRun(), orchestrate.PerSquash, nil)
		require.NoError(t, err)
		require.Len(t, plans, 1)

		msg := plans[0].Message
		assert.Equal(t, "tc", plans[0].Tree)
		assert.Contains(
			t,
			msg,
			"- Close: Write docs/decisions/rate-limit-api.md and remove\n  changes/rate-limit-api/.",
		)
		assert.Contains(t, msg, "Change: rate-limit-api\n")
		assert.Contains(t, msg, "ADR: docs/decisions/rate-limit-api.md\n")
		assert.Contains(t, msg, "Ticket: DX-100\nTicket: DX-200\n")
		assert.NotContains(t, msg, "\nPhase:")
	})
}

func TestCommitPlansAutoClosePreCloseTreesRetainChangeFiles(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	cfg.Implement.Closeout.AutoClose = true

	run, output, err := startRun(t, dir, cfg, &fakeHarness{}, false)
	require.NoError(t, err, output)
	require.NotNil(t, run.Close)
	require.Equal(t, closing.CloseDone, run.Close.Status)

	wt := runWorktree(t, dir)
	for _, grouping := range []string{orchestrate.PerTask, orchestrate.PerPhase} {
		plans, err := orchestrate.CommitPlans(run, grouping, nil)
		require.NoError(t, err)
		require.GreaterOrEqual(t, len(plans), 2)

		for i, plan := range plans[:len(plans)-1] {
			tree := gitOutput(t, wt, "ls-tree", "-r", "--name-only", plan.Tree)
			assert.Contains(t, tree, "changes/rate-limit-api/proposal.md", "grouping %s plan %d", grouping, i)
			assert.Contains(t, tree, "changes/rate-limit-api/design.md", "grouping %s plan %d", grouping, i)
			assert.NotContains(t, tree, "docs/decisions/rate-limit-api.md", "grouping %s plan %d", grouping, i)
		}

		closePlan := plans[len(plans)-1]
		closeTree := gitOutput(t, wt, "ls-tree", "-r", "--name-only", closePlan.Tree)
		assert.Contains(t, closeTree, "docs/decisions/rate-limit-api.md", "grouping %s close plan", grouping)
		assert.NotContains(t, closeTree, "changes/rate-limit-api/proposal.md", "grouping %s close plan", grouping)
		assert.NotContains(t, closeTree, "changes/rate-limit-api/design.md", "grouping %s close plan", grouping)
	}

	squash, err := orchestrate.CommitPlans(run, orchestrate.PerSquash, nil)
	require.NoError(t, err)
	require.Len(t, squash, 1)
	squashTree := gitOutput(t, wt, "ls-tree", "-r", "--name-only", squash[0].Tree)
	assert.Contains(t, squashTree, "docs/decisions/rate-limit-api.md")
	assert.NotContains(t, squashTree, "changes/rate-limit-api/proposal.md")
	assert.NotContains(t, squashTree, "changes/rate-limit-api/design.md")
}
