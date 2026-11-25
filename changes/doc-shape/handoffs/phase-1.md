# Phase 1: Phase 1: Move the flow's headings into one leaf

## Done

### Task 1: Add `internal/docshape` with the heading constants, the section lists, `Headings`, `IsStandardProposal`, and `IsLensReserved`. Move `change-record`'s heading constants and `ProposalSections`, `CloseoutSections`, and `check.DesignSections` into it, and repoint `change`, `check`, and `docs/lint.go` (Goals alias through `Headings`), with `docshape` unit tests

- Added `internal/docshape`, a standard-library-only leaf, with the flow's heading constants, `ProposalSections`,
  `DesignSections`, `CloseoutSections`, `Headings`, `IsStandardProposal`, and `IsLensReserved`.
- Moved `change`'s heading constants and its proposal/close-out section lists into the leaf and deleted
  `internal/change/sections.go`; `check.DesignSections` moved too.
- Repointed `change` (record, close-out, ADR renderer, provenance), `check`, and `docs/lint.go`; the Goals alias now
  comes from `docshape.Headings` in all three places.
- Added `docshape` unit tests for list contents and order, fresh copies, `Headings`, `IsStandardProposal`, and the exact
  15 lens-reserved titles (any case) with `Phases` and `Done` excluded.
- `go test ./...`, `golangci-lint run ./...`, and `good-vibes docs lint` pass.

### Task 2: Replace `config.builtinSectionTitles` with `docshape.IsLensReserved` and replace `TestBuiltinLensTitlesCoverFlowSections` with the exact-15 table test, so `config_test` no longer imports `change` or `check`

- Deleted `config.builtinSectionTitles`; `validateLenses` now rejects a title through `docshape.IsLensReserved`, so the
  hand-kept copy of the flow's headings is gone.
- Replaced `TestBuiltinLensTitlesCoverFlowSections` with `TestLensesRejectBuiltinSectionTitles`, a table of exactly the
  15 reserved names plus checks that `Phases` and `Done` still load.
- `config_test` now imports only `config`; it no longer needs `change`, `check`, or `docshape`.

### Task 3: Switch `orchestrate/summary.go`, `orchestrate/lane.go`, and `change/handoff.go` to the summary and handoff constants, drop `summaryDoneHeading`, and add the summary round-trip test

- `orchestrate/summary.go` writes `## Phases`, `#### Done`, and `## Docs checked` through `docshape`, reads the handoff's
  `Done` through the same constants, and no longer has `summaryDoneHeading`.
- `change/handoff.go` reads and writes the handoff `Done` heading through `docshape.HandoffDone`, and
  `orchestrate/lane.go` reads it the same way when deciding whether to keep an old worker handoff.
- `change/prbody.go` now matches the summary's level-four `Done` heading through `docshape.HandoffDone`, so the PR
  renderer and the summary writer share one name.
- Added `TestBuildSummaryRoundTripsThroughPRBody`: `BuildSummary` output goes through `change.ReadRecord` and
  `change.RenderPRBody`, which must yield each phase's heading and Done text.

## Deviations

### Task 1

- `TestBuiltinLensTitlesCoverFlowSections` had to stop importing `change` and `check` in this task because the lists it
  read were deleted. It now builds its titles from `docshape` lists and constants; Task 2 still replaces it with the
  `IsLensReserved` table test.
- `orchestrate/summary.go` had to move its two references to `SummaryPhasesHeading` and `SummaryDocsHeading` now, since
  those constants left `change`. Task 3 still owns `HandoffDone`, `summaryDoneHeading`, `lane.go`, and `handoff.go`.

### Task 3

- The design counted four `Done` sites in `change/handoff.go`; there were five, including the `AssembleHandoff` writer.
  All five now use the constant, so the writer and readers cannot drift.

## Open issues

### Task 1

- `config.builtinSectionTitles` still repeats the 15 names. Task 2 must replace it with `docshape.IsLensReserved` and
  swap the drift test for the table test.
- `StripHints` and `FitsInHint` from the design's interface belong to Phase 2; the leaf deliberately has neither yet.

### Task 2

- `StripHints` and `FitsInHint` from the design's interface still belong to Phase 2; the leaf has neither yet.

### Task 3

- `docshape` still lacks `StripHints` and `FitsInHint`; Phase 2 adds them and repoints `lens`, `Closeout.Sections`, the
  PR renderer, and `renderADR`.

## Next-phase notes

### Task 1

- `IsLensReserved` currently has no production caller, which is expected until Task 2.
- The heading constants include `SummaryPhases`, `SummaryDocsChecked`, and `HandoffDone`, ready for the remaining
  summary/handoff repoint.

### Task 2

- `IsLensReserved` now has its production caller in `config`, so the 15-name set is shared end to end.
- `orchestrate/summary.go` still spells `## Phases`, `#### Done`, and `## Docs checked`; Task 3 repoints the summary,
  handoff, and lane readers through the leaf constants.

### Task 3

- No summary or handoff heading literals remain in production code, so Phase 2 can change the hint rule without
  touching these readers.
- `parseSummaryPhases` still reads only a level-four `Done` under a phase heading, which matches what the summary writes.

## Files touched

- `internal/change/closeout.go`
- `internal/change/done.go`
- `internal/change/done_test.go`
- `internal/change/handoff.go`
- `internal/change/prbody.go`
- `internal/change/proposal.go`
- `internal/change/provenance.go`
- `internal/change/provenance_test.go`
- `internal/change/record.go`
- `internal/change/sections.go`
- `internal/check/check.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/docs/lint.go`
- `internal/docshape/docshape.go`
- `internal/docshape/docshape_test.go`
- `internal/orchestrate/closeout_test.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/summary.go`
- `internal/orchestrate/summary_test.go`
- `internal/templates/templates_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: lint 8.2s, test 1m18.1s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
