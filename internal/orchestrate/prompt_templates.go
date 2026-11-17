package orchestrate

import (
	"embed"
	"errors"
	"fmt"
	"os"
	"strings"
	"text/template"

	"github.com/kalverra/good-vibes/internal/config"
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

// loadReviewPrompts reads the review context and parses the reviewer and
// integration prompt templates. An override must render .Context when review
// context is set, so a configured standards file is never silently dropped.
func loadReviewPrompts(cfg config.Config, projectDir string) (promptSet, error) {
	context, err := loadReviewContext(projectDir, cfg.Implement.ReviewContext)
	if err != nil {
		return promptSet{}, err
	}

	reviewer, reviewerSource, err := loadPromptTemplate(
		reviewerTemplate,
		cfg.Implement.Prompts.Reviewer,
		projectDir,
	)
	if err != nil {
		return promptSet{}, fmt.Errorf("implement.prompts.reviewer: %w", err)
	}
	if context != "" && !strings.Contains(reviewerSource, ".Context") {
		return promptSet{}, errors.New(
			"implement.prompts.reviewer does not use .Context; add {{.Context}} or remove implement.review_context",
		)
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
		return promptSet{}, errors.New(
			"implement.prompts.handoff_reviewer does not use .Context; add {{.Context}} or remove implement.review_context",
		)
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
		return promptSet{}, errors.New(
			"implement.prompts.final_reviewer does not use .Context; add {{.Context}} or remove implement.review_context",
		)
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
