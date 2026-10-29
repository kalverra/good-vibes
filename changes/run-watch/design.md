# Design: Watch a run in the terminal

## Context

`orchestrate.Store` owns `.good-vibes/runs/<id>/state.json`. Every turn also leaves a transcript, and reviewers
leave verdict files. The state is written atomically. `Run` has the position, status, stop reason, pending role,
checkpoints, and nits, but not the last verify result; that lives only in memory during the run and in the phase
handoff after it.

`good-vibes status <slug>` is a one-shot view. Herdr's sidebar is live but only inside Herdr, and only shows the
position.

## Approach

### Data

Three small additions expose what the watcher needs without duplicating logic:

- `Run.Verify` records `passed` or `failed: <reason>` after each verify. The next state save persists it.
- `Store.List()` returns every run, oldest first, so `watch` can find the only unfinished run when no slug is
  given.
- `orchestrate.ParseVerdict` exports the existing reviewer parser, so the watcher reads verdicts the same way
  the loop does.

### `internal/watch`

```go
type Snapshot struct { /* change, run, position, verify, log tail, review, nits */ }
func Load(cfg config.Config, projectDir, slug, runID string, lines int) (*Snapshot, error)
func Render(s *Snapshot, width int, color bool) string
```

`Load` reads one run by id. It reads the design from the run worktree and falls back to the main tree when the
worktree is gone. It takes the newest `.log` by modification time and keeps the last `lines` lines. It takes the
newest review or handoff verdict, parses it, and counts blockers and nits. A missing log, review, or design is not
an error; a missing run is.

`Render` is pure: a snapshot in, a frame out. It truncates to `width` and uses ANSI only when `color` is true.
The frame has a header, the run identity, the position, verify and checkpoints, the stop or blocked reason, the
log tail, the latest review, and nits.

### CLI

`good-vibes watch [slug] [--once] [--interval 1s] [--lines 12] [--width 100]`:

- With a slug, watch the newest run for that change. Without one, watch the only unfinished run; if there are
  several, print their ids and slugs and fail with a clear message.
- On a terminal, hide the cursor, clear and redraw every interval, and restore the cursor on exit, including
  Ctrl-C.
- A non-terminal output, or `--once`, prints one color-free frame and exits. That is what tests use.
- A done run renders and exits. A stopped run keeps refreshing, so a resume from another terminal appears.
- No keys, no start, stop, or resume. `q` is not a quit key; Ctrl-C is. This is a dashboard, not a controller.

## Risks

- Polling cost: a run with a huge log is read whole every tick. The watcher reads only files in the run folder and
  keeps the tail; logs are small. If it grows, read only the last bytes.
- A file can change while it is read. `state.json` is atomic; a log tail can be one line short for one frame.
- A fixed default width of 100 can wrap on a narrow terminal. `--width` is the escape hatch; the frame never
  assumes a size.
- `Run.Verify` is only as fresh as the last state save. The watcher labels it as the last recorded verify, not a
  live one.
- A newer run for the same slug starts while watching. The watcher stays on the run it opened; restart it to
  follow the new one.

## TODO

### Phase 1: Snapshot

- [x] Add `Run.Verify`, `Store.List`, and an exported `ParseVerdict`
- [x] Add `internal/watch` with `Snapshot`, `Load`, and tests for a running, stopped, and done run
- [x] Docs: none (the command arrives in phase 2)

### Phase 2: Render and command

- [x] Add `Render` with truncation, colors, log tail, review, and stop reason
- [x] Add `good-vibes watch` with slug lookup, `--once`, interval, lines, width, and Ctrl-C cleanup
- [x] Test rendering, the no-slug cases, and a `--once` command run
- [x] Docs: update docs/reference/commands.md, docs/concepts/orchestrated-runs.md, README.md, and llms.txt
