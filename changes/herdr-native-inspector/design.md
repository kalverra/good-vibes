# Design: Use native Herdr agent panes for live inspection

## Context

`cli.implement` resolves the runner and UI before constructing the dashboard. `orchestrate.ensureWall` then opens one wall
per run and stores it on `Run.Wall`; every lane's hosted runner shares its `Grid`. When a role starts, continues, or adopts
a warm spare, `coreHost.place` asks the grid to show that terminal in the role's slot. Placement is display-only: an error
warns once and leaves the agent available as a sub-agent.

Today `OpenWall` creates slot 0 with `hc run` under fresh `herdr.space` and `herdr.tab` labels. That makes a separate
worktree space. `startWall` splits the remaining placeholders into rows of at most two columns, and `Grid.Show` uses
`terminal.show` to swap a live agent into a slot without replacing its placeholder. Resume trusts live placeholders with
the same run id and repairs later slots. Herdr 0.1.15's `pane.split` leaves focus alone, but `terminal.show` selects the
target space, tab, and pane.

Two other contracts depend on that separate space:

- The status feed publishes only the wall's space and tab. The panel claims that space as the run worktree, renames it, and
  closes it after the worktree disappears. Reusing the run's own space without distinguishing it would let the panel close
  unrelated user tabs.
- The dashboard has no runner input. Its wide, Focus, and compact layouts all reserve rows for the Live Inspector. Only
  the headless path's harness output passes through `orchestrate.logWriter`; hosted turns communicate through `hc`, so they
  produce no inspector tool or thought entries.

```mermaid
flowchart LR
  CLI[implement CLI] --> D[dashboard]
  CLI --> O[orchestrate]
  O --> W[OpenWall<br/>new worktree space]
  O --> H[hosted role adapter]
  H -->|start, continue, adopt| G[shared Grid]
  G -->|terminal.show| W
  H -->|hc send and wait| A[native agent terminal]
  HH[headless adapter output] --> L[orchestrate logWriter] --> D
  A -.no tool or thought events.-> D
  W --> F[status feed] --> P[panel claims worktree space]
```

The invariants stay intact: the runner changes where a turn runs, never what runs; a display failure never changes a run
result; warm spares stay unplaced until adoption; parallel lane roles keep distinct slots; and the headless dashboard keeps
its real-time Live Inspector.

## Approach

### 1. Locate the grid in the run tab

Extend the existing wall record rather than adding a second layout record:

```go
type Wall struct {
    Space  string `json:"space"`
    Tab    string `json:"tab"`
    RunTab bool   `json:"run_tab,omitempty"`
    Slots  []Slot `json:"slots,omitempty"`
}
```

`RunTab` means the slots share the run terminal's tab. Its zero value preserves every saved record's current meaning: an
older wall is a separate worktree space. `WallOptions` gains the desktop target's terminal address (or derives it once from
`Environ`) so `OpenWall` can find that terminal in `herdr-app ls` and read its actual space, tab, and pane ids. Unknown or
pane-less run terminals fail before any app mutation.

For a new desktop-app wall, `startWall` splits the run pane **right** to create slot 0. It no longer starts a labeled shell
in a new space. The placeholder inherits the current tab; the runner adds only the existing `gv.run`, `gv.change`, and
`gv.role=slot` labels. The returned wall uses the located ids and `RunTab: true`. `orchestrate` continues to save the wall
and share the resulting grid unchanged.

The run pane is outside the slot topology. A two-role lineup therefore matches the proposal: slot 0 sits right of the run,
and slot 1 splits **down** from slot 0. Larger grids retain the existing two-column cap inside the right-hand region. Use a
location-aware shape helper for construction, neighbor lookup, and closed-slot repair; a two-slot `RunTab` grid is one
column of two rows, while legacy walls retain their current two-column row. Do not change the six-slot cap or overflow
behavior in this change.

```mermaid
sequenceDiagram
  participant O as orchestrate.ensureWall
  participant W as runner.OpenWall
  participant A as herdr-app
  participant H as hc
  participant R as run record

  O->>W: run environment, prior wall, slot count
  W->>A: ls
  A-->>W: run terminal's space, tab, and pane
  W->>A: pane.split(run pane, right, slot 0 placeholder)
  A-->>W: slot 0 pane and terminal
  W->>H: label slot 0 with gv ownership
  loop remaining slots
    W->>A: split the slot neighbor in the right-hand grid
    W->>H: label the new placeholder
  end
  W-->>O: Wall{RunTab: true, actual ids, slots}
  O->>R: save once
```

Existing placeholders remain swap anchors. If any creation step fails, cleanup acts only on placeholder terminals created
by this attempt, in reverse order; it never kills the run terminal. `ensureWall` keeps its warning-and-sub-agent fallback.
A missing `herdr-app`, an incomplete `ls`, a closed run pane, and a failed label all take that path.

### 2. Keep existing resume and role lifecycle

A live saved `RunTab` wall reuses its actual slots exactly as a separate wall does. Resume does not move a live grid between
tabs: resuming from the original run terminal gives the same side-by-side layout, while a manual resume elsewhere leaves the
saved grid in its recorded tab rather than duplicating or closing live panes. A saved wall with no `RunTab` continues through
the legacy reuse path, so existing runs do not jump spaces on upgrade.

Placeholder liveness must require both `gv.run=<id>` and `gv.role=slot`, not the run id alone: the run terminal also carries
the run label and must never be accepted, cleaned up, or replaced as a slot. Extend resume repair to every slot, including
slot 0. If any compatible placeholder survives, rebuild missing slots from it; only start a fresh right-hand grid when none
survives. This avoids appending a second grid to a populated run tab after slot 0 closes.

`Grid`, `coreHost.place`, and the warm-spare lifecycle need no new control path. Starting, continuing, adopting, releasing,
and final-gate roles still call `Show` with the same role and terminal identifiers. Neighbor repairs use the saved location
shape, so rebuilding a slot cannot turn the two-slot vertical arrangement into a rightward append. Closing one grid slot,
slot 0, or every grid slot retains the existing rebuild-or-disable behavior without touching the run pane. Closing the run
pane does not implicitly close the remaining slots. Closing the whole shared tab follows normal Herdr semantics and ends its
run and placeholder terminals.

### 3. Restore focus around a slot swap

The grid's app client takes a small focus snapshot before `terminal.show`: selected space, selected tab, and focused pane.
After a successful show, it restores only the fields that differ, in space → tab → pane order. If the person was already on
the target pane, no restore commands run. Memoized repeat shows still make no app calls.

```mermaid
sequenceDiagram
  participant G as Grid.Show
  participant S as herdr-app status
  participant A as herdr-app commands
  participant T as native terminal

  G->>S: read selected space, tab, focused pane
  S-->>G: prior focus
  G->>A: terminal.show(agent, role slot)
  A->>T: draw agent in stable slot
  alt prior view differs from target
    G->>A: space.select(prior space), if needed
    G->>A: tab.select(prior tab), if needed
    G->>A: pane.focus(prior pane), if needed
  end
  G-->>G: record role-to-terminal memo and save claims
```

A failed snapshot means no show occurs. A failed show keeps the current recovery and fallback behavior. A failed focus
restore happens after the agent is already visible, so it returns a display warning without rolling back the valid slot
assignment or disabling the grid. Restores share the grid lock with shows, preventing two role placements from interleaving
their snapshots. The sequence is best effort, not an atomic Herdr transaction; a person who changes focus during it wins no
new guarantee beyond prompt restoration to the snapshot taken immediately before placement.

Initial `pane.split` calls keep their current explicit-target, non-focus-stealing behavior. Dashboard keys do not invoke
these app commands: clicking, focusing, peeking, and zooming native agents belong to Herdr and its existing panel controls.

### 4. Mark the location through the panel contract

Add `RunTab` to the feed's wall wire object as `run_tab` and bump the feed version from 7 to 8. The version bump is required:
an older panel that ignored the field could claim and later close the user's project space.

For the embedded panel, `wallSpace` returns no owned worktree space when `run_tab` is true. Consequently `syncSpaces` does
not claim, rename, folder-watch, or close the run's own space. The run Worktree button still goes to the agents: for a
same-tab wall it explicitly selects the recorded space and tab without recording mod ownership. Do not route that action
through `spaceAt(worktree)`: native agent panes report the worktree as their cwd from inside the project space, so the
heuristic could claim the project space while resolving a newly opened worktree. Legacy wall entries retain the existing
selection and cleanup behavior, and lane worktrees are untouched. Update the old-board notice so it no longer says every
current run's agents live in a worktree space.

The wall remains display metadata in `status --json`; the panel still cannot mutate a run. `ARCHITECTURE.md`'s Herdr
integration section will show the extra native-terminal output responsibility explicitly: Herdr renders agent activity in
the run tab, while good-vibes renders run status through its existing observer and feed.

### 5. Give hosted runs a status-only dashboard

Add one `DashboardOptions.HostedAgents` boolean and set it only when the concrete runner is `herdr` and `herdr.Detect`
selects `TargetCore`. It describes the available desktop-native agent UI, not whether opening a grid already succeeded. A
failed grid still has sub-agents accessible through Herdr and must not fall back to a permanently empty inspector. Headless
runs inside the desktop app, explicit Herdr runs in the legacy multiplexer, and plain output keep their current behavior.

`dashModel.render` branches on this option before the normal Overview/Focus split:

- Wide and medium sizes render the existing header, full-width plan and active lanes, Roster & Gates, and Event Log/Usage.
  Reuse `renderMasterPane` and its row-budget logic rather than defining a second plan or roster.
- When verification is running or a check is running or failed, insert the existing `verifyGateBlock` between the roster
  and Event Log and account for it in the row budget. This preserves check names, elapsed time, log names, and failure tails
  that the headless inspector currently carries.
- Compact sizes use the existing compact plan, lane, and agent-list reductions, followed by an activity-only drawer. No
  Live Inspector divider, blank stream, or Focus Mode minimap appears at any size.
- Agent cards omit inspector pin stars and numeric hotkey badges in hosted mode. Event Log and Usage retain their current
  content; the role picker, resizing, completion hold, and cancellation are unchanged. Full `Intent`/`Good`/`Bad` verdict
  breakdowns remain a headless Focus Mode feature; hosted runs keep the card summaries and the panel's stored review
  document rather than adding another verdict section.

In hosted mode, `u`, `q`, and `ctrl+c` keep working. `a`, `v`, `f`, `j`/`k`, arrow scrolling, `esc`, and `1`–`9` do not
mutate inspector-only state or print attach errors; their footer hints disappear. Desktop Herdr owns native agent
navigation. The legacy multiplexer's dashboard, split direction, and pane lifecycle all stay unchanged.

Headless and multiplexer paths never set `HostedAgents`, so all of their current layouts, inspector buffers, keybindings,
and rendering stay byte-for-byte covered by their existing tests. Add a small CLI predicate test for desktop Herdr true,
desktop headless false, and legacy Herdr false so production selection matches that boundary.

```mermaid
flowchart TD
  O[DashboardOptions] --> H{HostedAgents?}
  H -->|no| N[existing Overview, Focus, and compact inspector]
  H -->|yes| S[status composition]
  S --> P[plan and lanes]
  S --> R[roster and gates]
  S --> V[inline active or failed verification detail]
  S --> E[Event Log or Usage]
  HR[Herdr native agent panes] -.owns live agent UI.-> S
```

## Verification

Run `go test ./...`, `good-vibes verify` (including the installed-mod check), `good-vibes docs lint`, and
`good-vibes check herdr-native-inspector`.

### Grid and app integration

- Unit-test new-grid creation against fake `hc` and `herdr-app` clients for 1, 2, 4, and the capped 6 slots. Assert the
  first split targets the run pane to the right, two slots stack on the right, ids come from the run terminal's actual
  location, `run_tab` persists, and no fresh space labels or space-opening `hc run` occur.
- Fail lookup, each split, and each labeling step. Assert only newly created placeholders are cleaned up, the run terminal
  is never killed, and `ensureWall` warns while leaving a nil grid so turns still run as sub-agents.
- Snapshot focus from the run pane, another pane in the tab, another tab, and another space. Replacement and warm-spare
  adoption show into the same role slot and restore all three focus fields; memo hits issue no commands. Cover snapshot,
  show, and restore failures separately.
- Reuse and repair saved same-tab grids, including dead slot 0 with surviving neighbors, every agent slot closed while the
  dashboard stays live, a dead later slot, a full grid, released roles, final-gate roles, and multiple lane role names.
  Verify same-tab neighbor directions and reject the run terminal or any agent as a placeholder by requiring the slot label.
  Also reuse a legacy separate-space fixture with `run_tab` absent and assert its topology and panel semantics stay unchanged.
- Exercise blocked-agent response and resume, fresh sessions, warm-spare adoption, dropped reviewers, parallel lanes, and
  run cancellation. Assert display calls never change prompts, verdicts, checkpoints, usage, or run results.

### Feed and panel

- Test the feed's `run_tab` value, version 8 gate, golden output, and old-record decoding. Test that the panel never
  claims/renames/closes a same-tab run space or routes its Worktree action through `spaceAt`; that action explicitly selects
  the recorded run space and tab without an ownership record. A legacy wall follows all old paths. Worktree deletion must
  leave the project space and every unrelated tab open.
- Check the installed mod with `herdr-app check`. In the real panel, use agent pills to peek at native terminals, open the
  review/log documents, and resume a stopped run without an extra agent-grid space appearing.

### Dashboard

- With `HostedAgents` true, assert wide, medium, compact, and resized frames never contain `Live Inspector`; include 79
  columns, 19 lines, and the unchanged noncompact 80×20 boundary. The plan, active task, lanes, roster, gates, Event Log,
  and usage fit their budgets. Active and failed checks expose the inline verification block and failure tail after the
  inspector is gone.
- Assert hosted keys do not create Focus Mode, pin state, scrolling, or attach errors; cards have no misleading pin or
  hotkey decoration. Role picking, usage toggling, cancellation, and final hold still work.
- Keep the existing headless inspector tests unchanged to prove its tool stream, thoughts, verdicts, Focus Mode, and key
  handling are unaffected.

### Real Herdr run

Use a disposable change with one worker and one reviewer, then a parallel-group fixture:

1. Start from a Herdr project tab. The run pane stays left, two agents stack right, no `gv-*` wall space is created, and
   the worker's native output advances while the left dashboard reports the same task and gate state.
2. Switch to another tab before a fresh worker or reviewer placement. Placement returns focus there. Return to the run and
   verify replacements keep their slots, warm spares never take a slot early, and direct interaction in an agent pane works.
3. Force a failed verify and confirm its tail remains readable in the left dashboard. Block a reviewer, answer it in its
   native pane, and resume from the panel without repeating the already-running prompt.
4. Resize and zoom the app and panes, toggle Usage, close and rebuild slot 0 and then every agent slot, and cancel and resume
   from the same run terminal. Resume once from another terminal and assert the saved grid stays singular in its recorded
   tab. Finish with the panel open: the Worktree button selects the run tab, and worktree cleanup must not rename or close
   the project space; old separate-space wall cleanup must still work. Capture app screenshots of ordinary and compact
   layouts.

## Risks

- **The panel closes a space it does not own.** This is the highest-impact failure. The persisted `RunTab` distinction,
  feed version gate, old/new mod tests, and real worktree-cleanup check all guard it.
- **Focus restoration races with the person.** Herdr 0.1.15 has no non-focusing `terminal.show`. Snapshot and restore are
  best effort and could restore a just-vacated view after a very fast manual switch. Keep the operation inside one grid
  lock, skip no-op restores, and test real app focus. If flicker remains, request a native no-focus app option rather than
  adding polling or delays.
- **The right-hand grid becomes cramped with many roles.** The existing six-slot cap and Herdr zoom remain; this change does
  not claim to redesign role sizing. The left dashboard compacts independently, and real screenshots must include a
  parallel lineup so unreadable layouts are visible rather than hidden by unit tests.
- **Resume could duplicate live panes.** Reuse the saved wall in place for both locations and never migrate a live grid.
  Tests assert one placeholder set and stable role-to-terminal placement. The trade-off is that a manual resume elsewhere
  does not move the old grid beside the new terminal.
- **A shared tab couples closure to the run.** Closing the whole tab now ends the run terminal as normal Herdr behavior;
  there is no detached wall to survive it. Individual slot and run-pane closure retain the documented recovery behavior,
  and closing the tab must not be used as a display-failure test that expects the run to continue.
- **Status-only mode could hide diagnostics.** Reuse the verification block and failed tails inline, retain gate/review
  summaries and Event Log errors, and rely on native agents for their own output. Size tests must prove the added block
  does not push every other section away.

## TODO

Effort: medium (the change reuses existing slot and renderer components, but it cross-checks app focus, persisted display
locations, panel cleanup, resume, parallel lanes, and responsive TUI behavior across several package boundaries.)

### Phase 1: Put the native agent grid in the run tab

- [x] Open new desktop-app grids beside the located run pane with stable, location-aware slot topology and placeholder-only
  cleanup, with slot-label validation and repair for every slot including slot 0. Persist `run_tab`, carry it through a
  versioned status feed, and teach the panel's worktree selection, claiming, renaming, and cleanup to distinguish shared tabs
  from legacy separate walls without using the worktree-cwd heuristic for shared tabs. Cover creation failure, old-record
  resume, same-tab reuse, complete/partial slot loss, and panel ownership with unit and mod tests. Amend
  `ARCHITECTURE.md`'s **Herdr integration** section to assign live agent output to native Herdr panes and run status to
  good-vibes, and update the affected Herdr guide behavior.
- [ ] Wrap slot replacement in focus snapshot and best-effort restoration while keeping placement nonfatal and memoized.
  Prove fresh sessions, continued turns, warm-spare adoption, dropped roles, final-gate roles, and parallel lane roles keep
  their existing run semantics and stable slots, including closed-slot recovery and no-app fallback. Update the Herdr guide's
  focus, resume, and agent-discovery sections for both grid locations.

### Phase 2: Render hosted run status without an empty inspector

- [ ] Select the status-only composition for desktop Herdr through a small CLI predicate, leaving headless and legacy
  multiplexer dashboards unchanged. Reuse the plan, lanes, roster, gates, Event Log/Usage, responsive row budgets, and inline
  verification details. Scope inspector-only decorations and keys away from hosted mode. Cover target selection, wide,
  compact, resized, active-gate, failed-check, picker, cancellation, and completion states with rendering and interaction
  tests.
- [ ] Docs: update the orchestrated-run concept, command reference, and implementation configuration reference for same-tab
  native inspection, the hosted dashboard's layout and key differences, display-failure fallback, and the unchanged headless
  Live Inspector. Align the Herdr guide's dashboard and panel instructions with the final behavior.
