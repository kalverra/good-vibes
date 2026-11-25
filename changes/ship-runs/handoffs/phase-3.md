# Phase 3: Phase 3: Conflict forecast

## Done

### Task 5: Save `Run.Forecast` after each checkpoint with a name-only `MergeTrees` and show it in `status`, `watch`, the feed, and the Herdr panel's run card in the warning tone. Add **Conflict forecast** to `GLOSSARY.md` and update `docs/guides/herdr.md` and `docs/reference/run-state.md`.

- Every checkpoint now saves `Run.Forecast{BaseTip, Conflicts, At}` by comparing the checkpoint tree with the base branch's local tip through `MergeTrees` in name-only mode. A tip the run base already contains skips the merge and saves a clean forecast.
- `status` and `watch` print `forecast: ⚠ conflicts with main in 2 files: a.go, b.go`; the feed carries `run.forecast` with a `summary`; the Herdr run card draws the same line in the warning tone.
- A base sync clears the saved forecast because the merge it ran resolved the warning.
- Added the Conflict forecast term to `GLOSSARY.md` and updated `docs/guides/herdr.md` and `docs/reference/run-state.md`.
- Tests cover a moved base that conflicts, a clean base, the view text, feed wire shape, panel card, and status/output.

## Deviations

### Task 5

- A checkpoint whose base tip is the run base or one of its ancestors records `BaseTip` with no conflicts without calling `MergeTrees`. It is the same clean result for one ancestor check instead of a tree write.
- The sync stages clear `Run.Forecast` after moving `base` instead of running a fresh forecast. The views only show conflicts, so a nil forecast means the same thing and avoids a warning computed from the old base.

## Open issues

### Task 5

- The forecast reads only the local base ref, so a `pr` recipe whose remote has moved can miss remote-only changes until the final gate fetches. This follows the design but matters to the ship-time resync.
- Parallel lanes share one run-level forecast, so the saved value reflects whichever lane checkpoint saved last. It is still a useful early warning, but it is not per lane.

## Next-phase notes

### Task 5

- `Run.Forecast` and the feed's `run.forecast` are ready for the ship report and `summary.md`; `runview.Forecast.Summary()` holds the shared wording.
- Any ship-time resync that moves `base` should clear or refresh `Run.Forecast` the way `syncBase` and `finishSync` do now.
- The forecast tests use `fakeHarness.onWorker` to advance the base branch after the first turn; reuse that pattern for an end-to-end ship test.

## Files touched

- `GLOSSARY.md`
- `docs/guides/herdr.md`
- `docs/reference/run-state.md`
- `internal/cli/change_cmds.go`
- `internal/cli/cli_test.go`
- `internal/feed/feed.go`
- `internal/feed/feed_test.go`
- `internal/feed/testdata/document.golden.json`
- `internal/feed/testdata/project/good-vibes-runs/20261102-100000-running-change/state.json`
- `internal/herdr/mod/panel.js`
- `internal/herdr/mod_panel_test.go`
- `internal/orchestrate/autoclose.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/forecast.go`
- `internal/orchestrate/forecast_test.go`
- `internal/orchestrate/group.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/sync.go`
- `internal/runview/runview.go`
- `internal/runview/runview_test.go`
- `internal/runview/testdata/project/.good-vibes/runs/20261104-120000-parallel-change/state.json`
- `internal/watch/render.go`
- `internal/watch/render_test.go`

## Run log

- Mode: 
- Checkpoints: task-5
- Verify: verify passed: lint 8s, test 1m15.1s, mod 1m7.4s, docs 1.4s
- Rounds used: 1 of 2; verify failures: 0
