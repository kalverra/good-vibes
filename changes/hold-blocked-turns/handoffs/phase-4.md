# Phase 4: Phase 4: Show holds in every view

## Done

### Task 6: Resolve the hold in `runview` beside the blocker, carry it into `status`, `watch`, `report`, the dashboard, and the feed's `hold` field, and word each kind as the design's table does. Update `docs/reference/run-state.md` and the feed testdata.

- `runview` now resolves a live lane hold beside the blocker: `View.Hold`, `View.Holding`, and `Blocker.Hold` carry the saved kind, bounds, and retry budget.
- Heading and recovery wording live in `internal/runview/hold.go` and cover `blocked`/`question`, `pre-check`, and `retry`. A hold past `Until` is no longer live and falls back to stopped wording.
- `status`, `watch`, the dashboard, and the end-of-run report render the hold heading, suppress Resume while the lane waits, and offer Resume once the hold expires. The feed carries `hold` on run and lane blockers. `docs/reference/run-state.md` documents the wording, resolution, and feed field.
- Added runview, feed, watch, CLI, dashboard, and report tests, plus a live hold in the feed fixture and its golden.

### Task 7: Show the panel banner during a hold with **Open** and the deadline and no **Resume**, and raise one `notify` per hold. Update `docs/guides/herdr.md`.

- The panel banner words a live hold like `runview`: `Worker needs you · waiting 2m, gives up at 16:40`, a pre-check hold names the failing check, and a retry hold gets the transient-failure wording if a feed ever carries one.
- A live hold keeps **Open**, hides **Resume**, and leaves the run's saved question and remedy in the banner. Once the hold passes its `until`, the same banner falls back to stopped wording and offers **Resume**, because the process that waited is gone.
- The panel raises one `notify` per hold, keyed by run, lane, role, and `since`, so repeated feed polls and redraws do not notify twice.
- `docs/guides/herdr.md` now describes the hold banner, its notification, the no-Resume wait, and the timeout that turns a hold back into a stop.

## Deviations

### Task 6

- Added `View.Hold` in addition to the design's `Blocker.Hold` and `View.Holding`. A retry saves no blocker, so a heading needs the hold itself, not just the blocker.
- The design's retry heading says `<role> hit <pattern>`. The saved hold has no pattern, so the heading reads `transient failure · retry 2/3 at 16:21`, as the task 5 open issue anticipated.
- The design's pre-check heading names the check. The name is read from the blocker's readiness report (`pre-checks failed:\n  <name>: ...`) and falls back to `pre-check failed` when the report has no parseable name.

### Task 7

- The design says the panel shows a banner during a hold. The feed still carries `hold` only on blockers, so a retry hold, which has no blocker, cannot reach the panel. The panel's heading code already handles `retry`; the feed needs a run or lane hold field before it fires.

## Open issues

### Task 6

- The feed exposes `hold` only on blockers, as the design says. A retry hold has no blocker, so the feed and the Phase 4 panel cannot see retry waits until another field carries them.
- `printRunReport` still fills `Report.Recovery` only for a stopped run. The report's hold fields are implemented and tested, but a live hold is normally not a report state.
- `View.Holding` describes only live holds. An expired hold is reported by `View.HoldExpired` and by the saved `Blocker.Hold`, so a reader must check both.

### Task 7

- Retry holds remain invisible in the panel for the same feed reason, matching the Task 6 open issue. Blocked, question, and pre-check holds all arrive on a blocker and render.
- The notification set lives for the panel's lifetime. Holds are few and keys are scoped to their start, so it stays small, but it is not pruned on a feed change.
- An expired saved hold on a `running` run now offers **Resume** from both the banner and the change header. This is the crash-recovery path the design describes; ordinary stopped and failed runs are unchanged.

## Next-phase notes

### Task 6

- Use `Blocker.Hold` in the panel feed: `kind`, `since`, and `until` are RFC 3339 strings on the wire. Word the same three headings as `runview` and hide Resume while the hold is live.
- `runview.View.HoldHeading` and `View.HoldAction` hold the canonical wording. If the panel duplicates it in JS, keep the exact phrases `needs you · waiting`, `rechecking, gives up at`, and `transient failure · retry`.
- The feed fixture `running-change` lane 1 now saves a `blocked` hold with a 2099 deadline so the hold stays live when tests run. Do not shorten that deadline without updating the golden.
- Run-state prose lives in `internal/orchestrate/doc.go`; regenerate with `good-vibes docs generate run-state`, then run `rumdl check` because the generator preserves the source line breaks.

### Task 7

- Panel wording is duplicated in `internal/herdr/mod/panel.js` (`holdHeading`, `holdClock`, `holdWait`, `preCheckName`). Keep it in step with `internal/runview/hold.go`; the exact phrases are `needs you · waiting`, `rechecking, gives up at`, and `transient failure · retry`.
- Expired-hold recovery lives in `actions.js` (`savedHoldExpired`). It resumes only when every saved hold has passed its deadline and none is open-ended.
- Panel tests run through `node` with stubbed Herdr exports. The `hold` scenario exercises a live 2099-style deadline, and `hold-expired` covers Resume; both are in `internal/herdr/mod_panel_test.go`.
- `docs/guides/herdr.md` is at its 500-line guide budget. Compress an existing paragraph before adding a new one, and run `rumdl check` after editing.

## Files touched

- `docs/guides/herdr.md`
- `docs/reference/run-state.md`
- `internal/cli/blocker.go`
- `internal/cli/change_cmds.go`
- `internal/cli/cli_test.go`
- `internal/cli/summary.go`
- `internal/feed/feed.go`
- `internal/feed/feed_test.go`
- `internal/feed/testdata/document.golden.json`
- `internal/feed/testdata/project/good-vibes-runs/20261102-100000-running-change/state.json`
- `internal/herdr/mod/actions.js`
- `internal/herdr/mod/panel.js`
- `internal/herdr/mod_panel_test.go`
- `internal/orchestrate/doc.go`
- `internal/orchestrate/report.go`
- `internal/runview/hold.go`
- `internal/runview/hold_test.go`
- `internal/runview/runview.go`
- `internal/tui/dashboard_render.go`
- `internal/tui/report.go`
- `internal/tui/report_test.go`
- `internal/tui/tui_test.go`
- `internal/watch/render.go`
- `internal/watch/render_test.go`

## Run log

- Mode: 
- Checkpoints: task-6, task-7
- Verify: verify passed: gv-fix reused, lint reused, markdown reused, test reused, mod reused, tidy 0s, docs reused; skipped: test-runs (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 1
