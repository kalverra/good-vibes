# Phase 3: Phase 3: Consult and critique

## Done

### Task 5: Add the `consult` package: brief builder in the stable-first order, notes path…

- Added `internal/consult` with the stable-first brief, numbered `changes/<slug>/consults/NN-<topic>.md` paths, and a
  git-status guard that reports new files other than the notes file.
- Added `good-vibes consult <slug> [question]` with `--critique`, `--role`, `--effort`, repeatable `--path`, and
  `--print`. It resolves `[plan] advisor`, `critic`, and `advisor_effort` through the existing role rules and runs one
  interactive harness session with `harness.Edit`.
- Added the `[plan]` defaults table, its config validation, the generated config and command references, the `Consult`
  glossary term, the `consult` code-map node, and the consult and critique steps in the write-a-proposal guide.
- Added package tests for brief ordering and hint stripping, notes numbering, and the edit guard, plus CLI tests for
  `--print`, numbered notes, stray warnings, critique resolution, and a missing question off a terminal.

### Task 6: Connect the form's consult outcome: save the draft, run the consult with the asked…

- `ctrl+o` in both guided flows now saves any typed draft, runs one consult on the question's plain `Ask`, and reopens
  the same form with a new `Notes` line naming `changes/<slug>/consults/NN-<topic>.md`.
- `runConsult` returns the project-relative notes path, including in `--print`, so the form can show it; the standalone
  command ignores the return value.
- `gv-close`'s skill and the shared close-out guide now read `changes/<slug>/consults/` and distill Alternatives
  considered from the notes.
- Added tests for the notes line, the proposal draft saved before the consult, the reopened proposal question, and the
  reopened Key decisions question.

## Deviations

### Task 5

- None.

### Task 6

- Front matter pickers no longer accept `ctrl+o`; their footer never offered it, and a picker has no prose to send to a
  consult.
- The design asks the CLI to restore the terminal after a consult. The form is already a fresh Bubble Tea program per
  question, so exiting it restores the terminal before the consult starts; no explicit suspend and resume was needed.
- The consult runs with the configured `[plan]` advisor and effort. The form does not expose `--role` or `--effort`.

## Open issues

### Task 5

- The guard reports files that appear during the session. It does not notice a second edit to a file that was already
  dirty before the consult, because it compares changed sets rather than patch contents.
- Area decisions include flat ADRs (an empty area) when the change also has no area, so a repo with no declared areas
  still gets its decision history in the brief.
- `ctrl+o` in the guided forms still prints that consult is unavailable. The standalone command is ready for that
  wiring.

### Task 6

- A consult failure (empty `[plan].advisor`, a missing harness, or an adapter error) aborts the guided flow. Answers
  already written stay in the file, and the person can rerun the command to resume.
- A picker consult reopens the picker with the notes line but saves no draft, since its current cursor is not a
  confirmed answer.
- The separate docs pass for listing `consults/` in `docs/reference/change-files.md` is still open.

## Next-phase notes

### Task 5

- To wire `ctrl+o`, save the in-flight draft first, then call `c.runConsult` with `tui.QuestionOptions.Question.Ask` as
  the question. `runConsult` currently returns only an error; return the notes path too when the form must show
  `notes at changes/<slug>/consults/...` on the reopened question.
- `gv-close` should read `changes/<slug>/consults/*.md` when it writes Alternatives considered; the notes carry no front
  matter and disappear with the folder.
- A later docs pass may want `consults/` in `docs/reference/change-files.md` beside handoffs and notes.

### Task 6

- Phase 4's `gv-propose` and `gv-design` rewrites can read the notes folder the same way `gv-close` now does.
- To prefill the form with an answer already in the document, set `tui.QuestionOptions.Text`; the guided flows leave it
  empty today because `Pending` already skips answered questions.

## Files touched

- `.agents/skills/gv-close/SKILL.md`
- `ARCHITECTURE.md`
- `GLOSSARY.md`
- `docs/guides/write-a-proposal.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/change/closeout_guide.md`
- `internal/cli/change_cmds.go`
- `internal/cli/cli.go`
- `internal/cli/consult.go`
- `internal/cli/consult_test.go`
- `internal/cli/reference.go`
- `internal/config/config.go`
- `internal/config/defaults.toml`
- `internal/consult/consult.go`
- `internal/consult/consult_test.go`
- `internal/templates/files/skills/close/SKILL.md`
- `internal/tui/question.go`
- `internal/tui/question_test.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: gv-fix reused, lint 2.9s, markdown reused, test 40.9s, test-runs 1m42.7s, tidy 0s; skipped: mod (no matching files), actionlint (no matching files), docs (no matching files)
- Rounds used: 1 of 3; verify failures: 0
