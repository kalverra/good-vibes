## Done

- `runview` now resolves a live lane hold beside the blocker: `View.Hold`, `View.Holding`, and `Blocker.Hold` carry the saved kind, bounds, and retry budget.
- Heading and recovery wording live in `internal/runview/hold.go` and cover `blocked`/`question`, `pre-check`, and `retry`. A hold past `Until` is no longer live and falls back to stopped wording.
- `status`, `watch`, the dashboard, and the end-of-run report render the hold heading, suppress Resume while the lane waits, and offer Resume once the hold expires. The feed carries `hold` on run and lane blockers. `docs/reference/run-state.md` documents the wording, resolution, and feed field.
- Added runview, feed, watch, CLI, dashboard, and report tests, plus a live hold in the feed fixture and its golden.

## Deviations

- Added `View.Hold` in addition to the design's `Blocker.Hold` and `View.Holding`. A retry saves no blocker, so a heading needs the hold itself, not just the blocker.
- The design's retry heading says `<role> hit <pattern>`. The saved hold has no pattern, so the heading reads `transient failure · retry 2/3 at 16:21`, as the task 5 open issue anticipated.
- The design's pre-check heading names the check. The name is read from the blocker's readiness report (`pre-checks failed:\n  <name>: ...`) and falls back to `pre-check failed` when the report has no parseable name.

## Open issues

- The feed exposes `hold` only on blockers, as the design says. A retry hold has no blocker, so the feed and the Phase 4 panel cannot see retry waits until another field carries them.
- `printRunReport` still fills `Report.Recovery` only for a stopped run. The report's hold fields are implemented and tested, but a live hold is normally not a report state.
- `View.Holding` describes only live holds. An expired hold is reported by `View.HoldExpired` and by the saved `Blocker.Hold`, so a reader must check both.

## Next-phase notes

- Use `Blocker.Hold` in the panel feed: `kind`, `since`, and `until` are RFC 3339 strings on the wire. Word the same three headings as `runview` and hide Resume while the hold is live.
- `runview.View.HoldHeading` and `View.HoldAction` hold the canonical wording. If the panel duplicates it in JS, keep the exact phrases `needs you · waiting`, `rechecking, gives up at`, and `transient failure · retry`.
- The feed fixture `running-change` lane 1 now saves a `blocked` hold with a 2099 deadline so the hold stays live when tests run. Do not shorten that deadline without updating the golden.
- Run-state prose lives in `internal/orchestrate/doc.go`; regenerate with `good-vibes docs generate run-state`, then run `rumdl check` because the generator preserves the source line breaks.

## Commit

feat(runview): Show holds in every view

Views now word a live hold beside the blocker and tell a person what to do, while an expired hold still reads as a stop and offers resume. The feed carries the saved hold on run and lane blockers so the panel can render the same wait.
