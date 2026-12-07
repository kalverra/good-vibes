package orchestrate

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/review"
)

// rulesInlineLimit caps the REVIEW.md text inlined in a reviewer prompt, in
// bytes. A larger set lists the files and points at rules.md instead.
const rulesInlineLimit = 24 * 1024

// loadReviewStack returns the review standards for the run's current base. It
// returns the stack loaded at prompt load when the base has not moved, and
// reloads after a base sync so the final review reads the rules that landed on
// the base branch, not the ones the run started with. A reload re-checks the
// .Context and .Rules override guards. A repo or base that is missing falls back
// to the stack loaded at start.
func (l *lane) loadReviewStack() (review.Stack, error) {
	rev := ""
	if l.r.run != nil {
		rev = l.r.run.Base
	}
	if l.r.prompts.stackRev != "" && l.r.prompts.stackRev == rev {
		return l.r.prompts.stack, nil
	}
	if l.r.repo == nil || strings.TrimSpace(rev) == "" {
		return l.r.prompts.stack, nil
	}
	// Keep the standards read at start and replace only the repo files at the
	// new base, so a standards file edited or deleted mid-run cannot change the
	// prompts or fail the reload.
	stack, err := l.r.prompts.stack.AtRev(l.r.repo, rev)
	if err != nil {
		return review.Stack{}, err
	}
	for _, warning := range stack.Warnings {
		l.r.report("warning: %s", warning)
	}
	if err := l.r.prompts.checkContext(stack); err != nil {
		return review.Stack{}, err
	}
	if err := l.r.prompts.checkRules(stack); err != nil {
		return review.Stack{}, err
	}
	l.r.prompts.stack = stack
	l.r.prompts.stackRev = rev
	return stack, nil
}

// contextFor is the run-constant standards text for a reviewer prompt: the
// configured stack plus the root REVIEW.md, then the review-stage lens guidance.
func (p promptSet) contextFor(stack review.Stack) string {
	context := stack.Stable()
	if p.lensGuidance != "" {
		if context != "" {
			context += "\n\n"
		}
		context += p.lensGuidance
	}
	return context
}

// reviewContext is the run-constant standards text for a reviewer prompt.
func (l *lane) reviewContext() (string, error) {
	stack, err := l.loadReviewStack()
	if err != nil {
		return "", err
	}
	return l.r.prompts.contextFor(stack), nil
}

// reviewRules writes the nested REVIEW.md files that apply to paths into
// dir/rules.md and returns the .Rules block. It inlines the bodies under
// rulesInlineLimit; otherwise it lists the files and points at the saved file.
// An empty selection returns an empty block.
func (l *lane) reviewRules(paths []string, dir string) (string, error) {
	stack, err := l.loadReviewStack()
	if err != nil {
		return "", err
	}
	scoped := stack.Scoped(paths)
	if len(scoped) == 0 {
		return "", nil
	}
	block := review.RulesBlock(scoped)
	rulesPath := filepath.Join(dir, "rules.md")
	if err := fsx.WriteFile(rulesPath, []byte(block+"\n")); err != nil {
		return "", fmt.Errorf("write review rules: %w", err)
	}
	if len(block) <= rulesInlineLimit {
		return block, nil
	}
	var b strings.Builder
	b.WriteString("These `REVIEW.md` files apply to the changed paths:\n\n")
	for _, source := range scoped {
		fmt.Fprintf(&b, "- %s\n", source.Label)
	}
	fmt.Fprintf(&b, "\nRead every one in %s.\n", rulesPath)
	return b.String(), nil
}
