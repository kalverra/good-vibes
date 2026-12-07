# Task 5

## Done

- Added `internal/consult` with the stable-first brief, numbered `changes/<slug>/consults/NN-<topic>.md` paths, and a
  git-status guard that reports new files other than the notes file.
- Added `good-vibes consult <slug> [question]` with `--critique`, `--role`, `--effort`, repeatable `--path`, and
  `--print`. It resolves `[plan] advisor`, `critic`, and `advisor_effort` through the existing role rules and runs one
  interactive harness session with `harness.Edit`.
- Added the `[plan]` defaults table, its config validation, the generated config and command references, the `Consult`
  glossary term, the `consult` code-map node, and the consult and critique steps in the write-a-proposal guide.
- Added package tests for brief ordering and hint stripping, notes numbering, and the edit guard, plus CLI tests for
  `--print`, numbered notes, stray warnings, critique resolution, and a missing question off a terminal.

## Deviations

- None.

## Open issues

- The guard reports files that appear during the session. It does not notice a second edit to a file that was already
  dirty before the consult, because it compares changed sets rather than patch contents.
- Area decisions include flat ADRs (an empty area) when the change also has no area, so a repo with no declared areas
  still gets its decision history in the brief.
- `ctrl+o` in the guided forms still prints that consult is unavailable. The standalone command is ready for that
  wiring.

## Next-phase notes

- To wire `ctrl+o`, save the in-flight draft first, then call `c.runConsult` with `tui.QuestionOptions.Question.Ask` as
  the question. `runConsult` currently returns only an error; return the notes path too when the form must show
  `notes at changes/<slug>/consults/...` on the reopened question.
- `gv-close` should read `changes/<slug>/consults/*.md` when it writes Alternatives considered; the notes carry no front
  matter and disappear with the folder.
- A later docs pass may want `consults/` in `docs/reference/change-files.md` beside handoffs and notes.

## Commit

feat(consult): add planning consult command

People need one bounded planning question answered without leaving the terminal. The command builds a cache-friendly
brief, starts a configured advisor or critic, and leaves numbered notes under the change while warning about edits made
outside that file.
