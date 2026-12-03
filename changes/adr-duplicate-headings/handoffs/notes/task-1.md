## Done

- A proposal extra whose heading matches a close-out or `Docs checked` heading is held back and merged into that
  later section, keeping the proposal text first.
- The merge uses the later step's canonical heading and position, so the ADR order stays the standard three, other
  proposal sections, then the close-out sections and `Docs checked`.
- A repeated heading anywhere else fails the close with an error naming the heading and `proposal.md`, before any ADR
  write or change-folder removal.
- A `--force` close with no close-out leaves the proposal's own section in place.
- Docs updated in `docs/concepts/change-lifecycle.md` (Decisions) and `docs/reference/commands.md` (done).
- Tests cover the merge, a case-only difference, a `Docs checked` collision, a `--force` close, two repeated extra
  headings, an all-comment proposal section, and the existing lens test still keeps its place.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 2 still needs the two `Alternatives considered` sections in `docs/decisions/docs/fix-command.md` merged by hand at
the close-out's position, proposal text first, dropping no line.

## Commit

Merge a repeated ADR heading into one section

The close previously copied every proposal section and every close-out section without comparing headings, so an ADR
could carry one heading twice and fail the Markdown fixer. Holding the proposal text for a later section merges the
two, and a guard refuses any other repeat before the ADR is written.
