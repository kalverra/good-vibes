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
	fmt.Fprintf(&b, "- %s\n", targetedTestsRule)
	fmt.Fprintf(&b, "- %s\n", verifyRule("full verify", p.Verify))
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

// targetedTestsRule keeps a worker from running the suite the binary runs
// right after the turn.
const targetedTestsRule = "Run only the package tests you touch, for example `go test ./internal/tui/`. " +
	"Do not run `go test ./...`, linters, or `good-vibes check`."

// verifyRule tells a worker which commands the binary runs after its turn.
// name is the verify's name in the sentence, for example "full verify".
func verifyRule(name string, commands []string) string {
	if len(commands) == 0 {
		return fmt.Sprintf("The binary has no %s commands for this project.", name)
	}
	return fmt.Sprintf(
		"The binary runs the %s (%s) right after your turn and sends you any failure.",
		name,
		strings.Join(commands, "; "),
	)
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
	fmt.Fprintf(&b, "- %s\n", targetedTestsRule)
	fmt.Fprintf(&b, "- %s\n", verifyRule("full verify", p.Verify))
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
	return verifyRule("full verify", p.VerifyCommands)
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
	return verifyRule("final verify", p.VerifyCommands)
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
	// Tasks are the phase's approved task texts, from the run's checkpoints.
	// The handoff turn starts a fresh session, so these are its ground truth.
	Tasks []string
	// Files are the paths changed since the phase began. The binary also
	// writes them into the handoff, so the worker does not list them.
	Files []string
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
	b.WriteString("   - Next-phase notes\n")
	b.WriteString("   The binary adds Files touched and the run log; leave them out.\n")
	fmt.Fprintf(
		&b,
		"2. If the approach or risks in %s are now wrong, update those sections. "+
			"Do not reword tasks or tick boxes.\n",
		p.DesignPath,
	)
	b.WriteString("3. Do not commit, tag, push, or run `good-vibes done`.\n")
	b.WriteString("4. Leave the worktree green.\n")

	writeThisPhase(&b, p.Tasks, p.Files)
	writeSection(&b, "Proposal", p.Proposal)
	writeSection(&b, "Design", p.Design)
	writeSection(&b, "Latest handoff before this phase", p.Handoff)
	return b.String()
}

// writeThisPhase lists what the phase approved and changed. Read the code for
// details; these lists say where to look.
func writeThisPhase(b *strings.Builder, tasks, files []string) {
	if len(tasks) == 0 && len(files) == 0 {
		return
	}
	b.WriteString("\n## This phase\n")
	writeList(b, "Approved tasks", tasks, false)
	writeList(b, "Files touched", files, true)
}

// writeList appends a level-three bullet list, or nothing when it is empty.
func writeList(b *strings.Builder, title string, items []string, code bool) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(b, "\n### %s\n\n", title)
	for _, item := range items {
		if code {
			item = "`" + item + "`"
		}
		fmt.Fprintf(b, "- %s\n", item)
	}
}

// renderFilesTouched is the binary's Files touched section for a handoff.
func renderFilesTouched(files []string) string {
	var b strings.Builder
	b.WriteString("\n## Files touched\n\n")
	if len(files) == 0 {
		b.WriteString("None.\n")
	}
	for _, file := range files {
		fmt.Fprintf(&b, "- `%s`\n", file)
	}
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
