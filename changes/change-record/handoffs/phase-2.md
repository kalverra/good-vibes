# Phase 2: Phase 2: Read a change's record through one interface

## Done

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

## Deviations

### Task 4

- The old "empty ADR and proposal" renderer case asserted a renderer error. Missing content is now `ReadRecord`'s error,
  so that case reads an empty `MemSource` and asserts `no ADR or active change found for "missing"` instead.
  Expected bodies for every other case are unchanged.
- The `pr-body` command no longer calls `change.ValidateSlug` itself; `ReadRecord` validates first, so the check would
  be redundant.

## Open issues

### Task 3

- `RenderPRBody` and `PRTitle` still take `PRBodyInput`, and `cli/prbody.go` still builds it by hand. The next task
  switches both to `Record` and deletes the old loader.
- `ReadRecord` treats a present ADR as closed even when the file is empty. The old `loadPRBodySourceAt` fell back to the
  proposal whenever the ADR bytes were empty, so the next task should not rely on an empty ADR existing.
- `RevFiles.ReadFile` treats an empty committed file as missing because `ShowAt` returns nil for both cases. This
  matches the current publish path and no valid record file is empty.

### Task 4

- `RenderPRBody` still returns an `error` to match the design signature, but it never fails now. A later change can
  simplify the signature once callers no longer pass the error through.

### Task 5

- None.

## Next-phase notes

### Task 3

- Build `Layout` from config once and share it between `pr-body` and `publish`; `ChangesDir` and `DecisionsDir` are
  project-relative slash paths and `DecisionsDir` is empty when the project has no decision doc type.
- Use `rec.Paths` for the link resolver and `rec.Title` for the title fallback. `ReadRecord` already returns slash
  paths for proposal, design, and ADR.
- The round-trip test lives on `change.RenderADR`, a test-only wrapper in `export_test.go`, so a later change to
  `renderADR` keeps the reader honest.

### Task 4

- `recordLayout` is the one place that turns config paths into a `change.Layout`; the `github-host-port` work should
  build on it rather than rebuilding paths in the link resolver.
- The link resolver's body is untouched and still takes `change.RecordPaths`, so `github-host-port` can rework link
  resolution without touching record reading.

### Task 5

- `commands.md` still describes `pr-body` as reading "a change's ADR or active files" because that string comes from the
  command's cobra `Short` text. Changing the docs wording alone would break the generated region.

## Files touched

- `docs/concepts/change-lifecycle.md`
- `internal/change/export_test.go`
- `internal/change/prbody.go`
- `internal/change/prbody_test.go`
- `internal/change/record.go`
- `internal/change/record_test.go`
- `internal/cli/prbody.go`
- `internal/cli/prbody_internal_test.go`
- `internal/cli/publish.go`
- `internal/cli/publish_internal_test.go`
- `internal/gitx/gitx.go`
- `internal/gitx/gitx_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, task-5
- Verify: verify passed: docs 600ms; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
