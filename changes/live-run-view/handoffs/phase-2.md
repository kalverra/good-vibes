# Phase 2 handoff: Record and show each check

## Done

- Added `gate.Running` and `gate.Options.Progress`. The gate reports a skipped check once before any check starts, then
  reports `running` when a check starts and its final result when it ends. A check the gate cancels before it starts is
  reported once as failed with output `canceled`. Tests cover serial and parallel order, skipped checks, cancel, and a
  parallel run under `-race`.
- Added `CheckState`, the `CheckQueued`/`running`/`passed`/`failed`/`skipped` constants, `Cursor.Checks`, and
  `GateState.Checks`. `CheckLine` renders the one compact line (`lint ✓ 2s · test ● 12s · build ○`), with a running row
  counting up from `StartedAt`.
- `lane.verifyCommands` now takes an `into *[]CheckState` target. Task, phase, and integration verifies pass the lane
  cursor's rows; the final gate passes `Run.Gate.Checks`. Each verify seeds every configured check `queued` and emits an
  `EventCheck`, then updates one row per progress report and saves. A failed row keeps its log name and the last 20 lines
  of output. Every update holds `r.mu` across the row write, the lane copy, and the encode.
- Added `EventCheck` with a copied row slice. A lane event carries its lane number; the sequential lane and the final
  gate carry lane 0.
- Mapped rows through `runview`: `View.Checks`, `Lane.Checks`, and `FinalGate.Checks`, with each log turned into an
  absolute path in the run folder, a running row's elapsed time filled from the view clock, and a running row read on a
  non-running run reported as `canceled`. `LoadAt` pins the clock for tests.
- Bumped the feed to version 6 and added `Check` to the run, every lane, and the final gate, with `duration_seconds`, a
  failed check's `tail`, and the absolute `log`. `feed.js` knows version 6. Updated the feed golden and its fixture
  runs, including a canceled row.
- Watch now draws the check line in place of the verify word, then each failed check's name, log path, and up to eight
  lines of output. Running lanes and the final gate block get their own check line and failure tails. The line is red
  when a check failed, yellow while one runs, and green otherwise. A render golden covers checks, a lane, and the final
  gate.
- The dashboard folds `EventCheck` into the sequential rows and a per-lane map, puts the check line in the verify chip,
  adds a line under each lane row, and prints `verify: <check line>` in the plain log when a verify ends. Covered by the
  dashboard render test.
- Docs: `docs/concepts/orchestrated-runs.md` (recording checks, the verify gate, the watch section, and the JSON shape),
  `docs/guides/herdr.md` (the wall's check line and failure tail), and `docs/reference/commands.md` (the check fields
  and `canceled`).

## Deviations

- **The save happens under the run lock.** The approach said the progress callback updates the row, releases the lock,
  then saves. The code holds `r.mu` across the row update, the lane copy, and the encode, which is what the risk section
  required; releasing first would let a parallel lane's encode overwrite the row. Updated the approach sentence to match.
- **`runview.LoadAt` is new.** The design gave the view "its clock" without naming the seam. `Load` calls `LoadAt` with
  `time.Now()`, and tests pass a fixed clock.
- **A seeded verify emits an `EventCheck`.** The design described only the progress reports. Seeding also saves and
  emits once, so a dashboard that attaches mid-verify sees the queued rows instead of waiting for the first check to
  start.
- **Cancelled rows have no glyph.** `CheckLine` keeps the five documented glyphs; a `canceled` row drawn by watch shows
  the queued `○` rather than counting up or naming the word. The feed and the panel still carry `canceled`. The watch
  paragraph in `docs/concepts/orchestrated-runs.md` now says exactly that instead of promising the word in the line.
- **Plain log falls back when there are no rows.** A verify with no configured checks prints `verify passed` or
  `verify failed` as before, so a run that never had checks does not get an empty `verify:` line.

## Open issues

- The dashboard's sequential check line is fed only by `EventCheck`. A dashboard opened after a verify has finished —
  for example on resume — leaves the chip without a line until the next verify starts, while watch and the panel show
  the saved rows. Lanes already fall back to the loaded view; the sequential chip could do the same if that gap matters.
- The feed is version 6, so an installed panel refuses it until `good-vibes herdr setup` runs again. The panel ignores
  the new `checks` fields until Phase 3 draws them.
- A held watch pane started by the previous binary keeps the old frame format until its tab is reopened, the same
  `--hold` caveat Phase 1 recorded.
- The watch line can exceed the pane width when a run has many checks; `fit` truncates it, so later checks fall off the
  right edge rather than wrapping. The panel pills in Phase 3 do not have this limit.

## Next-phase notes

- Consume the rows from the feed, one `checks` array on the run, each lane, and the final gate. `state` can be `queued`,
  `running`, `passed`, `failed`, `skipped`, or `canceled`; `log` is already absolute, and `tail` holds up to 20 lines for
  a failed check. A failed pill can open `log` directly in the Document view.
- Keep using `orchestrate.CheckLine` for any Go view. The panel draws the same states itself from the feed.
- `EventCheck` uses lane 0 for both the sequential cursor and the final gate, and the lane number for a group lane. The
  final gate's rows live on `Run.Gate.Checks`, not on the cursor, so a view that wants the gate's line reads the gate.
- The remaining Phase 1 note still holds: `docs/guides/herdr.md` says the panel opens its own `gv <slug>` space beside
  the wall. Phase 3 replaces that paragraph when `syncSpaces` claims `run.wall.space`.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/guides/herdr.md`
- `docs/reference/commands.md`
- `internal/feed/feed.go`
- `internal/feed/feed_test.go`
- `internal/feed/testdata/document.golden.json`
- `internal/feed/testdata/project/good-vibes-runs/20261102-090000-stopped-change/state.json`
- `internal/feed/testdata/project/good-vibes-runs/20261102-100000-running-change/state.json`
- `internal/feed/testdata/project/good-vibes-runs/20261102-110000-done-change/state.json`
- `internal/gate/gate.go`
- `internal/gate/gate_test.go`
- `internal/herdr/mod/feed.js`
- `internal/orchestrate/checks_internal_test.go`
- `internal/orchestrate/checks_test.go`
- `internal/orchestrate/event.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/progress.go`
- `internal/orchestrate/state.go`
- `internal/runview/runview.go`
- `internal/runview/runview_test.go`
- `internal/tui/dashboard.go`
- `internal/tui/dashboard_events.go`
- `internal/tui/dashboard_render.go`
- `internal/tui/tui_test.go`
- `internal/watch/render.go`
- `internal/watch/render_test.go`
- `internal/watch/testdata/frame.golden.txt`

## Run log

- Mode: 
- Checkpoints: task-4, task-5, task-6
- Verify: verify passed: docs 200ms; skipped: lint (no matching files), test (no matching files)
- Rounds used: 1 of 2; verify failures: 0
