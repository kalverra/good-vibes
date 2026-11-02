package orchestrate

import (
	"fmt"
	"strings"

	"github.com/kalverra/good-vibes/internal/change"
)

// workerPrompt is the context for one worker turn.
type workerPrompt struct {
	Slug       string
	Mode       string
	Phase      change.Phase
	Task       change.Task
	TaskIndex  int // position within the phase, 1-based
	Global     int
	Proposal   string
	Design     string
	Handoff    string
	Feedback   string
	Verify     []string
	DesignPath string
}

// renderWorker builds the worker's task prompt.
func renderWorker(p workerPrompt) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Task %d: %s\n\n", p.Global, p.Task.Text)
	fmt.Fprintf(
		&b,
		"You are the worker for the change %q, mode %s, in the run worktree.\n",
		p.Slug,
		p.Mode,
	)
	fmt.Fprintf(&b, "The run worktree is the truth. Implement only the current task.\n\n")

	fmt.Fprintf(&b, "## Phase %d: %s\n\n", p.Phase.Number, p.Phase.Name)
	for i, task := range p.Phase.Tasks {
		box := "[ ]"
		if task.Done {
			box = "[x]"
		}
		marker := " "
		if i+1 == p.TaskIndex {
			marker = ">"
		}
		fmt.Fprintf(&b, "%s - %s %s\n", marker, box, task.Text)
	}

	b.WriteString("\n## Rules\n\n")
	b.WriteString("- Do only this task. Do not start the next one.\n")
	b.WriteString("- Do not tick checkboxes in the design. The binary owns them and resets any you touch.\n")
	b.WriteString("- Do not commit, tag, or push. The binary records checkpoints and real commits.\n")
	b.WriteString("- Do not run `good-vibes done`, `commit`, or `sign`.\n")
	b.WriteString("- Do not reword a task. If the design is wrong, stop and say so.\n")
	b.WriteString("- Keep the worktree green. Run the tests yourself before you finish.\n")
	if len(p.Verify) > 0 {
		fmt.Fprintf(&b, "- The binary will also run: %s\n", strings.Join(p.Verify, "; "))
	} else {
		b.WriteString("- The binary has no verify commands for this project.\n")
	}
	fmt.Fprintf(&b, "- Write docs the task names under docs/.\n")
	fmt.Fprintf(&b, "- Do not write the phase handoff; the phase end asks for it.\n")
	fmt.Fprintf(&b, "- The design lives at %s.\n", p.DesignPath)

	if strings.TrimSpace(p.Feedback) != "" {
		b.WriteString("\n## Feedback from the last attempt\n\n")
		b.WriteString(strings.TrimSpace(p.Feedback))
		b.WriteString("\n")
	}

	b.WriteString("\n## Proposal\n\n")
	b.WriteString(strings.TrimSpace(p.Proposal))
	b.WriteString("\n\n## Design\n\n")
	b.WriteString(strings.TrimSpace(p.Design))
	b.WriteString("\n\n## Latest handoff\n\n")
	if strings.TrimSpace(p.Handoff) == "" {
		b.WriteString("None. This is the first phase of the run.\n")
	} else {
		b.WriteString(strings.TrimSpace(p.Handoff))
		b.WriteString("\n")
	}
	return b.String()
}

// reviewerPrompt is the context for one reviewer turn.
type reviewerPrompt struct {
	Slug        string
	Mode        string
	Reviewer    string
	Number      int
	Task        string
	Diff        string
	Verify      string
	Proposal    string
	Design      string
	VerdictPath string
}

// renderReviewer builds a reviewer's task prompt. The reviewer is read-only in
// the project; its only write target is the verdict file.
func renderReviewer(p reviewerPrompt) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Review task: %s\n\n", p.Task)
	fmt.Fprintf(
		&b,
		"You are reviewer %d (%s) for the change %q, mode %s.\n",
		p.Number,
		p.Reviewer,
		p.Slug,
		p.Mode,
	)
	b.WriteString("You may read files in the worktree. Do not change project files.\n")
	b.WriteString("Your only write is the verdict file below.\n\n")

	b.WriteString("## Verify output\n\n```text\n")
	b.WriteString(strings.TrimSpace(p.Verify))
	b.WriteString("\n```\n\n")

	if strings.TrimSpace(p.Diff) == "" {
		b.WriteString("## Diff\n\nNo changes since the last approved checkpoint.\n")
	} else {
		b.WriteString("## Diff since the last approved checkpoint\n\n```diff\n")
		b.WriteString(strings.TrimSpace(p.Diff))
		b.WriteString("\n```\n")
	}

	b.WriteString("\n## Proposal\n\n")
	b.WriteString(strings.TrimSpace(p.Proposal))
	b.WriteString("\n\n## Design\n\n")
	b.WriteString(strings.TrimSpace(p.Design))

	b.WriteString("\n\n## Verdict\n\n")
	fmt.Fprintf(&b, "Write exactly this file and nothing else: %s\n\n", p.VerdictPath)
	b.WriteString("Its front matter must be:\n\n```yaml\n---\n")
	fmt.Fprintf(&b, "verdict: approve\nreviewer: %s\n", p.Reviewer)
	b.WriteString("---\n```\n\n")
	b.WriteString("Use `verdict: changes` when the task is not done. Then add one line per finding:\n\n")
	b.WriteString("```markdown\n## Findings\n\n")
	b.WriteString("- blocker: what is wrong and where\n")
	b.WriteString("- nit: optional improvement\n")
	b.WriteString("```\n\n")
	b.WriteString("Only blockers send the task back. A nit is recorded for the phase handoff.\n")
	b.WriteString("If there is nothing to change, use `verdict: approve` with no findings.\n")
	return b.String()
}

// handoffPrompt is the context for the worker's phase-end turn.
type handoffPrompt struct {
	Slug        string
	Mode        string
	Phase       change.Phase
	Proposal    string
	Design      string
	Handoff     string
	HandoffPath string
	DesignPath  string
}

// renderHandoff asks the worker to write the phase handoff and correct the
// design where reality diverged.
func renderHandoff(p handoffPrompt) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Finish phase %d: %s\n\n", p.Phase.Number, p.Phase.Name)
	fmt.Fprintf(&b, "You are the worker for the change %q, mode %s.\n", p.Slug, p.Mode)
	b.WriteString("Every task in this phase is approved. Close the phase, do not start the next one.\n\n")

	b.WriteString("## Steps\n\n")
	fmt.Fprintf(&b, "1. Write %s with these sections:\n", p.HandoffPath)
	b.WriteString("   - Done: what landed\n")
	b.WriteString("   - Deviations: where the design was wrong and what you did instead\n")
	b.WriteString("   - Open issues: anything the next phase must know\n")
	b.WriteString("   - Files touched\n")
	b.WriteString("   - Next-phase notes\n")
	fmt.Fprintf(
		&b,
		"2. If the approach or risks in %s are now wrong, update those sections. "+
			"Do not reword tasks or tick boxes.\n",
		p.DesignPath,
	)
	b.WriteString("3. Do not commit, tag, push, or run `good-vibes done`.\n")
	b.WriteString("4. Leave the worktree green.\n")

	b.WriteString("\n## Proposal\n\n")
	b.WriteString(strings.TrimSpace(p.Proposal))
	b.WriteString("\n\n## Design\n\n")
	b.WriteString(strings.TrimSpace(p.Design))
	b.WriteString("\n\n## Latest handoff before this phase\n\n")
	if strings.TrimSpace(p.Handoff) == "" {
		b.WriteString("None.\n")
	} else {
		b.WriteString(strings.TrimSpace(p.Handoff))
		b.WriteString("\n")
	}
	return b.String()
}

// handoffReviewPrompt asks a reviewer to check a phase handoff.
type handoffReviewPrompt struct {
	Slug        string
	Mode        string
	Reviewer    string
	Number      int
	Phase       change.Phase
	Proposal    string
	Design      string
	Handoff     string
	VerdictPath string
}

// renderHandoffReview builds the short handoff check.
func renderHandoffReview(p handoffReviewPrompt) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Review the phase %d handoff\n\n", p.Phase.Number)
	fmt.Fprintf(
		&b,
		"You are reviewer %d (%s) for the change %q, mode %s.\n",
		p.Number,
		p.Reviewer,
		p.Slug,
		p.Mode,
	)
	b.WriteString("Check that the handoff is accurate, specific, and names real deviations.\n")
	b.WriteString("Do not change project files. Your only write is the verdict file.\n\n")

	b.WriteString("## Handoff\n\n")
	b.WriteString(strings.TrimSpace(p.Handoff))
	b.WriteString("\n\n## Proposal\n\n")
	b.WriteString(strings.TrimSpace(p.Proposal))
	b.WriteString("\n\n## Design\n\n")
	b.WriteString(strings.TrimSpace(p.Design))
	b.WriteString("\n\n## Verdict\n\n")
	fmt.Fprintf(&b, "Write exactly this file: %s\n\n", p.VerdictPath)
	b.WriteString("Front matter is `verdict: approve` or `verdict: changes`, plus `reviewer:`.\n")
	b.WriteString("Use `- blocker:` for a claim that is wrong or missing, and `- nit:` for style.\n")
	return b.String()
}
