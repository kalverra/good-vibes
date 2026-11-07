# Phase 2 handoff

## Done

- `internal/runview.Review` now carries `Intent`, `Good`, and the unified `Issues` count. `parseReview` copies them
  straight from `orchestrate.Verdict`, so every view reads one shape.
- `internal/feed` bumped `Version` to `5`. `feed.Review` exposes `intent`, `good`, and `issues` and always serializes
  `good` as a list, never `null`. The fixture and `document.golden.json` match the new contract.
- Herdr mod updated for version 5: `panel.js`, `board.js`, and `feed.js` read `review.issues`, and the panel/board
  pills read `review <verdict> · N issue(s)`. The full verdict still opens in the review document pane.
- `internal/watch/render.go` dropped `renderNits` and the `run.Nits` section. A verdict now prints the reviewer's
  `intent`, each `good` bullet, and `N issue(s)`.
- The TUI dashboard uses one issue count everywhere: agent cards show `N Issues`, the Gate Consensus card shows
  `approved N · issues N`, and the inspector header shows `issues N · reviewed N · N approved`. The verdict history
  renders each review's `Intent`, `Good` bullets, and `Bad` items.
- Removed the deprecated two-tier fields now that every reader is migrated: `Verdict.Blockers`/`Nits` and
  `Event.Blockers`/`Nits` are gone. `Event` carries `Intent`, `Good`, and `IssueItems` for the TUI.
- Docs describe the current system: `docs/concepts/orchestrated-runs.md` gained a "Review verdicts" section and
  updated the review, handoff, final-gate, summary, watch, and TUI prose; `docs/reference/config.md` describes the
  `Intent` / `Good` / `Bad` format and unified issue handling; `docs/reference/commands.md` shows feed version 5 and
  the new review keys; `docs/concepts/change-lifecycle.md` says open issues instead of open nits.
- Tests updated in `internal/runview`, `internal/feed`, `internal/watch`, `internal/tui`, and the affected orchestrate
  tests. `go test ./...` passes and `good-vibes docs lint` reports `ok`.

## Deviations

- The design's Approach still described the deprecated `Verdict`/`Event` blocker and nit fields. They are removed in
  this phase, so the Approach section was updated. `Cursor.Nits` and the legacy `blockers` unmarshal shims on
  `GateState` and `GateVerdict` stay on purpose: they only let older `state.json` files load, and no view reads them.
- Herdr's panel and board show the verdict and unified count, not inline `Intent` / `Good` prose. That matches the
  existing Herdr pattern: a pill opens the review document for the full verdict. The TUI inspector and `watch`, where
  verdicts are inspected inline, do render `Intent`, `Good`, and `Bad`.
- Docs beyond the two named files were touched to remove stale blocker/nit wording that the schema change made wrong:
  `docs/concepts/change-lifecycle.md` and `docs/reference/commands.md`.
- `go` and `golangci-lint` are not on `PATH` in this environment. Tests ran with the mise-installed Go 1.27.3; the
  binary still runs the full lint pass.

## Open issues

- None known. The full Go test suite and docs lint pass. The feed version bump means an installed Herdr mod refuses an
  old feed until `herdr setup` or `implement` refreshes it, as the design expects.
- No follow-up work is needed before close. Legacy verdict files with `blocker:` / `nit:` labels still parse into
  issues, and that fallback is covered by `review_test.go` and the feed fixture test.

## Next-phase notes

- Every phase is complete, so the change is ready for the close flow. The closeout should point at the new review
  verdict format, the single `Issues` count across views, and feed version `5` as the user-visible changes.
- If an old Herdr install shows a feed version error after this lands, the fix is `good-vibes herdr setup` or an
  `implement` run with `herdr.app = "on"`; the code needs no fallback.

## Files touched

- `docs/concepts/change-lifecycle.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/feed/feed.go`
- `internal/feed/feed_test.go`
- `internal/feed/testdata/document.golden.json`
- `internal/herdr/mod/board.js`
- `internal/herdr/mod/feed.js`
- `internal/herdr/mod/panel.js`
- `internal/orchestrate/event.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/review.go`
- `internal/runview/review.go`
- `internal/runview/runview_test.go`
- `internal/runview/testdata/project/.good-vibes/runs/20261104-120000-parallel-change/handoff-p3-r1-1.md`
- `internal/runview/testdata/project/.good-vibes/runs/20261104-120000-parallel-change/review-p2-t3-r1.md`
- `internal/tui/dashboard.go`
- `internal/tui/dashboard_events.go`
- `internal/tui/dashboard_render.go`
- `internal/tui/tui_test.go`
- `internal/watch/render.go`
- `internal/watch/render_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: docs 0s; skipped: lint (no matching files), test (no matching files)
- Rounds used: 1 of 2; verify failures: 0
