# Task 2

## Done

- Updated `doneCmd` (`Long` description and `--force` flag help) and removed `draft-close-out` from `forcedSkips` in `internal/cli/done.go`.
- Simplified `closeHint` in `internal/cli/land.go` to return `next: good-vibes done <slug>` whenever `closeout.md` exists and is readable, dropping the `change.CloseoutIsDraft` branch.
- Updated `TestCloseHintNamesTheNextStep` in `internal/cli/land_test.go` so a `closeout.md` with `draft: true` front matter expects `next: good-vibes done rate-limit-api`.
- Updated `TestDoneRefusesDraftCloseout` in `internal/cli/cli_test.go` to assert `forcedSkips` no longer includes `draft-close-out`.

## Deviations

- `TestDoneRefusesDraftCloseout` in `internal/cli/cli_test.go` still asserts that `good-vibes done rate-limit-api` refuses a `draft: true` close-out without `--force`, because Task 1 stopped without removing `closeoutDraftProblem` from `internal/change/done.go`.

## Open issues

- Once `closeoutDraftProblem` is removed from `internal/change/done.go` (and `CloseoutDraftKey`, `IsDraft`, and `CloseoutIsDraft` are removed from `internal/change/closeout.go`), `TestDoneRefusesDraftCloseout` in `internal/cli/cli_test.go` must be updated to expect `good-vibes done rate-limit-api` to succeed without `--force`.
- `internal/orchestrate/closeout.go` and `internal/orchestrate/closeout_test.go` still call `change.CloseoutIsDraft` until Phase 2 Task 2.

## Next-phase notes

- `internal/cli` no longer calls `change.CloseoutIsDraft`, unblocking its eventual removal once `internal/orchestrate` is updated in Phase 2.
