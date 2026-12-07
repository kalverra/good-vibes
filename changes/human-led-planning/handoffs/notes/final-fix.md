# Final gate fix

## Done

- `questionForm.Update` now returns `tea.Quit` whenever a key finishes the question. Before, `finish` set `done` and
  `result`, but the key handlers returned a nil command, so a real Bubble Tea program kept the form on screen and every
  guided `propose` and `design` hung on the first question. The window-size and editor paths still return normally.
- Fixed the text area's focus ordering while testing the real program: `newQuestionForm` copied the text area into the
  form before calling `Focus`, so the form's copy was never focused and typed answers never reached the document. The
  form now focuses first, then copies.
- `question_test.go` asserts the quit command from `Update` and runs `Ask` through a real `tea.Program` with scripted
  input for save, skip, consult, and picker enter. A window-size test keeps that path covered too.
- `consult.Guard` now records a content hash for every file that was already dirty at `Begin` and reports files whose
  content changed, so an advisor editing the uncommitted `proposal.md` or `design.md` is caught. It also reports a dirty
  file the session reverts or deletes.
- `consult.Begin` now takes the list of allowed paths. `runConsult` passes the notes file, plus the proposal for a
  `--critique` session, so a critique that adds diagrams does not warn. The warning names every allowed path.
- Added guard tests for an edited dirty file and for the allowed critique edit, plus CLI tests for both.
- Reworked the generated command reference. The cobra long text no longer repeats the brief order or the `--print`,
  `--role`, and `--effort` rules; `reference.go` owns the brief order, permissions, warning, and overrides once. The
  document was regenerated with `good-vibes docs generate`.
- Updated getting started step 4 to say a terminal `design` asks the Key decisions questions first, `--no-prompt` only
  scaffolds, and Key decisions must hold prose before the status moves to `designed`.
- Shortened the `Consult` glossary entry to its meaning and a link, and trimmed `write-a-proposal.md` to what the person
  needs, linking to the command reference for brief contents, overrides, and the stray-edit warning.
- Pointed getting-started step 4 at `write-a-proposal.md` for the form's keys and resume behavior, and at the command
  reference only for the `--no-prompt` flag, since the design command section does not hold the keys.

## Files touched

- `GLOSSARY.md`
- `docs/guides/getting-started.md`
- `docs/guides/write-a-proposal.md`
- `docs/reference/commands.md`
- `internal/cli/consult.go`
- `internal/cli/consult_test.go`
- `internal/cli/reference.go`
- `internal/consult/consult.go`
- `internal/consult/consult_test.go`
- `internal/tui/question.go`
- `internal/tui/question_test.go`

## Commit

fix: Close the guided form and catch dirty edits

The guided question form set its result but never quit the Bubble Tea program, so every real terminal `propose` and
`design` hung on the first question, and a focus-ordering bug meant typed answers never landed. The consult guard now
compares content hashes for files that were already dirty and allows the proposal during a critique, so it catches the
advisor edit it exists to catch. The generated consult reference and the guides now state the brief and the Key
decisions behavior once, and getting started links to the write guide for the form keys and resume rules.
