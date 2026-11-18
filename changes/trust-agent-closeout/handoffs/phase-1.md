# Phase 1: Phase 1: Remove the draft marker gate from change and cli

## Done

### Task 1: Remove `CloseoutDraftKey`, `IsDraft`, `CloseoutIsDraft`, and `closeoutDraftProblem` from `internal/change/closeout.go` and `PlanDone` in `internal/change/done.go`, keeping `closeoutSections` enforcement intact, and update `internal/change/closeout_test.go` and `internal/change/done_test.go`.

- Stopped without modifying code because removing `CloseoutIsDraft` in Task 1 breaks compilation in `internal/cli` (Phase 1 Task 2) and `internal/orchestrate` (Phase 2 Task 2), which would fail `golangci-lint run ./... --fix` and `go test ./...`.

### Task 2: Update `doneCmd`, `--force` help, and `forcedSkips` in `internal/cli/done.go` plus `closeHint` in `internal/cli/land.go` so landing prints `next: good-vibes done <slug>` whenever `closeout.md` exists, and update `internal/cli/cli_test.go` and `internal/cli/land_test.go`.

- Updated `doneCmd` (`Long` description and `--force` flag help) and removed `draft-close-out` from `forcedSkips` in `internal/cli/done.go`.
- Simplified `closeHint` in `internal/cli/land.go` to return `next: good-vibes done <slug>` whenever `closeout.md` exists and is readable, dropping the `change.CloseoutIsDraft` branch.
- Updated `TestCloseHintNamesTheNextStep` in `internal/cli/land_test.go` so a `closeout.md` with `draft: true` front matter expects `next: good-vibes done rate-limit-api`.
- Updated `TestDoneRefusesDraftCloseout` in `internal/cli/cli_test.go` to assert `forcedSkips` no longer includes `draft-close-out`.

## Deviations

### Task 1

- Did not implement Task 1 as written in `changes/trust-agent-closeout/design.md`. `internal/cli/land.go` (`L687`), `internal/orchestrate/closeout.go` (`L117`), and `internal/orchestrate/closeout_test.go` (`L59`) still call `change.CloseoutIsDraft`, so `CloseoutIsDraft` cannot be removed from `internal/change/closeout.go` until those callers are updated.

### Task 2

- `TestDoneRefusesDraftCloseout` in `internal/cli/cli_test.go` still asserts that `good-vibes done rate-limit-api` refuses a `draft: true` close-out without `--force`, because Task 1 stopped without removing `closeoutDraftProblem` from `internal/change/done.go`.

## Open issues

### Task 1

- Reorder or split the TODO tasks in `changes/trust-agent-closeout/design.md` so `CloseoutIsDraft` (and `TestCloseoutIsDraft` in `internal/change/closeout_test.go`) stays in `internal/change/closeout.go` until `internal/cli/land.go`, `internal/orchestrate/closeout.go`, and `internal/orchestrate/closeout_test.go` no longer reference it.

### Task 2

- Once `closeoutDraftProblem` is removed from `internal/change/done.go` (and `CloseoutDraftKey`, `IsDraft`, and `CloseoutIsDraft` are removed from `internal/change/closeout.go`), `TestDoneRefusesDraftCloseout` in `internal/cli/cli_test.go` must be updated to expect `good-vibes done rate-limit-api` to succeed without `--force`.
- `internal/orchestrate/closeout.go` and `internal/orchestrate/closeout_test.go` still call `change.CloseoutIsDraft` until Phase 2 Task 2.

## Next-phase notes

### Task 1

- Once `CloseoutIsDraft` is kept until Phase 2 Task 2 (or its callers are updated first), `CloseoutDraftKey`, `IsDraft`, and `closeoutDraftProblem` can be removed from `internal/change/closeout.go` and `internal/change/done.go` safely.

### Task 2

- `internal/cli` no longer calls `change.CloseoutIsDraft`, unblocking its eventual removal once `internal/orchestrate` is updated in Phase 2.

## Files touched

- `internal/cli/cli_test.go`
- `internal/cli/done.go`
- `internal/cli/land.go`
- `internal/cli/land_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 3.7s, test 59.2s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
