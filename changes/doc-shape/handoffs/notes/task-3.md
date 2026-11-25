# Task 3 handoff

## Done

- `orchestrate/summary.go` writes `## Phases`, `#### Done`, and `## Docs checked` through `docshape`, reads the handoff's
  `Done` through the same constants, and no longer has `summaryDoneHeading`.
- `change/handoff.go` reads and writes the handoff `Done` heading through `docshape.HandoffDone`, and
  `orchestrate/lane.go` reads it the same way when deciding whether to keep an old worker handoff.
- `change/prbody.go` now matches the summary's level-four `Done` heading through `docshape.HandoffDone`, so the PR
  renderer and the summary writer share one name.
- Added `TestBuildSummaryRoundTripsThroughPRBody`: `BuildSummary` output goes through `change.ReadRecord` and
  `change.RenderPRBody`, which must yield each phase's heading and Done text.

## Deviations

- The design counted four `Done` sites in `change/handoff.go`; there were five, including the `AssembleHandoff` writer.
  All five now use the constant, so the writer and readers cannot drift.

## Open issues

- `docshape` still lacks `StripHints` and `FitsInHint`; Phase 2 adds them and repoints `lens`, `Closeout.Sections`, the
  PR renderer, and `renderADR`.

## Next-phase notes

- No summary or handoff heading literals remain in production code, so Phase 2 can change the hint rule without
  touching these readers.
- `parseSummaryPhases` still reads only a level-four `Done` under a phase heading, which matches what the summary writes.

## Commit

Read summary and handoff Done through docshape

The summary and handoff code spelled their section headings as literals, so a
rename in the leaf could miss a reader or writer. Both now use the shared
constants, and the new round-trip test proves the summary the binary writes is
the one the PR renderer reads.
