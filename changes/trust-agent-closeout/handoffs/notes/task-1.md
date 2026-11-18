# Task 1

## Done

- Stopped without modifying code because removing `CloseoutIsDraft` in Task 1 breaks compilation in `internal/cli` (Phase 1 Task 2) and `internal/orchestrate` (Phase 2 Task 2), which would fail `golangci-lint run ./... --fix` and `go test ./...`.

## Deviations

- Did not implement Task 1 as written in `changes/trust-agent-closeout/design.md`. `internal/cli/land.go` (`L687`), `internal/orchestrate/closeout.go` (`L117`), and `internal/orchestrate/closeout_test.go` (`L59`) still call `change.CloseoutIsDraft`, so `CloseoutIsDraft` cannot be removed from `internal/change/closeout.go` until those callers are updated.

## Open issues

- Reorder or split the TODO tasks in `changes/trust-agent-closeout/design.md` so `CloseoutIsDraft` (and `TestCloseoutIsDraft` in `internal/change/closeout_test.go`) stays in `internal/change/closeout.go` until `internal/cli/land.go`, `internal/orchestrate/closeout.go`, and `internal/orchestrate/closeout_test.go` no longer reference it.

## Next-phase notes

- Once `CloseoutIsDraft` is kept until Phase 2 Task 2 (or its callers are updated first), `CloseoutDraftKey`, `IsDraft`, and `closeoutDraftProblem` can be removed from `internal/change/closeout.go` and `internal/change/done.go` safely.
