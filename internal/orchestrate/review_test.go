package orchestrate

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/fsx"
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

## Findings

- nit: rename the helper
`)
	verdict, err := ParseVerdict(approve, "fallback")
	require.NoError(t, err)
	assert.True(t, verdict.Approved)
	assert.Equal(t, "claude:top", verdict.Reviewer)
	assert.Equal(t, []string{"rename the helper"}, verdict.Nits)
	assert.Empty(t, verdict.Blockers)

	changes := writeTestFile(t, filepath.Join(dir, "changes.md"), `---
verdict: changes
---
# Review

- blocker: tests fail
- BLOCKER: docs missing
- Nit: naming
`)
	verdict, err = ParseVerdict(changes, "fallback")
	require.NoError(t, err)
	assert.False(t, verdict.Approved)
	assert.Equal(t, "fallback", verdict.Reviewer)
	assert.Equal(t, []string{"tests fail", "docs missing"}, verdict.Blockers)
	assert.Equal(t, []string{"naming"}, verdict.Nits)

	blockedApproval := writeTestFile(t, filepath.Join(dir, "blocked.md"), `---
verdict: approve
---
- blocker: still wrong
`)
	verdict, err = ParseVerdict(blockedApproval, "fallback")
	require.NoError(t, err)
	assert.False(t, verdict.Approved, "a blocker overrides an approve")

	unlabeled := writeTestFile(t, filepath.Join(dir, "unlabeled.md"), `---
verdict: changes
---
Please fix it.
`)
	verdict, err = ParseVerdict(unlabeled, "fallback")
	require.NoError(t, err)
	assert.Len(t, verdict.Blockers, 1, "changes must have at least one blocker")

	invalid := writeTestFile(t, filepath.Join(dir, "invalid.md"), "---\nverdict: maybe\n---\n")
	_, err = ParseVerdict(invalid, "fallback")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "approve or changes")

	_, err = ParseVerdict(filepath.Join(dir, "missing.md"), "fallback")
	require.Error(t, err)
}

func TestRequireVerdictMissingIsBlocker(t *testing.T) {
	t.Parallel()
	verdict := requireVerdict(filepath.Join(t.TempDir(), "none.md"), "claude:top")
	assert.False(t, verdict.Approved)
	assert.Len(t, verdict.Blockers, 1)
}

func TestMergeFeedback(t *testing.T) {
	t.Parallel()
	text := mergeFeedback(
		"Add the table",
		VerifyResult{Passed: false, Output: "go test failed", Failed: "go test"},
		[]Verdict{
			{Reviewer: "claude:top", Blockers: []string{"missing test"}, Nits: []string{"naming"}},
		},
	)
	assert.Contains(t, text, "Add the table")
	assert.Contains(t, text, "## Verify failed")
	assert.Contains(t, text, "go test failed")
	assert.Contains(t, text, "Reviewer 1: claude:top")
	assert.Contains(t, text, "- blocker: missing test")
	assert.Contains(t, text, "- nit: naming")
}

func TestVerifyCommands(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("verify runs sh commands")
	}
	dir := t.TempDir()
	result := verify(context.Background(), dir, nil)
	assert.True(t, result.Passed)

	result = verify(context.Background(), dir, []string{"true"})
	assert.True(t, result.Passed)
	assert.Contains(t, result.Output, "$ true")

	result = verify(context.Background(), dir, []string{"echo hi", "false", "echo never"})
	assert.False(t, result.Passed)
	assert.Equal(t, "false", result.Failed)
	assert.Contains(t, result.Output, "hi")
	assert.NotContains(t, result.Output, "never")
}

func TestRenderWorkerAndReviewer(t *testing.T) {
	t.Parallel()
	worker := renderWorker(workerPrompt{
		Slug:       "rate-limit-api",
		Mode:       "balanced",
		Phase:      phaseOne(),
		Task:       taskOne(),
		TaskIndex:  1,
		Global:     1,
		Proposal:   "# Rate limit the API\n\n## Context\n\nTraffic spikes.\n",
		Design:     "# Design\n\n## TODO\n",
		Handoff:    "phase notes",
		Feedback:   "fix the test",
		Verify:     []string{"go test ./..."},
		DesignPath: "changes/rate-limit-api/design.md",
	})
	assert.Contains(t, worker, "# Task 1: First task")
	assert.Contains(t, worker, "Do not tick checkboxes")
	assert.Contains(t, worker, "fix the test")
	assert.Contains(t, worker, "go test ./...")
	assert.Contains(t, worker, "changes/rate-limit-api/design.md")
	assert.Contains(t, worker, "Traffic spikes.")
	assert.Contains(t, worker, "phase notes")

	tmpl, _, err := loadPromptTemplate(reviewerTemplate, "", t.TempDir())
	require.NoError(t, err)
	reviewer, err := renderPrompt(tmpl, reviewerPrompt{
		Slug:        "rate-limit-api",
		Mode:        "balanced",
		Reviewer:    "claude:top",
		Number:      1,
		Task:        "First task",
		Diff:        "+package main",
		Verify:      "ok",
		Proposal:    "# Rate limit the API\n\n## Context\n\nTraffic spikes.\n",
		Design:      "# Design\n\n## TODO\n",
		VerdictPath: "/tmp/review.md",
		Context:     "Name the rule in every finding.",
	})
	require.NoError(t, err)
	assert.Contains(t, reviewer, "# Review task: First task")
	assert.Contains(t, reviewer, "reviewer 1 (claude:top)")
	assert.Contains(t, reviewer, "Traffic spikes.")
	assert.Contains(t, reviewer, "# Design")
	assert.Contains(t, reviewer, "+package main")
	assert.Contains(t, reviewer, "/tmp/review.md")
	assert.Contains(t, reviewer, "verdict: approve")
	assert.Contains(t, reviewer, "blocker")
	assert.Contains(t, reviewer, "Name the rule in every finding.")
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
	run, err := store.New("rate-limit-api", "balanced", time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	r := &runner{run: run, runs: store}
	file, err := r.openLog("worker.log")
	require.NoError(t, err)
	require.NoError(t, file.Close())
	info, err := os.Stat(filepath.Join(store.Dir(run.ID), "worker.log"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}
