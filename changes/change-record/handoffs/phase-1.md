# Phase 1: Phase 1: One ADR path and one section table

## Done

### Task 1: Add `ADRFile` and `ADRPath` to `change` and replace every hand-joined `slug + ".md"` ADR path in `cli/prbody.go`, `cli/done.go`, `change/depends.go`, `orchestrate/autoclose.go`, and `orchestrate/run.go`, with a unit test for both functions

- Added `change.ADRFile(slug)` and `change.ADRPath(decisionsDir, slug)` in `internal/change/change.go`.
- Replaced every hand-joined `slug + ".md"` ADR path in `cli/prbody.go` (both the slash link and disk path), `cli/done.go` (two closures), `change/depends.go`, `orchestrate/autoclose.go`, and `orchestrate/run.go`.
- Slash-relative paths now join `change.ADRFile` with `path.Join`; OS paths use `change.ADRPath`.
- Added `TestADRFile` and `TestADRPath` in `internal/change/change_test.go`.

### Task 2: Add the section heading constants, build `ProposalSections`, `CloseoutSections`, `renderADR`, `isStandardProposalSection`, and `parsePRBodySource` from them, with the existing ADR and PR-body tests passing unchanged

- Added heading constants in `internal/change/sections.go`, moving `SummaryDocsHeading` there from `done.go`, so one
  file names every shared section heading.
- Built `ProposalSections` and `CloseoutSections` from those constants.
- `renderADR`, `isStandardProposalSection`, `parsePRBodySource`, and the `Overview` comparisons in
  `Closeout.Sections` now read headings by constant.
- Existing ADR, PR-body, cli, and orchestrate tests pass unchanged, as does `go test ./...`.

## Deviations

### Task 2

- The design named a subset of headings. Building `CloseoutSections` entirely from constants required the remaining
  three, so I also added `SectionAlternatives`, `SectionImplementationNotes`, and `SectionFollowUps`.
- In `renderADR` the alias fallback no longer reassigns `heading`; it was already `SectionGoals`. Output is unchanged.
- The design did not name `Closeout.Sections`, but its two `"Overview"` comparisons now use `SectionOverview` so the
  constant is the only spelling.

## Open issues

### Task 1

- `ADRFile` is now the only place that spells the `.md` suffix; later record-reading code should use it rather than rebuilding the name.
- The slash join in `orchestrate/run.go` no longer calls `filepath.ToSlash`; `path.Join` covers the existing Unix relative path and `rel` was already slash-safe in practice.

### Task 2

- `orchestrate/summary.go` still writes `## Phases` and `## Docs checked` as literals. The reader and renderer now
  share the constants, but the summary writer is still free to drift.
- `config.builtinSectionTitles` repeats these names on purpose, since config cannot import change. It must be kept in
  step by hand when a heading changes.

## Next-phase notes

### Task 1

- `FileSource`, `DirSource`, `MemSource`, `Layout`, `Record`, and `ReadRecord` are not part of this task and remain to be added.
- The call sites still read files ad hoc; the next phase replaces them with `ReadRecord` over a `FileSource`.

### Task 2

- Use these constants for the Phase 2 field table. Values did not change, so golden PR bodies and ADR output stay
  byte-identical.
- `parsePRBodySource` still takes `PRBodyInput`; Phase 2 replaces it with `ReadRecord` over a `FileSource`.

## Files touched

- `internal/change/change.go`
- `internal/change/change_test.go`
- `internal/change/closeout.go`
- `internal/change/depends.go`
- `internal/change/done.go`
- `internal/change/prbody.go`
- `internal/change/proposal.go`
- `internal/change/sections.go`
- `internal/cli/done.go`
- `internal/cli/prbody.go`
- `internal/orchestrate/autoclose.go`
- `internal/orchestrate/run.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 7.5s, test 57.3s, docs 1.2s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
