# Phase 2 handoff: Name review the same everywhere

## Done

- `orchestrate.CadenceLabel` returns `final review` for change cadence and keeps `review per phase` and
  `review per task`. `orchestrate.ReviewLabel` returns `no review` for a change-cadence phase with no reviewer and no
  final gate fallback. No surface has its own string table; the feed, `--print`, `status`, the watch view, the herdr
  chip, and the start screen all print these labels.
- `internal/feed/testdata/document.golden.json` now carries `final review` and `no review`. The expectations in
  `internal/cli/implement_test.go`, `internal/tui/tui_test.go`, `internal/feed/feed_test.go`, and
  `internal/watch/render_test.go` match.
- Comments in `internal/feed/feed.go` and `internal/herdr/mod/panel.js` quote the new labels.
- Docs: `docs/concepts/orchestrated-runs.md`, `docs/reference/commands.md`, and `docs/guides/herdr.md` use the new
  labels wherever they quote the old ones.
- `rg "review at end|review none"` over the repo finds no source, fixture, or doc outside `changes/` and
  `docs/decisions/`.

## Deviations

- None in the implementation. The design's risk line said `rg` must return only `docs/decisions/`; the change folder
  itself quotes the old labels in the design, proposal, and handoffs. The risk now names `changes/` too. The rule for
  shipped source, fixtures, and docs is unchanged: no old label outside history.

## Open issues

- The start screen render work from the design's sections 3 and 4 has not started: the review plan line, three-line
  phase rows, labeled pills, detail-pane suppression, and effort badges. Phase 3 owns it.
- Phase 3's render tests will use these labels. `final review` must stay the label on a phase row, in a status line,
  and on a chip; the start screen adds its own `build [mid] ·` prefix in front of it.

## Next-phase notes

- Keep the labels sourced from `CadenceLabel` and `ReviewLabel`. Do not reintroduce a surface-local string or a second
  table for the start screen.
- `PlanReview` should reuse the same rule `ReviewLabel` uses: a change-cadence phase is reviewed only when the final
  gate has a reviewer. `NeedsFinalReview` stays where it is.
- `rg "review at end|review none"` is the check before closing. Expected hits are limited to `changes/` and
  `docs/decisions/`; anything else is a leftover.
- `go test ./internal/orchestrate/ ./internal/cli/ ./internal/tui/ ./internal/feed/ ./internal/watch/` and
  `good-vibes docs lint` pass at the end of this phase.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/guides/herdr.md`
- `docs/reference/commands.md`
- `internal/cli/implement.go`
- `internal/cli/implement_test.go`
- `internal/feed/feed.go`
- `internal/feed/feed_test.go`
- `internal/feed/testdata/document.golden.json`
- `internal/herdr/mod/panel.js`
- `internal/orchestrate/roster.go`
- `internal/orchestrate/roster_test.go`
- `internal/tui/tui_test.go`
- `internal/watch/render_test.go`

## Run log

- Mode: 
- Checkpoints: task-4, task-5
- Verify: verify passed: docs 0s; skipped: lint (no matching files), test (no matching files)
- Rounds used: 1 of 2; verify failures: 0
