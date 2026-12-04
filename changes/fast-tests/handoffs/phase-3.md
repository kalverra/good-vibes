# Phase 3: Phase 3: Read refs without starting git

## Done

### Task 6: Add the `gitx` ref reader with git fallback, route `RefHash`, `Head`, `Worktree.Head`, `refExists`, and `CurrentBranch` through it, and prove it with the differential test across repository states

- Added `internal/gitx/refs.go`, a ref reader that answers a ref's hash from the git dir's loose ref files, then `packed-refs`, following symbolic refs up to git's own depth of 5. It declines to answer for the reftable backend, per-worktree refs, revision expressions, malformed ref names or contents, and unreadable files, so the caller asks git instead.
- `RefHash` reads the files first and falls back to `git rev-parse --verify --quiet`; a missing `HEAD` also falls back because a plain repo always has one. `Head`, `Worktree.Head`, and `refExists` inherit that path.
- `CurrentBranch` reads the `HEAD` symref and returns its `refs/heads/` suffix, or "" for a detached HEAD, without starting git.
- `Repo` memoizes one `rev-parse --git-dir --git-common-dir` call as `gitDirs`, which replaces the old `commonDir` memo; `CommonDir` reads the same memo and keeps its one-call budget.
- Added `refs_test.go`, a differential test against `git rev-parse --verify --quiet` over loose refs, packed refs, a loose ref shadowing a packed one, a detached HEAD, a symbolic HEAD to an unborn branch, a linked worktree's own HEAD, a ref moved by another git process between two reads, and a ref deleted after packing. The reftable case proves the fallback and skips on a git that lacks it; a per-worktree ref proves that guard too. Every file-backend read asserts zero git processes after the dirs memo is warm.

### Task 7: Lower the `gitx` and run-level budgets to the new counts, and note the narrowed shell-out rule in the `gitx` package doc

- Lowered `runGitBudget` in `internal/orchestrate/budget_test.go` from 75 to 65, the count the ref reader left behind.
- Lowered the `ChangedFiles` budget in `internal/gitx/budget_test.go` from 4 to 3, and added budgets for the new ref path: `CommonDir` resolves both git dirs in one call, and a warm `RefHash` starts no git process.
- Noted the narrowed shell-out rule in the `gitx` package doc: ref reads use the plain files layout and fall back to git for any other layout.

## Deviations

### Task 6

- `CurrentBranch` on an unborn HEAD still returns git's error rather than the branch name. The design's "returns its `refs/heads/` suffix" reads as a behavior change, and callers today get an error, so the reader hands that shape back to git.
- A missing `HEAD` now returns `resolve HEAD: repository has no commits` (wrapping `ErrNoCommits`) instead of git's exit-status text. Only error presence is used by callers.
- `usesReftable` looks in both the worktree's own git dir and the common dir. The design names one check, but a linked worktree keeps its HEAD in the first.

## Open issues

### Task 6

- `RefHash` no longer asks git whether the object a ref names exists, which `rev-parse --verify` did. A ref left pointing at a pruned object now reads as present. This matches the design's "read the ref's hash" scope; nothing in the run loop creates such a ref.

## Next-phase notes

### Task 6

- `TestRunGitBudget` measured 65 git processes after this change, down from 75. Task 7 should pin `runGitBudget` to 65.
- A warm `Repo` now answers any `HEAD` or `refs/...` lookup with zero processes. The one new call is `rev-parse --git-dir --git-common-dir` per Repo, which also serves `CommonDir`, so a Repo that only read refs before now pays one extra call and every later lookup is free.
- Task 7 still owns the `gitx` package doc note on the narrowed shell-out rule.

### Task 7

- The run budget is now 65. Phase 4's `-short` work does not change this test, and any new call in the loop must lower the count rather than raise it.
- The `gitx` budget test warms `CommonDir` before the zero-cost `RefHash` assertion, so a Repo that never reads a ref still pays one `rev-parse --git-dir --git-common-dir`.
- The ref path now costs nothing after that memo is warm, so future orchestrate budgets should count only the first ref read per `Repo`.

## Files touched

- `internal/gitx/budget_test.go`
- `internal/gitx/gitx.go`
- `internal/gitx/refs.go`
- `internal/gitx/refs_test.go`
- `internal/gitx/worktree.go`
- `internal/orchestrate/budget_test.go`

## Run log

- Mode: 
- Checkpoints: task-6, task-7
- Verify: verify passed: lint 9s, test 1m13.4s, tidy 0s; skipped: gv-fix (no matching files), markdown (no matching files), mod (no matching files), actionlint (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
