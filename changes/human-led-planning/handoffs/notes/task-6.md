# Task 6

## Done

- `ctrl+o` in both guided flows now saves any typed draft, runs one consult on the question's plain `Ask`, and reopens
  the same form with a new `Notes` line naming `changes/<slug>/consults/NN-<topic>.md`.
- `runConsult` returns the project-relative notes path, including in `--print`, so the form can show it; the standalone
  command ignores the return value.
- `gv-close`'s skill and the shared close-out guide now read `changes/<slug>/consults/` and distill Alternatives
  considered from the notes.
- Added tests for the notes line, the proposal draft saved before the consult, the reopened proposal question, and the
  reopened Key decisions question.

## Deviations

- Front matter pickers no longer accept `ctrl+o`; their footer never offered it, and a picker has no prose to send to a
  consult.
- The design asks the CLI to restore the terminal after a consult. The form is already a fresh Bubble Tea program per
  question, so exiting it restores the terminal before the consult starts; no explicit suspend and resume was needed.
- The consult runs with the configured `[plan]` advisor and effort. The form does not expose `--role` or `--effort`.

## Open issues

- A consult failure (empty `[plan].advisor`, a missing harness, or an adapter error) aborts the guided flow. Answers
  already written stay in the file, and the person can rerun the command to resume.
- A picker consult reopens the picker with the notes line but saves no draft, since its current cursor is not a
  confirmed answer.
- The separate docs pass for listing `consults/` in `docs/reference/change-files.md` is still open.

## Next-phase notes

- Phase 4's `gv-propose` and `gv-design` rewrites can read the notes folder the same way `gv-close` now does.
- To prefill the form with an answer already in the document, set `tui.QuestionOptions.Text`; the guided flows leave it
  empty today because `Pending` already skips answered questions.

## Commit

feat(propose): consult from the guided questions

A person stuck on a question can now ask the configured advisor without leaving the terminal. The draft is saved first
and the notes path returns to the same question, so the answer and the advice both survive; close-outs can now read
those notes when they record alternatives.
