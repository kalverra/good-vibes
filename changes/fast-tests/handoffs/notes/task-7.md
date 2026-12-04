# Task 7 note

## Done

- Lowered `runGitBudget` in `internal/orchestrate/budget_test.go` from 75 to 65, the count the ref reader left behind.
- Lowered the `ChangedFiles` budget in `internal/gitx/budget_test.go` from 4 to 3, and added budgets for the new ref path: `CommonDir` resolves both git dirs in one call, and a warm `RefHash` starts no git process.
- Noted the narrowed shell-out rule in the `gitx` package doc: ref reads use the plain files layout and fall back to git for any other layout.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- The run budget is now 65. Phase 4's `-short` work does not change this test, and any new call in the loop must lower the count rather than raise it.
- The `gitx` budget test warms `CommonDir` before the zero-cost `RefHash` assertion, so a Repo that never reads a ref still pays one `rev-parse --git-dir --git-common-dir`.
- The ref path now costs nothing after that memo is warm, so future orchestrate budgets should count only the first ref read per `Repo`.

## Commit

test(gitx): lower pinned git budgets

The ref reader removed processes from both the per-operation and whole-run counts, so the old ceilings no longer measured the new cost. Pinning the measured counts keeps the next extra git spawn from slipping in unnoticed.
