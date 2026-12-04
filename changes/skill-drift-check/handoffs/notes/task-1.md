# Task 1: Stamp the copies good-vibes writes

## Done

- Added `internal/managed` with `Copies`, `Stamp`, `Body`, and `Inspect`, plus `Copy`, `Kind`, `State`, `Result`, and
  `Report`. Inspect compares the body first and reads the stamp only for a differing body.
- `init` and `update` now render through `managed.Copies` and `managed.Stamp`, writing a stamped comment after each
  skill's front matter and a versioned managed notice in the `AGENTS.md` block.
- `update` leaves a copy alone when its unstamped body already matches, so a release whose text did not change does not
  rewrite a stamp.
- Tests cover current, missing, older, newer, edited, differs, pseudo-version, symlinked and copied harness folders, the
  init/Inspect round trip, and the unstamped-but-equal update case.
- Documented the **Managed copy** term in `GLOSSARY.md` and the stamp behavior in `docs/guides/agent-access.md`.

## Deviations

The design's exported surface grew: `managed.Body` compares a repo copy with `Want` without a stamp, and the
`AgentsFile`/block marker constants moved into `managed` so `cli` and `Inspect` share one definition. The `AGENTS.md`
`Want` is the rendered instructions without the notice; `Stamp` prepends the versioned notice, which keeps the notice
as the block's stamp.

## Open issues

- This repo's own `AGENTS.md` still carries the old notice that names `good-vibes init`. Phase 2 runs `update` here,
  and `internal/templates/lint_test.go` pins that old notice, so it must be updated in the same change.
- The proposal's status changed to `implementing` before this turn. That edit was not part of this task.

## Next-phase notes

- `update` refusal can use `managed.Inspect(dir, version).WithState(managed.Newer)`; each result carries `Stamp` and the
  report carries `BinaryVersion` for the message.
- `check.Managed` and `implement` can group results by `State` and use `Result.Copy.Path` for the first path.
- When running `update` in this repo, update the `notice` constant in `internal/templates/lint_test.go` to the versioned
  notice, or that test will fail.

## Commit

feat(managed): stamp the copies good-vibes writes

A repo could not tell whether its committed skills and AGENTS.md block came from the binary it was running. Stamp each
copy with the version that last changed its text and compare bodies first, so matching text stays quiet while stale or
newer copies can be reported.
