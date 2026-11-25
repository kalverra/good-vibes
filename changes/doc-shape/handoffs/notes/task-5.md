# Task 5 handoff

## Done

- `renderADR` passes every copied proposal section, standard and extra, through `docshape.StripHints`, so a lens
  guidance comment or a leftover proposal hint no longer reaches the ADR. Close-out bodies still arrive already
  stripped from `Closeout.Sections`.
- Added `TestDoneStripsHintsFromCopiedProposalSections`: a hint left in Context and a lens guidance comment above the
  prose both vanish, while the prose stays verbatim.
- Updated `docs/concepts/change-lifecycle.md` "Decisions" to say `done` drops HTML hint comments from every copied
  proposal section.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- The heading is kept even when stripping leaves a copied proposal section empty, matching the existing empty-section
  behavior.
- An unclosed hint in a copied proposal section is cut at `<!--`, as everywhere else; the test pins the closed-comment
  case, and the leaf and other callers pin the unclosed one.

## Commit

Drop hints from proposal sections in the ADR

Copied proposal sections went into the ADR verbatim, so scaffold guidance and lens hints leaked into the lasting
decision record. Stripping them at the copy point keeps the ADR prose-only without changing any heading the renderer
keeps.
