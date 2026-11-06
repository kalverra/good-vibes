# Design: Live pipeline board for the running change

## Context

The pieces this change builds on:

- **Run state.** `orchestrate.Cursor` (`internal/orchestrate/state.go`) saves the phase, task, round, verify result,
  pending role, and the open `InFlight` usage window. It does not save which kind of turn is running. Each harness
  request already carries a step (`internal/orchestrate/step.go`): `task`, `phase-fix`, `integrate`, `handoff`,
  `final-fix` for the worker, and `task-review`, `phase-review`, `handoff-review`, `final-review` for reviewers. The
  final gate saves its own `Gate.Stage`. Parallel lanes each have their own cursor in `Run.Group`.
- **Run view.** `runview.Load` (`internal/runview/runview.go`) turns a change and its run into a `View`. Each `Phase`
  already holds `Tasks []Task` with number, text, done, and usage, and a `State` of done, active, or queued that the
  binary decides. `Segments()` folds adjacent done or queued phases while keeping each active phase separate. `watch`
  and the feed both read this view.
- **Feed.** `internal/feed` maps the view to `status --json`, version 3. It sends phase counts, segments, lanes, and
  roles, but not tasks. The mod checks `FEED_VERSION` in `feed.js`.
- **Mod.** `internal/herdr/mod/main.js` picks a view from its props: the panel when there is no `file`, else the
  `Document` viewer. The panel opens the viewer with `run("pane.split", { direction, mod: "good-vibes", props })`.
  `spaces.js` shows the pattern for an automatic action: `syncSpaces(feed)` runs on each panel render, opens a run's
  worktree space once, and remembers it in a `shared()` key so a closed space stays closed. `Feed` follows the active
  space's project. `herdr.install` copies a fixed file list, pinned by `TestInstallWritesMainLast`.
- **App API.** `panes()` lists every pane with its `terminal` and `tab`. `pane.split` takes a `pane` to split, and
  `pane.zoom {pane}` toggles a pane filling its tab. `terminal.peek {terminal}` opens a peek overlay over the tab for a
  sub-agent terminal, and `agent.focus {terminal}` focuses a blocked or running agent. The `hc` CLI has no pane or
  layout commands, so the binary cannot open the board itself.

## Approach

```mermaid
flowchart TD
  Cursor["orchestrate.Cursor (Step)"] --> RV["runview.Load (TaskState, Activity, Final.State)"]
  RV --> Feed["feed.Build v4 (phases[].tasks, activity, final.state, run.project)"]
  Feed --> ModFeed["internal/herdr/mod/feed.js (pinned project)"]
  ModFeed --> Sync["boards.js: syncBoards(feed)"]
  Sync -->|pane.split + pane.zoom once| Board["board.js: Pipeline + Live Stage"]
  ModFeed --> Board
  Board --> Header["1. Header (Log, Resume, Worktree)"]
  Board --> Pipeline["2. Phase pipeline strip (segments + active phases + final gate)"]
  Board --> Stage["3. Now Running stage (active tasks/lanes, phase activity, final gate)"]
  Board --> Checklist["4. Selected phase task checklist (in design order)"]
```

**1. The run saves its step.** Add `Step string` (`json:"step,omitempty"`) to `Cursor`. `callHarness` sets it to the
turn's step and saves the lane before `Run`. A parallel reviewer batch saves its shared step once before its reviewers
start, because each reviewer writing and saving at once races with the others' usage writes. The gate sets `verify`
before it runs checks. Checkpointing a task or a phase clears it. A stopped run keeps the step it stopped on, so the
board shows where it stopped.

**2. The binary decides each task and activity state.** In `runview`, add:

```go
type TaskState string // queued, working, review, done

type Task struct {
	Number  int
	Text    string
	Done    bool
	State   TaskState
	Lane    int    // lane number in a group, 0 otherwise
	Round   int    // set on the task a cursor points at
	Blocked bool   // the cursor's Pending role waits on a person
	Usage   orchestrate.Usage
}

// Activity is phase-level work no single task owns.
type Activity struct {
	Kind    string    // phase-review, phase-fix, handoff, handoff-review, integrate
	State   TaskState // working or review
	Round   int
	Blocked bool
}
```

The rules: a done task is `done`. The task a run or lane cursor points at is `working` or `review` by its step: review
steps and `verify` map to `review`, the rest to `working`, and no step yet maps to `working`. Every other task is
`queued`. A phase-level step sets `Phase.Activity` instead of marking a task active. The final gate maps to
`View.Final.State` (`queued`, `working`, `review`, `done`) the same way. Only a cursor of a run whose status is running,
stopped, or blocked marks a task or activity. A finished run marks none.

**3. The feed carries tasks and activity.** Bump the feed to version 4. Add `tasks` (number, text, state, lane, round,
blocked, usage) and `activity` to each phase, and `state` to `final`. The feed also sends the change's `project` folder
on the run, which the board needs to pin itself. `feed.js` checks version 4.

**4. A pipeline + live stage board view in the mod.** Add `board.js`. `main.js` routes
`props.board = { project, slug, run }` to it. `Feed` takes an optional pinned project, so the board reads that project
no matter which space is active. The board picks the change by slug and shows only the run whose id matches. A newer run
for the same change shows a "newer run" banner with a button that reopens the board for it.

Layout, top to bottom:

- **Header:** title, slug, run status, phase position, and the run's time, tokens, and spend. It has three buttons:
  **Log** zooms the run terminal's pane, or focuses the terminal when it has no pane; **Resume** appears when stopped
  and reuses the panel's resume action; **Worktree** reuses `worktreeButton`.
- **Phase pipeline strip:** a horizontal flow of phases connected in design order. To keep 20-phase designs readable,
  adjacent `done` or `queued` phases fold into one segment pill (`✓ Phases 1–3 · 8/8`, `○ Phases 5–8 · 0/11`) using the
  feed's `segments`, while each `active` phase renders as its own pill (`● Phase 4: Name · 1/3 · $0.42`). When the run
  has a `final` gate, a `Final gate` pill sits at the end of the strip. Clicking any phase or segment selects a phase to
  inspect in the task checklist below; when none is clicked, selection follows the first active phase (or the last phase
  when finished).
- **Now Running stage:** full-width spotlight cards for active work right now. In a sequential phase, this is one card
  for the `working` or `review` task, or one card for `phase.activity` (`Phase 3 review`, `Phase 3 handoff`, and so on).
  In a parallel group, it renders one card per active lane side by side (wrapping on narrow widths). During the final
  gate, it renders the final gate card. Each stage card shows:
  - its stage badge (`Working` or `Review`), round (when above 1), verify status, and lane/phase label;
  - the full task or activity text, plus active time and spend;
  - the matching live sub-agent terminal (matched from Herdr's `terminals()`/`agents()` the same way `panel.js` matches
    phase agents), with a **Peek** button (`terminal.peek`) and, when `blocked`, a warning border and a `needs you`
    button (`agent.focus`). When no work is active (before start or after completion), the stage collapses to a single
    compact status bar.
- **Phase task checklist:** the selected phase's heading (number, name, effort chip, review verdict pill, and phase
  usage) followed by its tasks in design order. Each task row shows a state marker (`✓` for `done`, `●` for `working`,
  `◎` for `review`, `○` for `queued`), the task number and text, active badges (lane, round, `needs you` when blocked),
  and the task's time and spend. Clicking a folded segment in the pipeline expands or cycles through its phases in this
  checklist.

**5. The panel opens it.** Add `boards.js`, with `syncBoards(feed)` called beside `syncSpaces` in `main.js`. For each
change whose run is `running` and has a `terminal`, and whose run id is not in the `good-vibes.boards` shared record:

1. find the pane whose `terminal` is the run's terminal;
2. remember the run id with that tab and the set of good-vibes mod panes already in it;
3. `run("pane.split", { direction: "right", pane, mod: "good-vibes", props: { board } })`;
4. on a later render, find the new good-vibes pane in that tab and `run("pane.zoom", { pane })` once.

No pane for the terminal, for example a layout block, falls back to `tab.new { name: "gv <slug> board", mod, props }`.
The record keeps a closed board closed for that run, the same way `spaces.js` treats a closed space. A **Board** button
on the panel's change card opens it again on demand. The record drops runs that left the feed, so it does not grow
without bound.

**6. The run's terminal line.** `implement`'s plain output line becomes
`Run board and details are in the good-vibes panel.`

**Rejected.** A four-column Kanban board was rejected because only 1–3 tasks are active at once, leaving the middle
columns mostly empty while squeezing active work into 25% of the width and scattering tasks out of design order. Working
out task or activity state in the mod was rejected because it would break the rule that the binary decides state. Having
the binary open the pane would need an app API that `hc` does not have. Opening the board as its own tab hides the run's
tab status. Splitting and then zooming keeps the board and terminal in one tab, with the terminal one click away.

## Verification

- Orchestrate: a fake harness run records `step` in `state.json` before each turn, `verify` during the gate, and clears
  it at checkpoint. A blocked reviewer turn saves `task-review` with `pending`.
- Runview: fixtures cover a sequential run on a task (`working`), in task review (`review`), in verify (`review`),
  blocked on a reviewer (`review` and blocked), on a phase review (activity, no task moved), a parallel group with two
  lanes on different tasks, a final gate in each stage, a finished run (no task marked), and a run that never started
  (all queued).
- Feed: golden JSON for version 4 with tasks, activity, and final state. Lanes and phases agree on which task each lane
  holds.
- Mod: `tsc -p internal/herdr/mod` passes with `checkJs`. The install test lists `board.js` and `boards.js`.
- In the app:
  1. Start a run. A board opens in the run's tab and fills it. The phase pipeline shows at the top, the active task sits
     in the Now Running stage, and the phase's task checklist updates in order below as tasks move from queued to
     working, review, and done.
  2. Click a completed or queued phase in the pipeline. The task checklist switches to that phase's tasks while the Now
     Running stage keeps showing live work.
  3. Press **Log**. The terminal shows, and pressing it again returns to the board.
  4. Close the board. It stays closed after the next refresh, and the panel's **Board** button reopens it.
  5. Run a design with a parallel group. Two cards sit side by side in the Now Running stage, each labeled with its lane
     and agent controls.
  6. Make an agent block. Its stage card and checklist row turn to the warning color, and `needs you` focuses that
     agent. Resume from the board.
  7. Start a second run of the same change. The old board shows the newer-run line, and a new board opens for the new
     run.
  8. Switch spaces while the run goes. The board keeps showing its run.
- `go test ./...`, `golangci-lint run`, and `good-vibes docs lint` pass.

## Risks

- **The app's pane API changes.** `pane.split` with a target pane, or `pane.zoom`, may move between app versions. Then
  the board opens unzoomed, opens as a tab, or does not open. The run is not affected, and the panel's **Board** button
  still works. The mod error shows in `herdr-app status`.
- **Finding the new pane is a guess.** It is the good-vibes mod pane that appeared in the run's tab after the split. A
  person opening a document in the same tab at that moment could get zoomed instead. That is rare and harmless.
- **The panel is not loaded, or is showing another project.** Like worktree spaces, auto-open runs from the panel's
  render, and the panel reads one project at a time. With the panel never shown in a session, or following a different
  project than the run's, no board opens. The guide says so.
- **The zoom waits for a later render.** The split happens on one panel render and the zoom on the next. A panel that
  stops rendering after the split leaves the board as a split rather than filling the tab. **Log** still switches
  between the board and the terminal, and the run is unaffected.
- **Save churn.** Saving state before every turn adds one small write per turn. That is a few hundred writes on a long
  run, next to turns that take minutes.
- **Feed size.** Tasks make the feed larger, and the panel and board read it on every change. A 60-task design adds
  about 10 KB, which is fine. Segment folding in the pipeline and showing one selected phase's tasks at a time keep the
  draw cost bounded.

## TODO

Effort: hard (a new mod view with layout, live refresh, and pane handling against a moving app API, plus new run state
and feed fields)

### Phase 1: The binary decides each task's state

Effort: medium (new state and view fields with clear rules and fixture tests)

- [x] Save `Cursor.Step` before each harness turn and `verify` during the gate, and clear it at checkpoint, with
  orchestrate tests for sequential, group, blocked, and resumed runs.
- [x] Add `TaskState`, the new `Task` fields, `Phase.Activity`, and the final gate state to `runview`, following the
  rules above, with fixture tests for each case in Verification.
- [x] Bump the feed to version 4 with `tasks`, `activity`, final `state`, and the run's `project`, and bump
  `FEED_VERSION` in `feed.js`. Docs: update the `status --json` section of `docs/reference/commands.md`.

### Phase 2: The pipeline board view

- [x] Let `Feed` pin a project, route `props.board` in `main.js` to a new `board.js`, and draw the header, phase
      pipeline strip (with folded segments and phase selection), Now Running stage (for active tasks, parallel lanes,
      phase activity, and final gate), and selected phase task checklist. Add a **Board** button to the panel's change
      card that opens it to the right. Add `board.js` to the install list and its test.
- [x] Add the header's **Log**, **Resume**, and **Worktree** controls, the stage card's **Peek** and blocked `needs you`
  agent actions, the newer-run banner, and responsive wrapping for narrow widths.

### Phase 3: Open the board when a run starts

- [x] Add `boards.js` with `syncBoards`: split the run terminal's pane, zoom the new board once, fall back to a tab,
  remember each run so a closed board stays closed, and prune runs that left the feed. Change `implement`'s plain
  output line. Add `boards.js` to the install list.
- [x] Docs: add a board section to `docs/guides/herdr.md` covering auto-open, the phase pipeline, the Now Running stage,
  the phase task checklist, the controls, and the panel-must-load limit, and update its plain output section.
