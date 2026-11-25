# Task 2 handoff

## Done

- Deleted `config.builtinSectionTitles`; `validateLenses` now rejects a title through `docshape.IsLensReserved`, so the
  hand-kept copy of the flow's headings is gone.
- Replaced `TestBuiltinLensTitlesCoverFlowSections` with `TestLensesRejectBuiltinSectionTitles`, a table of exactly the
  15 reserved names plus checks that `Phases` and `Done` still load.
- `config_test` now imports only `config`; it no longer needs `change`, `check`, or `docshape`.

## Deviations

None.

## Open issues

- `StripHints` and `FitsInHint` from the design's interface still belong to Phase 2; the leaf has neither yet.

## Next-phase notes

- `IsLensReserved` now has its production caller in `config`, so the 15-name set is shared end to end.
- `orchestrate/summary.go` still spells `## Phases`, `#### Done`, and `## Docs checked`; Task 3 repoints the summary,
  handoff, and lane readers through the leaf constants.

## Commit

Reject lens titles through docshape

Config kept a hand copy of the flow's fifteen headings, which could drift
from the sections the commands actually write. One predicate in the new leaf
now owns that set, and a table test pins exactly which names config refuses.
