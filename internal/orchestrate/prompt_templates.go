package orchestrate

import (
	"embed"
	"fmt"
	"os"
	"strings"
	"text/template"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/lens"
	"github.com/kalverra/good-vibes/internal/review"
)

const (
	reviewerTemplate        = "reviewer"
	handoffReviewerTemplate = "handoff-reviewer"
	integrationTemplate     = "integration"
	finalWorkerTemplate     = "final-worker"
	finalReviewerTemplate   = "final-reviewer"
	closeoutTemplate        = "closeout"
	// finalReviewerSystemTemplate is the run-constant half of the final
	// reviewer prompt: role rules, verdict format, and review standards. It is
	// not configurable, so one agent's system text never changes between
	// rounds.
	finalReviewerSystemTemplate = "final-reviewer-system"
	// finalDocsTemplate is the embedded docs pass prompt. It owns the doc
	// judgment the code reviewers used to hold. It is not configurable.
	finalDocsTemplate = "final-docs"
	// finalDocsSystemTemplate is the run-constant half of the docs pass prompt:
	// role rules, verdict format, and doc rules.
	finalDocsSystemTemplate = "final-docs-system"
	// finalReviewerDocsTemplate is the embedded doc re-ask prompt. It is not
	// configurable, so it keeps its own name.
	finalReviewerDocsTemplate = "final-reviewer-docs"
)

//go:embed prompts/*.md
var promptFiles embed.FS

// promptSet is the parsed reviewer prompt templates and the context they share
// for one run.
type promptSet struct {
	reviewer    *template.Template
	handoff     *template.Template
	integration *template.Template
	finalWorker *template.Template
	// finalReviewer is the per-round turn text. finalReviewerSystem is the
	// run-constant text the agent reads on every turn.
	finalReviewer       *template.Template
	finalReviewerSystem *template.Template
	// closeout drafts the close-out after the final gate.
	closeout *template.Template
	// finalDocs is the embedded docs pass prompt. It is not configurable: it is
	// one mechanical turn after the code reviewers. finalDocsSystem is its
	// run-constant text.
	finalDocs       *template.Template
	finalDocsSystem *template.Template
	// finalReviewerDocs is the embedded doc re-ask prompt. It is not
	// configurable: it is a mechanical follow-up to the final review.
	finalReviewerDocs *template.Template
	context           string
	// stack is the resolved review standards the context came from. The lane
	// reloads it when a base sync moves the run base.
	stack    review.Stack
	stackRev string
	// rendersRules records whether each configurable reviewer template uses
	// .Rules, so a reload after a base sync can re-check the guard against the
	// new base.
	reviewerRendersRules bool
	handoffRendersRules  bool
	finalRendersRules    bool
	// lensGuidance is the review-stage lens text that follows the standards.
	lensGuidance string
	// finalDocsAsked is true when the final reviewer template renders
	// .ImpactDocs, so the reviewer is held to a verdict for every listed doc.
	finalDocsAsked bool
}

// loadReviewPrompts resolves the review standards and review-stage lenses, then
// parses the reviewer and integration prompt templates. The policy supplies the
// run's prompts and review context, so a resume keeps what it saved. An override
// must render .Context when either source is set, so configured guidance is
// never silently dropped, and .Rules when the base holds a nested REVIEW.md.
func loadReviewPrompts(
	cfg config.Config,
	policy Policy,
	projectDir string,
	repo *gitx.Repo,
	rev string,
) (promptSet, error) {
	lenses, err := lens.Load(projectDir, cfg)
	if err != nil {
		return promptSet{}, err
	}
	stack, err := review.Load(projectDir, policy.ReviewContext, nil, repo, rev)
	if err != nil {
		return promptSet{}, err
	}
	guidance := lenses.ReviewGuidance()
	context := stack.Stable()
	if guidance != "" {
		if context != "" {
			context += "\n\n"
		}
		context += guidance
	}

	reviewer, reviewerSource, err := loadPromptTemplate(
		reviewerTemplate,
		policy.Prompts.Reviewer,
		projectDir,
	)
	if err != nil {
		return promptSet{}, fmt.Errorf("implement.prompts.reviewer: %w", err)
	}
	if context != "" && !strings.Contains(reviewerSource, ".Context") {
		return promptSet{}, reviewContextError("implement.prompts.reviewer", policy, lenses)
	}
	if rulesError := reviewRulesError(
		"implement.prompts.reviewer", strings.Contains(reviewerSource, ".Rules"), stack,
	); rulesError != nil {
		return promptSet{}, rulesError
	}

	handoff, handoffSource, err := loadPromptTemplate(
		handoffReviewerTemplate,
		policy.Prompts.HandoffReviewer,
		projectDir,
	)
	if err != nil {
		return promptSet{}, fmt.Errorf("implement.prompts.handoff_reviewer: %w", err)
	}
	if context != "" && !strings.Contains(handoffSource, ".Context") {
		return promptSet{}, reviewContextError("implement.prompts.handoff_reviewer", policy, lenses)
	}
	if rulesError := reviewRulesError(
		"implement.prompts.handoff_reviewer", strings.Contains(handoffSource, ".Rules"), stack,
	); rulesError != nil {
		return promptSet{}, rulesError
	}

	integration, _, err := loadPromptTemplate(integrationTemplate, "", projectDir)
	if err != nil {
		return promptSet{}, fmt.Errorf("integration prompt: %w", err)
	}

	finalWorker, _, err := loadPromptTemplate(
		finalWorkerTemplate,
		policy.Prompts.FinalWorker,
		projectDir,
	)
	if err != nil {
		return promptSet{}, fmt.Errorf("implement.prompts.final_worker: %w", err)
	}

	finalReviewer, finalReviewerSource, err := loadPromptTemplate(
		finalReviewerTemplate,
		policy.Prompts.FinalReviewer,
		projectDir,
	)
	if err != nil {
		return promptSet{}, fmt.Errorf("implement.prompts.final_reviewer: %w", err)
	}
	if rulesError := reviewRulesError(
		"implement.prompts.final_reviewer", strings.Contains(finalReviewerSource, ".Rules"), stack,
	); rulesError != nil {
		return promptSet{}, rulesError
	}
	// The review standards live in the run-constant system text, so a turn
	// override never drops them.
	finalReviewerSystem, _, err := loadPromptTemplate(finalReviewerSystemTemplate, "", projectDir)
	if err != nil {
		return promptSet{}, fmt.Errorf("final reviewer system prompt: %w", err)
	}

	finalReviewerDocs, _, err := loadPromptTemplate(finalReviewerDocsTemplate, "", projectDir)
	if err != nil {
		return promptSet{}, fmt.Errorf("final reviewer docs prompt: %w", err)
	}

	finalDocs, _, err := loadPromptTemplate(finalDocsTemplate, "", projectDir)
	if err != nil {
		return promptSet{}, fmt.Errorf("final docs prompt: %w", err)
	}

	finalDocsSystem, _, err := loadPromptTemplate(finalDocsSystemTemplate, "", projectDir)
	if err != nil {
		return promptSet{}, fmt.Errorf("final docs system prompt: %w", err)
	}

	closeout, _, err := loadPromptTemplate(
		closeoutTemplate,
		policy.Prompts.Closeout,
		projectDir,
	)
	if err != nil {
		return promptSet{}, fmt.Errorf("implement.prompts.closeout: %w", err)
	}

	return promptSet{
		reviewer:             reviewer,
		handoff:              handoff,
		integration:          integration,
		finalWorker:          finalWorker,
		finalReviewer:        finalReviewer,
		finalReviewerSystem:  finalReviewerSystem,
		finalDocs:            finalDocs,
		finalDocsSystem:      finalDocsSystem,
		finalReviewerDocs:    finalReviewerDocs,
		closeout:             closeout,
		context:              context,
		stack:                stack,
		stackRev:             rev,
		reviewerRendersRules: strings.Contains(reviewerSource, ".Rules"),
		handoffRendersRules:  strings.Contains(handoffSource, ".Rules"),
		finalRendersRules:    strings.Contains(finalReviewerSource, ".Rules"),
		lensGuidance:         guidance,
		finalDocsAsked:       strings.Contains(finalReviewerSource, ".ImpactDocs"),
	}, nil
}

// checkRules re-runs the .Rules override guard against a newly loaded stack, so
// a nested REVIEW.md that landed on a synced base is never silently dropped.
func (p promptSet) checkRules(stack review.Stack) error {
	for _, check := range []struct {
		label   string
		renders bool
	}{
		{"implement.prompts.reviewer", p.reviewerRendersRules},
		{"implement.prompts.handoff_reviewer", p.handoffRendersRules},
		{"implement.prompts.final_reviewer", p.finalRendersRules},
	} {
		if err := reviewRulesError(check.label, check.renders, stack); err != nil {
			return err
		}
	}
	return nil
}

// reviewRulesError names a nested REVIEW.md file when an override cannot render
// .Rules, so the rules are never silently dropped.
func reviewRulesError(label string, renders bool, stack review.Stack) error {
	if len(stack.Nested) == 0 || renders {
		return nil
	}
	return fmt.Errorf(
		"%s does not use .Rules; add {{.Rules}} to render %s",
		label, stack.Nested[0].Label,
	)
}

// reviewContextError names the settings that feed an override's missing
// .Context, so the fix is visible whether the context comes from files, lenses,
// or both.
func reviewContextError(label string, policy Policy, lenses lens.Set) error {
	switch {
	case lenses.ReviewGuidance() == "":
		return fmt.Errorf(
			"%s does not use .Context; add {{.Context}} or set implement.review_context = []",
			label,
		)
	case len(policy.ReviewContext) == 0:
		return fmt.Errorf(
			"%s does not use .Context; add {{.Context}} or remove the review lenses",
			label,
		)
	default:
		return fmt.Errorf(
			"%s does not use .Context; add {{.Context}} or set implement.review_context = [] and remove the review lenses",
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
	path, err := review.ResolvePath(projectDir, override)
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
