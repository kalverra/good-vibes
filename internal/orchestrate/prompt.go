package orchestrate

import (
	"fmt"
	"strings"

	"github.com/kalverra/good-vibes/internal/change"
)

// workerPrompt is the context for one worker turn.
type workerPrompt struct {
	Slug       string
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
	// Siblings are the other phases in this phase's parallel group. Their
	// tasks run elsewhere and are off-limits.
	Siblings []change.Phase
}

// renderWorker builds the worker's task prompt.
func renderWorker(p workerPrompt) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Task %d: %s\n\n", p.Global, p.Task.Text)
	fmt.Fprintf(
		&b,
		"You are the worker for the change %q in the run worktree.\n",
		p.Slug,
	)
	fmt.Fprintf(&b, "The run worktree is the truth. Implement only the current task.\n\n")

	fmt.Fprintf(&b, "## Phase %d: %s\n\n", p.Phase.Number, p.Phase.Name)
	for i, task := range p.Phase.Tasks {
		box := "[ ]"
		if task.Done {
			box = "[x]"
		}
		marker := " "
		text := task.Text
		switch {
		case i+1 == p.TaskIndex:
			marker = ">"
		case !task.Done && i+1 > p.TaskIndex:
			text = "(later task — do not implement in this turn)"
		}
		fmt.Fprintf(&b, "%s - %s %s\n", marker, box, text)
	}

	b.WriteString("\n## Rules\n\n")
	b.WriteString("- Do only this task. Do not start the next one.\n")
	if len(p.Siblings) > 0 {
		fmt.Fprintf(&b, "- Phases %s are running in parallel elsewhere; their tasks are off-limits.\n",
			parallelPhaseNames(p.Siblings))
	}
	b.WriteString("- Do not tick checkboxes in the design. The binary owns them and resets any you touch.\n")
	b.WriteString("- Do not commit, tag, or push. The binary records checkpoints and real commits.\n")
	b.WriteString("- Do not run `good-vibes done`, `commit`, or `sign`.\n")
	b.WriteString("- Do not reword a task. If the design is wrong, stop and say so.\n")
	b.WriteString("- Keep the worktree green. Run the tests yourself before you finish.\n")
	b.WriteString("- Run only the package tests you touch while iterating, for example `go test ./internal/tui/`. ")
	b.WriteString("Do not run `go test ./...` or pass `-count=1`; the binary runs full verify after you finish.\n")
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

	writeSection(&b, "Proposal", p.Proposal)
	writeSection(&b, "Design", p.Design)
	writeSection(&b, "Latest handoff", p.Handoff)
	return b.String()
}

// parallelPhaseNames names sibling phases in a worker rule.
func parallelPhaseNames(phases []change.Phase) string {
	names := make([]string, 0, len(phases))
	for _, phase := range phases {
		names = append(names, fmt.Sprintf("%d (%s)", phase.Number, displayPhaseName(phase)))
	}
	return strings.Join(names, ", ")
}

// displayPhaseName drops a repeated "Phase N:" prefix from a heading name.
func displayPhaseName(phase change.Phase) string {
	prefix := fmt.Sprintf("Phase %d:", phase.Number)
	if rest, ok := strings.CutPrefix(phase.Name, prefix); ok {
		return strings.TrimSpace(rest)
	}
	return phase.Name
}

// phaseFixPrompt is the context for the worker's phase review fix turn.
type phaseFixPrompt struct {
	Slug       string
	Phase      change.Phase
	Proposal   string
	Design     string
	Handoff    string
	Feedback   string
	Verify     []string
	DesignPath string
	Siblings   []change.Phase
}

// renderPhaseFix asks the worker to fix the blockers a phase review found.
func renderPhaseFix(p phaseFixPrompt) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Fix phase %d: %s\n\n", p.Phase.Number, p.Phase.Name)
	fmt.Fprintf(&b, "You are the worker for the change %q in the run worktree.\n", p.Slug)
	b.WriteString("Reviewers found blockers in the full phase diff. Fix them and close the phase, ")
	b.WriteString("do not start the next one.\n\n")

	b.WriteString("## Phase tasks\n\n")
	for _, task := range p.Phase.Tasks {
		box := "[ ]"
		if task.Done {
			box = "[x]"
		}
		fmt.Fprintf(&b, "- %s %s\n", box, task.Text)
	}

	b.WriteString("\n## Rules\n\n")
	b.WriteString("- Fix the phase review findings. Do not start or reword a task.\n")
	if len(p.Siblings) > 0 {
		fmt.Fprintf(&b, "- Phases %s are running in parallel elsewhere; their tasks are off-limits.\n",
			parallelPhaseNames(p.Siblings))
	}
	b.WriteString("- Do not tick checkboxes in the design. The binary owns them and resets any you touch.\n")
	b.WriteString("- Do not commit, tag, or push. The binary records checkpoints and real commits.\n")
	b.WriteString("- Do not run `good-vibes done`, `commit`, or `sign`.\n")
	b.WriteString("- Keep the worktree green. Run the tests yourself before you finish.\n")
	b.WriteString("- Run only the package tests you touch while iterating, for example `go test ./internal/tui/`. ")
	b.WriteString("Do not run `go test ./...` or pass `-count=1`; the binary runs full verify after you finish.\n")
	if len(p.Verify) > 0 {
		fmt.Fprintf(&b, "- The binary will also run: %s\n", strings.Join(p.Verify, "; "))
	} else {
		b.WriteString("- The binary has no verify commands for this project.\n")
	}
	fmt.Fprintf(&b, "- Write docs the task names under docs/.\n")
	fmt.Fprintf(&b, "- Do not write the phase handoff; the phase end asks for it.\n")
	fmt.Fprintf(&b, "- The design lives at %s.\n", p.DesignPath)

	if strings.TrimSpace(p.Feedback) != "" {
		b.WriteString("\n## Findings from the phase review\n\n")
		b.WriteString(strings.TrimSpace(p.Feedback))
		b.WriteString("\n")
	}

	writeSection(&b, "Proposal", p.Proposal)
	writeSection(&b, "Design", p.Design)
	writeSection(&b, "Latest handoff", p.Handoff)
	return b.String()
}

// writeSection appends a titled section when the body has text. A resumed
// session already holds these documents, so the caller passes empty strings to
// leave the section out.
func writeSection(b *strings.Builder, title, body string) {
	body = strings.TrimSpace(body)
	if body == "" {
		return
	}
	fmt.Fprintf(b, "\n## %s\n\n%s\n", title, body)
}

// reviewerPrompt is the context for one reviewer turn.
type reviewerPrompt struct {
	Slug        string
	Reviewer    string
	Number      int
	Task        string
	Diff        string
	Verify      string
	Proposal    string
	Design      string
	DesignPath  string
	VerdictPath string
	// Scope is "task" or "phase", so a custom template can tell them apart.
	Scope string
	// Context is the joined review context files from config.
	Context string
}

// integrationPrompt is the context for a worker's integration turn. It fixes
// the combination of a parallel group's lanes: a merge conflict or a failed
// verify on the combined tree.
type integrationPrompt struct {
	Slug       string
	Group      change.Group
	Phase      change.Phase
	Conflicts  []string
	Verify     string
	Feedback   string
	Handoffs   string
	Proposal   string
	Design     string
	DesignPath string
	// VerifyCommands are the commands the binary runs after the turn.
	VerifyCommands []string
}

// The list helpers below build whole Markdown lines in Go, so the template
// stays free of range loops that a Markdown formatter would reflow.

// PhaseList is one bullet per phase in the group.
func (p integrationPrompt) PhaseList() string {
	lines := make([]string, 0, len(p.Group.Phases))
	for _, phase := range p.Group.Phases {
		lines = append(lines, fmt.Sprintf("- Phase %d: %s", phase.Number, displayPhaseName(phase)))
	}
	return strings.Join(lines, "\n")
}

// ConflictList is one bullet per conflicted file.
func (p integrationPrompt) ConflictList() string {
	lines := make([]string, 0, len(p.Conflicts))
	for _, path := range p.Conflicts {
		lines = append(lines, "- "+path)
	}
	return strings.Join(lines, "\n")
}

// VerifyRule names the verify commands the binary runs after the turn.
func (p integrationPrompt) VerifyRule() string {
	if len(p.VerifyCommands) == 0 {
		return "The binary has no verify commands for this project."
	}
	return "The binary will also run: " + strings.Join(p.VerifyCommands, "; ")
}

// finalWorkerPrompt is the context for one final gate fix turn.
type finalWorkerPrompt struct {
	Slug           string
	Verify         string
	Blockers       []string
	Handoffs       string
	Proposal       string
	Design         string
	DesignPath     string
	VerifyCommands []string
}

// VerifyRule names the final verify commands the binary runs after the turn.
func (p finalWorkerPrompt) VerifyRule() string {
	if len(p.VerifyCommands) == 0 {
		return "The binary has no final verify commands for this project."
	}
	return "The binary will also run the final verify commands: " + strings.Join(p.VerifyCommands, "; ")
}

// BlockerList is one bullet per final review blocker.
func (p finalWorkerPrompt) BlockerList() string {
	lines := make([]string, 0, len(p.Blockers))
	for _, blocker := range p.Blockers {
		lines = append(lines, "- "+blocker)
	}
	return strings.Join(lines, "\n")
}

// finalReviewerPrompt is the context for one final gate reviewer turn.
type finalReviewerPrompt struct {
	Slug          string
	Reviewer      string
	Number        int
	Proposal      string
	Design        string
	DesignPath    string
	Handoffs      string
	Context       string
	Verify        string
	VerifySkipped bool
	Diff          string
	DiffStat      string
	DiffPath      string
	LargeDiff     bool
	VerdictPath   string
}

// handoffPrompt is the context for the worker's phase-end turn.
type handoffPrompt struct {
	Slug        string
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
	fmt.Fprintf(&b, "You are the worker for the change %q.\n", p.Slug)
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

	writeSection(&b, "Proposal", p.Proposal)
	writeSection(&b, "Design", p.Design)
	writeSection(&b, "Latest handoff before this phase", p.Handoff)
	return b.String()
}

// handoffReviewPrompt asks a reviewer to check a phase handoff.
type handoffReviewPrompt struct {
	Slug        string
	Reviewer    string
	Number      int
	Phase       change.Phase
	Proposal    string
	Design      string
	DesignPath  string
	Handoff     string
	VerdictPath string
	// Context is the joined review context files from config.
	Context string
}
