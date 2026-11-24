# Task 1 notes

## Done

- Added `change.ADRFile(slug)` and `change.ADRPath(decisionsDir, slug)` in `internal/change/change.go`.
- Replaced every hand-joined `slug + ".md"` ADR path in `cli/prbody.go` (both the slash link and disk path), `cli/done.go` (two closures), `change/depends.go`, `orchestrate/autoclose.go`, and `orchestrate/run.go`.
- Slash-relative paths now join `change.ADRFile` with `path.Join`; OS paths use `change.ADRPath`.
- Added `TestADRFile` and `TestADRPath` in `internal/change/change_test.go`.

## Deviations

None.

## Open issues

- `ADRFile` is now the only place that spells the `.md` suffix; later record-reading code should use it rather than rebuilding the name.
- The slash join in `orchestrate/run.go` no longer calls `filepath.ToSlash`; `path.Join` covers the existing Unix relative path and `rel` was already slash-safe in practice.

## Next-phase notes

- `FileSource`, `DirSource`, `MemSource`, `Layout`, `Record`, and `ReadRecord` are not part of this task and remain to be added.
- The call sites still read files ad hoc; the next phase replaces them with `ReadRecord` over a `FileSource`.

## Commit

Add change.ADRFile and ADRPath helpers

Centralize the ADR file name so every caller agrees on where a change's decision record lives.
