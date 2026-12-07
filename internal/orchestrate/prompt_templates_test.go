package orchestrate

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
)

// loadConfigPrompts loads prompts for a config with no saved run settings.
func loadConfigPrompts(cfg config.Config, projectDir string) (promptSet, error) {
	return loadReviewPrompts(cfg, PolicyFor(nil, cfg), projectDir, nil, "")
}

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

	prompts, err := loadConfigPrompts(cfg, dir)
	require.NoError(t, err)
	assert.Contains(t, prompts.contextFor(prompts.stack), "# Universal rules")
	assert.NotContains(t, prompts.contextFor(prompts.stack), "name: coding-standards")

	reviewer, err := renderPrompt(prompts.reviewer, reviewerPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    "claude:top",
		Number:      1,
		Task:        "First task",
		Diff:        testDiffView(),
		Verify:      "ok",
		Scope:       reviewScopeTask,
		Proposal:    "# Proposal",
		Design:      "# Design",
		VerdictPath: "/tmp/review.md",
		Context:     prompts.contextFor(prompts.stack),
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
		Context:     prompts.contextFor(prompts.stack),
	})
	require.NoError(t, err)
	assert.Contains(t, handoff, "## Review standards")
	assert.Contains(t, handoff, "Name the rule in every finding.")
}

// TestReviewPromptsShipBuiltinStandards pins the default review_context entry:
// every reviewer kind opens on the embedded standards, and review-stage lens
// guidance follows them.
func TestReviewPromptsShipBuiltinStandards(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "docs", "lenses", "threat.md"),
		[]byte("Judge what an attacker can reach.\n")))
	cfg := config.Config{
		Implement: config.ImplementConfig{ReviewContext: []string{"@default"}},
		Lenses: map[string]config.LensConfig{
			"threat": {Title: "Threat model", Guidance: "docs/lenses/threat.md"},
		},
	}
	prompts, err := loadConfigPrompts(cfg, dir)
	require.NoError(t, err)
	assert.True(
		t,
		strings.HasPrefix(prompts.contextFor(prompts.stack), "# Coding standards"),
		"the built-in standards come first",
	)
	assert.Less(
		t,
		strings.Index(prompts.contextFor(prompts.stack), "# Coding standards"),
		strings.Index(
			prompts.contextFor(prompts.stack),
			"### Lens: Threat model",
		),
		"lens guidance follows the standards",
	)

	for _, scope := range []string{reviewScopeTask, reviewScopePhase} {
		text, err := renderPrompt(prompts.reviewer, reviewerPrompt{
			Slug:        "rate-limit-api",
			Task:        "First task",
			Diff:        testDiffView(),
			Verify:      "ok",
			Scope:       scope,
			VerdictPath: "/tmp/review.md",
			Context:     prompts.contextFor(prompts.stack),
		})
		require.NoError(t, err)
		assert.Contains(t, text, "# Coding standards", scope)
		assert.Contains(t, text, "`REVIEW.md` rules win", scope)
		assert.Contains(t, text, "### Lens: Threat model", scope)
	}

	handoff, err := renderPrompt(prompts.handoff, handoffReviewPrompt{
		Slug:        "rate-limit-api",
		Phase:       phaseOne(),
		Handoff:     "# Phase 1 handoff",
		VerdictPath: "/tmp/handoff.md",
		Context:     prompts.contextFor(prompts.stack),
	})
	require.NoError(t, err)
	assert.Contains(t, handoff, "# Coding standards")
	assert.Contains(t, handoff, "`REVIEW.md` rules win")

	final := finalReviewerPrompt{
		Slug:        "rate-limit-api",
		VerdictPath: "/tmp/final.md",
		Context:     prompts.contextFor(prompts.stack),
	}
	system, err := renderPrompt(prompts.finalReviewerSystem, final)
	require.NoError(t, err)
	assert.Contains(t, system, "# Coding standards")
	assert.Contains(t, system, "`REVIEW.md` rules win")
}

func TestReviewPromptsCarryReviewLenses(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "docs", "lenses", "threat-model.md"), []byte(`---
title: Internal note
---

Name the attacker and the asset.
`)))
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "design-lens.md"), []byte("Design only.\n")))
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "standards.md"), []byte("Apply the rules.\n")))
	cfg := config.Config{
		Implement: config.ImplementConfig{ReviewContext: []string{"standards.md"}},
		Lenses: map[string]config.LensConfig{
			"threat-model": {
				Title:    "Threat model",
				Guidance: "docs/lenses/threat-model.md",
			},
			"design-detail": {
				Title:    "Design detail",
				Guidance: "design-lens.md",
				Stages:   []string{config.LensStageDesign},
			},
		},
	}

	prompts, err := loadConfigPrompts(cfg, dir)
	require.NoError(t, err)
	assert.Contains(t, prompts.contextFor(prompts.stack), "Apply the rules.")
	assert.Contains(t, prompts.contextFor(prompts.stack), "### Lens: Threat model")
	assert.Contains(t, prompts.contextFor(prompts.stack), "Name the attacker and the asset.")
	assert.NotContains(t, prompts.contextFor(prompts.stack), "title: Internal note", "front matter is dropped")
	assert.NotContains(t, prompts.contextFor(prompts.stack), "### Lens: Design detail", "a non-review lens stays out")
	assert.Less(t, strings.Index(prompts.contextFor(prompts.stack), "Apply the rules."),
		strings.Index(prompts.contextFor(prompts.stack), "### Lens: Threat model"),
		"lenses come after the review context files")

	reviewer, err := renderPrompt(prompts.reviewer, reviewerPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    "claude:top",
		Number:      1,
		Task:        "First task",
		Verify:      "ok",
		Scope:       reviewScopeTask,
		VerdictPath: "/tmp/review.md",
		Context:     prompts.contextFor(prompts.stack),
	})
	require.NoError(t, err)
	assert.Contains(t, reviewer, "### Lens: Threat model")
	assert.Contains(t, reviewer, "Name the attacker and the asset.")

	handoff, err := renderPrompt(prompts.handoff, handoffReviewPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    "claude:top",
		Number:      1,
		Phase:       phaseOne(),
		Handoff:     "# Phase 1 handoff",
		VerdictPath: "/tmp/handoff.md",
		Context:     prompts.contextFor(prompts.stack),
	})
	require.NoError(t, err)
	assert.Contains(t, handoff, "### Lens: Threat model")
	assert.Contains(t, handoff, "Name the attacker and the asset.")

	final, err := renderPrompt(prompts.finalReviewer, finalReviewerPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    "claude:top",
		Number:      1,
		VerdictPath: "/tmp/final.md",
		Context:     prompts.contextFor(prompts.stack),
	})
	require.NoError(t, err)
	assert.NotContains(t, final, "### Lens: Threat model", "standards live in the system text")

	system, err := renderPrompt(prompts.finalReviewerSystem, finalReviewerPrompt{
		Slug:     "rate-limit-api",
		Reviewer: "claude:top",
		Number:   1,
		Context:  prompts.contextFor(prompts.stack),
	})
	require.NoError(t, err)
	assert.Contains(t, system, "### Lens: Threat model")
	assert.Contains(t, system, "Name the attacker and the asset.")
}

func TestLoadReviewPromptsRejectsOverrideWithoutContextForLenses(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		file   string
		label  string
		config config.PromptConfig
	}{
		{
			name:  "reviewer",
			file:  "reviewer.md",
			label: "implement.prompts.reviewer",
			config: config.PromptConfig{
				Reviewer: "reviewer.md",
			},
		},
		{
			name:  "handoff reviewer",
			file:  "handoff.md",
			label: "implement.prompts.handoff_reviewer",
			config: config.PromptConfig{
				HandoffReviewer: "handoff.md",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			require.NoError(t, fsx.WriteFile(filepath.Join(dir, "guidance.md"), []byte("Check the asset.\n")))
			require.NoError(t, fsx.WriteFile(filepath.Join(dir, tt.file), []byte("# Custom {{.Slug}}\n")))
			cfg := config.Config{
				Implement: config.ImplementConfig{Prompts: tt.config},
				Lenses: map[string]config.LensConfig{
					"threat-model": {Title: "Threat model", Guidance: "guidance.md"},
				},
			}

			_, err := loadConfigPrompts(cfg, dir)

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.label)
			assert.Contains(t, err.Error(), ".Context")
			assert.Contains(t, err.Error(), "the review lenses")
		})
	}
}

func TestLoadReviewPromptsStopsOnBrokenLens(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cfg := config.Config{Lenses: map[string]config.LensConfig{
		"threat-model": {Title: "Threat model", Guidance: "docs/missing.md"},
	}}

	_, err := loadConfigPrompts(cfg, dir)

	require.Error(t, err)
	assert.Contains(t, err.Error(), `lens "threat-model"`)
	assert.Contains(t, err.Error(), "read guidance docs/missing.md")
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
	prompts, err := loadConfigPrompts(cfg, dir)
	require.NoError(t, err)
	require.NotEmpty(t, prompts.contextFor(prompts.stack))

	firstReview := reviewerPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    "claude:top",
		Number:      1,
		Task:        "First task",
		Diff:        testDiffView(),
		Verify:      "ok",
		Scope:       reviewScopeTask,
		VerdictPath: "/tmp/review.md",
		Context:     prompts.contextFor(prompts.stack),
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
	assert.Contains(t, reviewer, "## Verify")
	assert.Contains(t, reviewer, "## Verdict")

	firstHandoff := handoffReviewPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    "claude:top",
		Number:      1,
		Phase:       phaseOne(),
		Handoff:     "# Phase 1 handoff",
		VerdictPath: "/tmp/handoff.md",
		Context:     prompts.contextFor(prompts.stack),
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

// TestDefaultFinalReviewerTemplateOmitsDocs checks that the embedded final
// reviewer leaves docs to the docs pass: no map, no impact list, no doc rules,
// and no Docs rank.
func TestDefaultFinalReviewerTemplateOmitsDocs(t *testing.T) {
	t.Parallel()
	prompts, err := loadConfigPrompts(config.Config{}, t.TempDir())
	require.NoError(t, err)
	assert.False(t, prompts.finalDocsAsked, "the default template is not held to doc verdicts")

	data := finalReviewerPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    "claude:top",
		Number:      1,
		VerdictPath: "/tmp/final.md",
		DocsMap:     "# demo\n\n## Concept\n\n- [Limits](concepts/limits.md): How limits apply.\n",
		TouchedDocs: []string{"docs/concepts/limits.md"},
		ImpactDocs: []docs.ImpactDoc{{
			Rel:     "docs/concepts/living-docs.md",
			Entries: []string{"internal/docs"},
			Changed: []string{"internal/docs/lint.go", "internal/docs/names.go"},
		}},
	}
	prompt, err := renderPrompt(prompts.finalReviewer, data)
	require.NoError(t, err)
	system, err := renderPrompt(prompts.finalReviewerSystem, data)
	require.NoError(t, err)
	for name, text := range map[string]string{"turn": prompt, "system": system} {
		assert.NotContains(t, text, "## Docs to check", name)
		assert.NotContains(t, text, "## Docs checked", name)
		assert.NotContains(t, text, "## Docs\n", name)
		assert.NotContains(t, text, "[Limits](concepts/limits.md)", name)
		assert.NotContains(t, text, "Cross-doc duplication", name)
		assert.NotContains(t, text, "Code-retelling in `docs/`", name)
		assert.NotContains(t, text, "Glossary scope", name)
	}
	assert.Contains(t, system, "Correctness, Architecture/Design, Tests, Performance, Naming/Comments")
}

// TestDefaultFinalReviewerDocsTemplate checks that the doc re-ask prompt names
// the reviewer, the skipped docs, the diff, and the file to write, so it works
// on a resumed session and on a fresh conversation.
func TestDefaultFinalReviewerDocsTemplate(t *testing.T) {
	t.Parallel()
	prompts, err := loadConfigPrompts(config.Config{}, t.TempDir())
	require.NoError(t, err)

	prompt, err := renderPrompt(prompts.finalReviewerDocs, finalReviewerDocsPrompt{
		Slug:     "rate-limit-api",
		Reviewer: "claude:top",
		Number:   2,
		MissingDocs: []docs.ImpactDoc{{
			Rel:     "docs/concepts/living-docs.md",
			Entries: []string{"internal/docs"},
			Changed: []string{"internal/docs/lint.go"},
		}},
		Diff: diffView{
			Dir:        "/tmp/diffs/final-r1",
			IndexPath:  "/tmp/diffs/final-r1/index.md",
			SourcePath: "/tmp/diffs/final-r1/source.diff",
		},
		OutputPath: "/tmp/final-review-2-docs.md",
	})
	require.NoError(t, err)
	assert.Contains(t, prompt, "Your final review left these docs")
	assert.NotContains(t, prompt, "claude:top", "no per-session reviewer metadata")
	assert.Contains(t, prompt, "- docs/concepts/living-docs.md (internal/docs: lint.go)")
	assert.Contains(t, prompt, "/tmp/diffs/final-r1")
	assert.Contains(t, prompt, "/tmp/final-review-2-docs.md")
	assert.Contains(t, prompt, "## Docs checked")
}

// TestDefaultFinalDocsTemplate checks that the docs pass names the impact list,
// the touched docs, the map, the doc rules, and the verdict file.
func TestDefaultFinalDocsTemplate(t *testing.T) {
	t.Parallel()
	prompts, err := loadConfigPrompts(config.Config{}, t.TempDir())
	require.NoError(t, err)

	data := finalDocsPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    "docs:claude:top",
		DocsMap:     "# demo\n\n## Concept\n\n- [Limits](concepts/limits.md): How limits apply.\n",
		TouchedDocs: []string{"docs/concepts/limits.md"},
		ImpactDocs: []docs.ImpactDoc{{
			Rel:     "docs/concepts/living-docs.md",
			Entries: []string{"internal/docs"},
			Changed: []string{"internal/docs/lint.go"},
		}},
		Diff: diffView{
			Dir:        "/tmp/diffs/final-r1",
			IndexPath:  "/tmp/diffs/final-r1/index.md",
			SourcePath: "/tmp/diffs/final-r1/source.diff",
		},
		VerdictPath: "/tmp/final-docs-r1.md",
		Fresh:       true,
	}
	prompt, err := renderPrompt(prompts.finalDocs, data)
	require.NoError(t, err)
	assert.Contains(t, prompt, "## Docs to check")
	assert.Contains(t, prompt, "- docs/concepts/living-docs.md (internal/docs: lint.go)")
	assert.Contains(t, prompt, "This change touched: docs/concepts/limits.md")
	assert.Contains(t, prompt, "/tmp/final-docs-r1.md")
	assert.Contains(t, prompt, "done file")
	assert.Contains(t, prompt, "written last")

	system, err := renderPrompt(prompts.finalDocsSystem, data)
	require.NoError(t, err)
	assert.Contains(t, system, "Cross-doc duplication")
	assert.Contains(t, system, "Code-retelling in `docs/`")
	assert.Contains(t, system, "Glossary scope")
	assert.NotContains(t, system, "docs:claude:top", "no per-session reviewer metadata")
	assert.Contains(t, system, "every listed doc still holds")
}

// TestDefaultReviewPromptsAllowDoneFile pins that every review template leaves
// room for the done file the runner appends to a hosted turn. A reviewer that
// follows its template writes the done file last instead of stopping at its
// verdict and sitting out the nudge cap.
func TestDefaultReviewPromptsAllowDoneFile(t *testing.T) {
	t.Parallel()
	prompts, err := loadConfigPrompts(config.Config{}, t.TempDir())
	require.NoError(t, err)

	reviewer, err := renderPrompt(prompts.reviewer, reviewerPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    "claude:top",
		Number:      1,
		Task:        "First task",
		Diff:        testDiffView(),
		Verify:      "ok",
		Scope:       reviewScopeTask,
		VerdictPath: "/tmp/review.md",
	})
	require.NoError(t, err)

	handoff, err := renderPrompt(prompts.handoff, handoffReviewPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    "claude:top",
		Number:      1,
		Phase:       phaseOne(),
		Handoff:     "# Phase 1 handoff",
		VerdictPath: "/tmp/handoff.md",
	})
	require.NoError(t, err)

	final, err := renderPrompt(prompts.finalReviewer, finalReviewerPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    "claude:top",
		Number:      1,
		Diff:        testDiffView(),
		VerdictPath: "/tmp/final.md",
	})
	require.NoError(t, err)

	finalDocs, err := renderPrompt(prompts.finalReviewerDocs, finalReviewerDocsPrompt{
		Slug:     "rate-limit-api",
		Reviewer: "claude:top",
		Number:   1,
		MissingDocs: []docs.ImpactDoc{{
			Rel: "docs/concepts/living-docs.md",
		}},
		Diff:       testDiffView(),
		OutputPath: "/tmp/final-review-1-docs.md",
	})
	require.NoError(t, err)

	docsPass, err := renderPrompt(prompts.finalDocs, finalDocsPrompt{
		Slug:     "rate-limit-api",
		Reviewer: "docs:claude:top",
		Diff:     testDiffView(),
	})
	require.NoError(t, err)

	for name, prompt := range map[string]string{
		"reviewer":   reviewer,
		"handoff":    handoff,
		"final":      final,
		"final docs": finalDocs,
		"docs pass":  docsPass,
	} {
		assert.NotContains(t, prompt, "nothing else", name)
		assert.NotContains(t, prompt, "stop your turn immediately", name)
		assert.Contains(t, prompt, "done file", name)
		assert.Contains(t, prompt, "prompt names one", name)
		assert.Contains(t, prompt, "written last", name)
	}
}

func TestLoadReviewPromptsDetectsImpactDocs(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "plain.md"), []byte(
		"# Custom final review for {{.Slug}}\n",
	)))
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "docs.md"), []byte(
		"# Custom final review for {{.Slug}}\n\n{{if .ImpactDocs}}{{.ImpactDocList}}{{end}}\n",
	)))

	plain, err := loadConfigPrompts(config.Config{Implement: config.ImplementConfig{
		Prompts: config.PromptConfig{FinalReviewer: "plain.md"},
	}}, dir)
	require.NoError(t, err)
	assert.False(t, plain.finalDocsAsked, "a template that never renders the list is not held to verdicts")

	asked, err := loadConfigPrompts(config.Config{Implement: config.ImplementConfig{
		Prompts: config.PromptConfig{FinalReviewer: "docs.md"},
	}}, dir)
	require.NoError(t, err)
	assert.True(t, asked.finalDocsAsked)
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

	prompts, err := loadConfigPrompts(cfg, dir)
	require.NoError(t, err)

	worker, err := renderPrompt(prompts.finalWorker, finalWorkerPrompt{Slug: "rate-limit-api"})
	require.NoError(t, err)
	assert.Contains(t, worker, "# Custom final worker for rate-limit-api")

	reviewer, err := renderPrompt(prompts.finalReviewer, finalReviewerPrompt{
		Slug:    "rate-limit-api",
		Context: prompts.contextFor(prompts.stack),
	})
	require.NoError(t, err)
	assert.Contains(t, reviewer, "# Custom final review for rate-limit-api")
	assert.Contains(t, reviewer, "Apply the rules.")
}

// TestFinalReviewerOverrideKeepsSystemStandards pins that a turn-only override
// cannot drop the review standards: they live in the embedded system text.
func TestFinalReviewerOverrideKeepsSystemStandards(t *testing.T) {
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

	prompts, err := loadConfigPrompts(cfg, dir)
	require.NoError(t, err)
	system, err := renderPrompt(prompts.finalReviewerSystem, finalReviewerPrompt{
		Slug:    "rate-limit-api",
		Context: prompts.contextFor(prompts.stack),
	})
	require.NoError(t, err)
	assert.Contains(t, system, "Apply the rules.")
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

	prompts, err := loadConfigPrompts(cfg, dir)
	require.NoError(t, err)
	reviewer, err := renderPrompt(prompts.reviewer, reviewerPrompt{
		Task:    "First task",
		Scope:   reviewScopeTask,
		Context: prompts.contextFor(prompts.stack),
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

	_, err := loadConfigPrompts(cfg, dir)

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
		Phase:      change.Phase{Number: 3, Name: "API"},
		Conflicts:  []string{"shared.txt", "docs/llms.txt"},
		Handoffs:   "## Phase 2\n\nWork landed.",
		DesignPath: "/tmp/design.md",
		Checks: checksSection(
			[]config.CheckConfig{{Name: "test", Run: "go test ./...", Quick: "go test ./pkg/", Fix: true}},
		),
	})
	require.NoError(t, err)
	assert.Contains(t, prompt, `Integrate the parallel group "surfaces"`)
	// Each list item is its own line, and a "Phase N:" heading is not repeated.
	assert.Contains(t, prompt, "- Phase 2: Storage\n- Phase 3: API\n")
	assert.Contains(t, prompt, "- shared.txt\n- docs/llms.txt\n")
	assert.Contains(t, prompt, "Work landed.")
	assert.Contains(t, prompt, "- The design lives at /tmp/design.md.\n")
	assert.Contains(t, prompt,
		"- test: `go test ./...` (quick: `go test ./pkg/`) (fixing)\n")
	assert.Contains(t, prompt, "Fixing checks run first, one at a time in config order")
	assert.NotContains(t, prompt, "Run only the package tests you touch")
	assert.NotContains(t, prompt, "Combined verify failed", "a conflict alone has no verify section")
	assert.NotContains(t, prompt, "## Commit note", "NotePath is optional")

	withNote, err := renderPrompt(tmpl, integrationPrompt{
		Slug:       "rate-limit-api",
		Group:      change.Group{Name: "surfaces", Phases: []change.Phase{{Number: 2, Name: "Storage"}}},
		Phase:      change.Phase{Number: 2, Name: "Storage"},
		NotePath:   "changes/rate-limit-api/handoffs/notes/integrate-surfaces.md",
		DesignPath: "/tmp/design.md",
	})
	require.NoError(t, err)
	assert.Contains(t, withNote, "## Commit note")
	assert.Contains(t, withNote, "changes/rate-limit-api/handoffs/notes/integrate-surfaces.md")
	assert.Contains(t, withNote, "## Commit")

	failed, err := renderPrompt(tmpl, integrationPrompt{
		Slug:       "rate-limit-api",
		Group:      change.Group{Name: "surfaces", Phases: []change.Phase{{Number: 2, Name: "Storage"}}},
		Phase:      change.Phase{Number: 2, Name: "Storage"},
		Verify:     "combined test failed",
		DesignPath: "/tmp/design.md",
	})
	require.NoError(t, err)
	assert.Contains(t, failed,
		"Before you end your turn, re-run each failing check "+
			"with `good-vibes verify <name>` until it passes.")

	withDerived, err := renderPrompt(tmpl, integrationPrompt{
		Slug:       "rate-limit-api",
		Group:      change.Group{Name: "surfaces", Phases: []change.Phase{{Number: 2, Name: "Storage"}}},
		Phase:      change.Phase{Number: 2, Name: "Storage"},
		Conflicts:  []string{"shared.txt"},
		Derived:    []string{"docs/llms.txt"},
		DesignPath: "/tmp/design.md",
	})
	require.NoError(t, err)
	assert.Contains(t, withDerived, "- shared.txt")
	assert.NotContains(t, withDerived, "- docs/llms.txt")
	assert.Contains(t, withDerived,
		"derived files the binary regenerates: `docs/llms.txt`. Leave them alone")

	reviewOnly, err := renderPrompt(tmpl, integrationPrompt{
		Slug:       "rate-limit-api",
		Group:      change.Group{Name: "surfaces", Phases: []change.Phase{{Number: 2, Name: "Storage"}}},
		Phase:      change.Phase{Number: 2, Name: "Storage"},
		Feedback:   "the reviewer found a gap",
		DesignPath: "/tmp/design.md",
	})
	require.NoError(t, err)
	assert.Contains(t, reviewOnly, "## Feedback from the last integration round")
	assert.NotContains(t, reviewOnly, "Before you end your turn",
		"a review-only round has no failing check to re-run")

	gateFailed, err := renderPrompt(tmpl, integrationPrompt{
		Slug:       "rate-limit-api",
		Group:      change.Group{Name: "surfaces", Phases: []change.Phase{{Number: 2, Name: "Storage"}}},
		Phase:      change.Phase{Number: 2, Name: "Storage"},
		Feedback:   "the test still fails",
		DesignPath: "/tmp/design.md",
		GateFailed: true,
	})
	require.NoError(t, err)
	assert.Contains(t, gateFailed,
		"Before you end your turn, re-run each failing check "+
			"with `good-vibes verify <name>` until it passes.")
}

func TestDefaultIntegrationTemplateCarriesHandRuns(t *testing.T) {
	t.Parallel()
	tmpl, _, err := loadPromptTemplate(integrationTemplate, "", t.TempDir())
	require.NoError(t, err)
	prompt, err := renderPrompt(tmpl, integrationPrompt{
		Slug:       "rate-limit-api",
		Group:      change.Group{Name: "surfaces", Phases: []change.Phase{{Number: 2, Name: "Storage"}}},
		Phase:      change.Phase{Number: 2, Name: "Storage"},
		DesignPath: "/tmp/design.md",
		HandRuns:   []HandRun{{Command: "go test -short ./...", Check: "test", Count: 1, DurationMS: 5000}},
	})
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(prompt, "## Checks you ran by hand"))
	assert.Contains(t, prompt, "A pass it records is reused by the gate.")
}

func TestDefaultFinalWorkerTemplateCarriesHandRuns(t *testing.T) {
	t.Parallel()
	tmpl, _, err := loadPromptTemplate(finalWorkerTemplate, "", t.TempDir())
	require.NoError(t, err)
	prompt, err := renderPrompt(tmpl, finalWorkerPrompt{
		Slug:       "rate-limit-api",
		DesignPath: "/tmp/design.md",
		HandRuns: []HandRun{{
			Command: "go test -race ./internal/orchestrate/", Check: "race", Final: true, Count: 1, DurationMS: 61000,
		}},
	})
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(prompt, "## Checks you ran by hand"))
	assert.Contains(t, prompt, "Run a narrow form with `good-vibes verify --exec -- go test -race")
}

func TestDefaultIntegrationTemplateSyncBlock(t *testing.T) {
	t.Parallel()
	tmpl, _, err := loadPromptTemplate(integrationTemplate, "", t.TempDir())
	require.NoError(t, err)
	prompt, err := renderPrompt(tmpl, integrationPrompt{
		Slug:       "rate-limit-api",
		Sync:       &integrationSync{Branch: "main", From: "a1b2c3d", To: "d4e5f6a"},
		Conflicts:  []string{"shared.txt"},
		DesignPath: "/tmp/design.md",
	})
	require.NoError(t, err)
	assert.Contains(t, prompt, "# Sync the run with main")
	assert.Contains(t, prompt, "moved from `a1b2c3d` to `d4e5f6a`")
	assert.Contains(t, prompt, "- shared.txt")
	assert.Contains(t, prompt, "base's changes are already reviewed")
	assert.NotContains(t, prompt, "## Phases in this group")
	assert.NotContains(t, prompt, "## Commit note", "NotePath is optional")
}

// reviewSamplePrompts renders one sample of each of the five embedded reviewer
// prompts with the given per-session metadata, so tests can compare what each
// template does with the reviewer, number, prompt path, and verdict path.
func reviewSamplePrompts(t *testing.T, prompts promptSet, number int, reviewer, verdictPath string) map[string]string {
	t.Helper()
	view := testDiffView()
	view.PromptPath = "/tmp/saved-9.prompt.md"
	impact := []docs.ImpactDoc{{
		Rel:     "docs/concepts/living-docs.md",
		Entries: []string{"internal/docs"},
		Changed: []string{"internal/docs/lint.go"},
	}}

	reviewerText, err := renderPrompt(prompts.reviewer, reviewerPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    reviewer,
		Number:      number,
		Task:        "First task",
		Diff:        view,
		Verify:      "ok",
		Scope:       reviewScopeTask,
		Proposal:    "# Proposal",
		Design:      "# Design",
		VerdictPath: verdictPath,
		Context:     "Apply the rules.",
	})
	require.NoError(t, err)

	handoffText, err := renderPrompt(prompts.handoff, handoffReviewPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    reviewer,
		Number:      number,
		Phase:       phaseOne(),
		Handoff:     "# Handoff",
		Proposal:    "# Proposal",
		Design:      "# Design",
		VerdictPath: verdictPath,
		Context:     "Apply the rules.",
	})
	require.NoError(t, err)

	finalText, err := renderPrompt(prompts.finalReviewer, finalReviewerPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    reviewer,
		Number:      number,
		Proposal:    "# Proposal",
		Design:      "# Design",
		Handoffs:    "# Handoffs",
		Verify:      "ok",
		Diff:        view,
		VerdictPath: verdictPath,
	})
	require.NoError(t, err)

	finalDocsText, err := renderPrompt(prompts.finalDocs, finalDocsPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    reviewer,
		DocsMap:     "# Docs",
		TouchedDocs: []string{"docs/concepts/living-docs.md"},
		ImpactDocs:  impact,
		Diff:        view,
		VerdictPath: verdictPath,
		Fresh:       true,
	})
	require.NoError(t, err)

	finalSystemText, err := renderPrompt(prompts.finalReviewerSystem, finalReviewerPrompt{
		Slug:     "rate-limit-api",
		Reviewer: reviewer,
		Number:   number,
		Context:  "Apply the rules.",
	})
	require.NoError(t, err)

	finalDocsSystemText, err := renderPrompt(prompts.finalDocsSystem, finalDocsPrompt{
		Slug:     "rate-limit-api",
		Reviewer: "docs:" + reviewer,
	})
	require.NoError(t, err)

	docsReaskText, err := renderPrompt(prompts.finalReviewerDocs, finalReviewerDocsPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    reviewer,
		Number:      number,
		MissingDocs: impact,
		Diff:        view,
		OutputPath:  verdictPath,
	})
	require.NoError(t, err)

	return map[string]string{
		"reviewer":     reviewerText,
		"handoff":      handoffText,
		"final":        finalText,
		"final docs":   finalDocsText,
		"docs re-ask":  docsReaskText,
		"final system": finalSystemText,
		"docs system":  finalDocsSystemText,
	}
}

// commonPromptPrefix returns the bytes two prompts share before they differ.
func commonPromptPrefix(a, b string) string {
	limit := min(len(a), len(b))
	i := 0
	for i < limit && a[i] == b[i] {
		i++
	}
	return a[:i]
}

// TestReviewerTemplatesOmitSessionMetadata pins that the embedded reviewer
// templates, including the run-constant system text, keep the reviewer number,
// reviewer name, saved prompt path, and reviewer front-matter line out of the
// prompt, so parallel reviewers and later sessions can share a prefix.
func TestReviewerTemplatesOmitSessionMetadata(t *testing.T) {
	t.Parallel()
	prompts, err := loadConfigPrompts(config.Config{}, t.TempDir())
	require.NoError(t, err)

	for name, prompt := range reviewSamplePrompts(t, prompts, 9, "claude:top-unique", "/tmp/verdict-9.md") {
		assert.NotContains(t, prompt, "claude:top-unique", name)
		assert.NotContains(t, prompt, "reviewer 9", name)
		assert.NotContains(t, prompt, "/tmp/saved-9.prompt.md", name)
		assert.NotContains(t, prompt, "reviewer:", name)
	}
}

// TestReviewerTemplatesShareStablePrefix checks that two parallel reviewers on
// the same task or phase render the same bytes through the last shared section,
// differing only in the per-session `## Before you stop` tail. The system text
// is identical in full because it carries no per-session value.
func TestReviewerTemplatesShareStablePrefix(t *testing.T) {
	t.Parallel()
	prompts, err := loadConfigPrompts(config.Config{}, t.TempDir())
	require.NoError(t, err)

	first := reviewSamplePrompts(t, prompts, 1, "claude:top", "/tmp/review-1.md")
	second := reviewSamplePrompts(t, prompts, 2, "other:top", "/tmp/review-2.md")
	stable := map[string]string{
		"reviewer":   "## Design",
		"handoff":    "## Design",
		"final":      "## Design",
		"final docs": "## Diff since the run base",
	}
	for name, marker := range stable {
		prefix := commonPromptPrefix(first[name], second[name])
		assert.Contains(t, prefix, marker, name)
		assert.Contains(t, prefix, "## Before you stop", name)
		assert.NotContains(t, prefix, "/tmp/review-1.md", name)
		assert.NotContains(t, prefix, "/tmp/review-2.md", name)
	}
	for _, name := range []string{"final system", "docs system"} {
		assert.Equal(t, first[name], second[name], name)
	}
}

func TestDefaultFinalWorkerTemplateVerifyRules(t *testing.T) {
	t.Parallel()
	tmpl, _, err := loadPromptTemplate(finalWorkerTemplate, "", t.TempDir())
	require.NoError(t, err)
	prompt, err := renderPrompt(tmpl, finalWorkerPrompt{
		Slug:       "rate-limit-api",
		Issues:     []string{"the seam is bypassed"},
		DesignPath: "/tmp/design.md",
		Checks: finalChecksSection([]config.CheckConfig{
			{Name: "race", Run: "go test -race ./..."},
		}),
	})
	require.NoError(t, err)
	assert.NotContains(t, prompt, "Run only the package tests you touch")
	assert.Contains(t, prompt, "- race: `go test -race ./...`\n")
	assert.Contains(t, prompt,
		"Run a check through the binary: `good-vibes verify --exec -- go test -race ./...`.")
	assert.NotContains(t, prompt, "Before you end your turn")

	none, err := renderPrompt(tmpl, finalWorkerPrompt{
		Slug:       "rate-limit-api",
		DesignPath: "/tmp/design.md",
		Checks:     finalChecksSection(nil),
	})
	require.NoError(t, err)
	assert.Contains(t, none, "This project configures no checks.")
	assert.NotContains(t, none, "## Commit note", "NotePath is optional")

	withNote, err := renderPrompt(tmpl, finalWorkerPrompt{
		Slug:       "rate-limit-api",
		NotePath:   "changes/rate-limit-api/handoffs/notes/final-fix.md",
		DesignPath: "/tmp/design.md",
	})
	require.NoError(t, err)
	assert.Contains(t, withNote, "## Commit note")
	assert.Contains(t, withNote, "changes/rate-limit-api/handoffs/notes/final-fix.md")
	assert.Contains(t, withNote, "## Commit")

	noDesign, err := renderPrompt(tmpl, finalWorkerPrompt{
		Slug:   "rate-limit-api",
		Checks: finalChecksSection(nil),
	})
	require.NoError(t, err)
	assert.NotContains(t, noDesign, "The design lives at", "an empty DesignPath renders no line")
}

// TestDefaultFinalWorkerTemplatePutsStaticSectionsFirst pins that the final
// worker's rules, checks, and commit guidance lead, then the change context,
// with the verify failures and note path last.
func TestDefaultFinalWorkerTemplatePutsStaticSectionsFirst(t *testing.T) {
	t.Parallel()
	tmpl, _, err := loadPromptTemplate(finalWorkerTemplate, "", t.TempDir())
	require.NoError(t, err)
	prompt, err := renderPrompt(tmpl, finalWorkerPrompt{
		Slug:       "rate-limit-api",
		Verify:     "go test ./... failed",
		Proposal:   "# Proposal",
		Design:     "# Design",
		Handoffs:   "# Handoffs",
		DesignPath: "/tmp/design.md",
		NotePath:   "/tmp/note.md",
		Checks:     finalChecksSection(nil),
	})
	require.NoError(t, err)

	sections := map[string]int{
		"rules":    strings.Index(prompt, "## Rules"),
		"checks":   strings.Index(prompt, "## Checks"),
		"commit":   strings.Index(prompt, "## Commit note"),
		"change":   strings.Index(prompt, "## Change"),
		"proposal": strings.Index(prompt, "## Proposal"),
		"design":   strings.Index(prompt, "## Design"),
		"handoffs": strings.Index(prompt, "## Phase handoffs"),
		"problem":  strings.Index(prompt, "## Problem"),
		"note":     strings.Index(prompt, "/tmp/note.md"),
	}
	for name, at := range sections {
		require.Positive(t, at, "%s missing from:\n%s", name, prompt)
	}
	assert.Less(t, sections["rules"], sections["problem"])
	assert.Less(t, sections["checks"], sections["problem"])
	assert.Less(t, sections["commit"], sections["change"])
	assert.Less(t, sections["change"], sections["proposal"])
	assert.Less(t, sections["proposal"], sections["design"])
	assert.Less(t, sections["design"], sections["handoffs"])
	assert.Less(t, sections["handoffs"], sections["problem"])
	assert.Less(t, sections["problem"], sections["note"], "the note path comes last")
}

// promptReviewRepo commits files into a fresh repo and returns it with its head.
func promptReviewRepo(t *testing.T, files map[string]string) (*gitx.Repo, string) {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) {
		//nolint:gosec // test helper with fixed arguments
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	git("init", "-q")
	git("config", "user.email", "test@example.com")
	git("config", "user.name", "Test")
	for name, content := range files {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	}
	git("add", "-A")
	git("-c", "commit.gpgsign=false", "commit", "-q", "-m", "fixture")
	repo := gitx.New(dir)
	head, err := repo.Head()
	require.NoError(t, err)
	return repo, head
}

// TestReviewPromptsReadRootReviewFile pins that the root REVIEW.md joins the
// stable context for fresh sessions.
func TestReviewPromptsReadRootReviewFile(t *testing.T) {
	t.Parallel()
	repo, head := promptReviewRepo(t, map[string]string{
		"REVIEW.md": "Root rule.\n",
	})
	cfg := config.Config{Implement: config.ImplementConfig{ReviewContext: []string{"@default"}}}
	prompts, err := loadReviewPrompts(cfg, PolicyFor(nil, cfg), t.TempDir(), repo, head)
	require.NoError(t, err)
	assert.True(t, strings.HasSuffix(prompts.contextFor(prompts.stack), "Root rule."),
		"the root REVIEW.md follows the standards")
	require.NotNil(t, prompts.stack.Root)
	assert.Equal(t, head, prompts.stack.Root.Origin)
}

// TestReviewOverrideNeedsRulesWhenNestedReviewFileExists checks the guard: a
// custom reviewer, handoff, or final template must render .Rules when the base
// holds a nested REVIEW.md, and loads without .Rules when it holds none.
func TestReviewOverrideNeedsRulesWhenNestedReviewFileExists(t *testing.T) {
	t.Parallel()
	templates := []struct {
		name    string
		label   string
		prompts func(string) config.PromptConfig
	}{
		{
			name:  "reviewer",
			label: "implement.prompts.reviewer",
			prompts: func(path string) config.PromptConfig {
				return config.PromptConfig{Reviewer: path}
			},
		},
		{
			name:  "handoff reviewer",
			label: "implement.prompts.handoff_reviewer",
			prompts: func(path string) config.PromptConfig {
				return config.PromptConfig{HandoffReviewer: path}
			},
		},
		{
			name:  "final reviewer",
			label: "implement.prompts.final_reviewer",
			prompts: func(path string) config.PromptConfig {
				return config.PromptConfig{FinalReviewer: path}
			},
		},
	}
	for _, tt := range templates {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			template := filepath.Join(dir, "custom.md")
			require.NoError(t, fsx.WriteFile(template, []byte("{{.Context}}\n")))
			cfg := config.Config{Implement: config.ImplementConfig{
				ReviewContext: []string{"@default"},
				Prompts:       tt.prompts(template),
			}}

			plainRepo, plainHead := promptReviewRepo(t, map[string]string{
				"REVIEW.md": "Root rule.\n",
			})
			_, err := loadReviewPrompts(cfg, PolicyFor(nil, cfg), dir, plainRepo, plainHead)
			require.NoError(t, err, "a base with no nested file needs no .Rules")

			repo, head := promptReviewRepo(t, map[string]string{
				"internal/a/REVIEW.md": "A rule.\n",
			})
			_, err = loadReviewPrompts(cfg, PolicyFor(nil, cfg), dir, repo, head)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.label)
			assert.Contains(t, err.Error(), "internal/a/REVIEW.md")
			assert.Contains(t, err.Error(), ".Rules")

			require.NoError(t, fsx.WriteFile(template, []byte("{{.Context}}\n{{.Rules}}\n")))
			_, err = loadReviewPrompts(cfg, PolicyFor(nil, cfg), dir, repo, head)
			require.NoError(t, err, "a template that renders .Rules loads")
		})
	}
}

// TestReviewPromptRendersRules pins the turn section for nested REVIEW.md files.
func TestReviewPromptRendersRules(t *testing.T) {
	t.Parallel()
	prompts, err := loadConfigPrompts(config.Config{
		Implement: config.ImplementConfig{ReviewContext: []string{"@default"}},
	}, t.TempDir())
	require.NoError(t, err)

	text, err := renderPrompt(prompts.reviewer, reviewerPrompt{
		Slug:        "rate-limit-api",
		Scope:       reviewScopeTask,
		VerdictPath: "/tmp/review.md",
		Rules:       "### internal/a/REVIEW.md\n\nA rule.",
	})
	require.NoError(t, err)
	assert.Contains(t, text, "## Review files")
	assert.Contains(t, text, "### internal/a/REVIEW.md")
	assert.Contains(t, text, "A rule.")
	assert.Less(t, strings.Index(text, "## Verify"), strings.Index(text, "## Review files"),
		"the diff-dependent rules follow the stable sections")
	assert.Less(t, strings.Index(text, "## Review files"), strings.Index(text, "## Diff since"))

	final, err := renderPrompt(prompts.finalReviewer, finalReviewerPrompt{
		Slug:        "rate-limit-api",
		VerdictPath: "/tmp/final.md",
		Rules:       "### internal/a/REVIEW.md\n\nA rule.",
	})
	require.NoError(t, err)
	assert.Contains(t, final, "## Review files")
}
