---
slug: change-record
run: 20261124-011606-change-record
outcome: done
generated: 2026-11-24T01:42:17Z
---

# Run summary: change-record

## Outcome

- Status: done
- Branch: change-record
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 5 of 5
- Phases: 2
- Checkpoints: 6
- Duration: 21m32s
- Cost: $0.30
- Fresh input tokens: 554206
- Cache read tokens: 6576794
- Cache write tokens: 0
- Output tokens: 76222

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 7207222 | $0.30 |

## Phases

### Phase 1: One ADR path and one section table

Tasks:

- [x] Add `ADRFile` and `ADRPath` to `change` and replace every hand-joined `slug + ".md"` ADR path in `cli/prbody.go`, `cli/done.go`, `change/depends.go`, `orchestrate/autoclose.go`, and `orchestrate/run.go`, with a unit test for both functions
- [x] Add the section heading constants, build `ProposalSections`, `CloseoutSections`, `renderADR`, `isStandardProposalSection`, and `parsePRBodySource` from them, with the existing ADR and PR-body tests passing unchanged

Phase totals: 2 checkpoints, 7m29s, $0.08, 2142148 input / 21561 output / 2016890 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 2: Read a change's record through one interface

Tasks:

- [x] Add `FileSource`, `DirSource`, `MemSource`, `Layout`, `Record`, `RecordPaths`, and `ReadRecord` with the shared field table, plus `gitx.Repo.FilesAt`; cover them with `MemSource` unit tests, the `renderADR` round-trip test, and the `gitx` subfolder test
- [x] Change `RenderPRBody` and `PRTitle` to take a `Record`; delete `PRBodyInput` and `parsePRBodySource`; switch `pr-body` and `publish` to `ReadRecord` and pass `rec.Paths` to the link resolver; delete `loadPRBodySourceAt`, `readPRFileAt`, and `readPRFile`; convert the renderer tests to `MemSource` fixtures with the same expected bodies
- [x] Docs: update `docs/concepts/change-lifecycle.md` "Drafting a PR body" to say pr-body and publish read one change record (closed from the ADR, active from proposal, close-out, and summary), and check `docs/reference/commands.md` still holds

Phase totals: 4 checkpoints, 13m11s, $0.20, 4688709 input / 50557 output / 4308086 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, task-5, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `FileSource`, `DirSource`, `MemSource`, `Layout`, `Record`, `RecordPaths`, and `ReadRecord` with the shared field table, plus `gitx.Repo.FilesAt`; cover them with `MemSource` unit tests, the `renderADR` round-trip test, and the `gitx` subfolder test

- Added `FileSource`, `DirSource`, `MemSource`, `Layout`, `Record`, `RecordPaths`, and `ReadRecord` in
  `internal/change/record.go`, with one unexported table mapping Context, Decision, Overview, Consequences, and Phases
  to their headings and active file.
- `ReadRecord` validates the slug, reads a decision-folder ADR first, and otherwise reads the proposal, close-out, and
  summary. Section bodies stay raw, a missing section is empty, and only a failed read is an error.
- Added `gitx.Repo.FilesAt`, whose `RevFiles.ReadFile` wraps `ShowAt`, so publish can read a record at the pushed
  revision.
- Cover with `MemSource` tests for closed, active, proposal-only, no-decisions-folder, ADR-wins, Goals alias, neither
  file, invalid slug, and source errors; a `renderADR` round-trip test; and `FilesAt` tests for a committed file, a
  missing file, and a project subfolder.
- `go test ./...` and `good-vibes docs lint` pass.

### Task 4: Change `RenderPRBody` and `PRTitle` to take a `Record`; delete `PRBodyInput` and `parsePRBodySource`; switch `pr-body` and `publish` to `ReadRecord` and pass `rec.Paths` to the link resolver; delete `loadPRBodySourceAt`, `readPRFileAt`, and `readPRFile`; convert the renderer tests to `MemSource` fixtures with the same expected bodies

- `RenderPRBody` and `PRTitle` now take a `change.Record`; `PRBodyInput`, `parsePRBodySource`, and the intermediate
  `prSource` type are gone. `PRTitle` reads `rec.Title`, then the fallback, then the slug.
- `pr-body` and `publish` both call `change.ReadRecord`. `pr-body` reads through `change.DirSource`; publish reads the
  pushed revision through `gitx.Repo.FilesAt`. A new `recordLayout` helper in `internal/cli/prbody.go` builds
  `change.Layout` from config once for both paths.
- `resolvePRBodyLinks` and `resolvePRBodyLinksAt` take `change.RecordPaths`, and both callers pass `rec.Paths`.
  `loadPRBodySource`, `loadPRBodySourceAt`, `readPRFileAt`, `readPRFile`, and `prBodyLinkPaths` are deleted.
- `internal/change/prbody_test.go` renderer and title cases now build `MemSource` fixtures, read them with
  `ReadRecord`, and assert the same expected bodies. The cli internal tests use `change.RecordPaths` and `ReadRecord`.
- `go test ./...`, `golangci-lint run` on the touched packages, `good-vibes docs lint`, and the embedded-herdr check
  pass.

### Task 5: Docs: update `docs/concepts/change-lifecycle.md` "Drafting a PR body" to say pr-body and publish read one change record (closed from the ADR, active from proposal, close-out, and summary), and check `docs/reference/commands.md` still holds

- Rewrote "Drafting a PR body" in `docs/concepts/change-lifecycle.md`: `pr-body` and `pr` read one change record, closed
  from the ADR and active from the proposal plus the close-out and run summary when they exist.
- Updated the `pr` paragraph to say it reads the same record at the pushed branch for the title and body, replacing the
  old "title from the ADR or proposal, body from `pr-body`" split.
- Checked `docs/reference/commands.md`: the generated `pr-body` row, the `pr` title/body sentence, and the renderer
  breakdown still match the code, so nothing changed there.
- `go run ./cmd/good-vibes docs lint` passes.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Docs checked

- docs/concepts/orchestrated-runs.md — still true: the summary headings and ADR path are unchanged in output, and the close-out, auto-close, and `pr-body` permalink text still matches the code. (claude@claude-sonnet-5-5)
- docs/reference/commands.md — still true: the `pr` and `pr-body` text still matches (title from ADR or proposal H1, body at the pushed branch, same sections and footer). (claude@claude-sonnet-5-5)
