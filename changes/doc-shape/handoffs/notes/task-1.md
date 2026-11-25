# Task 1 handoff

## Done

- Added `internal/docshape`, a standard-library-only leaf, with the flow's heading constants, `ProposalSections`,
  `DesignSections`, `CloseoutSections`, `Headings`, `IsStandardProposal`, and `IsLensReserved`.
- Moved `change`'s heading constants and its proposal/close-out section lists into the leaf and deleted
  `internal/change/sections.go`; `check.DesignSections` moved too.
- Repointed `change` (record, close-out, ADR renderer, provenance), `check`, and `docs/lint.go`; the Goals alias now
  comes from `docshape.Headings` in all three places.
- Added `docshape` unit tests for list contents and order, fresh copies, `Headings`, `IsStandardProposal`, and the exact
  15 lens-reserved titles (any case) with `Phases` and `Done` excluded.
- `go test ./...`, `golangci-lint run ./...`, and `good-vibes docs lint` pass.

## Deviations

- `TestBuiltinLensTitlesCoverFlowSections` had to stop importing `change` and `check` in this task because the lists it
  read were deleted. It now builds its titles from `docshape` lists and constants; Task 2 still replaces it with the
  `IsLensReserved` table test.
- `orchestrate/summary.go` had to move its two references to `SummaryPhasesHeading` and `SummaryDocsHeading` now, since
  those constants left `change`. Task 3 still owns `HandoffDone`, `summaryDoneHeading`, `lane.go`, and `handoff.go`.

## Open issues

- `config.builtinSectionTitles` still repeats the 15 names. Task 2 must replace it with `docshape.IsLensReserved` and
  swap the drift test for the table test.
- `StripHints` and `FitsInHint` from the design's interface belong to Phase 2; the leaf deliberately has neither yet.

## Next-phase notes

- `IsLensReserved` currently has no production caller, which is expected until Task 2.
- The heading constants include `SummaryPhases`, `SummaryDocsChecked`, and `HandoffDone`, ready for the remaining
  summary/handoff repoint.

## Commit

Add docshape for the flow's document headings

The flow spelled the same headings in change, check, docs, and config, so a
rename could drift between readers and writers. One leaf now owns the names,
letting config and docs share them without an import cycle.
