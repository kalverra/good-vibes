# Task 3 notes

## Done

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

## Deviations

None.

## Open issues

- `RenderPRBody` and `PRTitle` still take `PRBodyInput`, and `cli/prbody.go` still builds it by hand. The next task
  switches both to `Record` and deletes the old loader.
- `ReadRecord` treats a present ADR as closed even when the file is empty. The old `loadPRBodySourceAt` fell back to the
  proposal whenever the ADR bytes were empty, so the next task should not rely on an empty ADR existing.
- `RevFiles.ReadFile` treats an empty committed file as missing because `ShowAt` returns nil for both cases. This
  matches the current publish path and no valid record file is empty.

## Next-phase notes

- Build `Layout` from config once and share it between `pr-body` and `publish`; `ChangesDir` and `DecisionsDir` are
  project-relative slash paths and `DecisionsDir` is empty when the project has no decision doc type.
- Use `rec.Paths` for the link resolver and `rec.Title` for the title fallback. `ReadRecord` already returns slash
  paths for proposal, design, and ADR.
- The round-trip test lives on `change.RenderADR`, a test-only wrapper in `export_test.go`, so a later change to
  `renderADR` keeps the reader honest.

## Commit

Add a record reader for every change

The PR-body and publish paths each rebuilt a change's record by hand, so
the ADR renderer and its reader could drift. ReadRecord now reads one record
through a FileSource, with a git adapter for revisions.
