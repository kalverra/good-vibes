package orchestrate

import (
	"fmt"
	"strings"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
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
	Checks     string
	DesignPath string
	// NotePath is where the worker writes this task's note.
	NotePath string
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
	fmt.Fprintf(&b, "- Write docs the task names under docs/.\n")
	fmt.Fprintf(&b, "- The design lives at %s.\n", p.DesignPath)

	writeTaskNotes(&b, p.NotePath, p.DesignPath)
	writeChecks(&b, p.Checks)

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

// writeTaskNotes tells a task worker how to write the note the phase handoff
// reads. The design-correction rule lives here, while the task is live, instead
// of at the phase end.
func writeTaskNotes(b *strings.Builder, notePath, designPath string) {
	b.WriteString("\n## Task notes\n\n")
	fmt.Fprintf(b, "Write `%s` last, after the code, with these sections:\n\n", notePath)
	b.WriteString("- Done: what landed, in one to five bullets.\n")
	b.WriteString("- Deviations: where the design was wrong and what you did instead. \"None.\" when nothing.\n")
	b.WriteString("- Open issues: anything the next phase must know.\n")
	b.WriteString("- Next-phase notes\n\n")
	b.WriteString("Rewrite the note on a fix round so it describes the final state. ")
	fmt.Fprintf(b, "If the approach or risks in `%s` are now wrong, correct those sections in place; ", designPath)
	b.WriteString("never reword a task.\n")
}

// writePhaseFixNote tells a phase fix worker where its note goes. The phase
// handoff reads it beside the task notes.
func writePhaseFixNote(b *strings.Builder, phase int, notePath string) {
	b.WriteString("\n## Phase fix note\n\n")
	fmt.Fprintf(b, "Write `%s` last, after the fix, with these sections:\n\n", notePath)
	b.WriteString("- Done: what the fix changed, in one to five bullets.\n")
	b.WriteString("- Deviations: where the design was wrong and what you did instead. \"None.\" when nothing.\n")
	b.WriteString("- Open issues: anything the next phase must know.\n")
	b.WriteString("- Next-phase notes\n\n")
	fmt.Fprintf(b, "Describe the final state of phase %d.\n", phase)
}

// renderPlaceholderNote is the note the binary writes when a worker never
// writes one. It keeps the handoff shape and names the missing notes.
func renderPlaceholderNote(global int, task change.Task) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Task %d: %s\n\n", global, task.Text)
	b.WriteString("## Done\n\nThe worker wrote no notes.\n\n")
	b.WriteString("## Deviations\n\nNone.\n\n")
	b.WriteString("## Open issues\n\nNone.\n\n")
	b.WriteString("## Next-phase notes\n\nNone.\n")
	return b.String()
}

// writeChecks appends a rendered checks section, or nothing when the prompt
// carries none.
func writeChecks(b *strings.Builder, checks string) {
	checks = strings.TrimSpace(checks)
	if checks == "" {
		return
	}
	b.WriteString("\n")
	b.WriteString(checks)
	b.WriteString("\n")
}

// checksSection tells a task worker which commands the binary runs after its
// turn. failed adds the re-run rule for a turn that follows a gate failure.
func checksSection(fix []string, checks []config.CheckConfig, failed bool) string {
	return renderChecks(fix, checks, failed, false)
}

// finalChecksSection is checksSection for the final worker. The final gate
// never reuses a pass, and its checks may not appear in implement.verify, so it
// points at verify --exec, which runs any command in the run's environment.
func finalChecksSection(fix []string, checks []config.CheckConfig, failed bool) string {
	return renderChecks(fix, checks, failed, true)
}

func renderChecks(fix []string, checks []config.CheckConfig, failed, final bool) string {
	var b strings.Builder
	b.WriteString("## Checks\n\n")
	if len(checks) == 0 {
		b.WriteString("This project configures no checks. Run the tests for what you touch.\n")
	} else {
		b.WriteString("The binary runs these after your turn, before any reviewer sees the code:\n\n")
		for _, check := range checks {
			fmt.Fprintf(&b, "- %s: `%s`", check.Name, check.Run)
			if strings.TrimSpace(check.Quick) != "" {
				fmt.Fprintf(&b, " (quick: `%s`)", check.Quick)
			}
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}
	if len(fix) > 0 {
		fmt.Fprintf(&b, "It runs %s first; you do not need to run %s yourself.\n",
			commandList(fix), pronoun(len(fix)))
	}
	if len(checks) > 0 {
		b.WriteString(verifyHints(checks, final))
	}
	if failed {
		b.WriteString("\nBefore you end your turn, re-run each failing check ")
		if final {
			b.WriteString("with `good-vibes verify --exec -- <command>` until it passes.\n")
		} else {
			b.WriteString("with `good-vibes verify <name>` until it passes.\n")
		}
	}
	return b.String()
}

// verifyHints points a worker at the binary's verify command, using this
// project's own check names and quick forms so it never names a command the
// config omits. A check with a quick form is the better example: its name and
// its narrower command belong together.
func verifyHints(checks []config.CheckConfig, final bool) string {
	example := hintCheck(checks)
	var b strings.Builder
	if final {
		command := strings.TrimSpace(example.Quick)
		if command == "" {
			command = example.Run
		}
		fmt.Fprintf(&b, "Run a check through the binary: `good-vibes verify --exec -- %s`. ", command)
		b.WriteString("The final gate always runs fresh, so this shares the environment without recording a pass.\n")
		b.WriteString("You do not need to run the full list yourself; the binary runs it once for everyone.\n")
		return b.String()
	}
	fmt.Fprintf(&b, "Run a check through the binary: `good-vibes verify %s`. ", example.Name)
	b.WriteString("A pass is recorded, and the gate reuses it if nothing changes.\n")
	if quick := strings.TrimSpace(example.Quick); quick != "" {
		fmt.Fprintf(&b, "Run a narrower command the same way: `good-vibes verify --exec -- %s`.\n", quick)
	}
	b.WriteString("You do not need to run the full list yourself; the binary runs it once for everyone.\n")
	return b.String()
}

// hintCheck returns the first check with a quick form, or the first check.
func hintCheck(checks []config.CheckConfig) config.CheckConfig {
	for _, check := range checks {
		if strings.TrimSpace(check.Quick) != "" {
			return check
		}
	}
	return checks[0]
}

// commandList quotes commands for a sentence.
func commandList(commands []string) string {
	quoted := make([]string, 0, len(commands))
	for _, command := range commands {
		quoted = append(quoted, "`"+command+"`")
	}
	return strings.Join(quoted, ", ")
}

// pronoun picks the pronoun for a command list.
func pronoun(count int) string {
	if count == 1 {
		return "it"
	}
	return "them"
}

// gateFixPrompt is the short prompt for a worker whose live session already
// holds the task and only the gate failed.
type gateFixPrompt struct {
	Global     int
	Task       change.Task
	Feedback   string
	Checks     string
	DesignPath string
	NotePath   string
	Siblings   []change.Phase
}

// renderGateFix asks a live worker session to fix the gate's findings without
// repeating the phase list or the design.
func renderGateFix(p gateFixPrompt) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Fix task %d: %s\n\n", p.Global, p.Task.Text)
	b.WriteString("The binary's gate failed after your last turn. Fix only what it reports; ")
	b.WriteString("the worktree is the truth.\n\n")

	b.WriteString("## Rules\n\n")
	b.WriteString("- Fix the gate failure. Do not start, reword, or tick a task.\n")
	if len(p.Siblings) > 0 {
		fmt.Fprintf(&b, "- Phases %s are running in parallel elsewhere; their tasks are off-limits.\n",
			parallelPhaseNames(p.Siblings))
	}
	b.WriteString("- Do not tick checkboxes in the design. The binary owns them and resets any you touch.\n")
	b.WriteString("- Do not commit, tag, or push. The binary records checkpoints and real commits.\n")
	b.WriteString("- Do not run `good-vibes done`, `commit`, or `sign`.\n")
	b.WriteString("- Write docs the task names under docs/.\n")
	fmt.Fprintf(&b, "- Update `%s` if the fix changed what landed.\n", p.NotePath)
	fmt.Fprintf(&b, "- The design lives at %s.\n", p.DesignPath)

	writeChecks(&b, p.Checks)

	if strings.TrimSpace(p.Feedback) != "" {
		b.WriteString("\n## Feedback from the last attempt\n\n")
		b.WriteString(strings.TrimSpace(p.Feedback))
		b.WriteString("\n")
	}
	return b.String()
}

// noteFixPrompt is the short prompt for a worker whose task note is missing.
// It runs in the live task session, so it names only the task and the file.
type noteFixPrompt struct {
	Global   int
	Task     change.Task
	NotePath string
}

// renderNoteFix asks a live worker to write the note its task turn skipped.
func renderNoteFix(p noteFixPrompt) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Write the task note for task %d: %s\n\n", p.Global, p.Task.Text)
	b.WriteString("The code turn ended, but the binary found no task note at:\n\n")
	fmt.Fprintf(&b, "`%s`\n\n", p.NotePath)
	b.WriteString("Write it now, describing the final state of the work. Use exactly these sections:\n\n")
	b.WriteString("- Done: what landed, in one to five bullets. This section is required.\n")
	b.WriteString("- Deviations: where the design was wrong and what you did instead. \"None.\" when nothing.\n")
	b.WriteString("- Open issues: anything the next phase must know.\n")
	b.WriteString("- Next-phase notes\n\n")
	b.WriteString("Do not change the code or the design in this turn.\n")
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
	Checks     string
	DesignPath string
	NotePath   string
	Siblings   []change.Phase
}

// renderPhaseFix asks the worker to fix the issues a phase review found.
func renderPhaseFix(p phaseFixPrompt) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Fix phase %d: %s\n\n", p.Phase.Number, p.Phase.Name)
	fmt.Fprintf(&b, "You are the worker for the change %q in the run worktree.\n", p.Slug)
	b.WriteString("Reviewers found issues in the full phase diff. Fix every one and close the phase, ")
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
	b.WriteString("- Fix every phase review issue. Do not start or reword a task.\n")
	if len(p.Siblings) > 0 {
		fmt.Fprintf(&b, "- Phases %s are running in parallel elsewhere; their tasks are off-limits.\n",
			parallelPhaseNames(p.Siblings))
	}
	b.WriteString("- Do not tick checkboxes in the design. The binary owns them and resets any you touch.\n")
	b.WriteString("- Do not commit, tag, or push. The binary records checkpoints and real commits.\n")
	b.WriteString("- Do not run `good-vibes done`, `commit`, or `sign`.\n")
	fmt.Fprintf(&b, "- Write docs the task names under docs/.\n")
	fmt.Fprintf(&b, "- Do not write the phase handoff; the phase end asks for it.\n")
	fmt.Fprintf(&b, "- The design lives at %s.\n", p.DesignPath)

	writePhaseFixNote(&b, p.Phase.Number, p.NotePath)
	writeChecks(&b, p.Checks)

	if strings.TrimSpace(p.Feedback) != "" {
		b.WriteString("\n## Reviewer feedback\n\n")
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
	// Checks is the rendered checks section the binary runs after the turn.
	Checks string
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

// finalWorkerPrompt is the context for one final gate fix turn.
type finalWorkerPrompt struct {
	Slug       string
	Verify     string
	Intent     string
	Good       []string
	Issues     []string
	Handoffs   string
	Proposal   string
	Design     string
	DesignPath string
	// Checks is the rendered checks section the binary runs after the turn.
	Checks string
}

// GoodList is one bullet per pattern the final reviewers asked the worker to
// keep.
func (p finalWorkerPrompt) GoodList() string {
	lines := make([]string, 0, len(p.Good))
	for _, good := range p.Good {
		lines = append(lines, "- "+good)
	}
	return strings.Join(lines, "\n")
}

// IssueList is one bullet per final review issue.
func (p finalWorkerPrompt) IssueList() string {
	lines := make([]string, 0, len(p.Issues))
	for _, issue := range p.Issues {
		lines = append(lines, "- "+issue)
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
	// Checks is the rendered checks section the binary runs after the handoff.
	Checks string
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
	b.WriteString("2. Do not commit, tag, push, or run `good-vibes done`.\n")
	b.WriteString("3. Leave the worktree green.\n")

	writeChecks(&b, p.Checks)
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
