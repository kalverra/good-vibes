# Phase 3: Phase 3: Answer why a line exists

## Done

### Task 4: Add `gitx.BlameLine` and `gitx.CommitMessage`, and add `good-vibes docs why <path>:<line> [--json]` printing the commit, why, change, task, ADR (with summary, id, and replaced-by), and a `design` line when the commit's tree or its first parent's still holds the change folder; fall back to `docs for` matches with no trailers. Document it in `docs/reference/commands.md`.

- Added `gitx.BlameLine` (`BlameHit` with commit, original path and line, and line text) and `gitx.CommitMessage`
  (subject plus body) in `internal/gitx/blame.go`, with fixture tests.
- Added `good-vibes docs why <path>:<line> [--json]`, which prints the blamed commit, its prose, `Change`, `Task`, and
  `ADR` details (path, id, summary, replaced-by), plus a `design` line when the commit or its first parent still holds
  the change folder.
- A commit with no `Change` or `ADR` trailer falls back to the path's `docs for` matches under a `fallback docs for`
  heading, in text and JSON.
- Documented the command and its JSON fields in `docs/reference/commands.md`, raised that doc's line budget, and
  regenerated the docs command table.

## Deviations

### Task 4

None. The design's `--fetch` and `--remote` flags belong to Phase 5 and are not part of this task.

## Open issues

### Task 4

- `docs why` blames `HEAD` only, so it needs a committed line and cannot follow a squash commit yet.
- The fallback runs when the commit carries no `Change` or `ADR` trailer, even if it does carry `Task` or `Phase`, so a
  task-only message still gets the path matches.
- `BlameLine` trims git's boundary `^` from the commit hash and reports the path stored in the blamed commit, not the
  queried path.
- The design line points at the first parent's hash when the blamed commit already removed the folder.

## Next-phase notes

### Task 4

- Phase 5 can call `BlameLine` with a fetched revision and reuse `CommitMessage`, `provenance.Parse`, `designFor`, and
  the JSON writer unchanged.
- The squash PR hint is not printed yet; add it beside the offline answer and keep `--fetch` failure text on the same
  output path.

## Files touched

- `docs/reference/commands.md`
- `internal/cli/docs_cmds.go`
- `internal/cli/docs_why.go`
- `internal/cli/docs_why_test.go`
- `internal/gitx/blame.go`
- `internal/gitx/blame_test.go`

## Run log

- Mode: 
- Checkpoints: task-4
- Verify: verify passed: lint 6.9s, markdown 100ms, test 1m20.2s, tidy 0s, docs 200ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
