# Phase 2: Phase 2: Guided propose and design in the terminal

## Done

### Task 3: Add the tui question form: multi-line text area, skip, quit, `$EDITOR` handoff, the…

- Added `internal/tui/question.go`, a question form with a multi-line text area, save, skip, quit, `$EDITOR` handoff,
  single- and multi-select pickers, and footer hints. It returns an outcome and never writes the document.
- Wired `propose` to run the form after scaffolding on a terminal, write each answer through `interview.Fill` before
  the next question shows, resume an existing `proposed` change, and skip the flow on `--no-prompt`.
- Offered the area, amends, and depends-on pickers only when a value is unset and the repo has choices. The text
  questions use the same `interview.Pending` rule, so hand-written prose counts as answered.
- Ended the guided flow with a next step naming `check`, `consult --critique`, and `accept`. The non-guided path keeps
  today's `Next:` hint.
- Added `docs/guides/write-a-proposal.md`, pointed the getting-started guide and the commands reference at it, and ran
  `good-vibes docs index`.

### Task 4: Wire `design` to ask the Key decisions questions on first scaffold and before…

- `design` still scaffolds the template, then on a terminal asks the three Key decisions questions and writes each
  answer through `interview.Fill` before the next question shows. Design lens questions follow in name order.
- Re-running `design` asks any labeled Key decisions question still open before TODO validation. Any prose in the
  section counts as answered, so a person or agent who wrote Key decisions by hand is never asked again.
- Added `--no-prompt` to `design`; it scaffolds or validates only, keeping the old behavior for scripts and agents.
- Ended the guided scaffold with a `Next:` line naming the remaining design sections and the rerun, and kept the old
  hint on the non-guided path.
- Updated the change-lifecycle Propose and Design steps and the commands reference for the new flag.

## Deviations

### Task 3

- Added an `App.Interview` hook beside `App.Preview`, so CLI tests can drive the form without a TTY. Production leaves
  it nil and opens Bubble Tea only when both streams are terminals.
- The form emits an `AnswerConsult` outcome for `ctrl+o`, but the propose loop only prints that consult is not
  available yet and leaves the question open. Wiring the consult is Phase 3.
- The tickets picker is deliberately not offered in the guided proposal. The task names the area, amends, and
  depends-on pickers; tickets stay a flag or a hand edit until the flow decides otherwise.
- The rich next-step line prints only when the guided flow runs. `--no-prompt` keeps the earlier hint, as the design's
  "keeps today's behavior" rule asks.
- `go mod tidy` added two `github.com/MakeNowJust/heredoc` checksum lines to `go.sum`, pulled in by the textarea
  package.

## Open issues

### Task 3

- `ctrl+o` currently ends that question's turn with a note. Phase 3 must save the draft, run the consult, and reopen
  the form on the same question.
- `design` still scaffolds and validates without asking the Key decisions questions; that is the next task.
- The form opens a fresh Bubble Tea program per question, so each answer is durably written between questions.

### Task 4

- `ctrl+o` still prints that consult is unavailable and leaves the question open in both guided flows. Phase 3 wires
  the consult run and the notes path.
- The guided design flow asks design lens questions too, because `interview.KeyDecisionQuestions` appends them after
  the three Key decisions questions. That matches the proposal flow even though the task named only Key decisions.

## Next-phase notes

### Task 3

- Task 4: reuse `c.guided(noPrompt)` and `c.askQuestion`; the form takes `interview.Question`, `tui.Choice`, and an
  `Index`/`Total` for the header. `interview.KeyDecisionQuestions(lenses)` is already built.
- Phase 3: replace the `tui.AnswerConsult` branch in `runProposalQuestions` with the consult run, then reopen the form
  on the same item and show the notes path.
- `pickIsSet` reads `change.Meta`; the picks are optional, so a repo with no areas, no high-level docs, or no sibling
  changes silently skips that picker.

### Task 4

- Phase 3: replace the `tui.AnswerConsult` branch in both `runProposalQuestions` and `runDesignQuestions` with the
  consult run, then reopen the form on the same question.
- `runDesignQuestions` is silent when nothing is pending, so a normal validation on a terminal prints no noise.
- A person who skips or quits before filling Key decisions gets the usual `design` refusal naming the section; the
  answers already written stay in the file.
- The `design` command now loads lenses before the guided step and reuses them for the later lens-gap check.

## Files touched

- `docs/concepts/change-lifecycle.md`
- `docs/guides/getting-started.md`
- `docs/guides/write-a-proposal.md`
- `docs/llms.txt`
- `docs/reference/commands.md`
- `go.sum`
- `internal/cli/change_cmds.go`
- `internal/cli/cli.go`
- `internal/cli/cli_test.go`
- `internal/tui/question.go`
- `internal/tui/question_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: gv-fix reused, lint 3.5s, markdown reused, test 1m35.3s, test-runs 1m56.7s, tidy 0s, docs reused; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
