# Task 1 notes

## Done

- Added `internal/docs/adr.go` with `DecisionType`, `DateLayout`, `IsADR`, `Scan.ADRs`, `ParseDate`, `ValidDate`, and
  `AreaProblem`, plus plain-value table tests in `adr_test.go`.
- Replaced every non-test `"decision"` literal and `NoFrontMatter || Type` guard in package `docs` with the new
  constant, `IsADR`, or `DecisionType`.
- Dropped `CloseDateLayout` and `validCloseDate`; `docs` now uses `DateLayout` and `ValidDate`.
- `lintArea` reports `AreaProblem`'s single sentence, and `areas_test.go` asserts the new wording.

## Deviations

- The task drops `CloseDateLayout`, but `cli/docs_cmds.go` still referenced it and Phase 3 owns that file. To keep the
  build green, its three uses now read `docs.DateLayout`. Phase 3 should still move `parseSince` onto `ParseDate`.

## Open issues

- `areaops.requireDeclaredArea` keeps the `docs area` command's own undeclared-area error (`... is not declared in
  docs.areas; declared areas: ...`). The proposal's non-goal says area moves change only to ask `IsADR`, so the
  design's final grep for that text outside `adr.go` should exclude the command error, or the non-goal should change.

## Next-phase notes

- Phase 2 can call `docs.AreaProblem` and use `docs.DateLayout`, `docs.ValidDate`, and `docs.DecisionType` outside
  `docs`.
- `cli/docs_cmds.go` already uses `DateLayout`; Phase 3 should move `parseSince` and `closedOnOrAfter` onto
  `ParseDate`.
- `lookup.go` keeps `doc.NoFrontMatter || IsADR(doc)` for the living-doc filter, because a high-level doc with no front
  matter must still be skipped.

## Commit

Add ADR record module to docs

The docs package repeated the decision type literal, the front-matter guard, the date layout, and the area sentence
across lint, lookup, and date code. One record module makes those rules testable in isolation and gives the check,
change, and CLI callers a single place to ask.
