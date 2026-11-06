# Design: Kanban board for the running change

## Context

The pieces this change builds on:

- **Run state.** `orchestrate.Cursor` (`internal/orchestrate/state.go`) saves the phase, task, round, verify result,
  pending role, and the open `InFlight` usage window. It does not save which kind of turn is running. Each harness
  request already carries a step (`internal/orchestrate/step.go`): `task`, `phase-fix`, `integrate`, `handoff`,
  `final-fix` for the worker, and `task-review`, `phase-review`, `handoff-review`, `final-review` for reviewers. The
  final gate saves its own `Gate.Stage`. Parallel lanes each have their own cursor in `Run.Group`.
- **Run view.** `runview.Load` (`internal/runview/runview.go`) turns a change and its run into a `View`. Each `Phase`
  already holds `Tasks []Task` with number, text, done, and usage, and a `State` of done, active, or queued that the
  binary decides. `watch` and the feed both read this view.
- **Feed.** `internal/feed` maps the view to `status --json`, version 3. It sends phase counts, segments, lanes, and
  roles, but not tasks. The mod checks `FEED_VERSION` in `feed.js`.
- **Mod.** `internal/herdr/mod/main.js` picks a view from its props: the panel when there is no `file`, else the
  `Document` viewer. The panel opens the viewer with `run("pane.split", { direction, mod: "good-vibes", props })`.
  `spaces.js` shows the pattern for an automatic action: `syncSpaces(feed)` runs on each panel render, opens a run's
  worktree space once, and remembers it in a `shared()` key so a closed space stays closed. `Feed` follows the active
  space's project. `herdr.install` copies a fixed file list, pinned by `TestInstallWritesMainLast`.
- **App API.** `panes()` lists every pane with its `terminal` and `tab`. `pane.split` takes a `pane` to split, and
  `pane.zoom {pane}` toggles a pane filling its tab. The `hc` CLI has no pane or layout commands, so the binary cannot
  open the board itself.

## Approach

**1. The run saves its step.** Add `Step string` (`json:"step,omitempty"`) to `Cursor`. `callHarness` sets it to the
turn's step and saves the lane before `Run`. The gate sets `verify` before it runs checks. Checkpointing a task or a
phase clears it. A stopped run keeps the step it stopped on, so the board shows where it stopped.

**2. The binary decides each card.** In `runview`, add:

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
`queued`. A phase-level step sets `Phase.Activity` instead of moving a task. The final gate maps to `View.Final.State`
the same way. Only a cursor of a run whose status is running, stopped, or blocked marks a task. A finished run marks
none.

**3. The feed carries tasks.** Bump the feed to version 4. Add `tasks` (number, text, state, lane, round, blocked,
usage) and `activity` to each phase, and `state` to `final`. The feed also sends the change's `project` folder on the
run, which the board needs to pin itself. `feed.js` checks version 4.

**4. A board view in the mod.** Add `board.js`. `main.js` routes `props.board = { project, slug, run }` to it. `Feed`
takes an optional pinned project, so the board reads that project no matter which space is active. The board picks the
change by slug and shows only the run whose id matches. A newer run for the same change shows a "newer run" line with a
button that reopens the board for it.

Layout, top to bottom:

- A header: title, slug, run status, phase position, and the run's time, tokens, and spend. It has three buttons.
  **Log** zooms the run terminal's pane, or focuses the terminal when it has no pane. **Resume** appears when stopped
  and reuses the panel's resume action. **Worktree** reuses `worktreeButton`.
- Four equal columns: **To do**, **Working**, **Review**, **Done**, each with a count.
- Cards. A task card shows its text (clamped to three lines), the phase number and name, the round when above 1, the
  lane when in a group, and its time and spend. A blocked card gets the warning color and a `needs you` pill that
  focuses the pending agent, the same action as the panel's agent pill. An activity card reads `Phase 3 review`,
  `Phase 3 handoff`, and so on. The final gate is one card.
- Folding, driven by the binary's phase state. A `done` phase is one card in Done with its task count and usage. A
  `queued` phase is one card in To do with its task count. An `active` phase shows every task as its own card. So a
  20-phase design shows one phase's tasks plus one card per other phase.

Cards keep design order within a column. Columns scroll on their own. Under 600 px wide, the columns stack into
sections.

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

**Rejected.** Phase columns read badly on long designs and say nothing about work stage. Working out columns in the mod
would break the rule that the binary decides state. Having the binary open the pane would need an app API that `hc` does
not have. Opening the board as its own tab hides the run's tab status. Splitting and then zooming keeps the board and
terminal in one tab, with the terminal one click away.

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
  1. Start a run. A board opens in the run's tab and fills it. Cards move from To do to Working to Review to Done as the
     run goes.
  2. Press **Log**. The terminal shows, and pressing it again returns to the board.
  3. Close the board. It stays closed after the next refresh, and the panel's **Board** button reopens it.
  4. Run a design with a parallel group. Two cards sit in Working at once, each labeled with its lane.
  5. Make an agent block. Its card turns to the warning color, and `needs you` focuses that agent. Resume from the
     board.
  6. Start a second run of the same change. The old board shows the newer-run line, and a new board opens for the new
     run.
  7. Switch spaces while the run goes. The board keeps showing its run.
- `go test ./...`, `golangci-lint run`, and `good-vibes docs lint` pass.

## Risks

- **The app's pane API changes.** `pane.split` with a target pane, or `pane.zoom`, may move between app versions. Then
  the board opens unzoomed, opens as a tab, or does not open. The run is not affected, and the panel's **Board** button
  still works. The mod error shows in `herdr-app status`.
- **Finding the new pane is a guess.** It is the good-vibes mod pane that appeared in the run's tab after the split. A
  person opening a document in the same tab at that moment could get zoomed instead. That is rare and harmless.
- **The panel is not loaded.** Like worktree spaces, auto-open runs from the panel's render. With the panel never shown
  in a session, no board opens. The guide says so.
- **Save churn.** Saving state before every turn adds one small write per turn. That is a few hundred writes on a long
  run, next to turns that take minutes.
- **Feed size.** Tasks make the feed larger, and the panel and board read it on every change. A 60-task design adds
  about 10 KB, which is fine. Folding keeps the draw cost bounded.

## TODO

Effort: hard (a new mod view with layout, live refresh, and pane handling against a moving app API, plus new run state
and feed fields)

### Phase 1: The binary decides each task's column

Effort: medium (new state and view fields with clear rules and fixture tests)

- [ ] Save `Cursor.Step` before each harness turn and `verify` during the gate, and clear it at checkpoint, with
  orchestrate tests for sequential, group, blocked, and resumed runs.
- [ ] Add `TaskState`, the new `Task` fields, `Phase.Activity`, and the final gate state to `runview`, following the
  rules above, with fixture tests for each case in Verification.
- [ ] Bump the feed to version 4 with `tasks`, `activity`, final `state`, and the run's `project`, and bump
  `FEED_VERSION` in `feed.js`. Docs: update the `status --json` section of `docs/reference/commands.md`.

### Phase 2: The board view

- [ ] Let `Feed` pin a project, route `props.board` in `main.js` to a new `board.js`, and draw the header and four
  columns with task, activity, final, and folded phase cards. Add a **Board** button to the panel's change card that
  opens it to the right. Add `board.js` to the install list and its test.
- [ ] Add the header's **Log**, **Resume**, and **Worktree** controls, the blocked card treatment with its `needs you`
  action, the newer-run line, and the narrow-width stacked layout.

### Phase 3: Open the board when a run starts

- [ ] Add `boards.js` with `syncBoards`: split the run terminal's pane, zoom the new board once, fall back to a tab,
      remember each run so a closed board stays closed, and prune runs that left the feed. Change `implement`'s plain
      output line. Add `boards.js` to the install list.
- [ ] Docs: add a board section to `docs/guides/herdr.md` covering auto-open, columns, folding, the controls, and the
  panel-must-load limit, and update its plain output section.
