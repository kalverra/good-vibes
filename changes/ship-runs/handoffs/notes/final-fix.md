# Final fix: recipe merge and sync refs

## Issues fixed

- **Merge wrote a commit when it could not fast-forward.** Added `gitx.Repo.FastForward`, which checks `HEAD` is
  an ancestor of the run branch and runs `merge --ff-only`. The recipe's merge step now uses it, so a base that moves
  after the resync (or during signing) blocks to the landing screen instead of writing a merge commit. Without a
  terminal, the step prints the problem and the finishing command.
- **Merge landed on whatever branch was checked out.** The recipe's merge step now compares
  `CurrentBranch()` with `Run.BaseBranch` before touching the tree and returns a `tui.LandProblem` on a mismatch.
  The pre-check still checks only that the base branch exists, because the checkout can change during the run.
- **A second sync overwrote the first resolution's ref.** `saveSyncCheckpoint` now suffixes the hidden ref with the
  target's short commit, matching `writeRebasedCheckpoints`, so each sync checkpoint stays inspectable.

The manual `commit --merge` path and the `ask` screen still allow a person to request a merge commit. Only the
unattended recipe promises and enforces the fast-forward.

## Tests added

- `TestFastForwardMovesAndRefusesDivergedHistory` covers the clean move, the diverged refusal, and an empty branch.
- `TestShipMergeRefusesMergeCommitWhenBaseMoved` starts from a base that moved after the last sync and asserts `main`
  stays put with the finishing command printed.
- `TestShipMergeRefusesAnotherBaseBranch` leaves the main checkout on `sidework` and asserts the merge blocks without
  moving `main`.
- `TestResyncConflictKeepsEarlierSyncRef` resolves a gate conflict, then a resync conflict, and asserts both
  `sync-<tip>` refs exist.

## Checks

- `go test -race ./...`: ok
- `go run ./cmd/good-vibes docs generate --check`: ok
- `go run ./cmd/good-vibes docs names`: ok
- `go run ./cmd/good-vibes docs fences`: ok
- `golangci-lint run ./internal/cli/... ./internal/gitx/... ./internal/orchestrate/...`: 0 issues

## Commit

Make the ship merge fast-forward only

The recipe promised linear history, but its merge step could write a merge commit or land the run on whatever branch
was checked out, and a second sync overwrote the earlier resolution's ref. This keeps the promise, blocks an
unattended landing on the wrong branch, and leaves every sync resolution inspectable.
