# Task 4: Ask the Key decisions questions in design

## Done

- `design` still scaffolds the template, then on a terminal asks the three Key decisions questions and writes each
  answer through `interview.Fill` before the next question shows. Design lens questions follow in name order.
- Re-running `design` asks any labeled Key decisions question still open before TODO validation. Any prose in the
  section counts as answered, so a person or agent who wrote Key decisions by hand is never asked again.
- Added `--no-prompt` to `design`; it scaffolds or validates only, keeping the old behavior for scripts and agents.
- Ended the guided scaffold with a `Next:` line naming the remaining design sections and the rerun, and kept the old
  hint on the non-guided path.
- Updated the change-lifecycle Propose and Design steps and the commands reference for the new flag.

## Deviations

None.

## Open issues

- `ctrl+o` still prints that consult is unavailable and leaves the question open in both guided flows. Phase 3 wires
  the consult run and the notes path.
- The guided design flow asks design lens questions too, because `interview.KeyDecisionQuestions` appends them after
  the three Key decisions questions. That matches the proposal flow even though the task named only Key decisions.

## Next-phase notes

- Phase 3: replace the `tui.AnswerConsult` branch in both `runProposalQuestions` and `runDesignQuestions` with the
  consult run, then reopen the form on the same question.
- `runDesignQuestions` is silent when nothing is pending, so a normal validation on a terminal prints no noise.
- A person who skips or quits before filling Key decisions gets the usual `design` refusal naming the section; the
  answers already written stay in the file.
- The `design` command now loads lenses before the guided step and reuses them for the later lens-gap check.

## Commit

feat: ask Key decisions questions in design

Design now meets a person where the proposal does, so they can settle the approach, scope, and done-when before an
agent writes the mechanics. Rerunning the command fills only the gaps and never re-asks an answer already written.
