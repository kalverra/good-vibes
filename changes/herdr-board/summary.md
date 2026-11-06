---
slug: herdr-board
run: 20261106-213401-herdr-board
outcome: done
generated: 2026-11-06T22:26:39Z
---

# Run summary: herdr-board

## Outcome

- Status: done
- Branch: herdr-board
- Final verdict: opencode:top approved (blockers: 0, nits: 8)

## Totals

- Tasks: 7 of 7
- Phases: 3
- Checkpoints: 7
- Duration: 47m57s
- Cost: $—
- Input tokens: 0
- Output tokens: 0
- Cache read tokens: 0

## Phases

### Phase 1: The binary decides each task's state

Tasks:

- [x] Save `Cursor.Step` before each harness turn and `verify` during the gate, and clear it at checkpoint, with orchestrate tests for sequential, group, blocked, and resumed runs.
- [x] Add `TaskState`, the new `Task` fields, `Phase.Activity`, and the final gate state to `runview`, following the rules above, with fixture tests for each case in Verification.
- [x] Bump the feed to version 4 with `tasks`, `activity`, final `state`, and the run's `project`, and bump `FEED_VERSION` in `feed.js`. Docs: update the `status --json` section of `docs/reference/commands.md`.

Phase totals: 3 checkpoints, 17m0s, $—, 0 input / 0 output / 0 cache tokens

Checkpoints: task-1, task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

- `orchestrate.Cursor.Step` records the kind of turn in flight. `callHarness` saves it before every harness turn, the
  verify gate saves `verify` before running checks, and task, phase, handoff, phase-fix, and final checkpoints clear it.
  Finishing a run and starting a new phase clear it too. A stopped run keeps the step it stopped on.
- Added `orchestrate.StepVerify`, because the gate has no harness request to name its wait.
- `runview` now carries `TaskState` (`done`, `working`, `review`, `queued`), `Task.State`, `Task.Lane`, `Task.Round`,
  `Task.Blocked`, `Phase.Activity`, and `FinalGate.State`. `markWork` applies run and lane cursors to the phase or task
  they point at. A finished run marks nothing.
- Tests cover a sequential run on a task, with no step yet, in task review, in verify, and blocked; every phase-level
  step; two lanes on different tasks; every final gate stage; a finished run; and a run that never started.
- The feed is version 4. Each phase carries `tasks` and `activity`, the final gate carries `state`, and each run carries
  its `project`. `FEED_VERSION` in `feed.js` is 4. The golden JSON and the `status --json` section of
  `docs/reference/commands.md` match the new shape.
- Orchestrate tests record the saved step at each harness turn, copy `state.json` during verify, and read it at each
  task and handoff checkpoint. They also cover a blocked reviewer and a stopped-then-resumed run.

### Phase 2: The pipeline board view

Tasks:

- [x] Let `Feed` pin a project, route `props.board` in `main.js` to a new `board.js`, and draw the header, phase pipeline strip (with folded segments and phase selection), Now Running stage (for active tasks, parallel lanes, phase activity, and final gate), and selected phase task checklist. Add a **Board** button to the panel's change card that opens it to the right. Add `board.js` to the install list and its test.
- [x] Add the header's **Log**, **Resume**, and **Worktree** controls, the stage card's **Peek** and blocked `needs you` agent actions, the newer-run banner, and responsive wrapping for narrow widths.

Phase totals: 2 checkpoints, 22m52s, $—, 0 input / 0 output / 0 cache tokens

Checkpoints: task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

- `Feed` takes an optional pinned project, so a board reads its run's project whatever space is active. `main.js` routes
  `props.board = { project, slug, run }` to the new `Board` view, and still routes `{ file }` to the document viewer and
  no props to the panel.
- `board.js` draws four sections from the version 4 feed:
  - a header with the change title, slug, run status, phase position, active time, tokens, spend, and the **Log**,
    **Resume**, and **Worktree** controls;
  - a phase pipeline strip with folded done and queued segments, one pill per active phase, and a final gate pill.
    Clicking a segment cycles through its phases and clicking an active phase selects it;
  - a Now Running stage with one spotlight card per active task or phase activity, side by side for parallel lanes,
    plus a final gate card and a compact idle bar when nothing is in flight. Cards carry a working/review badge, round,
    verify status, lane or phase label, text, usage, a **Peek** control, and a blocked `needs you` control;
  - the selected phase's heading and task checklist in design order, with state markers, lane/round/blocked badges, and
    per-task usage.
- The selected phase follows the first active phase when nothing is clicked, and the last phase for a finished run. A
  newer run for the same change shows a banner that reopens the board for the newest run.
- The panel's change card now has a **Board** button that opens the board in a split to the right.
- `board.js` is part of the embedded mod, and the install tests list it and count nine files.
- Fixed a data race the new step saving exposed. Parallel reviewers share one lane cursor and write usage while another
  reviewer saves, so a reviewer batch now saves its shared step once before its goroutines start. `callHarness` skips
  the step save for reviewer turns, and every step write goes through `lane.setStep`, which holds the run lock that
  `save` holds while it encodes the state.

### Phase 3: Open the board when a run starts

Tasks:

- [x] Add `boards.js` with `syncBoards`: split the run terminal's pane, zoom the new board once, fall back to a tab, remember each run so a closed board stays closed, and prune runs that left the feed. Change `implement`'s plain output line. Add `boards.js` to the install list.
- [x] Docs: add a board section to `docs/guides/herdr.md` covering auto-open, the phase pipeline, the Now Running stage, the phase task checklist, the controls, and the panel-must-load limit, and update its plain output section.

Phase totals: 2 checkpoints, 8m4s, $—, 0 input / 0 output / 0 cache tokens

Checkpoints: task-6, task-7 Review fixes: 0 Integration checks: 0

#### Done

- `boards.js` opens a running run's board from the panel. `syncBoards(feed)` runs beside `syncSpaces` on every panel
  render. For a run whose status is `running`, whose run has a terminal, and whose id is not already in the
  `good-vibes.boards` shared record, it:
  - finds the pane that owns the run's terminal;
  - records the run's project, that tab, and the good-vibes mod panes already in the tab, then splits the terminal's
    pane to the right with `{ board: { project, slug, run } }`;
  - zooms the new pane once on a later render, when the good-vibes mod pane that was not there before appears;
  - falls back to a `gv <slug> board` tab when the terminal has no pane, such as one a layout block shows.
- The record keeps a closed board closed for that run. It is pruned for runs that left a project the feed successfully
  read, so it does not grow without bound.
- `main.js` calls `syncBoards` from the panel render only, next to `syncSpaces`.
- `implement`'s plain output line is now `Run board and details are in the good-vibes panel.`
- `boards.js` is part of the embedded mod and the install tests list it beside `board.js` and expect ten files.
- Docs: `docs/guides/herdr.md` has a new **The run board** section covering auto-open, the phase pipeline, the Now
  Running stage, the phase task checklist, the controls, the panel-must-load limit, and the fallback tab. The panel
  actions and plain output sections now mention the board and the new line. `docs/concepts/orchestrated-runs.md` carries
  the same plain output line.
- Checks: `go test ./...`, `golangci-lint run ./...`, and `good-vibes docs lint` all pass.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open blockers: none

## Open nits

### final review

- `internal/herdr/mod/board.js` copies ~16 helpers verbatim from `internal/herdr/mod/panel.js` (`footer`, `pill`, `effortChip`, `effortLabel`, `verifyPill`, `reviewPill`, `reviewTone`, `cleanPhaseTitle`, `phaseTitle`, `runStatus`, `runTone`, `plural`, `activeTime`, `formatTokens`, `rounded`, `elapsed`, `terminalStatus`). Extract them into one shared module (e.g. `internal/herdr/mod/format.js`) and import from both, so a formatting fix cannot diverge between the panel and the board.
- `internal/herdr/mod/boards.js:46` (`boardProps`) repeats the `{ board: { project, slug, run } }` seam that `internal/herdr/mod/board.js:555` (`openBoard`) builds inline. Export one props helper from `board.js` and use it in both places; the phase-2 handoff explicitly asked for that, and today a props change must be made twice.
- `internal/runview/runview.go:411` only marks the run cursor inside a group when its step is activity-level, so the combined group verify (`StepVerify` with `Run.Group != nil`) leaves the board's Now Running stage showing "Waiting for the next turn." while checks run. Treat a run-level verify during a group as group work (or name the wait in the idle text).
- `internal/runview/runview.go` attaches `integrate` to `Run.Cursor.Phase`, which is the group's first phase and already done, not the group's last phase. The board labels the stage "Parallel group", but checklist selection and the `stageAgent` team lookup still use that phase. Give `Activity` a group/lane identity, or resolve integrate to the group's phase, so the checklist and Peek target are right.
- `docs/guides/herdr.md` (The run board, Controls) says the card's **needs you** works "the same way as the panel's agent pills", but the panel opens `terminal.peek` while the board calls `agent.focus`. Align the wording with the action, or make the actions match.
- `docs/guides/herdr.md` says pressing **Log** again returns to the board. In the no-pane fallback the board calls `pane.focus`, which has no toggle. Qualify that line so it only promises the return for the pane case.
- `changes/herdr-board/design.md` (Verification) still promises `tsc -p internal/herdr/mod` passes with `checkJs`, but the folder has only `jsconfig.json` and the app-generated type files are not resolvable from the repo, so neither that check nor design Verification steps 1–8 ran on this worktree. Fix the design's check to the repo reality and record the pending manual app pass in the closeout so the gap stays visible.
- `docs/reference/commands.md` task example shows `"blocked": false`, but `feed.Task.Blocked` is `json:"blocked,omitempty"`, so the field is absent when false. Drop it from the example (or the tag) so the sample matches the wire shape.
