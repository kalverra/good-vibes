# Task 2 notes

## Done

- Added heading constants in `internal/change/sections.go`, moving `SummaryDocsHeading` there from `done.go`, so one
  file names every shared section heading.
- Built `ProposalSections` and `CloseoutSections` from those constants.
- `renderADR`, `isStandardProposalSection`, `parsePRBodySource`, and the `Overview` comparisons in
  `Closeout.Sections` now read headings by constant.
- Existing ADR, PR-body, cli, and orchestrate tests pass unchanged, as does `go test ./...`.

## Deviations

- The design named a subset of headings. Building `CloseoutSections` entirely from constants required the remaining
  three, so I also added `SectionAlternatives`, `SectionImplementationNotes`, and `SectionFollowUps`.
- In `renderADR` the alias fallback no longer reassigns `heading`; it was already `SectionGoals`. Output is unchanged.
- The design did not name `Closeout.Sections`, but its two `"Overview"` comparisons now use `SectionOverview` so the
  constant is the only spelling.

## Open issues

- `orchestrate/summary.go` still writes `## Phases` and `## Docs checked` as literals. The reader and renderer now
  share the constants, but the summary writer is still free to drift.
- `config.builtinSectionTitles` repeats these names on purpose, since config cannot import change. It must be kept in
  step by hand when a heading changes.

## Next-phase notes

- Use these constants for the Phase 2 field table. Values did not change, so golden PR bodies and ADR output stay
  byte-identical.
- `parsePRBodySource` still takes `PRBodyInput`; Phase 2 replaces it with `ReadRecord` over a `FileSource`.

## Commit

Add shared section heading constants

The proposal, close-out, ADR, and PR-body code each spelled the same
headings by hand, so a rename could silently split a change's record. One
constant per heading keeps the ADR renderer and the PR-body reader on the same
names.
