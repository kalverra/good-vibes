# Task 5: Save and show the conflict forecast

## Done

- Every checkpoint now saves `Run.Forecast{BaseTip, Conflicts, At}` by comparing the checkpoint tree with the base branch's local tip through `MergeTrees` in name-only mode. A tip the run base already contains skips the merge and saves a clean forecast.
- `status` and `watch` print `forecast: ⚠ conflicts with main in 2 files: a.go, b.go`; the feed carries `run.forecast` with a `summary`; the Herdr run card draws the same line in the warning tone.
- A base sync clears the saved forecast because the merge it ran resolved the warning.
- Added the Conflict forecast term to `GLOSSARY.md` and updated `docs/guides/herdr.md` and `docs/reference/run-state.md`.
- Tests cover a moved base that conflicts, a clean base, the view text, feed wire shape, panel card, and status/output.

## Deviations

- A checkpoint whose base tip is the run base or one of its ancestors records `BaseTip` with no conflicts without calling `MergeTrees`. It is the same clean result for one ancestor check instead of a tree write.
- The sync stages clear `Run.Forecast` after moving `base` instead of running a fresh forecast. The views only show conflicts, so a nil forecast means the same thing and avoids a warning computed from the old base.

## Open issues

- The forecast reads only the local base ref, so a `pr` recipe whose remote has moved can miss remote-only changes until the final gate fetches. This follows the design but matters to the ship-time resync.
- Parallel lanes share one run-level forecast, so the saved value reflects whichever lane checkpoint saved last. It is still a useful early warning, but it is not per lane.

## Next-phase notes

- `Run.Forecast` and the feed's `run.forecast` are ready for the ship report and `summary.md`; `runview.Forecast.Summary()` holds the shared wording.
- Any ship-time resync that moves `base` should clear or refresh `Run.Forecast` the way `syncBase` and `finishSync` do now.
- The forecast tests use `fakeHarness.onWorker` to advance the base branch after the first turn; reuse that pattern for an end-to-end ship test.

## Commit

Warn when a checkpoint conflicts with the base

The run now saves a conflict forecast after each checkpoint so status, watch, the feed, and the panel can warn before the final gate. Views read the saved value and never run git.
