package orchestrate

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/docshape"
	"github.com/kalverra/good-vibes/internal/gitx"
)

// workerPrompt is the context for one worker turn.
type workerPrompt struct {
	Slug string
	// Todo is every phase in the design, so the worker sees the whole plan.
	Todo     []change.Phase
	Task     change.Task
	Global   int
	Proposal string
	Design   string
	Handoff  string
	Feedback string
	Checks   string
	// HandRuns are the configured-check commands the last turn ran by hand.
	HandRuns   []HandRun
	DesignPath string
	// NotePath is where the worker writes this task's note.
	NotePath string
	// Earlier is the capped brief of earlier tasks' notes in this phase. It
	// stays empty when the session continues, which already holds it.
	Earlier string
	// WorkingSet lists the files the run has changed so far. It stays empty
	// when the session continues, which already holds it.
	WorkingSet string
	// GateFailed says whether the last attempt failed the gate. Only then does
	// the feedback carry the checks re-run rule.
	GateFailed bool
	// Siblings are the other phases in this phase's parallel group. Their
	// tasks run elsewhere and are off-limits.
	Siblings []change.Phase
}

// renderWorker builds the worker's task prompt. The static rules, note
// instructions, and checks come first, so a provider's prefix cache can reuse
// them across tasks and even across changes in the same repo. The change
// context follows, then the per-task parts, with the task to implement last.
func renderWorker(p workerPrompt) string {
	var b strings.Builder
	b.WriteString("You are the worker in the run worktree. Implement only the task under Current task.\n\n")

	b.WriteString("## Rules\n\n")
	b.WriteString("- Do only this task. Do not start the next one.\n")
	if len(p.Siblings) > 0 {
		fmt.Fprintf(&b, "- Phases %s are running in parallel elsewhere; their tasks are off-limits.\n",
			parallelPhaseNames(p.Siblings))
	}
	b.WriteString("- Do not tick checkboxes in the design. The binary owns them and resets any you touch.\n")
	b.WriteString("- Do not commit, tag, or push. The binary records checkpoints and real commits.\n")
	b.WriteString("- Do not run `good-vibes done`, `commit`, or `sign`.\n")
	b.WriteString("- Do not reword a task. Stop and say so only when a task is wrong or the design cannot work. ")
	b.WriteString("For design prose that is out of date, correct it as the Task notes section says.\n")
	b.WriteString("- Write docs the task names under docs/.\n")

	writeTaskNotes(&b)
	writeChecks(&b, p.Checks)

	writeChangeHeader(&b, p.Slug, p.DesignPath)
	writeSection(&b, "Proposal", p.Proposal)
	writeSection(&b, "Design", p.Design)
	writeSection(&b, "Latest handoff", p.Handoff)

	if len(p.Todo) > 0 {
		b.WriteString("\n")
		b.WriteString(renderTodo(p.Todo, p.Siblings, p.Global))
	}
	writeEarlierTasks(&b, p.Earlier)
	writeWorkingSet(&b, p.WorkingSet)
	writeHandRuns(&b, p.HandRuns)
	writeFeedback(&b, "Feedback from the last attempt", p.Feedback, p.GateFailed)
	writeCurrentTask(&b, p.Global, p.Task.Text, p.NotePath)
	return b.String()
}

const commitNoteGuidance = "- Commit: first line is an imperative, capitalized subject " +
	"(target <=50 chars, max 72, no trailing period, no markdown backticks); " +
	"blank line; then 1-3 sentences explaining why the change was made rather than restating the diff.\n" +
	"- Type the first line when you know the type: `type(scope): description`, from feat, fix, perf, " +
	"refactor, revert, build, ci, test, docs, chore. Scope is optional, a short area name. " +
	"Add `!` before the colon, and a `BREAKING CHANGE: <what breaks>` paragraph, only when users must " +
	"change something. If unsure of the type, write a plain imperative subject.\n\n"

// writeTaskNotes tells a task worker how to write the note the phase handoff
// reads. It stays free of the change slug and design path so tasks in different
// changes share the prefix. The note path lives under Current task, which stays
// per task. The design-correction rule lives here, while the task is live,
// instead of at the phase end.
func writeTaskNotes(b *strings.Builder) {
	b.WriteString("\n## Task notes\n\n")
	b.WriteString("Write the note with these sections:\n\n")
	b.WriteString("- Done: what landed, in one to five bullets.\n")
	b.WriteString("- Deviations: where the design was wrong and what you did instead. \"None.\" when nothing.\n")
	b.WriteString("- Open issues: anything the next phase must know.\n")
	b.WriteString("- Next-phase notes\n")
	b.WriteString(commitNoteGuidance)
	b.WriteString("Rewrite the note on a fix round so it describes the final state. ")
	b.WriteString("If the approach or risks in the design are now wrong, correct those sections in place; ")
	b.WriteString("never reword a task.\n")
}

// writePhaseFixNote tells a phase fix worker how to write the note the phase
// handoff reads. It stays free of the phase number and design path so phase
// fixes share the prefix. Current fix names the note path.
func writePhaseFixNote(b *strings.Builder) {
	b.WriteString("\n## Phase fix note\n\n")
	b.WriteString("Write the note with these sections:\n\n")
	b.WriteString("- Done: what the fix changed, in one to five bullets.\n")
	b.WriteString("- Deviations: where the design was wrong and what you did instead. \"None.\" when nothing.\n")
	b.WriteString("- Open issues: anything the next phase must know.\n")
	b.WriteString("- Next-phase notes\n")
	b.WriteString(commitNoteGuidance)
	b.WriteString("Describe the final state of the phase.\n")
}

// writeChangeHeader names the change and where its design lives. It follows the
// static rules and checks, so tasks in different changes share that prefix.
func writeChangeHeader(b *strings.Builder, slug, designPath string) {
	b.WriteString("\n## Change\n\n")
	fmt.Fprintf(b, "The change slug is `%s`.\n", slug)
	designPath = strings.TrimSpace(designPath)
	if designPath != "" {
		fmt.Fprintf(b, "\nThe design lives at %s.\n", designPath)
	}
}

// renderTodo writes every phase in the design and marks the current task. The
// whole plan gives the worker context without another read of design.md. A
// sibling phase's tasks run in another lane, so only its heading is shown.
func renderTodo(phases, siblings []change.Phase, current int) string {
	var b strings.Builder
	b.WriteString("## TODO\n\n")
	b.WriteString("Tasks after the one marked `>` are context only. Do not implement them.\n")
	index := 0
	for _, phase := range phases {
		fmt.Fprintf(&b, "\n### Phase %d: %s\n\n", phase.Number, displayPhaseName(phase))
		if isSiblingPhase(siblings, phase.Number) {
			b.WriteString("(runs in another lane, off-limits)\n")
			index += len(phase.Tasks)
			continue
		}
		for _, task := range phase.Tasks {
			index++
			box := "[ ]"
			if task.Done {
				box = "[x]"
			}
			marker := " "
			if index == current {
				marker = ">"
			}
			fmt.Fprintf(&b, "%s - %s %s\n", marker, box, task.Text)
		}
	}
	return b.String()
}

// isSiblingPhase reports whether a phase runs in another lane.
func isSiblingPhase(siblings []change.Phase, number int) bool {
	for _, sibling := range siblings {
		if sibling.Number == number {
			return true
		}
	}
	return false
}

// writeCurrentTask names the one task this turn implements and where its note
// goes. It comes last so the task is the final thing the worker reads.
func writeCurrentTask(b *strings.Builder, global int, text, notePath string) {
	b.WriteString("\n## Current task\n\n")
	fmt.Fprintf(b, "### Task %d: %s\n\n", global, text)
	if strings.TrimSpace(notePath) != "" {
		fmt.Fprintf(b, "Write the task note at `%s` last, after the code.\n", notePath)
	}
}

// writeCurrentFix names the phase this review fix closes and where its note
// goes. It comes last so the phase is the final thing the worker reads.
func writeCurrentFix(b *strings.Builder, phase change.Phase, notePath string) {
	b.WriteString("\n## Current fix\n\n")
	fmt.Fprintf(b, "### Phase %d: %s\n\n", phase.Number, displayPhaseName(phase))
	if strings.TrimSpace(notePath) != "" {
		fmt.Fprintf(b, "Write the phase fix note at `%s` last, after the fix.\n", notePath)
	}
}

// writeFeedback appends a failure's feedback. When the gate failed, the checks
// re-run rule opens the section. A review-only finding has no failing check to
// re-run, so it leaves the rule out.
func writeFeedback(b *strings.Builder, title, feedback string, rerun bool) {
	feedback = strings.TrimSpace(feedback)
	if feedback == "" {
		return
	}
	fmt.Fprintf(b, "\n## %s\n\n", title)
	if rerun {
		b.WriteString(reRunRule())
		b.WriteString("\n\n")
	}
	b.WriteString(feedback)
	b.WriteString("\n")
}

// reRunRule tells a worker to confirm its fixes against the checks that failed.
// The final worker's wording lives in its template, because it uses verify
// --exec instead.
func reRunRule() string {
	return "Before you end your turn, re-run each failing check " +
		"with `good-vibes verify <name>` until it passes."
}

// writeEarlierTasks appends the brief of earlier tasks in the phase, or
// nothing when the session is not fresh or the phase has no earlier notes.
func writeEarlierTasks(b *strings.Builder, brief string) {
	brief = strings.TrimSpace(brief)
	if brief == "" {
		return
	}
	b.WriteString("\n")
	b.WriteString(brief)
	b.WriteString("\n")
}

// writeWorkingSet appends the working set section, or nothing when the run has
// no checkpoints yet or the git call failed.
func writeWorkingSet(b *strings.Builder, section string) {
	section = strings.TrimSpace(section)
	if section == "" {
		return
	}
	b.WriteString("\n")
	b.WriteString(section)
	b.WriteString("\n")
}

// workingSetLimit caps the files a working set lists, so a long run cannot
// flood a fresh prompt.
const workingSetLimit = 40

// workingSetSection lists the files the run has changed through its last
// checkpoint. Files changed in this phase come first and are marked, because
// the worker is picking up where the phase left off. The change folder stays
// out, since the prompt already carries the design and notes.
func workingSetSection(stats []gitx.FileStat, phasePaths []string, changeDir string) string {
	phase := make(map[string]bool, len(phasePaths))
	for _, path := range phasePaths {
		phase[filepath.ToSlash(path)] = true
	}
	changeDir = strings.TrimSuffix(filepath.ToSlash(changeDir), "/")

	var thisPhase, other []gitx.FileStat
	for _, stat := range stats {
		path := filepath.ToSlash(stat.Path)
		if path == changeDir || strings.HasPrefix(path, changeDir+"/") {
			continue
		}
		if phase[path] {
			thisPhase = append(thisPhase, stat)
			continue
		}
		other = append(other, stat)
	}
	byPath := func(a, b gitx.FileStat) int { return strings.Compare(a.Path, b.Path) }
	slices.SortFunc(thisPhase, byPath)
	slices.SortFunc(other, byPath)
	all := make([]gitx.FileStat, 0, len(thisPhase)+len(other))
	all = append(all, thisPhase...)
	all = append(all, other...)
	if len(all) == 0 {
		return ""
	}

	var b strings.Builder
	b.WriteString("## Working set\n\n")
	b.WriteString(
		"Files this run has changed so far. Read these first; earlier task notes say what changed in them.\n\n",
	)
	more := 0
	if len(all) > workingSetLimit {
		more = len(all) - workingSetLimit
		all = all[:workingSetLimit]
	}
	for _, stat := range all {
		mark := ""
		if phase[filepath.ToSlash(stat.Path)] {
			mark = ", this phase"
		}
		if stat.Binary {
			fmt.Fprintf(&b, "- %s (bin%s)\n", stat.Path, mark)
			continue
		}
		fmt.Fprintf(&b, "- %s (+%d −%d%s)\n", stat.Path, stat.Added, stat.Removed, mark)
	}
	if more > 0 {
		fmt.Fprintf(&b, "- … and %d more\n", more)
	}
	return b.String()
}

// renderPlaceholderNote is the note the binary writes when a worker never
// writes one. It keeps the handoff shape and names the missing notes.
func renderPlaceholderNote(global int, task change.Task) string {
	return renderPlaceholder(change.TaskHeading(global, task.Text))
}

// renderPhaseFixPlaceholder is the placeholder for a phase review fix whose
// worker wrote no note.
func renderPhaseFixPlaceholder(phase int) string {
	return renderPlaceholder(fmt.Sprintf("Phase %d review fix", phase))
}

// renderPlaceholder writes an empty note with the handoff's sections.
func renderPlaceholder(title string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", title)
	fmt.Fprintf(&b, "## %s\n\n%s\n\n", docshape.HandoffDone, change.PlaceholderNoteDone)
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

// writeHandRuns appends the nudge for a worker that ran a configured check's
// job by hand. It names what the command cost and the binary form that records
// a pass or warms the final gate's cache, so the next turn spends its time on
// new work.
func writeHandRuns(b *strings.Builder, runs []HandRun) {
	if len(runs) == 0 {
		return
	}
	b.WriteString("\n## Checks you ran by hand\n\n")
	for _, run := range runs {
		duration := shortCheckDuration(time.Duration(run.DurationMS) * time.Millisecond)
		fmt.Fprintf(b, "- `%s` ran %d %s, %s. It does the job of `%s`, ",
			run.Command, run.Count, runCountWord(run.Count), duration, run.Check)
		if run.Final {
			if run.Exact && len(run.Extra) == 0 {
				b.WriteString("which the final gate runs on the whole change. " +
					"Run a package-scoped form through `good-vibes verify --exec` " +
					"so it shares the gate's environment and cache.")
			} else {
				fmt.Fprintf(b, "which the final gate runs on the whole change. "+
					"Run a narrow form with `good-vibes verify --exec -- %s` so it shares the gate's environment and cache.",
					handRunNarrow(run))
			}
		} else {
			fmt.Fprintf(b, "which `good-vibes verify %s` runs on the whole change. "+
				"A pass it records is reused by the gate.", run.Check)
		}
		if len(run.Extra) > 0 {
			fmt.Fprintf(b, " Leave out `%s`: the run environment keeps the cache honest.",
				strings.Join(run.Extra, "`, `"))
		}
		b.WriteString("\n")
	}
}

// handRunsSection renders the hand-run nudge for a template field.
func handRunsSection(runs []HandRun) string {
	var b strings.Builder
	writeHandRuns(&b, runs)
	return b.String()
}

// handRunNarrow is the command a worker should run through verify --exec: the
// raw command without the flags the check's run already lacks, such as
// -count=1.
func handRunNarrow(run HandRun) string {
	if len(run.Extra) == 0 {
		return run.Command
	}
	drop := make(map[string]bool, len(run.Extra))
	for _, extra := range run.Extra {
		drop[extra] = true
	}
	fields := strings.Fields(run.Command)
	kept := fields[:0]
	for _, field := range fields {
		if !drop[field] {
			kept = append(kept, field)
		}
	}
	return strings.Join(kept, " ")
}

// runCountWord is "time" for one run and "times" otherwise.
func runCountWord(count int) string {
	if count == 1 {
		return "time"
	}
	return "times"
}

// checksSection tells a task worker which commands the binary runs after its
// turn. The re-run rule for a failed attempt lives in the feedback section.
func checksSection(checks []config.CheckConfig) string {
	return renderChecks(checks, false)
}

// finalChecksSection is checksSection for the final worker. The final gate runs
// each check fresh once, then trusts the cache this environment holds. Its
// checks may not appear in implement.verify, so it points at verify --exec,
// which runs any command in the run's environment and warms that cache.
func finalChecksSection(checks []config.CheckConfig) string {
	return renderChecks(checks, true)
}

func renderChecks(checks []config.CheckConfig, final bool) string {
	var b strings.Builder
	b.WriteString("## Checks\n\n")
	fixing := 0
	if len(checks) == 0 {
		b.WriteString("This project configures no checks. Run the tests for what you touch.\n")
	} else {
		b.WriteString("The binary runs these after your turn, before any reviewer sees the code:\n\n")
		for _, check := range checks {
			fmt.Fprintf(&b, "- %s: `%s`", check.Name, check.Run)
			if strings.TrimSpace(check.Quick) != "" {
				fmt.Fprintf(&b, " (quick: `%s`)", check.Quick)
			}
			if check.Fix {
				b.WriteString(" (fixing)")
				fixing++
			}
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}
	if fixing > 0 {
		b.WriteString("Fixing checks run first, one at a time in config order, and may rewrite files.\n")
	}
	if len(checks) > 0 {
		b.WriteString(verifyHints(checks, final))
	}
	return b.String()
}

// verifyHintChecks caps how many checks the hint lists, so a large config
// cannot crowd out the rest of the prompt.
const verifyHintChecks = 8

// verifyHints points a worker at the binary's verify command, pairing every
// check name with the exact command it runs. A worker that reaches for the raw
// command instead is the duplicate work the time ledger measures, so the list
// covers each one up to the cap. The final worker keeps a single example
// because its checks need not be in the config and the gate runs each one fresh
// once before trusting the cache this environment holds.
func verifyHints(checks []config.CheckConfig, final bool) string {
	var b strings.Builder
	if final {
		example := hintCheck(checks)
		command := strings.TrimSpace(example.Quick)
		if command == "" {
			command = example.Run
		}
		fmt.Fprintf(&b, "Run a check through the binary: `good-vibes verify --exec -- %s`. ", command)
		b.WriteString("The final gate runs each check fresh once, then trusts the cache this environment holds, ")
		b.WriteString("so a narrow run warms the same cache.\n")
		b.WriteString("You do not need to run the full list yourself; the binary runs it once for everyone.\n")
		return b.String()
	}
	var list strings.Builder
	listed := 0
	for _, check := range checks {
		run := strings.TrimSpace(check.Run)
		if run == "" {
			continue
		}
		if listed == verifyHintChecks {
			break
		}
		fmt.Fprintf(&list, "- `good-vibes verify %s` runs `%s`\n", check.Name, run)
		listed++
	}
	if listed == 0 {
		return ""
	}
	b.WriteString("Run a full check through the binary, never as the raw command. ")
	b.WriteString("A pass is recorded, and the gate reuses it:\n")
	b.WriteString(list.String())
	if quick := strings.TrimSpace(hintCheck(checks).Quick); quick != "" {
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

// gateFixPrompt is the short prompt for a worker whose live session already
// holds the task and only the gate failed.
type gateFixPrompt struct {
	Global     int
	Task       change.Task
	Feedback   string
	Checks     string
	HandRuns   []HandRun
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
	writeHandRuns(&b, p.HandRuns)
	writeFeedback(&b, "Feedback from the last attempt", p.Feedback, true)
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
	HandRuns   []HandRun
	DesignPath string
	NotePath   string
	// GateFailed says whether the last attempt failed the gate, which is the
	// only case that adds the checks re-run rule.
	GateFailed bool
	Siblings   []change.Phase
}

// renderPhaseFix asks the worker to fix the issues a phase review found. Like
// renderWorker, the static parts come first, the change context follows, and
// the phase to close comes last.
func renderPhaseFix(p phaseFixPrompt) string {
	var b strings.Builder
	b.WriteString("You are the worker in the run worktree. Reviewers found issues in the full phase diff. ")
	b.WriteString("Fix every one and close the phase, do not start the next one.\n\n")

	b.WriteString("## Rules\n\n")
	b.WriteString("- Fix every phase review issue. Do not start or reword a task.\n")
	if len(p.Siblings) > 0 {
		fmt.Fprintf(&b, "- Phases %s are running in parallel elsewhere; their tasks are off-limits.\n",
			parallelPhaseNames(p.Siblings))
	}
	b.WriteString("- Do not tick checkboxes in the design. The binary owns them and resets any you touch.\n")
	b.WriteString("- Do not commit, tag, or push. The binary records checkpoints and real commits.\n")
	b.WriteString("- Do not run `good-vibes done`, `commit`, or `sign`.\n")
	b.WriteString("- Write docs the task names under docs/.\n")

	writePhaseFixNote(&b)
	writeChecks(&b, p.Checks)

	writeChangeHeader(&b, p.Slug, p.DesignPath)
	writeSection(&b, "Proposal", p.Proposal)
	writeSection(&b, "Design", p.Design)
	writeSection(&b, "Latest handoff", p.Handoff)

	b.WriteString("\n## Phase tasks\n\n")
	for _, task := range p.Phase.Tasks {
		box := "[ ]"
		if task.Done {
			box = "[x]"
		}
		fmt.Fprintf(&b, "- %s %s\n", box, task.Text)
	}

	writeHandRuns(&b, p.HandRuns)
	writeFeedback(&b, "Reviewer feedback", p.Feedback, p.GateFailed)
	writeCurrentFix(&b, p.Phase, p.NotePath)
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
	Diff        diffView
	Verify      string
	Proposal    string
	Design      string
	DesignPath  string
	VerdictPath string
	// Scope is "task" or "phase", so a custom template can tell them apart.
	Scope string
	// FollowUp is set from round 2 on, when the reviewer checks the last
	// round's findings against a fix diff.
	FollowUp reviewFollowUp
	// Context is the resolved review standards from config.
	Context string
	// Rules are the nested REVIEW.md files that cover the changed paths.
	Rules string
}

// integrationPrompt is the context for a worker's integration turn. It fixes
// the combination of a parallel group's lanes or a run tree that conflicted
// with its base: a merge conflict or a failed verify on the combined tree.
type integrationPrompt struct {
	Slug      string
	Group     change.Group
	Phase     change.Phase
	Sync      *integrationSync
	Conflicts []string
	// Derived lists the conflicted paths the binary regenerates, so the prompt
	// tells the worker to leave them alone.
	Derived    []string
	Verify     string
	Feedback   string
	NotePath   string
	Handoffs   string
	Proposal   string
	Design     string
	DesignPath string
	// Checks is the rendered checks section the binary runs after the turn.
	Checks string
	// HandRuns are the configured-check commands the last turn ran by hand.
	HandRuns []HandRun
	// GateFailed says whether the last verify failed, so only then does the
	// feedback carry the checks re-run rule.
	GateFailed bool
}

// integrationSync is the base sync an integration round resolves. It replaces
// the group context in the sync prompt.
type integrationSync struct {
	// Branch is the base branch name.
	Branch string
	// From and To are the short tips before and after the sync.
	From string
	To   string
}

// Heading is the prompt's first line.
func (p integrationPrompt) Heading() string {
	if p.Sync != nil {
		return "# Sync the run with " + p.Sync.Branch
	}
	return fmt.Sprintf("# Integrate the parallel group %q", p.Group.Name)
}

// Intro says why the turn runs, after the worker's change line.
func (p integrationPrompt) Intro() string {
	if p.Sync != nil {
		return "The base branch moved while the run worked. The binary merged its changes into this worktree, and the " +
			"combination needs one fix turn before the final gate runs."
	}
	return "The phases in this group ran in separate lane worktrees. The binary has combined their work in this " +
		"worktree, and the combination needs one fix turn before the run can continue."
}

// HasPhases reports whether the turn integrates a parallel group.
func (p integrationPrompt) HasPhases() bool {
	return len(p.Group.Phases) > 0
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

// DerivedList names the derived files the binary regenerates, in a code span
// each so a path with a space or punctuation stays readable.
func (p integrationPrompt) DerivedList() string {
	names := make([]string, 0, len(p.Derived))
	for _, path := range p.Derived {
		names = append(names, "`"+path+"`")
	}
	return strings.Join(names, ", ")
}

// HandRunsText renders the hand-run nudge for the template.
func (p integrationPrompt) HandRunsText() string {
	return handRunsSection(p.HandRuns)
}

// finalWorkerPrompt is the context for one final gate fix turn.
type finalWorkerPrompt struct {
	Slug       string
	Verify     string
	Intent     string
	Good       []string
	Issues     []string
	NotePath   string
	Handoffs   string
	Proposal   string
	Design     string
	DesignPath string
	// Checks is the rendered checks section the binary runs after the turn.
	Checks string
	// HandRuns are the configured-check commands the last turn ran by hand.
	HandRuns []HandRun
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

// HandRunsText renders the hand-run nudge for the template.
func (p finalWorkerPrompt) HandRunsText() string {
	return handRunsSection(p.HandRuns)
}

// reviewFollowUp is the extra context a reviewer gets from round 2 on, at the
// final gate and at task and phase reviews. Its zero Active value keeps the
// first-round prompt unchanged.
type reviewFollowUp struct {
	Active bool
	// Round is the current review round number and Prior names the round whose
	// findings these are.
	Round int
	Prior int
	// Findings are the previous round's findings, tagged with reviewer and
	// category.
	Findings []GateFinding
	// Verdicts are the previous round's verdict file paths.
	Verdicts []string
	// FixDiff is the packet from the reviewed tree to the current tree.
	FixDiff diffView
}

// FindingsList is one bullet per previous finding.
func (f reviewFollowUp) FindingsList() string {
	lines := make([]string, 0, len(f.Findings))
	for _, finding := range f.Findings {
		line := "- " + finding.Text
		if finding.Reviewer != "" {
			line += " (" + finding.Reviewer + ")"
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// VerdictList is one bullet per previous verdict file.
func (f reviewFollowUp) VerdictList() string {
	lines := make([]string, 0, len(f.Verdicts))
	for _, verdict := range f.Verdicts {
		lines = append(lines, "- "+verdict)
	}
	return strings.Join(lines, "\n")
}

// finalReviewerPrompt is the context for one final gate reviewer turn.
type finalReviewerPrompt struct {
	Slug       string
	Reviewer   string
	Number     int
	Proposal   string
	Design     string
	DesignPath string
	Handoffs   string
	Context    string
	// Rules are the nested REVIEW.md files that cover the changed paths.
	Rules string
	// FollowUp is set from round 2 on, when the reviewer checks the last round's
	// findings against a fix diff.
	FollowUp reviewFollowUp
	// DocsMap is the docs map (llms.txt) as of the worktree. It is sent only on
	// a fresh session, like the other static documents.
	DocsMap string
	// TouchedDocs are docs-root paths the run diff adds, edits, or deletes.
	TouchedDocs []string
	// ImpactDocs are the docs whose coverage the run diff touched and that the
	// diff did not edit. They are set on every turn, fresh or resumed, because
	// a fix round can change the list.
	ImpactDocs    []docs.ImpactDoc
	Verify        string
	VerifySkipped bool
	Diff          diffView
	VerdictPath   string
}

// TouchedDocList names the docs the run diff touched, or says none did.
func (p finalReviewerPrompt) TouchedDocList() string {
	if len(p.TouchedDocs) == 0 {
		return "no docs"
	}
	return strings.Join(p.TouchedDocs, ", ")
}

// ImpactDocList is one bullet per doc on the impact list, with the covers
// entries and changed paths that put it there.
func (p finalReviewerPrompt) ImpactDocList() string {
	return impactDocLines(p.ImpactDocs)
}

// impactDocLines renders one bullet per impact doc, naming the covers entries
// and changed paths that put it on the list.
func impactDocLines(impact []docs.ImpactDoc) string {
	lines := make([]string, 0, len(impact))
	for _, doc := range impact {
		lines = append(lines, "- "+doc.Rel+" ("+doc.Detail()+")")
	}
	return strings.Join(lines, "\n")
}

// finalDocsPrompt is the context for the docs pass after the code reviewers.
// It names the docs the change touched and the docs whose coverage it hit,
// plus the map and rules for judging them.
type finalDocsPrompt struct {
	Slug     string
	Reviewer string
	// DocsMap is the docs map (llms.txt) scanned from the worktree.
	DocsMap string
	// TouchedDocs are docs-root paths the run diff adds, edits, or deletes.
	TouchedDocs []string
	// ImpactDocs are the docs whose coverage the run diff touched and that the
	// diff did not edit. From round 2 on, only the fix diff's impact docs are
	// listed.
	ImpactDocs []docs.ImpactDoc
	// FollowUp is set from round 2 on, when the docs pass reads the fix diff
	// and keeps the previous verdict for docs the fix did not touch.
	FollowUp    reviewFollowUp
	Diff        diffView
	VerdictPath string
	// Fresh is true when the docs pass starts a new conversation, so only then
	// does its prompt carry the docs map.
	Fresh bool
}

// TouchedDocList names the docs the run diff touched, or says none did.
func (p finalDocsPrompt) TouchedDocList() string {
	if len(p.TouchedDocs) == 0 {
		return "no docs"
	}
	return strings.Join(p.TouchedDocs, ", ")
}

// ImpactDocList is one bullet per doc on the impact list, with the covers
// entries and changed paths that put it there.
func (p finalDocsPrompt) ImpactDocList() string {
	return impactDocLines(p.ImpactDocs)
}

// finalReviewerDocsPrompt is the context for one doc re-ask turn. It names the
// docs the reviewer skipped and the file to write, so it works on a resumed
// session and on a harness that starts a fresh conversation.
type finalReviewerDocsPrompt struct {
	Slug        string
	Reviewer    string
	Number      int
	MissingDocs []docs.ImpactDoc
	Diff        diffView
	OutputPath  string
}

// MissingDocList is one bullet per doc that still needs a verdict.
func (p finalReviewerDocsPrompt) MissingDocList() string {
	return impactDocLines(p.MissingDocs)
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
	// Context is the resolved review standards from config.
	Context string
	// Rules are the nested REVIEW.md files that cover the changed paths.
	Rules string
}
