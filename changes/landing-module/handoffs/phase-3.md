# Phase 3: Phase 3: Test the recipe on fakes

## Done

### Task 6: Add `fakeRepo`, `fakeScreen`, and `fakeForge` in ship tests and the recipe, outcome, and `Land` scenarios from Verification; add the `GitRepo` real-git tests for backup, stash, fast-forward refusal, conflict abort, and prune.

- Filled the remaining fake-backed recipe scenarios: a diverged base and a main checkout on the wrong branch both open
  the screen at the merge step and never write a merge commit.
- Added the manual `Land` scenario where a stale change copy opens the screen, the person accepts overwrite, and the
  merge lands without stashing.
- Added `GitRepo` real-git tests for backing up and restoring a tracked file, stashing and unstashing an overlapping
  edit, fast-forwarding an ahead branch, refusing a diverged base, aborting a conflicted merge cleanly, and pruning an
  auto-closed change folder.
- Added a hermetic `TestMain` to `internal/ship` so the real-git tests share gitx's fixed identity and ignored global
  config.

### Task 7: Cut `land_test.go` to cli wiring (implement with the `App.Land` hook, `commit --merge` with and without a screen, `pr` replay, auto-closed landing output); delete `ShipScreenForTest` and `ShipWithPublishForTest`; list in the handoff which test replaces each deleted one.

- Cut `internal/cli/land_test.go` from 1,587 to 385 lines. It now covers only cli wiring: implement through `App.Land`
  and its report, `commit --merge` with and without a screen (including `--sign`), `pr` replay before publishing, and
  the auto-closed landing output.
- Deleted `ShipScreenForTest` and `ShipWithPublishForTest` from `export_test.go`; `ShipForTest` is the only ship helper
  left.
- Added the ship fake cases the deleted cli tests needed: ask with no screen, a forge error, a failed stash pop,
  conflict keep, conflict switch, sign/grouping callbacks, and a no-screen manual merge.
- Extended `TestShipMergesThenPushesAndSavesState` with checkpoints, a seeded summary, and the "configured mode keeps
  the screen closed" assertion.
- Moved `shipTestConfig` to `ship_resync_test.go` and moved the base-branch refusal test to `publish_test.go`.

## Deviations

### Task 7

- The task named four cli wiring cases. I kept a `--sign --merge` subtest under "commit --merge with a screen" because
  it was the only test of the `commit --sign` flag and the signed state the screen reports.
- I moved `TestPublishCurrentBranchRefusesTheBaseBranch` to `publish_test.go` as
  `TestPRCurrentRefusesTheBaseBranch` instead of deleting it. It tests `publishCurrentBranch`, which is not landing
  wiring, and had no other test.
- Added seven ship tests to cover deleted cases task 6 had missed: ask with no screen, a forge error, a failed stash
  pop, conflict keep, conflict switch, the sign/grouping callbacks, and a no-screen manual merge.
- Extended `TestShipMergesThenPushesAndSavesState` rather than keeping a separate ship summary test.

## Open issues

### Task 6

- Phase 3 still has to delete the old cli land tests and the `ShipScreenForTest` and `ShipWithPublishForTest` helpers.
- The cli wiring cases from Verification (implement through `App.Land`, `commit --merge` with and without a terminal,
  `pr` replay, and the auto-closed run report) are not covered yet.

### Task 7

- `cliForge` has no direct test now that `ShipWithPublishForTest` is gone. `publish_test` covers the publish functions
  it calls and `ship`'s fake covers the `Forge` port, but its label functions and screen PR actions are untested.
- `printRecipeCommands` has no test now. `ship` tests assert `Outcome.Next`; nothing asserts the cli prints the
  `sign:`/`merge:`/`pr:` commands for it.
- Checkout-mode stale overwrite and no-screen dirty-tree refusal share the merge path, but only merge is asserted.
- The auto-closed, stale-change, keep combination is no longer one test.

## Next-phase notes

### Task 6

- Map each deleted cli land test to its replacement here or in the adapter tests before removing it. The real-git file
  covers the `GitRepo` adapter; the fake scenarios cover the recipe and manual landing.
- The fake repo records call order in `calls`, so a test can keep asserting that stash, backup, merge, and pop stay in
  their safe order.

### Task 7

- Phase 3 is complete. Before closing, decide whether the `cliForge` adapter and `Outcome.Next` rendering need new cli
  tests.
- The ship fake gained `fakeRepo.unstashErr` and `fakeForge.runPRErr`; `fakeRepo.Replay` now reports `opts.Per` and one
  commit for squash.
- `sshSigningKey` and `assertSignedHistory` stay in `land_test.go` for the signed commit subtest.

## Files touched

- `internal/cli/export_test.go`
- `internal/cli/land_test.go`
- `internal/cli/publish_test.go`
- `internal/cli/ship_resync_test.go`
- `internal/ship/gitrepo_test.go`
- `internal/ship/ship_test.go`
- `internal/ship/testmain_test.go`

## Run log

- Mode: 
- Checkpoints: task-6, task-7
- Verify: verify passed: lint 4.3s, test 26s, tidy 100ms; skipped: markdown (no matching files), mod (no matching files), actionlint (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
