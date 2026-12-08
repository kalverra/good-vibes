package orchestrate

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/closing"
	"github.com/kalverra/good-vibes/internal/docshape"
	"github.com/kalverra/good-vibes/internal/fsx"
)

// BuildSummary renders the run summary from the run record and the phase
// handoffs. It is pure: the same state always produces the same bytes. The
// summary is written into the change folder so it lands with the branch, and a
// copy stays in the run folder.
func BuildSummary(run *Run, todo *change.Todo, handoffs map[int]string) string {
	var b strings.Builder
	generated := run.Updated
	if generated == "" {
		generated = run.Started
	}
	fmt.Fprintf(&b, "---\nslug: %s\nrun: %s\noutcome: %s\ngenerated: %s\n---\n\n",
		run.Slug,
		run.ID,
		summaryOutcome(run),
		generated,
	)
	fmt.Fprintf(&b, "# Run summary: %s\n\n", run.Slug)
	writeSummaryOutcome(&b, run)
	writeSummaryTotals(&b, run, todo)
	writeSummaryTime(&b, run)
	writeSummaryPhases(&b, run, todo, handoffs)
	writeSummaryGate(&b, run)
	writeSummaryShip(&b, run)
	writeSummaryDocs(&b, run)
	return strings.TrimRight(b.String(), "\n") + "\n"
}

// summaryOutcome names a finished run done, and a stopped run stopped. A run
// still marked running is being summarized by the done path before finish
// flips its status.
func summaryOutcome(run *Run) string {
	if run.Status == Stopped {
		return "stopped"
	}
	return "done"
}

// writeSummaryOutcome renders the status, branch, and final verdicts.
func writeSummaryOutcome(b *strings.Builder, run *Run) {
	b.WriteString("## Outcome\n\n")
	fmt.Fprintf(b, "- Status: %s\n", summaryOutcome(run))
	branch := run.Branch
	if branch == "" {
		branch = "—"
	}
	fmt.Fprintf(b, "- Branch: %s\n", branch)
	if summaryOutcome(run) == "stopped" && run.StopReason != "" {
		fmt.Fprintf(b, "- Stop reason: %s\n", run.StopReason)
	}
	if run.Closeout != nil {
		fmt.Fprintf(b, "- Close-out: %s\n", closing.CloseoutLine(run.Closeout.Status, run.Closeout.Reason))
	}
	if line := closing.Line(run.Close); line != "" {
		fmt.Fprintf(b, "- Close: %s\n", line)
	}
	if run.Gate != nil && len(run.Gate.Verdicts) > 0 {
		for _, verdict := range run.Gate.Verdicts {
			b.WriteString("- Final verdict: ")
			fmt.Fprintf(b, "%s %s (issues: %d)\n",
				verdict.Reviewer,
				verdictStatus(verdict.Approved),
				verdict.Issues,
			)
		}
	} else {
		b.WriteString("- Final verdict: no final review\n")
	}
	if run.Gate != nil && len(run.Gate.Issues) > 0 {
		b.WriteString("- Open issues:\n")
		for _, issue := range run.Gate.Issues {
			fmt.Fprintf(b, "  - %s\n", issue)
		}
	}
	b.WriteString("\n")
}

// verdictStatus renders one reviewer's result.
func verdictStatus(approved bool) string {
	if approved {
		return "approved"
	}
	return "requested changes"
}

// writeSummaryTotals renders the run totals. Spend, duration, and tokens come
// from the run's usage rollup.
func writeSummaryTotals(b *strings.Builder, run *Run, todo *change.Todo) {
	b.WriteString("## Totals\n\n")
	done, total := 0, 0
	phases := 0
	if todo != nil {
		done, total = todo.Counts()
		phases = len(todo.Phases)
	}
	usage := run.Usage(RunScope())
	fmt.Fprintf(b, "- Tasks: %d of %d\n", done, total)
	fmt.Fprintf(b, "- Phases: %d\n", phases)
	fmt.Fprintf(b, "- Checkpoints: %d\n", len(run.Checkpoints))
	fmt.Fprintf(b, "- Duration: %s\n", summaryDuration(time.Duration(usage.DurationMS)*time.Millisecond))
	fmt.Fprintf(b, "- Cost: %s\n", summaryCost(usage.CostUSD, usage.HasCost))
	fmt.Fprintf(b, "- Fresh input tokens: %d\n", usage.FreshInput())
	fmt.Fprintf(b, "- Cache read tokens: %d\n", usage.CacheReadTokens)
	fmt.Fprintf(b, "- Cache write tokens: %d\n", usage.CacheWriteTokens)
	fmt.Fprintf(b, "- Output tokens: %d\n", usage.OutputTokens)
	writeSummaryModels(b, usage)
	b.WriteString("\n")
}

// writeSummaryTime renders where the run's active time went. It writes nothing
// when no harness recorded a ledger field, so an older run's summary is
// unchanged.
func writeSummaryTime(b *strings.Builder, run *Run) {
	usage := run.Usage(RunScope())
	if !usage.HasLedger() {
		return
	}
	ledger := BuildTimeLedger(usage, run.Commands, run.GateChecks)
	b.WriteString("## Where the time went\n\n")
	b.WriteString("| Bucket | Time | Share |\n")
	b.WriteString("| --- | ---: | ---: |\n")
	for _, bucket := range ledger.Buckets {
		b.WriteString(timeBucketLine(bucket))
		b.WriteString("\n")
	}
	if ledger.OverlapMS > 0 {
		b.WriteString(
			"\nBuckets overlap by this much because lanes ran in parallel; " +
				"the Duration counts each lane once.\n",
		)
	}
	b.WriteString("\n")
	writeSummaryCommands(b, run.Commands)
	writeSummaryDuplicates(b, ledger.Duplicates)
}

// summaryCommandRows is how many of the run's slowest commands the summary
// lists. The rest stay in the run state.
const summaryCommandRows = 5

// writeSummaryCommands renders the slowest commands the run recorded.
func writeSummaryCommands(b *strings.Builder, commands []CommandStat) {
	if len(commands) == 0 {
		return
	}
	b.WriteString("Slowest commands:\n\n")
	b.WriteString("| Command | Kind | Count | Time |\n")
	b.WriteString("| --- | --- | ---: | ---: |\n")
	for _, command := range commands[:min(len(commands), summaryCommandRows)] {
		kind := command.Kind
		if kind == "" {
			kind = commandOther
		}
		fmt.Fprintf(b, "| `%s` | %s | %d | %s |\n",
			command.Command,
			kind,
			command.Count,
			summaryDuration(time.Duration(command.DurationMS)*time.Millisecond),
		)
	}
	b.WriteString("\n")
}

// writeSummaryDuplicates lists each command that repeats a full configured
// check beside the gate's runs of that check.
func writeSummaryDuplicates(b *strings.Builder, duplicates []DuplicateWork) {
	if len(duplicates) == 0 {
		return
	}
	b.WriteString("Duplicate work:\n\n")
	for _, duplicate := range duplicates {
		b.WriteString(duplicateWorkLine(duplicate))
		b.WriteString("\n")
	}
}

// duplicateWorkLine renders one duplicate: the run's command runs and time,
// then what the gate did with the same check.
func duplicateWorkLine(duplicate DuplicateWork) string {
	runs := "runs"
	if duplicate.Runs == 1 {
		runs = "run"
	}
	line := fmt.Sprintf("- `%s`: %d %s, %s; ",
		duplicate.Command,
		duplicate.Runs,
		runs,
		summaryDuration(time.Duration(duplicate.DurationMS)*time.Millisecond),
	)
	switch {
	case duplicate.GateRuns > 0:
		times := "times"
		if duplicate.GateRuns == 1 {
			times = "time"
		}
		line += fmt.Sprintf("the gate ran `%s` %d %s, %s",
			duplicate.Check,
			duplicate.GateRuns,
			times,
			summaryDuration(time.Duration(duplicate.GateMS)*time.Millisecond),
		)
	case duplicate.GateReused > 0:
		line += fmt.Sprintf("the gate reused a `%s` pass", duplicate.Check)
	default:
		line += fmt.Sprintf("the gate recorded no `%s` run", duplicate.Check)
	}
	return line + "."
}

// writeSummaryModels renders the run's spend per model. It writes nothing when
// the run records no model, so an old run keeps a totals list only.
func writeSummaryModels(b *strings.Builder, usage Usage) {
	models := usage.ModelsByCost()
	if len(models) == 0 {
		return
	}
	b.WriteString("\n| Model | Tokens | Cost |\n")
	b.WriteString("| --- | ---: | ---: |\n")
	for _, model := range models {
		fmt.Fprintf(b, "| %s | %d | %s |\n",
			model.Model,
			model.Usage.TotalTokens(),
			summaryCost(model.Usage.CostUSD, model.Usage.HasCost),
		)
	}
}

// writeSummaryPhases renders each phase's tasks, totals, checkpoints, and the
// Done section of its handoff.
func writeSummaryPhases(b *strings.Builder, run *Run, todo *change.Todo, handoffs map[int]string) {
	b.WriteString("## " + docshape.SummaryPhases + "\n\n")
	if todo == nil || len(todo.Phases) == 0 {
		b.WriteString("None.\n\n")
		return
	}
	for _, phase := range todo.Phases {
		fmt.Fprintf(b, "### Phase %d: %s\n\n", phase.Number, displayPhaseName(phase))
		b.WriteString("Tasks:\n\n")
		if len(phase.Tasks) == 0 {
			b.WriteString("- None.\n")
		}
		for _, task := range phase.Tasks {
			fmt.Fprintf(b, "- [%s] %s\n", taskBox(task.Done), task.Text)
		}
		b.WriteString("\n")
		checkpoints := checkpointsForPhase(run.Checkpoints, phase.Number)
		fmt.Fprintf(b, "Phase totals: %s\n\n", summaryPhaseTotals(run, phase.Number, checkpoints))
		fmt.Fprintf(
			b,
			"Checkpoints: %s Review fixes: %d Integration checks: %d\n\n",
			summaryCheckpointNames(checkpoints),
			countCheckpointPrefix(checkpoints, fmt.Sprintf("phase-%d-review-", phase.Number)),
			countCheckpointPrefix(checkpoints, "integrate-"),
		)
		b.WriteString("#### " + docshape.HandoffDone + "\n\n")
		writeHandoffDone(b, handoffs[phase.Number])
		b.WriteString("\n")
	}
}

// writeHandoffDone copies one phase's Done section, or says why it is missing.
func writeHandoffDone(b *strings.Builder, handoff string) {
	if handoff == "" {
		b.WriteString("_No handoff was written for this phase._\n")
		return
	}
	done, ok := change.HandoffSection(handoff, docshape.HandoffDone)
	switch {
	case !ok:
		fmt.Fprintf(b, "_The handoff has no \"## %s\" section._\n", docshape.HandoffDone)
	case done == "":
		fmt.Fprintf(b, "_The handoff's \"## %s\" section is empty._\n", docshape.HandoffDone)
	default:
		b.WriteString(done)
		b.WriteString("\n")
	}
}

// taskBox renders a task's checkbox state.
func taskBox(done bool) string {
	if done {
		return "x"
	}
	return " "
}

// checkpointsForPhase returns the checkpoints filed under one phase, excluding
// the post-run auto-close checkpoint.
func checkpointsForPhase(checkpoints []Checkpoint, phase int) []Checkpoint {
	var found []Checkpoint
	for _, checkpoint := range checkpoints {
		if checkpoint.Close {
			continue
		}
		if checkpoint.Phase == phase {
			found = append(found, checkpoint)
		}
	}
	return found
}

// summaryPhaseTotals renders the duration, cost, and tokens of one phase from
// the run's usage rollup.
func summaryPhaseTotals(run *Run, phase int, checkpoints []Checkpoint) string {
	usage := run.Usage(PhaseScope(phase))
	return fmt.Sprintf("%d checkpoints, %s, %s, %d input / %d output / %d cache read / %d cache write tokens",
		len(checkpoints),
		summaryDuration(time.Duration(usage.DurationMS)*time.Millisecond),
		summaryCost(usage.CostUSD, usage.HasCost),
		usage.InputTokens,
		usage.OutputTokens,
		usage.CacheReadTokens,
		usage.CacheWriteTokens,
	)
}

// summaryCheckpointNames joins a phase's checkpoint names, or says there are
// none.
func summaryCheckpointNames(checkpoints []Checkpoint) string {
	if len(checkpoints) == 0 {
		return "None."
	}
	names := make([]string, 0, len(checkpoints))
	for _, checkpoint := range checkpoints {
		names = append(names, checkpoint.Name)
	}
	return strings.Join(names, ", ")
}

// countCheckpointPrefix counts a phase's checkpoints whose name starts with a
// prefix. Review fixes are phase-<n>-review-* and integration checks are
// integrate-*.
func countCheckpointPrefix(checkpoints []Checkpoint, prefix string) int {
	count := 0
	for _, checkpoint := range checkpoints {
		if strings.HasPrefix(checkpoint.Name, prefix) {
			count++
		}
	}
	return count
}

// writeSummaryGate renders the gate's rounds, verify failures, verify result,
// and issues. A task or phase review's deferred findings show here too, even
// when the final gate deferred none.
func writeSummaryGate(b *strings.Builder, run *Run) {
	followUps := run.AllFollowUps()
	b.WriteString("## Final gate\n\n")
	if run.Gate == nil {
		b.WriteString("The final gate did not run.\n")
		writeSummaryFollowUps(b, followUps)
		b.WriteString("\n")
		return
	}
	fmt.Fprintf(b, "- Rounds used: %d; verify failures: %d\n", run.Gate.Round, run.Gate.VerifyTotal)
	fmt.Fprintf(b, "- Final verify: %s\n", summaryVerify(run))
	switch {
	case run.Gate.Stage == GateStageApproved && len(followUps) > 0:
		writeSummaryFollowUps(b, followUps)
	case len(run.Gate.Issues) == 0:
		b.WriteString("- Open issues: none\n")
	default:
		b.WriteString("- Open issues:\n")
		for _, issue := range run.Gate.Issues {
			fmt.Fprintf(b, "  - %s\n", issue)
		}
	}
	b.WriteString("\n")
}

// writeSummaryFollowUps renders every deferred finding as one bullet.
func writeSummaryFollowUps(b *strings.Builder, followUps []GateFinding) {
	if len(followUps) == 0 {
		return
	}
	b.WriteString("- Follow-ups:\n")
	for _, finding := range followUps {
		fmt.Fprintf(b, "  - %s\n", finding.Text)
	}
}

// writeSummaryShip renders the ship section: the base sync, the recipe or its
// result, and the pull request when one exists. It writes nothing for a run
// that saved no ship outcome, which keeps an old run's summary unchanged.
func writeSummaryShip(b *strings.Builder, run *Run) {
	ship := buildShipReport(run)
	if ship == nil {
		return
	}
	b.WriteString("## Ship\n\n")
	fmt.Fprintf(b, "- Sync: %s\n", ship.SyncLine())
	if !ship.Ran {
		fmt.Fprintf(b, "- Recipe: %s\n", ship.RecipeLine())
		b.WriteString("\n")
		return
	}
	fmt.Fprintf(b, "- Commits: %s\n", ship.CommitsLine())
	if line := ship.ResultLine(); line != "" {
		fmt.Fprintf(b, "- Result: %s\n", line)
	}
	if ship.PR != nil {
		fmt.Fprintf(b, "- Pull request: #%d %s\n", ship.PR.Number, ship.PR.URL)
	}
	b.WriteString("\n")
}

// writeSummaryDocs renders the impact docs the gate checked, with the fact or
// the reason that settled each one. A run with no impact docs writes nothing.
func writeSummaryDocs(b *strings.Builder, run *Run) {
	if run.Gate == nil || len(run.Gate.Checked) == 0 {
		return
	}
	b.WriteString("## " + docshape.SummaryDocsChecked + "\n\n")
	for _, check := range run.Gate.Checked {
		switch {
		case check.Updated:
			fmt.Fprintf(b, "- %s — updated\n", check.Path)
		case len(check.Reasons) > 0:
			fmt.Fprintf(b, "- %s — still true: %s\n", check.Path, strings.Join(check.Reasons, "; "))
		default:
			fmt.Fprintf(b, "- %s — not judged\n", check.Path)
		}
	}
	b.WriteString("\n")
}

// summaryVerify names the final verify result from the saved stage.
func summaryVerify(run *Run) string {
	if run.Settings.FinalVerify.Empty() {
		return "no commands configured"
	}
	switch run.Gate.Stage {
	case GateStageApproved, GateStageReview:
		return "passed"
	case GateStageFix:
		return "failed"
	default:
		return "not run yet"
	}
}

// summaryDuration renders a run or phase duration in the same shape the
// dashboard uses.
func summaryDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	d = d.Round(time.Second)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm%ds", int(d/time.Minute), int((d%time.Minute)/time.Second))
	default:
		return fmt.Sprintf("%dh%dm", int(d/time.Hour), int((d%time.Hour)/time.Minute))
	}
}

// summaryCost renders reported spend, or the dashboard's dash when no harness
// reported any.
func summaryCost(cost float64, hasCost bool) string {
	if !hasCost {
		return "$—"
	}
	if cost >= 0.01 {
		return fmt.Sprintf("$%.2f", cost)
	}
	return fmt.Sprintf("$%.4f", cost)
}

// writeRunSummary renders the summary into the run's change folder, folds it
// into the last checkpoint so it lands with the branch, and keeps a copy in the
// run folder.
func (r *runner) writeRunSummary() error {
	l := r.lane()
	todo, _, err := l.loadTodo()
	if err != nil {
		return err
	}
	content := []byte(BuildSummary(r.run, todo, l.handoffBodies(todo)))
	path := filepath.Join(l.changes.Dir(r.opts.Slug), change.SummaryFile)
	if err := fsx.WriteFile(path, content); err != nil {
		return fmt.Errorf("write run summary: %w", err)
	}
	if err := r.foldSummary(); err != nil {
		return err
	}
	return r.writeRunFolderSummary(content)
}

// writeRunFolderSummary writes summary.md into .good-vibes/runs/<id>/.
func (r *runner) writeRunFolderSummary(content []byte) error {
	if err := fsx.WriteFile(filepath.Join(r.runs.Dir(r.run.ID), change.SummaryFile), content); err != nil {
		return fmt.Errorf("copy run summary: %w", err)
	}
	return nil
}

// RefreshRunSummary updates the run-folder copy of summary.md with the ship
// result. The change-folder copy keeps what the run wrote, because it is
// already folded into the branch; rewriting it after a landing would leave an
// edit in the main checkout.
func RefreshRunSummary(projectDir string, run *Run) error {
	if run == nil {
		return nil
	}
	path := filepath.Join(NewStore(projectDir).Dir(run.ID), change.SummaryFile)
	content, err := os.ReadFile(path) //nolint:gosec // path is under the project's run folder
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return fsx.WriteFile(path, []byte(replaceSummarySection(string(content), "Ship", summaryShipSection(run))))
}

// summaryShipSection renders the ship heading and its lines.
func summaryShipSection(run *Run) string {
	var b strings.Builder
	writeSummaryShip(&b, run)
	return b.String()
}

// replaceSummarySection swaps one "## heading" section and keeps the rest of
// the summary as written. A missing heading appends the section.
func replaceSummarySection(content, heading, section string) string {
	marker := "## " + heading + "\n"
	before, after, ok := strings.Cut(content, marker)
	if !ok {
		return strings.TrimRight(content, "\n") + "\n\n" + section
	}
	rest := after
	end := len(rest)
	if next := strings.Index(rest, "\n## "); next >= 0 {
		end = next + 1
	}
	return before + section + rest[end:]
}

// rewriteRunFolderSummary updates .good-vibes/runs/<id>/summary.md after
// auto-close settles r.run.Close without touching the deleted change folder.
func (r *runner) rewriteRunFolderSummary(todo *change.Todo, handoffs map[int]string) error {
	content := []byte(BuildSummary(r.run, todo, handoffs))
	return r.writeRunFolderSummary(content)
}

// writeStoppedSummary keeps a summary for a run that stopped inside the final
// gate. It writes only to the run folder: the change folder and its checkpoint
// belong to a run that reached the end.
func (r *runner) writeStoppedSummary() {
	// A stop can happen before setup built the run lane and its change store.
	if r.run.Gate == nil || r.seq == nil || r.seq.changes == nil {
		return
	}
	todo, _, err := r.lane().loadTodo()
	if err != nil {
		r.report("warning: write stopped summary: %v", err)
		return
	}
	content := []byte(BuildSummary(r.run, todo, r.lane().handoffBodies(todo)))
	path := filepath.Join(r.runs.Dir(r.run.ID), change.SummaryFile)
	if err := fsx.WriteFile(path, content); err != nil {
		r.report("warning: write stopped summary: %v", err)
	}
}

// foldSummary re-snapshots the last checkpoint through the module so the
// summary reaches the branch, the same way a handoff folds in.
func (r *runner) foldSummary() error {
	_, err := r.lane().checkpoint(checkpointWrite{Kind: kindSummary})
	return err
}

// handoffBodies reads every phase handoff the run wrote, keyed by phase
// number. A missing handoff is left out so the summary can say so.
func (l *lane) handoffBodies(todo *change.Todo) map[int]string {
	handoffs := make(map[int]string)
	if todo == nil {
		return handoffs
	}
	for _, phase := range todo.Phases {
		body := readHandoffFile(filepath.Join(
			l.changes.Dir(l.r.opts.Slug),
			change.HandoffsDir,
			fmt.Sprintf("phase-%d.md", phase.Number),
		))
		if body == "" {
			continue
		}
		handoffs[phase.Number] = body
	}
	return handoffs
}
