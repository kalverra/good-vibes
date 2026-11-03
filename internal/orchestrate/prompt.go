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
	// Context is the joined review context files from config.
	Context string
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
	// Context is the joined review context files from config.
	Context string
}
