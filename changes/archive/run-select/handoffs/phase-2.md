# Phase 2: Offer the choice

## Done

- `implement --run <id>` continues a named run and implies resume. It is rejected with `--mode`, which starts a
  run instead.
- `implement --print --run <id>` reports the named run, its mode, branch, and position; a done run is refused
  there as well.
- The running, stopped, blocked-stop, and plain-implement hints name `--run <id>`.
- `status` prints `resume: good-vibes implement <slug> --run <id>` for a stopped run.
- `watch` takes `--run <id>`, with or without a slug, and asks for a slug or id when several runs are
  unfinished.
- CLI tests cover the named print, the unknown id listing, the mode conflict, the done refusal, the status
  resume line, and watch selection.

## Deviations

- The plain-implement refusal in `implement` also names the run id, though the design named only the running,
  stopped, and blocked-stop hints. It is the same "which run" problem and the test already covered the message.
- `watch --run <id>` without a slug uses `Store.Load`, while a slug plus an id uses `Store.Find`, so a
  mismatched pair fails with the same "belongs to" error as the dashboard already had.

## Open issues

- `--run` has no prefix matching. A wrong id lists the change's runs with status and start time, which is
  enough.
- Runs for one change share a worktree and branch. Resuming an older run uses the worktree as it is now; the
  docs say so. The CLI normally creates a new run only after the previous one is done, so an older stopped run
  usually comes from a manual state repair or a copied runs folder.

## Files touched

- `internal/cli/implement.go`
- `internal/cli/change_cmds.go`
- `internal/cli/watch.go`
- `internal/cli/implement_test.go`
- `internal/cli/cli_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `docs/reference/commands.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/guides/herdr.md`
- `changes/run-select/design.md`

## Next-phase notes

- The change is implemented. Close it with `good-vibes done run-select` after review; the ADR renders from the
  proposal.
