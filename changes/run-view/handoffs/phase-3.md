# Phase 3 handoff

## Done

- Replaced `watch.Load` and `Snapshot` with `watch.LoadTail` and `Render(view, tail, width, color)`. The position, lane,
  and review loaders are gone from `internal/watch`.
- `internal/cli/watch.go` loads a `runview.View` and a `watch.Tail` on each refresh.
- Rewrote the watch tests to render from view fixtures and added `TestWatchStatusAgreementDuringParallelGroup`, which
  asserts `watch --once`, `status`, and `status --json` report the same `2/4` during a parallel group.
- Added `Position.MaxVerifyFails` to the run view and the design, so the watch frame keeps its verify budget without a
  config read.
- Updated the watch paragraphs in `docs/reference/commands.md` and `docs/concepts/orchestrated-runs.md`.

## Deviations

- `watch.Render` reads the run record's branch, verify, checkpoints, nits, and stop reason directly from `view.Run`
  rather than through new view fields. Those are saved run fields, and the design only asked the frame not to recompute
  progress.

## Open issues

- `internal/tui/form.go` still has unrelated uncommitted edits and failing tests, so the full `go test ./...` run is red
  outside this change.
- The 35-phase segment scenario is a direct view test, not a file fixture. The checked-in parallel fixture covers
  loading.

## Files touched

- `internal/watch/watch.go`
- `internal/watch/render.go`
- `internal/watch/watch_test.go`
- `internal/watch/render_test.go`
- `internal/cli/watch.go`
- `internal/cli/cli_test.go`
- `internal/runview/runview.go`
- `changes/run-view/design.md`
- `docs/reference/commands.md`
- `docs/concepts/orchestrated-runs.md`

## Next-phase notes

- All four readers (`status` text, `status --json`, watch, and the panel) now read `runview`.
- `tui-run-view` can import `runview` from `tui` and feed it through `DashboardOptions.LoadView`.
