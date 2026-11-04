package orchestrate

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
)

func TestLoadReviewPromptsReadsContext(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "standards.md"), []byte(`---
name: coding-standards
description: Universal rules.
---

# Universal rules

Name the rule in every finding.
`)))
	cfg := config.Config{Implement: config.ImplementConfig{
		ReviewContext: []string{"standards.md"},
	}}

	prompts, err := loadReviewPrompts(cfg, dir)
	require.NoError(t, err)
	assert.Contains(t, prompts.context, "# Universal rules")
	assert.NotContains(t, prompts.context, "name: coding-standards")

	reviewer, err := renderPrompt(prompts.reviewer, reviewerPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    "claude:top",
		Number:      1,
		Task:        "First task",
		Diff:        "+package main",
		Verify:      "ok",
		Scope:       reviewScopeTask,
		Proposal:    "# Proposal",
		Design:      "# Design",
		VerdictPath: "/tmp/review.md",
		Context:     prompts.context,
	})
	require.NoError(t, err)
	assert.Contains(t, reviewer, "## Review standards")
	assert.Contains(t, reviewer, "Name the rule in every finding.")
	assert.NotContains(t, reviewer, "description: Universal rules.")

	handoff, err := renderPrompt(prompts.handoff, handoffReviewPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    "claude:top",
		Number:      1,
		Phase:       phaseOne(),
		Proposal:    "# Proposal",
		Design:      "# Design",
		Handoff:     "# Phase 1 handoff",
		VerdictPath: "/tmp/handoff.md",
		Context:     prompts.context,
	})
	require.NoError(t, err)
	assert.Contains(t, handoff, "## Review standards")
	assert.Contains(t, handoff, "Name the rule in every finding.")
}

func TestReviewPromptsOmitContextOnResumedTurns(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "standards.md"), []byte(`# Universal rules

Name the rule in every finding.
`)))
	cfg := config.Config{Implement: config.ImplementConfig{
		ReviewContext: []string{"standards.md"},
	}}
	prompts, err := loadReviewPrompts(cfg, dir)
	require.NoError(t, err)
	require.NotEmpty(t, prompts.context)

	firstReview := reviewerPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    "claude:top",
		Number:      1,
		Task:        "First task",
		Diff:        "+package main",
		Verify:      "ok",
		Scope:       reviewScopeTask,
		VerdictPath: "/tmp/review.md",
		Context:     prompts.context,
	}
	reviewer, err := renderPrompt(prompts.reviewer, firstReview)
	require.NoError(t, err)
	assert.Contains(t, reviewer, "## Review standards")
	assert.Contains(t, reviewer, "Name the rule in every finding.")

	// session.go sends no review context once the reviewer session is active.
	resumedReview := firstReview
	resumedReview.Context = ""
	reviewer, err = renderPrompt(prompts.reviewer, resumedReview)
	require.NoError(t, err)
	assert.NotContains(t, reviewer, "## Review standards")
	assert.NotContains(t, reviewer, "Name the rule in every finding.")
	assert.Contains(t, reviewer, "## Verify output")
	assert.Contains(t, reviewer, "## Verdict")

	firstHandoff := handoffReviewPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    "claude:top",
		Number:      1,
		Phase:       phaseOne(),
		Handoff:     "# Phase 1 handoff",
		VerdictPath: "/tmp/handoff.md",
		Context:     prompts.context,
	}
	handoff, err := renderPrompt(prompts.handoff, firstHandoff)
	require.NoError(t, err)
	assert.Contains(t, handoff, "## Review standards")
	assert.Contains(t, handoff, "Name the rule in every finding.")

	resumedHandoff := firstHandoff
	resumedHandoff.Context = ""
	handoff, err = renderPrompt(prompts.handoff, resumedHandoff)
	require.NoError(t, err)
	assert.NotContains(t, handoff, "## Review standards")
	assert.NotContains(t, handoff, "Name the rule in every finding.")
	assert.Contains(t, handoff, "## Verdict")
}

func TestLoadReviewPromptsUsesFinalOverrides(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "final-worker.md"), []byte(
		"# Custom final worker for {{.Slug}}\n",
	)))
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "final-reviewer.md"), []byte(
		"# Custom final review for {{.Slug}}\n\n{{.Context}}\n",
	)))
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "standards.md"), []byte("Apply the rules.\n")))
	cfg := config.Config{Implement: config.ImplementConfig{
		ReviewContext: []string{"standards.md"},
		Prompts: config.PromptConfig{
			FinalWorker:   "final-worker.md",
			FinalReviewer: "final-reviewer.md",
		},
	}}

	prompts, err := loadReviewPrompts(cfg, dir)
	require.NoError(t, err)

	worker, err := renderPrompt(prompts.finalWorker, finalWorkerPrompt{Slug: "rate-limit-api"})
	require.NoError(t, err)
	assert.Contains(t, worker, "# Custom final worker for rate-limit-api")

	reviewer, err := renderPrompt(prompts.finalReviewer, finalReviewerPrompt{
		Slug:    "rate-limit-api",
		Context: prompts.context,
	})
	require.NoError(t, err)
	assert.Contains(t, reviewer, "# Custom final review for rate-limit-api")
	assert.Contains(t, reviewer, "Apply the rules.")
}

func TestLoadReviewPromptsRejectsFinalReviewerOverrideWithoutContext(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "final-reviewer.md"), []byte(
		"# Custom final review for {{.Slug}}\n",
	)))
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "standards.md"), []byte("Apply the rules.\n")))
	cfg := config.Config{Implement: config.ImplementConfig{
		ReviewContext: []string{"standards.md"},
		Prompts:       config.PromptConfig{FinalReviewer: "final-reviewer.md"},
	}}

	_, err := loadReviewPrompts(cfg, dir)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "implement.prompts.final_reviewer")
	assert.Contains(t, err.Error(), ".Context")
}

func TestLoadReviewPromptsUsesOverride(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "review.md"), []byte(
		"# Custom {{.Scope}} review of {{.Task}}\n\n{{.Context}}\n",
	)))
	cfg := config.Config{Implement: config.ImplementConfig{
		ReviewContext: []string{"standards.md"},
		Prompts:       config.PromptConfig{Reviewer: "review.md"},
	}}
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "standards.md"), []byte("Apply the rules.\n")))

	prompts, err := loadReviewPrompts(cfg, dir)
	require.NoError(t, err)
	reviewer, err := renderPrompt(prompts.reviewer, reviewerPrompt{
		Task:    "First task",
		Scope:   reviewScopeTask,
		Context: prompts.context,
	})
	require.NoError(t, err)
	assert.Contains(t, reviewer, "# Custom task review of First task")
	assert.Contains(t, reviewer, "Apply the rules.")
}

func TestLoadReviewPromptsRejectsOverrideWithoutContext(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "review.md"), []byte("# Custom review of {{.Task}}\n")))
	cfg := config.Config{Implement: config.ImplementConfig{
		ReviewContext: []string{"standards.md"},
		Prompts:       config.PromptConfig{Reviewer: "review.md"},
	}}
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "standards.md"), []byte("Apply the rules.\n")))

	_, err := loadReviewPrompts(cfg, dir)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "implement.prompts.reviewer")
	assert.Contains(t, err.Error(), ".Context")
}

func TestLoadPromptTemplateRejectsBadTemplate(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "review.md"), []byte("# Broken {{.Task\n")))

	_, _, err := loadPromptTemplate(reviewerTemplate, "review.md", dir)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "parse")
}

func TestRenderPromptReportsMissingField(t *testing.T) {
	t.Parallel()
	tmpl, _, err := loadPromptTemplate(reviewerTemplate, "", t.TempDir())
	require.NoError(t, err)

	_, err = renderPrompt(tmpl, struct{ Task string }{Task: "First task"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "render")
}

func TestDefaultHandoffReviewTemplate(t *testing.T) {
	t.Parallel()
	tmpl, _, err := loadPromptTemplate(handoffReviewerTemplate, "", t.TempDir())
	require.NoError(t, err)
	handoff, err := renderPrompt(tmpl, handoffReviewPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    "claude:top",
		Number:      1,
		Phase:       change.Phase{Number: 2, Name: "API"},
		Proposal:    "# Proposal",
		Design:      "# Design",
		Handoff:     "- Done: storage",
		VerdictPath: "/tmp/handoff.md",
	})
	require.NoError(t, err)
	assert.Contains(t, handoff, "# Review the phase 2 handoff")
	assert.Contains(t, handoff, "verdict: approve")
	assert.Contains(t, handoff, "/tmp/handoff.md")
}

func TestDefaultIntegrationTemplate(t *testing.T) {
	t.Parallel()
	tmpl, _, err := loadPromptTemplate(integrationTemplate, "", t.TempDir())
	require.NoError(t, err)
	prompt, err := renderPrompt(tmpl, integrationPrompt{
		Slug: "rate-limit-api",
		Group: change.Group{
			Name: "surfaces",
			Phases: []change.Phase{
				{Number: 2, Name: "Phase 2: Storage"},
				{Number: 3, Name: "API"},
			},
		},
		Phase:          change.Phase{Number: 3, Name: "API"},
		Conflicts:      []string{"shared.txt", "docs/llms.txt"},
		Handoffs:       "## Phase 2\n\nWork landed.",
		DesignPath:     "/tmp/design.md",
		VerifyCommands: []string{"go test ./..."},
	})
	require.NoError(t, err)
	assert.Contains(t, prompt, `Integrate the parallel group "surfaces"`)
	// Each list item is its own line, and a "Phase N:" heading is not repeated.
	assert.Contains(t, prompt, "- Phase 2: Storage\n- Phase 3: API\n")
	assert.Contains(t, prompt, "- shared.txt\n- docs/llms.txt\n")
	assert.Contains(t, prompt, "Work landed.")
	assert.Contains(t, prompt, "- The binary runs the full verify (go test ./...) right after your turn and sends you "+
		"any failure.\n- The design lives at /tmp/design.md.\n")
	assert.NotContains(t, prompt, "Combined verify failed", "a conflict alone has no verify section")
	assert.Contains(t, prompt, "Do not run `go test ./...`, linters, or\n  `good-vibes check`.")
	assert.NotContains(t, prompt, "Run the tests yourself")
}

func TestDefaultFinalWorkerTemplateVerifyRules(t *testing.T) {
	t.Parallel()
	tmpl, _, err := loadPromptTemplate(finalWorkerTemplate, "", t.TempDir())
	require.NoError(t, err)
	prompt, err := renderPrompt(tmpl, finalWorkerPrompt{
		Slug:           "rate-limit-api",
		Blockers:       []string{"the seam is bypassed"},
		DesignPath:     "/tmp/design.md",
		VerifyCommands: []string{"make check"},
	})
	require.NoError(t, err)
	assert.Contains(t, prompt, "Do not run `go test ./...`, linters, or\n  `good-vibes check`.")
	assert.Contains(t, prompt, "- The binary runs the final verify (make check) right after your turn")
	assert.NotContains(t, prompt, "Run the tests yourself")

	none, err := renderPrompt(tmpl, finalWorkerPrompt{Slug: "rate-limit-api", DesignPath: "/tmp/design.md"})
	require.NoError(t, err)
	assert.Contains(t, none, "- The binary has no final verify commands for this project.")
}
