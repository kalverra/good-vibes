# Phase 1: Phase 1: Name and enforce unfilled change files

## Done

### Task 1: Move the comment-only test from `lens` into `docshape.Empty` and add `docshape.StarterPhase` and `docshape.StarterTask`, with a `templates_test` case that the design template's TODO holds exactly those strings. Add `Proposal.UnfilledSections`, `Design.UnfilledSections`, `Todo.StarterTodo`, and `change.UnfilledError` with unit tests, and report them from `check.Change` as `unfilled` errors with tests. Update the check rules in `docs/reference/change-files.md` and add an "Unfilled section" term to `GLOSSARY.md`.

- Moved the comment-only rule into `docshape.Empty`, and added `docshape.StarterPhase` and `docshape.StarterTask`; `lens.Set.Unfilled` now calls the shared rule.
- Added `Proposal.UnfilledSections`, `Design.UnfilledSections` (TODO skipped), `Todo.StarterTodo`, and `change.UnfilledError`, with unit tests covering rendered templates, aliases, unclosed comments, and starter text.
- `check.Change` now reports `unfilled` errors for each present core section that holds only its guidance comment, and for a TODO that still holds the starter phase or task.
- A `templates_test` case renders the design template, parses its TODO, and asserts it holds exactly `StarterPhase` and `StarterTask`.
- Updated the check rules in `docs/reference/change-files.md` and added the "Unfilled section" glossary term.

### Task 2: Refuse in `accept`, the `design` confirm path, and `implement.Validate` through `change.UnfilledError`, with lens gaps joined in `accept` and `design`. Fill the template-built fixtures in CLI and implement tests through one helper. Fix the `propose` `Next:` line to print the real slug and assert it. Update `accept` and `design` in `docs/reference/commands.md` and the step text in `docs/concepts/change-lifecycle.md` and `docs/guides/getting-started.md`.

- `accept` now refuses a proposal whose core sections or proposal-stage lens sections hold only guidance comments, lists each gap by section title, and writes nothing.
- The `design` confirm path refuses an empty proposal or design section, a missing or empty design lens section, and a starter TODO before it changes the status.
- `implement.Validate` refuses the same proposal and design gaps through `change.UnfilledError`, so sessions, orchestrated starts, `--print`, and the start screen all stop.
- CLI and implement fixtures now fill template-built proposals and designs through `fillChange`, with `fillProposal` and `fillDesign` kept for targeted cases.
- `propose` prints the real slug in its `Next:` line, and `accept`, `design`, the lifecycle steps, and getting started describe the new refusals.

## Deviations

### Task 1

The design places CLI fixture filling in task 2. The new check rule made six CLI tests fail immediately, so I added `fillProposal` and `fillDesign` helpers in `internal/cli/cli_test.go` and filled those fixtures now to keep the tree green. Task 2 can reuse the helpers for the remaining fixtures.

### Task 2

The design named one shared fixture helper. I added `fillChange` for whole-fixture filling, plus a narrower `fillSections` helper so a lens test can leave one lens gap open. The design also did not fix the order between TODO grammar and unfilled checks; `design` and `implement` still report a grammar error first, which keeps the existing bad-TODO tests focused.

## Open issues

### Task 1

- docs/reference/change-files.md and GLOSSARY.md describe only what `check` does. They do not yet claim that `accept`, `design`, and `implement` refuse an unfilled file, because that lands in task 2.
- `Todo.StarterTodo` drops a numeric `Phase N:` prefix by reading the heading text, since `Phase.Number` is the phase's position rather than the number in the heading.

### Task 2

- `docs/reference/change-files.md` and `GLOSSARY.md` still say only `check` reports an unfilled section. Task 1's note directed leaving that wording alone, but it now understates the refusal in `accept`, `design`, and `implement`.
- `good-vibes check` in the repo still warns that `docs/decisions/release/build-version.md` has a short summary; that predates this task.

## Next-phase notes

### Task 1

- Reuse `fillProposal` and `fillDesign` in the CLI and implement fixtures task 2 touches.
- Refuse in `accept`, the `design` confirm path, and `implement.Validate` through `change.UnfilledError`; join lens gaps by title in `accept` and `design`.
- `Design.UnfilledSections` already skips TODO, so pair it with `todo.StarterTodo()` rather than double-reporting the TODO.
- Update the command and lifecycle docs named in task 2; leave the check-only wording in change-files and the glossary as is.

### Task 2

Phase 1 is complete. A later docs pass can broaden the change-files and glossary wording to name every refusing command.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/change-lifecycle.md`
- `docs/decisions/release/build-version.md`
- `docs/guides/getting-started.md`
- `docs/reference/change-files.md`
- `docs/reference/commands.md`
- `internal/change/unfilled.go`
- `internal/change/unfilled_test.go`
- `internal/check/check.go`
- `internal/check/check_test.go`
- `internal/cli/change_cmds.go`
- `internal/cli/cli_test.go`
- `internal/cli/hints_test.go`
- `internal/cli/implement_test.go`
- `internal/cli/noinit_test.go`
- `internal/docshape/docshape.go`
- `internal/docshape/docshape_test.go`
- `internal/implement/implement.go`
- `internal/lens/lens.go`
- `internal/templates/templates_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix 500ms, lint 5.4s, markdown 100ms, test 26.1s, test-runs 2m8.7s, tidy 0s, docs 300ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
