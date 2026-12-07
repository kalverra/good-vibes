# Task 3: Guided proposal questions in the terminal

## Done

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

## Deviations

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

- `ctrl+o` currently ends that question's turn with a note. Phase 3 must save the draft, run the consult, and reopen
  the form on the same question.
- `design` still scaffolds and validates without asking the Key decisions questions; that is the next task.
- The form opens a fresh Bubble Tea program per question, so each answer is durably written between questions.

## Next-phase notes

- Task 4: reuse `c.guided(noPrompt)` and `c.askQuestion`; the form takes `interview.Question`, `tui.Choice`, and an
  `Index`/`Total` for the header. `interview.KeyDecisionQuestions(lenses)` is already built.
- Phase 3: replace the `tui.AnswerConsult` branch in `runProposalQuestions` with the consult run, then reopen the form
  on the same item and show the notes path.
- `pickIsSet` reads `change.Meta`; the picks are optional, so a repo with no areas, no high-level docs, or no sibling
  changes silently skips that picker.

## Commit

feat: ask proposal questions in the terminal

A person can now write the proposal in the terminal instead of editing around agent hints, and every answer lands in
the file before the next question appears. The guided flow resumes cleanly, while agents keep the scaffold-only path.
