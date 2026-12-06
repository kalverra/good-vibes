package orchestrate

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gate"
	"github.com/kalverra/good-vibes/internal/gitx"
)

func writeTestFile(t *testing.T, path, content string) string {
	t.Helper()
	require.NoError(t, fsx.WriteFile(path, []byte(content)))
	return path
}

func TestParseVerdict(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	approve := writeTestFile(t, filepath.Join(dir, "approve.md"), `---
verdict: approve
reviewer: claude:top
---
# Review

## Intent

The change adds a limiter.
It matches the design.

## Good

- Keeps the seam.
- Names the errors.
`)
	verdict, err := ParseVerdict(approve, "fallback")
	require.NoError(t, err)
	assert.True(t, verdict.Approved)
	assert.Equal(t, "claude:top", verdict.Reviewer)
	assert.Equal(t, "The change adds a limiter. It matches the design.", verdict.Intent)
	assert.Equal(t, []string{"Keeps the seam.", "Names the errors."}, verdict.Good)
	assert.Empty(t, verdict.Issues)

	changes := writeTestFile(t, filepath.Join(dir, "changes.md"), `---
verdict: changes
---
# Review

## Intent

The seam is bypassed.

## Good

- Keeps the seam.

## BAD

- [Correctness] internal/x.go:42 — drops the key. Fix: keep it.
  The second line continues.
- [Tests] no test for the empty key
`)
	verdict, err = ParseVerdict(changes, "fallback")
	require.NoError(t, err)
	assert.False(t, verdict.Approved)
	assert.Equal(t, "fallback", verdict.Reviewer)
	assert.Equal(t, "The seam is bypassed.", verdict.Intent)
	assert.Equal(t, []string{"Keeps the seam."}, verdict.Good)
	assert.Equal(t, []string{
		"[Correctness] internal/x.go:42 — drops the key. Fix: keep it. The second line continues.",
		"[Tests] no test for the empty key",
	}, verdict.Issues)

	blockedApproval := writeTestFile(t, filepath.Join(dir, "blocked.md"), `---
verdict: approve
---
## Bad

- still wrong
`)
	verdict, err = ParseVerdict(blockedApproval, "fallback")
	require.NoError(t, err)
	assert.False(t, verdict.Approved, "an issue overrides an approve")
	assert.Equal(t, []string{"still wrong"}, verdict.Issues)

	fenced := writeTestFile(t, filepath.Join(dir, "fenced.md"), `---
verdict: changes
---
## Bad

- first finding
  `+"```go"+`
  // code is not a heading
  `+"```"+`
  still first finding
- second finding
`)
	verdict, err = ParseVerdict(fenced, "fallback")
	require.NoError(t, err)
	assert.Equal(t, []string{
		"first finding still first finding",
		"second finding",
	}, verdict.Issues)

	legacy := writeTestFile(t, filepath.Join(dir, "legacy.md"), `---
verdict: changes
---
# Review

## Findings

- blocker: tests fail
- BLOCKER: docs missing
- Nit: naming
`)
	verdict, err = ParseVerdict(legacy, "fallback")
	require.NoError(t, err)
	assert.False(t, verdict.Approved)
	assert.Equal(t, []string{"tests fail", "docs missing", "naming"}, verdict.Issues)

	placeholders := writeTestFile(t, filepath.Join(dir, "placeholders.md"), `---
verdict: approve
---
## Good

- None.

## Bad

- n/a
`)
	verdict, err = ParseVerdict(placeholders, "fallback")
	require.NoError(t, err)
	assert.True(t, verdict.Approved)
	assert.Empty(t, verdict.Good)
	assert.Empty(t, verdict.Issues)

	unlabeled := writeTestFile(t, filepath.Join(dir, "unlabeled.md"), `---
verdict: changes
---
Please fix it.
`)
	verdict, err = ParseVerdict(unlabeled, "fallback")
	require.NoError(t, err)
	assert.Len(t, verdict.Issues, 1, "changes must have at least one issue")

	invalid := writeTestFile(t, filepath.Join(dir, "invalid.md"), "---\nverdict: maybe\n---\n")
	_, err = ParseVerdict(invalid, "fallback")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "approve or changes")

	_, err = ParseVerdict(filepath.Join(dir, "missing.md"), "fallback")
	require.Error(t, err)
}

// TestParseVerdictFallsBackWithoutReviewer pins that the embedded reviewer
// templates can drop the reviewer line and ParseVerdict still fills the role
// from the fallback it is given.
func TestParseVerdictFallsBackWithoutReviewer(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := writeTestFile(t, filepath.Join(dir, "no-reviewer.md"), `---
verdict: approve
---
## Good

- Keeps the seam.
`)
	verdict, err := ParseVerdict(path, "fallback-reviewer")
	require.NoError(t, err)
	assert.True(t, verdict.Approved)
	assert.Equal(t, "fallback-reviewer", verdict.Reviewer)
}

func TestParseVerdictDocsChecked(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := writeTestFile(t, filepath.Join(dir, "docs.md"), `---
verdict: approve
reviewer: claude:top
---
# Review

## Intent

The docs still hold.

## Good

- Keeps the seam.

## Docs checked

- docs/concepts/living-docs.md — still true: lint gains a rule, the concept is unchanged.
- `+"`docs/reference/config.md`"+`: stale: the Keys table lacks docs.coverage.ignore.
  Fix: run docs generate.
- docs/guides/other.md - stale: the old command name is gone.
- docs/guides/unreadable.md => stale: a novel separator.
`)
	verdict, err := ParseVerdict(path, "fallback")
	require.NoError(t, err)
	assert.True(t, verdict.Approved, "doc verdicts are not finding bullets")
	assert.Empty(t, verdict.Issues)
	assert.Equal(t, []DocVerdict{
		{
			Path:   "docs/concepts/living-docs.md",
			Reason: "lint gains a rule, the concept is unchanged.",
		},
		{
			Path:   "docs/reference/config.md",
			Stale:  true,
			Reason: "the Keys table lacks docs.coverage.ignore. Fix: run docs generate.",
		},
		{
			Path:   "docs/guides/other.md",
			Stale:  true,
			Reason: "the old command name is gone.",
		},
	}, verdict.Docs)
}

func TestApplyDocVerdicts(t *testing.T) {
	t.Parallel()
	impact := []docs.ImpactDoc{{Rel: "docs/b.md"}, {Rel: "docs/a.md"}}
	verdicts := []Verdict{{
		Approved: true,
		Docs: []DocVerdict{
			{Path: "docs/b.md", Stale: true, Reason: "the old behavior is gone."},
			{Path: "docs/a.md", Reason: "the rule is unchanged."},
			{Path: "docs/extra.md", Stale: true, Reason: "not on the list."},
		},
	}}

	applyDocVerdicts(verdicts, impact, true)

	assert.False(t, verdicts[0].Approved, "a stale doc rejects approval")
	assert.Equal(t, []string{"[Docs] docs/b.md — the old behavior is gone."}, verdicts[0].Issues)
	assert.Equal(t, []DocVerdict{
		{Path: "docs/a.md", Reason: "the rule is unchanged."},
		{Path: "docs/b.md", Stale: true, Reason: "the old behavior is gone."},
	}, verdicts[0].Docs, "extra docs are dropped and the rest are sorted")

	unasked := []Verdict{{
		Approved: true,
		Docs:     []DocVerdict{{Path: "docs/b.md", Stale: true, Reason: "the old behavior is gone."}},
	}}
	applyDocVerdicts(unasked, impact, false)
	assert.True(t, unasked[0].Approved, "a template without .ImpactDocs is not held to doc verdicts")
	assert.Empty(t, unasked[0].Issues)
	assert.Empty(t, unasked[0].Docs, "unasked docs are not recorded")
}

func TestParseDocVerdictFileIgnoresVerdictAndFindings(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := writeTestFile(t, filepath.Join(dir, "final-review-1-docs.md"), `---
verdict: changes
reviewer: claude:top
---
# Review

## Bad

- [Correctness] not a doc verdict.

## Docs checked

- docs/a.md — stale: the rule changed.
`)
	verdict := parseDocVerdictFile(path, "fallback")
	assert.Empty(t, verdict.Issues, "a re-ask cannot add a finding")
	assert.False(t, verdict.Approved, "a re-ask cannot approve or reject")
	assert.Equal(t, []DocVerdict{
		{Path: "docs/a.md", Stale: true, Reason: "the rule changed."},
	}, verdict.Docs)

	absent := parseDocVerdictFile(filepath.Join(dir, "absent.md"), "fallback")
	assert.Empty(t, absent.Docs, "a missing re-ask file leaves the docs unjudged")
}

func TestMissingDocIssuesNamesEverySkippedDoc(t *testing.T) {
	t.Parallel()
	impact := []docs.ImpactDoc{{Rel: "docs/a.md"}, {Rel: "docs/b.md"}}
	verdicts := []Verdict{
		{Reviewer: "claude:top", Approved: true, Docs: []DocVerdict{
			{Path: "docs/a.md", Reason: "still true."},
			{Path: "docs/b.md", Reason: "still true."},
		}},
		{Reviewer: "docs:claude:top", Approved: true},
	}

	missingDocIssues(verdicts, impact)

	assert.Empty(t, verdicts[0].Issues, "a reviewer that judged every doc gets no issue")
	assert.True(t, verdicts[0].Approved)
	assert.Equal(t, []string{
		"[Docs] docs:claude:top gave no verdict for docs/a.md, docs/b.md; check them against the diff",
	}, verdicts[1].Issues, "one issue names every doc the reviewer skipped and uses the verdict's own label")
	assert.False(t, verdicts[1].Approved)
}

func TestRequireVerdictMissingIsIssue(t *testing.T) {
	t.Parallel()
	verdict := requireVerdict(filepath.Join(t.TempDir(), "none.md"), "claude:top")
	assert.False(t, verdict.Approved)
	assert.Len(t, verdict.Issues, 1)
}

func TestMergeFeedback(t *testing.T) {
	t.Parallel()
	text := mergeFeedback(
		"task 1",
		gate.Result{
			Checks: []gate.CheckResult{
				{
					Name:    "lint",
					Command: "golangci-lint run ./... --fix",
					Status:  gate.Passed,
					Changed: []string{"internal/x.go"},
				},
				{
					Name:    "test",
					Command: "go test",
					Status:  gate.Failed,
					Output:  "go test failed",
				},
				{
					Name:   "docs",
					Status: gate.Skipped,
				},
			},
		},
		[]Verdict{{
			Reviewer: "claude:top",
			Intent:   "Adds the table.",
			Good:     []string{"Keeps the seam."},
			Issues:   []string{"missing test", "naming"},
		}},
		failureNone,
	)
	assert.Contains(t, text, "# Feedback for task 1")
	assert.NotContains(t, text, "Add the table")
	assert.Contains(t, text, "## Verify failed")
	assert.Contains(t, text, "### test failed: `go test`")
	assert.Contains(t, text, "go test failed")
	assert.Contains(t, text, "Skipped: docs (no matching files)")
	assert.Contains(t, text, "lint changed: internal/x.go")
	assert.NotContains(t, text, "Fix changed")
	assert.NotContains(t, text, "This is the same failure")
	assert.Contains(t, text, "Reviewer 1: claude:top")
	assert.Contains(t, text, "**Intent:** Adds the table.")
	assert.Contains(t, text, "- Keeps the seam.")
	assert.Contains(t, text, "### Issues to fix")
	assert.Contains(t, text, "- missing test")
	assert.Contains(t, text, "- naming")
	assert.Contains(t, text, "Fix every issue above across the change.")
}

func TestMergeFeedbackRepeatNote(t *testing.T) {
	t.Parallel()
	failed := gate.Result{Checks: []gate.CheckResult{{
		Name:    "test",
		Command: "go test",
		Status:  gate.Failed,
		Output:  "go test failed",
	}}}
	text := mergeFeedback("task 2", failed, nil, failureRepeated)
	assert.Contains(t, text, "This is the same failure as your last attempt. Your last change did not fix it.")
	assert.Less(t, strings.Index(text, "This is the same failure"), strings.Index(text, "### test failed"))

	passed := mergeFeedback("task 2", gate.Result{}, nil, failureRepeated)
	assert.NotContains(t, passed, "This is the same failure")
}

func TestMergeFeedbackUnchangedNote(t *testing.T) {
	t.Parallel()
	failed := gate.Result{Checks: []gate.CheckResult{{
		Name:    "test",
		Command: "go test",
		Status:  gate.Failed,
		Output:  "go test failed",
	}}}
	text := mergeFeedback("task 2", failed, nil, failureUnchanged)
	assert.Contains(t, text,
		"Your last turn changed nothing, so this is still the same failure. "+
			"Change something that addresses it, or write the blocker request if you cannot.")
	assert.Less(t, strings.Index(text, "Your last turn changed nothing"),
		strings.Index(text, "### test failed"))
	assert.NotContains(t, text, "This is the same failure as your last attempt")
}

func TestVerifyLogName(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "verify-p2-t5-a3.log", verifyLogName(2, 5, 3, reviewScopeTask))
	assert.Equal(t, "verify-p2-review-a3.log", verifyLogName(2, 0, 3, reviewScopePhase))
}

func TestShouldSkipReview(t *testing.T) {
	t.Parallel()
	r := &runner{opts: Options{Config: config.Config{
		Docs: config.DocsConfig{Root: "docs"},
	}}}
	tests := []struct {
		name string
		diff string
		want bool
	}{
		{
			name: "test file",
			diff: "diff --git a/internal/store/store_test.go b/internal/store/store_test.go\n" +
				"--- a/internal/store/store_test.go\n+++ b/internal/store/store_test.go\n",
			want: true,
		},
		{
			name: "test directory",
			diff: "diff --git a/test/harness.go b/test/harness.go\n" +
				"--- a/test/harness.go\n+++ b/test/harness.go\n",
			want: true,
		},
		{
			name: "docs",
			diff: "diff --git a/docs/concepts/runs.md b/docs/concepts/runs.md\n" +
				"--- a/docs/concepts/runs.md\n+++ b/docs/concepts/runs.md\n",
			want: true,
		},
		{
			name: "deleted docs",
			diff: "diff --git a/docs/old.md b/docs/old.md\n" +
				"--- a/docs/old.md\n+++ /dev/null\n",
			want: true,
		},
		{
			name: "renamed docs",
			diff: "diff --git a/docs/old.md b/docs/new.md\n" +
				"similarity index 100%\nrename from docs/old.md\nrename to docs/new.md\n",
			want: true,
		},
		{
			name: "mirrored test and doc",
			diff: "diff --git a/internal/store/store_test.go b/internal/store/store_test.go\n" +
				"--- a/internal/store/store_test.go\n+++ b/internal/store/store_test.go\n" +
				"diff --git a/docs/concepts/runs.md b/docs/concepts/runs.md\n" +
				"--- a/docs/concepts/runs.md\n+++ b/docs/concepts/runs.md\n",
			want: true,
		},
		{
			name: "code",
			diff: "diff --git a/internal/store/store.go b/internal/store/store.go\n" +
				"--- a/internal/store/store.go\n+++ b/internal/store/store.go\n",
			want: false,
		},
		{
			name: "mixed test and code",
			diff: "diff --git a/internal/store/store_test.go b/internal/store/store_test.go\n" +
				"--- a/internal/store/store_test.go\n+++ b/internal/store/store_test.go\n" +
				"diff --git a/internal/store/store.go b/internal/store/store.go\n" +
				"--- a/internal/store/store.go\n+++ b/internal/store/store.go\n",
			want: false,
		},
		{
			name: "markdown outside docs",
			diff: "diff --git a/README.md b/README.md\n" +
				"--- a/README.md\n+++ b/README.md\n",
			want: false,
		},
		{
			name: "empty",
			diff: "",
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, r.shouldSkipReview(tt.diff))
		})
	}
}

func TestRenderWorkerAndReviewer(t *testing.T) {
	t.Parallel()
	worker := renderWorker(workerPrompt{
		Slug:     "rate-limit-api",
		Todo:     []change.Phase{phaseOne()},
		Task:     taskOne(),
		Global:   1,
		Proposal: "# Rate limit the API\n\n## Context\n\nTraffic spikes.\n",
		Design:   "# Design\n\n## Approach\n\nSmall.\n",
		Handoff:  "phase notes",
		Feedback: "fix the test",
		Checks: checksSection(
			[]config.CheckConfig{{
				Name:  "test",
				Run:   "go test ./...",
				Quick: "go test ./internal/tui/",
				Fix:   true,
			}},
		),
		DesignPath: "changes/rate-limit-api/design.md",
		NotePath:   "changes/rate-limit-api/handoffs/notes/task-1.md",
	})
	assert.Contains(t, worker, "### Task 1: First task")
	assert.Contains(t, worker, "Do not tick checkboxes")
	assert.Contains(t, worker, "fix the test")
	assert.Contains(t, worker,
		"- test: `go test ./...` (quick: `go test ./internal/tui/`) (fixing)")
	assert.Contains(t, worker, "Fixing checks run first, one at a time in config order")
	assert.Contains(t, worker, "changes/rate-limit-api/design.md")
	assert.Contains(t, worker, "## Task notes")
	assert.Contains(t, worker, "changes/rate-limit-api/handoffs/notes/task-1.md")
	assert.Contains(t, worker, "Rewrite the note on a fix round")
	assert.Contains(t, worker, "never reword a task")
	assert.Contains(t, worker, "Traffic spikes.")
	assert.Contains(t, worker, "phase notes")
	assert.NotContains(t, worker, "Run only the package tests you touch")
	assert.NotContains(t, worker, "Do not run `go test ./...`, linters, or `good-vibes check`")
	assert.NotContains(t, worker, "Run the tests yourself")

	tmpl, _, err := loadPromptTemplate(reviewerTemplate, "", t.TempDir())
	require.NoError(t, err)
	reviewer, err := renderPrompt(tmpl, reviewerPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    "claude:top",
		Number:      1,
		Task:        "First task",
		Diff:        testDiffView(),
		Verify:      "ok",
		Scope:       reviewScopeTask,
		Proposal:    "# Rate limit the API\n\n## Context\n\nTraffic spikes.\n",
		Design:      "# Design\n\n## TODO\n",
		VerdictPath: "/tmp/review.md",
		Context:     "Name the rule in every finding.",
	})
	require.NoError(t, err)
	assert.Contains(t, reviewer, "# Review task: First task")
	assert.NotContains(t, reviewer, "claude:top", "no per-session reviewer metadata")
	assert.Contains(t, reviewer, "Traffic spikes.")
	assert.Contains(t, reviewer, "# Design")
	assert.Contains(t, reviewer, "main.go")
	assert.NotContains(t, reviewer, "+package main", "the prompt carries the index, not the patch")
	assert.Contains(t, reviewer, "/tmp/review.md")
	assert.Contains(t, reviewer, "verdict: approve")
	assert.Contains(t, reviewer, "## Bad")
	assert.Contains(t, reviewer, "Every finding is mandatory")
	assert.Contains(t, reviewer, "Name the rule in every finding.")
	assert.Contains(t, reviewer, "Do not run git diff")
	assert.Contains(t, reviewer, "Do not re-run test suites, linters, or check")
	assert.Contains(t, reviewer, "Do not call read_file")
	assert.Contains(t, reviewer, "files you just wrote")
	assert.Contains(t, reviewer, "indented continuation lines")
}

func TestRenderReviewerScope(t *testing.T) {
	t.Parallel()
	tmpl, _, err := loadPromptTemplate(reviewerTemplate, "", t.TempDir())
	require.NoError(t, err)
	tests := []struct {
		name      string
		scope     string
		wantHead  string
		wantLabel string
	}{
		{
			name:      "task",
			scope:     reviewScopeTask,
			wantHead:  "# Review task: First task",
			wantLabel: "## Diff since the last approved checkpoint",
		},
		{
			name:      "phase",
			scope:     reviewScopePhase,
			wantHead:  "# Review phase: First task",
			wantLabel: "## Diff since the start of the phase",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			reviewer, err := renderPrompt(tmpl, reviewerPrompt{
				Slug:        "rate-limit-api",
				Reviewer:    "claude:top",
				Number:      1,
				Task:        "First task",
				Diff:        testDiffView(),
				Verify:      "ok",
				Scope:       tt.scope,
				VerdictPath: "/tmp/review.md",
			})
			require.NoError(t, err)
			assert.Contains(t, reviewer, tt.wantHead)
			assert.Contains(t, reviewer, tt.wantLabel)
			assert.Contains(t, reviewer, "The diff packet below is the complete change for this "+tt.scope+".")
		})
	}
}

func TestRenderOmitsResumedContext(t *testing.T) {
	t.Parallel()
	worker := renderWorker(workerPrompt{
		Slug:       "rate-limit-api",
		Task:       taskOne(),
		Global:     1,
		Feedback:   "fix the test",
		DesignPath: "changes/rate-limit-api/design.md",
	})
	assert.NotContains(t, worker, "## Proposal")
	assert.NotContains(t, worker, "## Design")
	assert.NotContains(t, worker, "## Latest handoff")
	assert.NotContains(t, worker, "## TODO", "a continuing session already holds the plan")
	assert.Contains(t, worker, "## Feedback from the last attempt")
	assert.Contains(t, worker, "changes/rate-limit-api/design.md")

	tmpl, _, err := loadPromptTemplate(reviewerTemplate, "", t.TempDir())
	require.NoError(t, err)
	reviewer, err := renderPrompt(tmpl, reviewerPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    "claude:top",
		Number:      1,
		Task:        "First task",
		Diff:        testDiffView(),
		Verify:      "ok",
		Scope:       reviewScopeTask,
		DesignPath:  "changes/rate-limit-api/design.md",
		VerdictPath: "/tmp/review.md",
	})
	require.NoError(t, err)
	assert.NotContains(t, reviewer, "## Proposal")
	assert.NotContains(t, reviewer, "## Design")
	assert.Contains(t, reviewer, "The design lives at changes/rate-limit-api/design.md")
	assert.Contains(t, reviewer, "## Verdict")

	handoffTmpl, _, err := loadPromptTemplate(handoffReviewerTemplate, "", t.TempDir())
	require.NoError(t, err)
	handoffReview, err := renderPrompt(handoffTmpl, handoffReviewPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    "claude:top",
		Number:      1,
		Phase:       phaseOne(),
		DesignPath:  "changes/rate-limit-api/design.md",
		VerdictPath: "/tmp/handoff-review.md",
	})
	require.NoError(t, err)
	assert.NotContains(t, handoffReview, "## Handoff")
	assert.NotContains(t, handoffReview, "## Proposal")
	assert.NotContains(t, handoffReview, "## Design")
	assert.Contains(t, handoffReview, "The design lives at changes/rate-limit-api/design.md")
	assert.Contains(t, handoffReview, "## Verdict")
}

func TestRenderTodoShowsEveryPhaseAndMarksTheCurrentTask(t *testing.T) {
	t.Parallel()
	todo := []change.Phase{
		{Number: 1, Name: "Phase 1: Storage", Tasks: []change.Task{
			{Text: "First task", Line: 1, Done: true},
			{Text: "Second task", Line: 2, Done: true},
		}},
		{Number: 2, Name: "Phase 2: API", Tasks: []change.Task{
			{Text: "Third task", Line: 3},
			{Text: "Fourth task", Line: 4},
		}},
	}

	worker := renderWorker(workerPrompt{
		Slug:   "rate-limit-api",
		Todo:   todo,
		Task:   todo[1].Tasks[0],
		Global: 3,
	})

	assert.Contains(t, worker, "## TODO")
	assert.Contains(t, worker, "Tasks after the one marked `>` are context only. Do not implement them.")
	assert.Contains(t, worker, "### Phase 1: Storage")
	assert.Contains(t, worker, "  - [x] First task")
	assert.Contains(t, worker, "  - [x] Second task")
	assert.Contains(t, worker, "### Phase 2: API")
	assert.Contains(t, worker, "> - [ ] Third task")
	assert.Contains(t, worker, "  - [ ] Fourth task", "later tasks show in full as context")
}

func TestRenderWorkerPutsCurrentTaskLast(t *testing.T) {
	t.Parallel()
	worker := renderWorker(workerPrompt{
		Slug:       "rate-limit-api",
		Todo:       []change.Phase{phaseOne()},
		Task:       taskOne(),
		Global:     1,
		Proposal:   "# Proposal\n",
		Design:     "# Design\n",
		Handoff:    "phase notes",
		Feedback:   "fix the test",
		DesignPath: "changes/rate-limit-api/design.md",
		NotePath:   "changes/rate-limit-api/handoffs/notes/task-1.md",
	})

	current := strings.Index(worker, "## Current task")
	require.Positive(t, current, worker)
	assert.Contains(t, worker[current:], "### Task 1: First task")
	assert.Contains(t, worker[current:], "changes/rate-limit-api/handoffs/notes/task-1.md")
	assert.NotContains(t, worker[:current], "Task 1: First task",
		"no fixed section names the task")
	assert.NotContains(t, worker[:current], "task-1.md",
		"no fixed section names the note path")
	assert.Greater(t, current, strings.Index(worker, "## Latest handoff"))
	assert.Greater(t, current, strings.Index(worker, "## Feedback from the last attempt"))
}

func TestRenderWorkerPrefixIsStableAcrossTasks(t *testing.T) {
	t.Parallel()
	todo := []change.Phase{{Number: 1, Name: "Phase 1: Storage", Tasks: []change.Task{
		{Text: "First task", Line: 1, Done: true},
		{Text: "Second task", Line: 2, Done: true},
		{Text: "Third task", Line: 3},
		{Text: "Fourth task", Line: 4},
	}}}
	reason := func(global int) string {
		return renderWorker(workerPrompt{
			Slug:       "rate-limit-api",
			Todo:       todo,
			Task:       todo[0].Tasks[global-1],
			Global:     global,
			Proposal:   "# Proposal\n",
			Design:     "# Design\n",
			Handoff:    "phase notes",
			DesignPath: "changes/rate-limit-api/design.md",
			NotePath:   "changes/rate-limit-api/handoffs/notes/task.md",
		})
	}

	task2, task3 := reason(2), reason(3)
	todoAt := strings.Index(task2, "## TODO")
	handoffAt := strings.Index(task2, "## Latest handoff")
	require.Positive(t, todoAt, task2)
	require.Positive(t, handoffAt, task2)
	assert.Less(t, handoffAt, todoAt)
	assert.Contains(t, task2[:todoAt], "## Design")
	assert.Equal(t, task2[:todoAt], task3[:todoAt], "the fixed prefix caches across tasks")
	assert.NotEqual(t, task2, task3)
}

// TestRenderWorkerStaticPrefixIsStableAcrossChanges checks that the rules, note
// instructions, and checks come before the change slug and design path, so two
// runs for different changes share that leading prefix.
func TestRenderWorkerStaticPrefixIsStableAcrossChanges(t *testing.T) {
	t.Parallel()
	render := func(slug string) string {
		return renderWorker(workerPrompt{
			Slug:     slug,
			Todo:     []change.Phase{phaseOne()},
			Task:     taskOne(),
			Global:   1,
			Proposal: "# Proposal for " + slug + "\n",
			Design:   "# Design for " + slug + "\n",
			Checks: checksSection([]config.CheckConfig{
				{Name: "test", Run: "go test ./..."},
			}),
			DesignPath: "changes/" + slug + "/design.md",
			NotePath:   "changes/" + slug + "/handoffs/notes/task-1.md",
		})
	}

	first, second := render("alpha-change"), render("beta-change")
	firstChange := strings.Index(first, "## Change")
	secondChange := strings.Index(second, "## Change")
	require.Positive(t, firstChange, first)
	require.Positive(t, secondChange, second)
	assert.Equal(t, first[:firstChange], second[:secondChange], "the static sections cache across changes")
	prefix := first[:firstChange]
	assert.Contains(t, prefix, "## Rules")
	assert.Contains(t, prefix, "## Task notes")
	assert.Contains(t, prefix, "## Checks")
	assert.NotContains(t, prefix, "alpha-change")
	assert.NotContains(t, prefix, "changes/alpha-change")
}

func TestRenderWorkerMarksSiblingPhasesOffLimits(t *testing.T) {
	t.Parallel()
	worker := renderWorker(workerPrompt{
		Slug: "rate-limit-api",
		Todo: []change.Phase{
			phaseOne(),
			{Number: 2, Name: "API", Tasks: []change.Task{{Text: "Sibling task"}}},
		},
		Task:   taskOne(),
		Global: 1,
		Siblings: []change.Phase{
			{Number: 2, Name: "API"},
			{Number: 3, Name: "Dashboard"},
		},
	})
	assert.Contains(t, worker, "Phases 2 (API), 3 (Dashboard) are running in parallel elsewhere")
	assert.Contains(t, worker, "their tasks are off-limits")
	assert.Contains(t, worker, "### Phase 2: API\n\n(runs in another lane, off-limits)")
	assert.NotContains(t, worker, "Sibling task")
}

func TestWorkingSetSection(t *testing.T) {
	t.Parallel()
	stats := []gitx.FileStat{
		{Path: "internal/docs/lint.go", Added: 64, Removed: 3},
		{Path: "changes/rate-limit-api/design.md", Added: 10},
		{Path: "internal/docs/decisions.go", Added: 182},
		{Path: "assets/logo.bin", Binary: true},
	}
	section := workingSetSection(stats, []string{
		"internal/docs/lint.go",
		"internal/docs/decisions.go",
	}, "changes/rate-limit-api")
	assert.Contains(t, section, "## Working set")
	assert.Contains(t, section, "Files this run has changed so far.")
	assert.Contains(t, section, "- internal/docs/decisions.go (+182 −0, this phase)")
	assert.Contains(t, section, "- internal/docs/lint.go (+64 −3, this phase)")
	assert.Contains(t, section, "- assets/logo.bin (bin)")
	assert.NotContains(t, section, "changes/rate-limit-api", "the change folder stays out")
	assert.Less(t,
		strings.Index(section, "decisions.go"),
		strings.Index(section, "logo.bin"),
		"files from this phase come first, each group by path")

	assert.Empty(t, workingSetSection(nil, nil, "changes/rate-limit-api"))
	assert.Empty(t, workingSetSection([]gitx.FileStat{
		{Path: "changes/rate-limit-api/design.md"},
	}, nil, "changes/rate-limit-api"), "a change folder alone leaves no section")

	wide := make([]gitx.FileStat, 45)
	for i := range wide {
		wide[i] = gitx.FileStat{Path: fmt.Sprintf("file-%02d.txt", i), Added: 1}
	}
	capped := workingSetSection(wide, nil, "changes/rate-limit-api")
	assert.Contains(t, capped, "- file-39.txt (+1 −0)")
	assert.NotContains(t, capped, "- file-40.txt")
	assert.Contains(t, capped, "- … and 5 more")
}

func TestWorkingSetWarnsWhenGitFails(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	r := &runner{
		opts: Options{Slug: "rate-limit-api", Stdout: &out},
		run: &Run{
			Base:        "missing",
			Checkpoints: []Checkpoint{{Commit: "missing"}},
		},
	}
	l := &lane{
		r:        r,
		store:    &runProgress{r: r},
		worktree: &gitx.Worktree{Dir: t.TempDir()},
	}
	assert.Empty(t, l.workingSet(1), "a failed git read leaves the section out")
	assert.Contains(t, out.String(), "warning: working set:",
		"a failed git read reports a warning and never stops the turn")
}

func TestRenderWorkerPlacesWorkingSetBeforeFeedback(t *testing.T) {
	t.Parallel()
	worker := renderWorker(workerPrompt{
		Slug:       "rate-limit-api",
		Todo:       []change.Phase{phaseOne()},
		Task:       taskOne(),
		Global:     1,
		Earlier:    "## Earlier tasks in this phase\n\n- note",
		WorkingSet: "## Working set\n\n- main.go (+1 −0, this phase)",
		Feedback:   "fix the test",
		DesignPath: "changes/rate-limit-api/design.md",
		NotePath:   "changes/rate-limit-api/handoffs/notes/task-1.md",
	})
	earlier := strings.Index(worker, "## Earlier tasks in this phase")
	working := strings.Index(worker, "## Working set")
	feedback := strings.Index(worker, "## Feedback from the last attempt")
	require.Positive(t, earlier)
	require.Positive(t, working)
	require.Positive(t, feedback)
	assert.Less(t, earlier, working)
	assert.Less(t, working, feedback)
	assert.Contains(t, worker[working:feedback], "- main.go (+1 −0, this phase)")
}

func TestRenderPhaseFixRules(t *testing.T) {
	t.Parallel()
	prompt := renderPhaseFix(phaseFixPrompt{
		Slug:       "rate-limit-api",
		Phase:      phaseOne(),
		Feedback:   "handle the empty key",
		DesignPath: "changes/rate-limit-api/design.md",
		Checks: checksSection([]config.CheckConfig{
			{Name: "test", Run: "go test ./..."},
		}),
	})
	assert.Contains(t, prompt, "- test: `go test ./...`")
	assert.NotContains(t, prompt, "Run only the package tests you touch")
	assert.NotContains(t, prompt, "Do not run `go test ./...`, linters, or `good-vibes check`")
	assert.Contains(t, prompt, "handle the empty key")
	assert.Contains(t, prompt, "## Current fix")
}

func phaseOne() change.Phase {
	return change.Phase{Number: 1, Name: "Storage", Tasks: []change.Task{taskOne()}}
}

func taskOne() change.Task {
	return change.Task{Text: "First task", Line: 1}
}

// TestOpenLogIsPrivate checks the transcript permission. A transcript can hold
// source and prompts, so it is not world-readable like a project file.
func TestOpenLogIsPrivate(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store := NewStore(dir)
	run, err := store.New("rate-limit-api", "careful", time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	r := &runner{run: run, runs: store}
	file, err := r.openLog("worker.log")
	require.NoError(t, err)
	require.NoError(t, file.Close())
	info, err := os.Stat(filepath.Join(store.Dir(run.ID), "worker.log"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}
