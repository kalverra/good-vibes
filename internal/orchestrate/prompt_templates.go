package orchestrate

import (
	"embed"
	"fmt"
	"os"
	"strings"
	"text/template"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/lens"
)

const (
	reviewerTemplate        = "reviewer"
	handoffReviewerTemplate = "handoff-reviewer"
	integrationTemplate     = "integration"
	finalWorkerTemplate     = "final-worker"
	finalReviewerTemplate   = "final-reviewer"
	closeoutTemplate        = "closeout"
	// finalReviewerDocsTemplate is the embedded doc re-ask prompt. It is not
	// configurable, so it keeps its own name.
	finalReviewerDocsTemplate = "final-reviewer-docs"
)

//go:embed prompts/*.md
var promptFiles embed.FS

// promptSet is the parsed reviewer prompt templates and the context they share
// for one run.
type promptSet struct {
	reviewer      *template.Template
	handoff       *template.Template
	integration   *template.Template
	finalWorker   *template.Template
	finalReviewer *template.Template
	// closeout drafts the close-out after the final gate.
	closeout *template.Template
	// finalReviewerDocs is the embedded doc re-ask prompt. It is not
	// configurable: it is a mechanical follow-up to the final review.
	finalReviewerDocs *template.Template
	context           string
	// finalDocsAsked is true when the final reviewer template renders
	// .ImpactDocs, so the reviewer is held to a verdict for every listed doc.
	finalDocsAsked bool
}

// loadReviewPrompts reads the review context and review-stage lenses, then
// parses the reviewer and integration prompt templates. An override must render
// .Context when either source is set, so configured guidance is never silently
// dropped.
func loadReviewPrompts(cfg config.Config, projectDir string) (promptSet, error) {
	lenses, err := lens.Load(projectDir, cfg)
	if err != nil {
		return promptSet{}, err
	}
	reviewLenses := lens.For(lenses.All(), lens.StageReview)
	context, err := loadReviewContext(projectDir, cfg.Implement.ReviewContext)
	if err != nil {
		return promptSet{}, err
	}
	context = appendLensGuidance(context, reviewLenses)

	reviewer, reviewerSource, err := loadPromptTemplate(
		reviewerTemplate,
		cfg.Implement.Prompts.Reviewer,
		projectDir,
	)
	if err != nil {
		return promptSet{}, fmt.Errorf("implement.prompts.reviewer: %w", err)
	}
	if context != "" && !strings.Contains(reviewerSource, ".Context") {
		return promptSet{}, reviewContextError("implement.prompts.reviewer", cfg, reviewLenses)
	}

	handoff, handoffSource, err := loadPromptTemplate(
		handoffReviewerTemplate,
		cfg.Implement.Prompts.HandoffReviewer,
		projectDir,
	)
	if err != nil {
		return promptSet{}, fmt.Errorf("implement.prompts.handoff_reviewer: %w", err)
	}
	if context != "" && !strings.Contains(handoffSource, ".Context") {
		return promptSet{}, reviewContextError("implement.prompts.handoff_reviewer", cfg, reviewLenses)
	}

	integration, _, err := loadPromptTemplate(integrationTemplate, "", projectDir)
	if err != nil {
		return promptSet{}, fmt.Errorf("integration prompt: %w", err)
	}

	finalWorker, _, err := loadPromptTemplate(
		finalWorkerTemplate,
		cfg.Implement.Prompts.FinalWorker,
		projectDir,
	)
	if err != nil {
		return promptSet{}, fmt.Errorf("implement.prompts.final_worker: %w", err)
	}

	finalReviewer, finalReviewerSource, err := loadPromptTemplate(
		finalReviewerTemplate,
		cfg.Implement.Prompts.FinalReviewer,
		projectDir,
	)
	if err != nil {
		return promptSet{}, fmt.Errorf("implement.prompts.final_reviewer: %w", err)
	}
	if context != "" && !strings.Contains(finalReviewerSource, ".Context") {
		return promptSet{}, reviewContextError("implement.prompts.final_reviewer", cfg, reviewLenses)
	}

	finalReviewerDocs, _, err := loadPromptTemplate(finalReviewerDocsTemplate, "", projectDir)
	if err != nil {
		return promptSet{}, fmt.Errorf("final reviewer docs prompt: %w", err)
	}

	closeout, _, err := loadPromptTemplate(
		closeoutTemplate,
		cfg.Implement.Prompts.Closeout,
		projectDir,
	)
	if err != nil {
		return promptSet{}, fmt.Errorf("implement.prompts.closeout: %w", err)
	}

	return promptSet{
		reviewer:          reviewer,
		handoff:           handoff,
		integration:       integration,
		finalWorker:       finalWorker,
		finalReviewer:     finalReviewer,
		finalReviewerDocs: finalReviewerDocs,
		closeout:          closeout,
		context:           context,
		finalDocsAsked:    strings.Contains(finalReviewerSource, ".ImpactDocs"),
	}, nil
}

// appendLensGuidance puts the review-stage lens guidance after the review
// context files, so every reviewer sees the repo's own standards.
func appendLensGuidance(context string, lenses []lens.Lens) string {
	parts := make([]string, 0, len(lenses)+1)
	if context != "" {
		parts = append(parts, context)
	}
	for _, item := range lenses {
		parts = append(parts, fmt.Sprintf(
			"### Lens: %s\n\nJudge the change against this lens. A point it fails is a `## Bad` issue.\n\n%s",
			item.Title,
			item.Guidance,
		))
	}
	return strings.Join(parts, "\n\n")
}

// reviewContextError names the settings that feed an override's missing
// .Context, so the fix is visible whether the context comes from files, lenses,
// or both.
func reviewContextError(label string, cfg config.Config, reviewLenses []lens.Lens) error {
	switch {
	case len(reviewLenses) == 0:
		return fmt.Errorf(
			"%s does not use .Context; add {{.Context}} or remove implement.review_context",
			label,
		)
	case len(cfg.Implement.ReviewContext) == 0:
		return fmt.Errorf(
			"%s does not use .Context; add {{.Context}} or remove the review lenses",
			label,
		)
	default:
		return fmt.Errorf(
			"%s does not use .Context; add {{.Context}} or remove implement.review_context and the review lenses",
			label,
		)
	}
}

// loadPromptTemplate parses the embedded prompt or its configured override. It
// returns the template and the source text, which loadReviewPrompts checks for
// .Context.
func loadPromptTemplate(name, override, projectDir string) (*template.Template, string, error) {
	source, label, err := promptSource(name, override, projectDir)
	if err != nil {
		return nil, "", err
	}
	tmpl, err := template.New(name).Option("missingkey=error").Parse(source)
	if err != nil {
		return nil, "", fmt.Errorf("parse %s: %w", label, err)
	}
	return tmpl, source, nil
}

// promptSource returns the template text and a label for errors.
func promptSource(name, override, projectDir string) (string, string, error) {
	if override == "" {
		content, err := promptFiles.ReadFile("prompts/" + name + ".md")
		if err != nil {
			return "", "", fmt.Errorf("read embedded %s prompt: %w", name, err)
		}
		return string(content), "embedded " + name + " prompt", nil
	}
	path, err := resolvePromptPath(projectDir, override)
	if err != nil {
		return "", "", err
	}
	content, err := os.ReadFile(path) //nolint:gosec // the person names the template file
	if err != nil {
		return "", "", fmt.Errorf("read %s prompt %q: %w", name, override, err)
	}
	return string(content), fmt.Sprintf("%s prompt %q", name, override), nil
}

// renderPrompt executes a prompt template with its data.
func renderPrompt(tmpl *template.Template, data any) (string, error) {
	var b strings.Builder
	if err := tmpl.Execute(&b, data); err != nil {
		return "", fmt.Errorf("render %s prompt: %w", tmpl.Name(), err)
	}
	return b.String(), nil
}
