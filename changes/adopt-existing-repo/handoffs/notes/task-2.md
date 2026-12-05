# Task 2 note

## Done

- Added `docs.ErrNoFrontMatter` and made `Load`, `LoadHighLevel`, and `ParseDoc` return a path-free message, so check and docs findings no longer print absolute paths.
- Added `Fix` to `docs.Finding` and `check.Finding`, setting `good-vibes docs adopt` for missing front matter, `good-vibes docs area sync` for a misfiled ADR, `good-vibes docs index` for a stale index, and the update command for managed copies.
- Added one `printFindings` printer used by `check`, `docs lint`, `docs names`, and `docs fences`; five or more matching warnings collapse into a count line with the fix, and errors always print one per file.
- Added `--verbose` to those four commands, with tests for grouping, the small-group cutoff, relative paths, and the sentinel.
- Regenerated `docs/reference/commands.md` and added the task 1 high-level-doc prose to its `defaults.toml` source so `docs generate --check` and `check` pass.

## Deviations

None.

## Open issues

- `docs adopt` is not implemented yet; the fix string points at the command task 3 adds. Until then, a reader who follows it gets an unknown command.
- The grouped line says "docs have" for every rule. A non-doc warning that repeats five times would read a little oddly, but no current rule does that.

## Next-phase notes

- `printFindings` and `findingLine` live in `internal/cli/findings.go`; `docs.Finding.Fix` and `check.Finding.Fix` are ready for `docs adopt` to use.
- Add `docs adopt` next and keep its fix string aligned with the one already emitted here.

## Commit

feat(cli): Group repeated doc findings

A repo with many docs missing front matter printed one long absolute-path line each and buried the fix. Findings now print repo-relative paths, repeat warnings collapse into a count line that names the clearing command, and `--verbose` still lists every file.
