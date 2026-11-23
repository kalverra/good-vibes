# Task 4 notes

## Done

- `renderADR` appends every proposal `##` section outside `ProposalSections`, in document order, after Decision and
  before the close-out sections, so a lens survives `done`.
- The `Goals` alias is skipped so it is not copied a second time next to `Goals and non-goals`.
- Tested a proposal with a `## Threat model` section: the ADR keeps it and the decision type's lint stays clean. Tested
  a proposal without one: the ADR holds only the standard sections, as before.
- Noted the extra-section copy in `docs/concepts/change-lifecycle.md` where the ADR's contents are listed.

## Deviations

None.

## Open issues

- A proposal section whose heading matches a close-out section would appear twice in the ADR. Lens titles cannot
  collide with built-in names, but nothing checks them against close-out headings.

## Next-phase notes

- The proposal copy is config-free and stage-free: it reads the proposal body, so it carries any extra section whether
  or not it came from a lens.

## Commit

Keep extra proposal sections in the ADR

A repo's own sections, such as a lens, vanished when done folded a change into its decision record. The ADR now keeps
every proposal section after the standard three, so the lasting record matches what was agreed.
