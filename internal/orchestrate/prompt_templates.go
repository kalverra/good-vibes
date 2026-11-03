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
)

//go:embed prompts/*.md
var promptFiles embed.FS

// promptSet is the parsed reviewer prompt templates and the context they share
// for one run.
type promptSet struct {
	reviewer    *template.Template
	handoff     *template.Template
	integration *template.Template
	context     string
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

	return promptSet{
		reviewer:    reviewer,
		handoff:     handoff,
		integration: integration,
		context:     context,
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
