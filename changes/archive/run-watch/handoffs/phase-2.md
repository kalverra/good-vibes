# Phase 2: Render and command

## Done

- Added `watch.Render`: a pure frame from a snapshot. It fits every line to the width, colors status and verify
  only when asked, and shows the position, verify, checkpoints, stop or blocked reason, latest review, nits, and
  the log tail.
- Added `good-vibes watch [slug]`:
  - A slug follows its newest run. No slug follows the only unfinished run and lists the others when several
    are active.
  - On a terminal it hides the cursor, clears and redraws every `--interval`, and restores the cursor on exit,
    including Ctrl-C.
  - A pipe or `--once` prints one plain frame.
  - A done run renders and exits; a stopped run keeps refreshing so a resume from another terminal appears.
  - `--lines` and `--width` bound the frame. No keys, no control actions.
- Added a fallback to `changes/archive/` when the run's worktree and active change are gone, so a finished run
  still shows its phase and task.
- Tests cover the running, stopped, done, broken-review, empty, and truncated frames, the no-slug cases, a
  missing run, the done run, flag validation, and a real `--once` command run.
- Documented the command in the command reference, the orchestrated-runs concept, the Herdr guide, and the
  README. Regenerated `docs/llms.txt`.

## Deviations

- The footer "Ctrl-C to quit" is added by the command, not `Render`. A one-shot frame has no footer.
- The status line includes the state save time. It is a freshness signal, not a live clock.
- The archived-change fallback was not in the design. Without it, a done run whose change was archived lost its
  phase and task text.

## Open issues

- The frame is fixed-width and clears the main screen, not the alternate screen. A very short terminal can
  scroll; `--width` and a taller window are the workarounds.
- There is no key handling. Ctrl-C is the only quit.
- Watching a slug follows the newest run at startup. A newer run for the same slug needs a restart.

## Files touched

- `internal/watch/render.go`
- `internal/watch/render_test.go`
- `internal/watch/watch.go`
- `internal/watch/watch_test.go`
- `internal/cli/watch.go`
- `internal/cli/cli.go`
- `internal/cli/cli_test.go`
- `docs/reference/commands.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/guides/herdr.md`
- `docs/llms.txt`
- `README.md`
- `changes/run-watch/design.md`

## Next-phase notes

- The command is the only caller of `watch.Render`; a future full-screen UI can reuse the snapshot and replace the
  renderer without touching the data path.
- A lock file and `--run <id>` resume remain the next reliability pieces.
