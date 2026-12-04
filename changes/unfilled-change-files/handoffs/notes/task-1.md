# Task 1: Name and report unfilled change files

## Done

- Moved the comment-only rule into `docshape.Empty`, and added `docshape.StarterPhase` and `docshape.StarterTask`; `lens.Set.Unfilled` now calls the shared rule.
- Added `Proposal.UnfilledSections`, `Design.UnfilledSections` (TODO skipped), `Todo.StarterTodo`, and `change.UnfilledError`, with unit tests covering rendered templates, aliases, unclosed comments, and starter text.
- `check.Change` now reports `unfilled` errors for each present core section that holds only its guidance comment, and for a TODO that still holds the starter phase or task.
- A `templates_test` case renders the design template, parses its TODO, and asserts it holds exactly `StarterPhase` and `StarterTask`.
- Updated the check rules in `docs/reference/change-files.md` and added the "Unfilled section" glossary term.

## Deviations

The design places CLI fixture filling in task 2. The new check rule made six CLI tests fail immediately, so I added `fillProposal` and `fillDesign` helpers in `internal/cli/cli_test.go` and filled those fixtures now to keep the tree green. Task 2 can reuse the helpers for the remaining fixtures.

## Open issues

- docs/reference/change-files.md and GLOSSARY.md describe only what `check` does. They do not yet claim that `accept`, `design`, and `implement` refuse an unfilled file, because that lands in task 2.
- `Todo.StarterTodo` drops a numeric `Phase N:` prefix by reading the heading text, since `Phase.Number` is the phase's position rather than the number in the heading.

## Next-phase notes

- Reuse `fillProposal` and `fillDesign` in the CLI and implement fixtures task 2 touches.
- Refuse in `accept`, the `design` confirm path, and `implement.Validate` through `change.UnfilledError`; join lens gaps by title in `accept` and `design`.
- `Design.UnfilledSections` already skips TODO, so pair it with `todo.StarterTodo()` rather than double-reporting the TODO.
- Update the command and lifecycle docs named in task 2; leave the check-only wording in change-files and the glossary as is.

## Commit

feat(change): report unfilled change sections

The flow scaffolded proposals and designs whose sections held only guidance comments, and check passed them. Teaching change and check the same rule stops an empty file before a person accepts it or a run starts.
