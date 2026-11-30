# Task 6

## Done

- Filled the remaining fake-backed recipe scenarios: a diverged base and a main checkout on the wrong branch both open
  the screen at the merge step and never write a merge commit.
- Added the manual `Land` scenario where a stale change copy opens the screen, the person accepts overwrite, and the
  merge lands without stashing.
- Added `GitRepo` real-git tests for backing up and restoring a tracked file, stashing and unstashing an overlapping
  edit, fast-forwarding an ahead branch, refusing a diverged base, aborting a conflicted merge cleanly, and pruning an
  auto-closed change folder.
- Added a hermetic `TestMain` to `internal/ship` so the real-git tests share gitx's fixed identity and ignored global
  config.

## Deviations

None.

## Open issues

- Phase 3 still has to delete the old cli land tests and the `ShipScreenForTest` and `ShipWithPublishForTest` helpers.
- The cli wiring cases from Verification (implement through `App.Land`, `commit --merge` with and without a terminal,
  `pr` replay, and the auto-closed run report) are not covered yet.

## Next-phase notes

- Map each deleted cli land test to its replacement here or in the adapter tests before removing it. The real-git file
  covers the `GitRepo` adapter; the fake scenarios cover the recipe and manual landing.
- The fake repo records call order in `calls`, so a test can keep asserting that stash, backup, merge, and pop stay in
  their safe order.

## Commit

Test the ship recipe on fakes and real git

The remaining recipe and manual-landing cases needed fakes, and the GitRepo adapter had no test for its destructive
paths.
