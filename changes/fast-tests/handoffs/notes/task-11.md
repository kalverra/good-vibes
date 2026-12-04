# Task 11: Merge cli whole-flow tests and record the suite numbers

## Done

- Merged four cli whole-flow tests into two runs, each keeping every former test name as a subtest:
  - `TestPRReplayPublishesCheckpoints` ← `TestPRReplaysCheckpointsBeforePublishing` (moved from `land_test.go`) and
    `TestPRSinglePublishReplayCleanupAndRevisionAwareBody`. One two-checkpoint project now runs the dry-run and one real
    `pr`, then asserts the replay ordering, remote branch, worktree cleanup, dry-run side effects, and the
    revision-aware body.
  - `TestPRPublishesDoneRun` ← `TestPRLiveADRLinkAfterClose` and `TestPRWarnsWhenSquashDropsTheRecord`. One `pr` on a
    done run whose branch is already merged now asserts both the live ADR links and the single squash warning.
- Kept every whole-run implement test separate. Each differs in a config value, an injected failure, or a resume point,
  which the design's merge rule excludes.
- Recorded the before-and-after numbers below.

### Suite measurements on this machine

Task 11 (cli only):

| Measurement | Before this task | After this task |
| --- | --- | --- |
| `go test -count=1 ./internal/cli/` wall | 9.32 s | 8.77 s |
| `internal/cli` git processes (counting shim) | 3,398 | 3,317 |

Whole change (baseline from the design vs the current tree):

| Measurement | Baseline | Current |
| --- | --- | --- |
| `go test -count=1 ./...` wall | 100 s | 48.67 s |
| `go test -short -count=1 ./...` wall | 11 s (prototype) | 13.0 s |
| `internal/orchestrate` git processes | 27,519 | 20,911 |
| `internal/orchestrate` package time | 45.4 s before phase 5 | 36.9–40.7 s after task 10 |

Raw `assert`/`require` calls across `publish_test.go` and `land_test.go` stay at 173. The replay merge adds a commit-count
and a checkpoint-content check to cover the union fixture, so the moved assertions plus the new ones match the deleted
tests exactly.

## Deviations

- The design listed `TestImplement*` as a merge candidate family. None qualified under its own rule: the six whole-run
  implement tests each change a config value (`pair`, risk overlay, ship mode, `max_rounds`), inject a failing adapter,
  or resume at a different point, so each is its own run.
- The replay merge uses the two-checkpoint fixture rather than the single-checkpoint one, because the two-checkpoint
  project already carried the union of both former setups. The dry-run happens once in the parent so both subtests can
  assert its state without racing the publish.

## Open issues

- `TestPRPublishesDoneRun` now always runs `pr` after merging the branch into `main`. The squash warning is emitted before
  the plan, so it does not depend on the branch state, but a future change that skips already-merged branches would break
  both subtests together.
- The cli whole-run set is now 15 tests (down from 17). Remaining pairs such as `TestPRCurrentUses...` /
  `TestPRCurrentRefuses...` still drive different commands or branch states, so they stay separate.

## Next-phase notes

- The full suite now runs in 48.67 s against the 100 s baseline, well past the proposal's one-third target. The closeout
  should quote the table above.
- If another cli whole-run test is added, keep it in `internal/cli` and mark it with `testkit.WholeRun` so the
  `test-runs` guard and check still cover it.

## Commit

test(cli): merge duplicate whole-run PR flows

The cli package spent a full setup and publish on each of four tests that shared one PR flow. One run per flow now drives
the same assertions, cutting git process starts and wall time without narrowing coverage.
