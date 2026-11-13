# Design: Show run agents in a steady grid, without the wall

## Context

The desktop-app display has four parts today.

- **`internal/runner/wall.go`** opens the wall. It starts `good-vibes watch --hold` through `hc run` with `herdr.space`
  and `herdr.tab` labels, reads back the ids Herdr kept, and returns `Wall{Space, Tab, Terminal}`. The record is saved
  on the run (`run.Wall`) and reused on resume.
- **`internal/runner/core.go`** starts each agent with `hc run --bg`. When the run has a wall it adds the same two
  labels, so Herdr adopts the agent into the tab. Adoption appends a pane on the right and takes no focus. That append
  is the only placement control we use, and it is the cause of the shrinking panes.
- **`internal/orchestrate/lane.go`** builds one `herdrrunner.Runner` per lane, so a parallel run has several runners and
  several `coreHost`s. All of them share `r.run.Wall`, and each only holds a read-only pointer. Nothing coordinates
  between them.
- **`internal/runner/warm.go` and `runner.go`** start a spare under the role's alternate name, labeled `gv.warm=1`. The
  spare gets its own pane while it waits. Adopting it stops the old agent in the background (`stopLater`).

```mermaid
flowchart LR
  CLI[cli/implement.go<br/>watchCommand] --> Orch[orchestrate/wall.go<br/>ensureWall]
  Orch -->|OpenWall| Wall[runner/wall.go]
  Wall -->|hc run + herdr labels| Watch[watch pane]
  Orch -->|*Wall, read-only| Lane1[lane runner 1]
  Orch -->|*Wall, read-only| Lane2[lane runner 2]
  Lane1 --> Host1[coreHost]
  Lane2 --> Host2[coreHost]
  Host1 -->|hc run + herdr labels| Append[Herdr appends a pane]
  Host2 -->|hc run + herdr labels| Append
```

Three facts shape the design.

1. **The run terminal already shows the dashboard.** `resolveUI` turns `auto` into the dashboard on any terminal, and
   nothing in setup or in the Herdr runner forces `plain`. The docs say the runner "always defaults to plain output",
   and `writePanelPointer` prints a pointer line for plain runs. Both are stale. The first complaint therefore needs no
   new display code: remove the watch pane and make the docs match the code.
2. **The binary can only arrange panes through `herdr-app`.** `hc` starts terminals and labels them, and `hc --skill`
   says it "does not arrange windows". The window commands live in `herdr-app do <command> '<json>'`:
   `pane.split {pane, direction, argv}`, `pane.swap {pane, target}`, `terminal.show {terminal, pane}`, `pane.close`. The
   binary does not call `herdr-app` anywhere today, except `herdr-app check` in setup. Inside the app the CLI should
   talk to the app's socket, which this review sandbox blocks, so none of the calls below were run while writing this
   design.
3. **A pane is not only a view.** Closing the last pane of a tab closes the tab, and the last tab closes the space. The
   watch pane is what keeps the tab open while one agent is stopped and the next is started. Its replacement has to do
   the same job.

Herdr has no action that equalizes or retiles a tab. A layout can only be shaped by choosing which pane to split, and in
which direction, as panes are created.

## Approach

### The wall becomes a grid of slots

Keep the name and the run-record field `wall`: it is still the space and tab that show a run's agents. What changes is
what is in it. The tab holds **slots**, one pane per role, built once and laid out as a small grid. Agents do not own
panes. They are plain sub-agents (started with `hc run --bg`, no `herdr.*` labels, as they were before the wall existed)
that are **shown** in their role's slot with `terminal.show`.

```mermaid
flowchart TB
  subgraph Tab[Wall tab, 4 slots]
    direction TB
    subgraph Row1[ ]
      direction LR
      S0[slot 0<br/>worker]
      S1[slot 1<br/>reviewer-1]
    end
    subgraph Row2[ ]
      direction LR
      S2[slot 2<br/>reviewer-2]
      S3[slot 3<br/>reviewer-3]
    end
  end
  Spare[warm spare<br/>not shown]:::new -. "adopted: terminal.show into slot 0" .-> S0
  classDef new stroke-width:3px
```

Each slot has its own placeholder terminal, a tiny shell command that prints the role it is reserved for and sleeps. The
placeholder is the slot's own program. `terminal.show` puts an agent's terminal in the slot's place "for now"; when that
agent is killed, the pane shows the placeholder again. This gives the three properties we need:

- **A stable layout.** Slots are created up front and never move. A replacement agent is shown in the slot of the agent
  it replaces.
- **A tab that outlives a swap.** The placeholders hold the tab open, so the watch pane's one real job is covered. The
  old agent can stop before the new one starts.
- **Warm spares stay out of the way.** A spare runs as a hidden sub-agent. Adoption is one `terminal.show` into the
  role's slot, so the swap is instant and never adds a pane.

### Shape of the grid

`shape(n)` is a pure function from the slot count to rows of slot counts. It uses one row for up to two slots and two
rows above that, with the first row taking the extra slot: 1 → `[1]`, 2 → `[2]`, 3 → `[2,1]`, 4 → `[2,2]`, 5 → `[3,2]`,
6 → `[3,3]`. Slot 0 is the worker and is top-left. The grid is built with `pane.split`: first the rows (split `down`),
then each row (split `right`), always passing the explicit `pane` to split, so the user's focused pane never matters. A
role that arrives when every slot is taken (a larger parallel group than planned, after released slots are reused) gets
one more slot, made by splitting the last slot `down`. That is rare and still readable.

The slot count comes from the run's roster: the widest lineup (worker plus reviewers) times the widest parallel group,
capped at 6. When the roster is not at hand when the wall opens, the count defaults to 4.

### Types and ownership

One object owns the grid for the whole run, because every lane's `coreHost` needs the same slots and today none of them
can write to the shared wall.

```go
// Wall is the saved record. It replaces the watch terminal with slots.
type Wall struct {
    Space string `json:"space"`
    Tab   string `json:"tab"`
    Slots []Slot `json:"slots,omitempty"`
}

// Slot is one reserved pane. Role is the lane role it shows, with its team
// suffix. Pane and Terminal are the pane id and the placeholder's address.
type Slot struct {
    Role     string `json:"role,omitempty"` // empty until a role claims it
    Pane     string `json:"pane"`
    Terminal string `json:"terminal"`
}

// Grid is the run's shared, locked slot table. Lanes call it; it calls herdr-app.
type Grid struct { /* mu, wall, hc client, herdrApp client, save func(Wall) error */ }

func (g *Grid) Show(ctx context.Context, role, terminal string) error

// Release frees the role's slot. The caller has already stopped the agent, so
// the pane shows its placeholder again.
func (g *Grid) Release(role string)
```

- `Grid` lives in `internal/runner` next to the host. `orchestrate` creates it once in `ensureWall` and passes it to
  every lane's `Runner` in place of the `*Wall` pointer. Its `save` callback writes the run record under the runner's
  lock, the same way `ensureWall` saves today.
- `Show` is the only method agents use. It finds or claims the role's slot, then calls `terminal.show`. It remembers
  `role -> terminal` and skips the call when that terminal is already shown, so a turn that keeps its agent costs
  nothing. After a resume the memory is empty, so the first turn shows each live agent once.
- A second small client wraps `herdr-app do`. It takes an injectable command function, as `coreClient` does, so tests
  use a fake and never need the app.

### Calls

```mermaid
sequenceDiagram
  participant L as Lane runner
  participant H as coreHost
  participant G as Grid
  participant HC as hc
  participant HA as herdr-app
  Note over L,HA: Fresh agent
  L->>H: start(worker)
  H->>HC: run --bg (gv labels, no herdr labels)
  HC-->>H: terminal address
  H->>G: Show(worker, address)
  G->>HA: terminal.show {terminal, pane: slot 0}
  H->>HC: wait until ready, then prompt
  Note over L,HA: Warm spare adopted
  L->>H: adopt(spare)
  H->>G: Show(worker, spare address)
  G->>HA: terminal.show {terminal: spare, pane: slot 0}
  L->>H: stopLater(old agent)
  H->>HC: kill + rm old
  Note over G: slot 0 already shows the spare, so the kill leaves the layout alone
```

`coreHost` gains one optional interface, like `warmHost`, so the multiplexer host is untouched:

```go
type placeHost interface {
    place(ctx context.Context, name, role string) error
}
```

`startWith` calls `place` right after `hc run` returns for a non-warm agent, before the ready wait, so a startup dialog
is visible in its slot. `startWarm` does not place. `roleAdapter.ensure` calls `place` after it adopts a spare and when
it keeps a live agent, which covers resume. A `place` failure warns once and never stops the run, the same rule the wall
already follows.

### Releasing slots

Today an agent is stopped only when a new session replaces it. A role that simply goes quiet leaves an idle agent
behind: reviewer-3 after a phase with fewer reviewers, or every agent of a parallel lane that finished. With slots that
would fill the grid with dead panes, so the runner releases them. A slot is released in two cases:

- **A lane finishes.** The lane's runner stops every agent it hosts, including its warm spares, and releases each role's
  slot. A parallel group's slots return as its lanes complete, so the next group, the integration step, and the final
  gate find room.
- **A new lineup drops a role.** When `resolveAdapters` builds a lineup with fewer reviewers than the one before it, the
  lane retires the roles that no longer exist.

Both go through one `Runner.Retire(role)`: stop the agent under the base and the alternate name, drop the role's spare,
then call `Grid.Release`. Release clears the slot's role and the `Show` memo. A new role takes the lowest free slot
before the grid grows, so slots fill from the top-left and later roles reuse earlier gaps.

Release never runs on a stop path. A run that stops on a blocked agent, a failed check, or a cancel keeps every pane as
it was, so a person can read or answer the agent and then resume. A run that finishes keeps the last frames as well: it
leaves the tab to the person, as the Herdr guide says now. A replaced agent's pane is not kept either. Its tail stays in
the run's transcript files, and the grid does not hold a pane open for finished agents.

### Opening the wall

`OpenWall` keeps its job and its name. It drops `Watch` and the watch terminal.

1. If the saved wall's first slot placeholder is live and carries `gv.run=<id>`, reuse it. Re-read every other slot's
   placeholder; a dead one is rebuilt by splitting a live neighbor.
2. Otherwise start slot 0 with `hc run --bg --label herdr.space=… --label herdr.tab=…`, as the watch pane is started
   now, so Herdr opens the space and tab and the existing read-back of the adopted ids still works. Then build the other
   slots with `pane.split` and label each placeholder with `gv.run`, `gv.change`, and `gv.role=slot` through `hc label`.
3. Save the record with the slot table.

Because the placeholders are labeled `gv.role=slot`, the panel's role joins ignore them, as they ignore the watch pane
today. `spaces.js` reads only `wall.space`, so the worktree-space claim and rename keep working.

### Recovering from a closed pane

A person may close a slot's pane. `Show` handles it in two steps. If `terminal.show` reports the pane gone, rebuild that
slot by splitting a live neighbor and show the agent there. If no slot is live, the tab is gone: warn once, leave the
agents as sub-agents, and keep running. The panel's agent pills still reach them. This is the same failure mode the wall
already has when it cannot open.

### Feed and display cleanup

- `feed.Wall` loses `terminal`. The feed version moves from 6 to 7 and `FEED_VERSION` in the mod moves with it, so a
  stale panel says to run `good-vibes herdr setup`, as the feed contract already requires. The golden file and the
  `status --json` sample in `docs/reference/commands.md` change.
- `watchCommand` in `cli/implement.go`, `Options.WatchCommand`, and `Watch`/`wallWatchArgv` go away.
- `writePanelPointer` and its test go away. The dashboard needs no pointer, and a person on `--ui plain` already chose
  plain.
- `good-vibes watch` stays as a standalone command with `--hold`. Only the wall used `--hold`, but the flag costs
  nothing and is harmless to keep.

### Rejected options

- **Keep adoption and rebalance.** Herdr cannot equalize. Reordering with `pane.swap` moves panes but not the split
  tree, so it cannot fix sizes.
- **Give every new agent `pane.split` with an explicit target, with no placeholders.** This shapes the grid but needs
  the free slot to be rediscovered each time a pane closes and its sibling grows into the gap. The tree drifts again,
  and nothing holds the tab open during a swap. It is the **fallback** if `terminal.show` does not behave as documented
  (see Risks): the same `Grid.Show` seam would split a target pane instead of showing into a slot, and keep a hidden
  keep-alive terminal for the tab.
- **Do the layout in the panel mod.** The mod has the full window API, but the panel is optional and the runner works
  without it. The binary would also have no say over when a layout change happens relative to a turn.

## Verification

End to end, in the real desktop app, with the `herdr-app` and `hc` versions recorded in the header comment of the new
grid file (the existing wall file records its own the same way):

1. **Placement primitives.** By hand, in this order, against a throwaway space: `hc run --bg` with `herdr.space` and
   `herdr.tab` labels to open a tab; `pane.split` to build the 2×2 grid, noting what each call returns (pane id,
   terminal address); `hc run --bg` a sub-agent with no `herdr` labels; `terminal.show` it into a slot; kill it and
   confirm the slot shows its placeholder again; show a second agent into the same slot while the first is alive; check
   that none of these steals focus; check whether three same-direction splits come out equal or halved. Record every
   result.
2. **A four-role run.** Run `implement` on a small change with a worker and three reviewers. Panes must be four equal
   quadrants for the whole run: through a fix round, a session replacement, the final gate, and a warm spare adoption.
   No pane is narrower than half the tab.
3. **Tab survives a swap.** Stop and restart an agent with no spare. The tab and space never close.
4. **Parallel run.** Run a two-lane group. Each lane's roles take their own slots (`-phase<n>` names), and slots do not
   collide.
5. **Finished lanes and dropped roles.** Run a two-phase change where phase 1 has three reviewers and phase 2 has one:
   the two unused reviewer slots go back to their placeholders when phase 2 starts. Run a two-lane group followed by a
   single phase: each lane's panes clear as the lane finishes, and the next phase's roles take the first free slots.
   Stop a run on a blocked reviewer: every pane, including finished-but-not-released ones, stays as it was.
6. **Resume.** Kill the run process mid-turn and `--resume`. The same tab is reused, the live agents show again in their
   slots, and no second space opens.
7. **Closed pane and closed tab.** Close one slot's pane during a run; the next turn rebuilds it. Close the whole tab;
   the run warns once and finishes, and the panel still lists the agents.
8. **No `herdr-app` on `PATH`.** The wall warns once and agents start as sub-agents, and the run is unaffected.
9. **Main terminal.** In the app, `implement` draws the dashboard with no watch pane in the tab and no pointer line;
   `--ui plain` still prints plain lines.

Unit tests use fake `hc` and `herdr-app` commands and cover `shape(n)` for 1 through 7, the split order, claim and reuse
of a slot by role, the `Show` memo, a warm spare that is never shown until adopted, replacement staying in its slot, a
lane race on `Show` (run with `-race`), `Retire` and reuse of a released slot, no release on a stop path, rebuild after
a closed pane, the no-tab path, and the record round trip including a resume. The standard check is `good-vibes verify`.

## Risks

- **`terminal.show` may not behave as documented.** The docs say it shows a terminal "in a pane for now, in place of its
  own", and that no terminal puts the pane back. We have not run it on a sub-agent, and we do not know whether it takes
  focus, survives a Herdr restart, or reverts cleanly when the shown terminal is killed. Phase 1's first task checks
  this by hand before any other code is written. If it fails, use the `pane.split`-with-target fallback above behind the
  same `Grid` seam, and note the change in the phase handoff.
- **The `herdr-app` calls may not return ids.** We need the pane id and terminal address that `pane.split` makes. If a
  call returns neither, the grid reads them back with `herdr-app ls`. If that is not enough, the fallback applies.
- **Uneven splits.** Halving a row into three gives `1/2, 1/4, 1/4` unless Herdr balances same-direction siblings. The
  hand check finds out. If it does not, cap the grid at two columns and accept three rows for five and six roles.
- **A placeholder dies and the pane closes.** A program that exits closes its pane. The placeholder must never exit; the
  recovery path covers the case where something kills it.
- **A release that stops the wrong agent.** `Retire` kills by name, and a lane's names carry its phase, so two lanes
  never share one. A resumed run has no memory of what it hosted, so it retires only roles it resolved itself.
- **Per-turn cost.** Each `terminal.show` runs a `herdr-app` process. The memo keeps it to one call per agent change.
- **We notice trouble through** the one-line warning, a slot table that disagrees with `herdr-app ls`, and agents that
  run but show nowhere. Verification steps 7 and 8 exercise those.

## TODO

Effort: medium (a new shared seam across lanes, runner, and run record, built on placement calls that need a hand check
and have a documented fallback)

### Phase 1: Agents show in a fixed grid, without the watch pane

- [ ] Build the grid and its record: replace the watch pane with slots in `OpenWall`, with `shape(n)`, `pane.split`
      construction, labeled placeholders, reuse and rebuild on resume, and a `herdr-app do` client with an injectable
      command. Do the hand check from Verification step 1 first and write its results into the file's header comment.
      Change `Wall` to `{Space, Tab, Slots}`, drop `feed.Wall.terminal`, bump the feed version to 7 in Go and in the
      mod, and update the golden file. Remove `Watch`, `wallWatchArgv`, `Options.WatchCommand`, and `watchCommand`.
- [ ] Show agents in their slots: add `Grid.Show` with the claim and memo, give `coreHost` the `place` hook, and start
      agents without `herdr.*` labels. Place fresh agents, adopted spares, and kept agents on resume. Keep warm spares
      unplaced until adoption. Create one `Grid` in `ensureWall`, size it from the roster, and pass it to every lane
      runner. Tests cover replacement in the same slot, a spare adopted into the role's slot, parallel lanes, and a lane
      race under `-race`.

### Phase 2: Recover and clean up

- [ ] Recover from a closed pane or tab: rebuild a lost slot on the next `Show`, warn once and fall back to sub-agents
      when no slot is live or `herdr-app` is missing, and never stop the run. Tests cover both paths.
- [ ] Release slots: add `Runner.Retire` and `Grid.Release`. Retire a lane's roles when it finishes and the roles a new
      lineup drops, and never on a stop path. A new role takes the lowest free slot. Tests cover a shrinking lineup, a
      finished parallel lane, slot reuse, and a stop that keeps every pane.
- [ ] Remove the panel pointer: delete `writePanelPointer`, `showsPanelPointer`, and their tests, so the dashboard runs
      in the app without a pointer line. Add a test that `auto` resolves to the dashboard in the app and `--ui plain`
      still resolves to plain.

### Phase 3: Docs

Effort: easy (rewrites docs against code that already exists)

- [ ] Docs: rewrite the wall paragraphs and the "Layout and logs" section of `docs/guides/herdr.md`, and fix its
      statements that the app uses plain output and that the watch pane draws the run. Update the runners section of
      `docs/concepts/orchestrated-runs.md`, the `wall` shape and the `watch` text in `docs/reference/commands.md`, and
      the plain-output sentence in `docs/reference/config.md`. Refresh `sources` and `last_verified` front matter, then
      run `good-vibes docs lint` and `good-vibes docs index`.
