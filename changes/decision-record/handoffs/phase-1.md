# Phase 1: Phase 1: Add the ADR record module and move lint onto it

## Done

### Task 1: Add `internal/docs/adr.go` with `DecisionType`, `IsADR`, `Scan.ADRs`, `DateLayout`, `ParseDate`, `ValidDate`, and `AreaProblem`, with plain-value table tests. Replace every `"decision"` literal and `NoFrontMatter || Type` guard in `docs` with them, drop `CloseDateLayout` and `validCloseDate`, and have `lintArea` report `AreaProblem`'s sentence; update `areas_test.go` to the new wording.

- Added `internal/docs/adr.go` with `DecisionType`, `DateLayout`, `IsADR`, `Scan.ADRs`, `ParseDate`, `ValidDate`, and
  `AreaProblem`, plus plain-value table tests in `adr_test.go`.
- Replaced every non-test `"decision"` literal and `NoFrontMatter || Type` guard in package `docs` with the new
  constant, `IsADR`, or `DecisionType`.
- Dropped `CloseDateLayout` and `validCloseDate`; `docs` now uses `DateLayout` and `ValidDate`.
- `lintArea` reports `AreaProblem`'s single sentence, and `areas_test.go` asserts the new wording.

## Deviations

### Task 1

- The task drops `CloseDateLayout`, but `cli/docs_cmds.go` still referenced it and Phase 3 owns that file. To keep the
  build green, its three uses now read `docs.DateLayout`. Phase 3 should still move `parseSince` onto `ParseDate`.

## Open issues

### Task 1

- `areaops.requireDeclaredArea` keeps the `docs area` command's own undeclared-area error (`... is not declared in
  docs.areas; declared areas: ...`). The proposal's non-goal says area moves change only to ask `IsADR`, so the
  design's final grep for that text outside `adr.go` should exclude the command error, or the non-goal should change.

## Next-phase notes

### Task 1

- Phase 2 can call `docs.AreaProblem` and use `docs.DateLayout`, `docs.ValidDate`, and `docs.DecisionType` outside
  `docs`.
- `cli/docs_cmds.go` already uses `DateLayout`; Phase 3 should move `parseSince` and `closedOnOrAfter` onto
  `ParseDate`.
- `lookup.go` keeps `doc.NoFrontMatter || IsADR(doc)` for the living-doc filter, because a high-level doc with no front
  matter must still be skipped.

## Files touched

- `docs/decisions/landing-module.md`
- `internal/cli/docs_cmds.go`
- `internal/docs/adr.go`
- `internal/docs/adr_test.go`
- `internal/docs/areaops.go`
- `internal/docs/areas.go`
- `internal/docs/areas_test.go`
- `internal/docs/closedate.go`
- `internal/docs/coverage.go`
- `internal/docs/decision.go`
- `internal/docs/decisionmeta.go`
- `internal/docs/fences.go`
- `internal/docs/frontedit.go`
- `internal/docs/index.go`
- `internal/docs/lint.go`
- `internal/docs/lookup.go`
- `internal/docs/overlap.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: lint 10.7s, markdown changed: docs/decisions/landing-module.md, test 1m22.3s, tidy 0s, docs 1.6s; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
