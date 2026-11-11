# Design: Show live agents and validation in the run view

## Context

Four seams decide what a person sees during a run in the Herdr desktop app.

- **Agent placement.** `internal/runner/core.go` `coreHost.start` runs each role with
  `hc run --bg --json --name <agent> --cwd <worktree> --label gv.*`. With no `herdr.space`/`herdr.tab` labels, Herdr
  treats the terminal as a sub-agent of the run terminal (`HC_TERMINAL_ID`): it belongs to the run's tab with no pane.
  `stop` kills, waits, and removes the terminal, and the next `start` reuses the name. Names come from `agentName`
  (`<slug>-<role>[-phase<n>]`, 32-character cap). `orchestrate/lane.go` `resolveRoles` builds one `herdrrunner.Runner`
  per lane, with that lane's worktree.
- **Views the mod opens.** `mod/main.js` calls `syncSpaces` and `syncBoards` on every panel render. `spaces.js` runs
  `space.new` at the run worktree once per run id, which gives a blank shell, and closes the space after the worktree is
  removed. `boards.js` splits the run terminal's pane with a `{ board }` mod pane and zooms it. Both keep records in
  shared state (`good-vibes.worktree-spaces`, `good-vibes.boards`), and both only act while a panel showing that project
  is rendering.
- **Validation.** `gate.Run` runs fixes, then every check (serial or `parallel`), and returns one `Result` at the end.
  `lane.verifyCommands` turns it into `Cursor.Verify` (`passed` or `failed: lint, test`) and writes the verify log in
  the run folder. The final gate keeps its failure text in `GateState.Verify`. Events are `EventVerifyStarted` and
  `EventVerifyDone`. Nothing records a check while it runs.
- **Readers.** `runview` loads `state.json`; `feed` (version 5) maps it to JSON for the panel; `watch` renders `runview`;
  the dashboard (`internal/tui`) renders events. The panel never reads run files, so `status --json`, `watch`, and the
  panel agree by construction.

```mermaid
flowchart LR
    subgraph binary
        Lane[lane] -->|hc run, gv.* labels| Core[(herdr-core)]
        Lane --> Gate[gate.Run] -->|one Result| Cursor[Cursor.Verify string]
        Cursor --> State[(state.json)]
    end
    State --> RV[runview] --> Feed[feed v5] --> Panel
    RV --> Watch[watch]
    Lane -->|events| Dash[dashboard]
    Panel -->|space.new| Space[worktree space: blank shell]
    Panel -->|pane.split| Board[board pane]
    Core -.sub-agents, no pane.-> RunTab[run tab]
```

Herdr facts this design leans on (from `~/.config/herdr-app/AGENTS.md` and `hc --skill`):

- A terminal labeled `herdr.space=<id>` and `herdr.tab=<id>` shows up as a pane there, even one started with `hc run`.
  An id Herdr does not know becomes a new space or tab. Adoption also turns on core keep.
- Closing a pane ends its terminal, and a program exiting closes its pane. The last pane closing closes its tab, and the
  last tab closing closes its space.
- A child started with `hc run` ends when its parent's program ends, unless `--outlive-parent`. `--no-notify` keeps
  notes about it out of the parent.
- An unnamed space is named after its first terminal's folder. Herdr nests a linked worktree under its repo.
- `programs.json` maps a program to a name and icon (`tint` for a one-color glyph). An agent's own OSC 7501 `app` wins.

Two facts are not documented and decide the shape: whether a labeled terminal that also has a parent gets a pane, and
whether an unknown id is kept as given or replaced with Herdr's own. Phase 1 starts by confirming them.

Invariants to keep: the panel stays a view over the feed; a display failure warns once and never stops a run; a runner
failure stops the run; agent names stay within 32 characters; saves from parallel goroutines hold the run lock while the
record is encoded (`lane.setStep`); the legacy multiplexer path does not change.

## Approach

### The wall

The run owns one **wall**: a Herdr space and tab at the run worktree. Its first pane is a **watch pane** running
`good-vibes watch` for the run. Every app agent of the run, in every lane, starts with the wall's labels and lands there
as a pane. The watch pane keeps the tab, and so the space, alive while agents are replaced, and it is where the check
rows and failure tails show.

```mermaid
flowchart LR
    subgraph binary
        Lane[lane] -->|ensureWall once per run| Open[runner.OpenWall]
        Open -->|hc run, herdr.space + herdr.tab, watch argv| Core[(herdr-core)]
        Lane -->|hc run, gv.* + wall labels| Core
        Open --> RunWall[Run.Wall in state.json]
    end
    Core --> Space[space 'gv slug' at the run worktree]
    Space --> WP[watch pane]
    Space --> AP[worker / reviewer panes, all lanes]
    RunWall --> Feed[feed run.wall] --> Panel[panel: rename, Worktree button]
```

New types:

```go
// internal/runner/wall.go
type Wall struct{ Space, Tab, Terminal string }

type WallOptions struct {
    Worktree, Project, RunID, Change string
    Watch       []string  // argv of the watch pane; empty means no wall
    Environ     []string
    CoreCommand hcCommand // nil execs hc; tests inject a fake
}

// OpenWall reuses prev when its terminal is live and carries gv.run=RunID.
// Otherwise it starts the watch pane and returns the ids Herdr adopted.
func OpenWall(ctx context.Context, opts WallOptions, prev *Wall) (Wall, error)

// internal/orchestrate/state.go
Run.Wall *Wall `json:"wall,omitempty"` // {space, tab, terminal}
```

`OpenWall` starts the watch pane with:

```text
hc run --bg --json --no-notify --name <agentName(slug, "wall")> --cwd <run worktree>
  --label herdr.space=<space> --label herdr.tab=<tab>
  --label gv.run=<id> --label gv.change=<slug> --label gv.role=wall
  -- <good-vibes> --dir <project> watch <slug> --run <id> --hold
```

The proposed ids are `gv-<12 hex of sha256(run id)>` for the space and the same with `-w` for the tab. After the start,
`OpenWall` reads the terminal back with `hc get --json` until its `herdr.space` and `herdr.tab` labels are set, at most
5 seconds, and returns those values. If Herdr keeps the ids as given, the read-back is a no-op; if it replaces them, the
agents still use the real ones.

`orchestrate.Options` gains `WatchCommand []string`. `implement` fills it from `os.Executable()`; tests and headless runs
leave it nil, which means no wall. `runner.ensureWall` (on the orchestrate runner, under `r.mu`) runs once per process
when the resolved runner is `herdr` and the target is the desktop app. It passes the saved `Run.Wall` as `prev`, saves
the result, and on error warns once and leaves the wall nil. With no wall, agents start as today's sub-agents.

`herdrrunner.Options` gains `Wall *Wall`. `coreHost.start` adds the two `herdr.*` labels when it is set. Each lane passes
the run's wall, so a parallel run's lanes share one wall; the agent names already carry `-phase<n>`, which is how a
person tells lanes apart.

```mermaid
sequenceDiagram
    participant L as lane
    participant R as runner (orchestrate)
    participant W as runner.OpenWall
    participant H as hc / herdr-core
    participant A as Herdr app
    L->>R: resolveRoles (herdr runner, app target)
    R->>W: ensureWall(prev = Run.Wall)
    alt prev live and same run
        W->>H: hc get prev.Terminal
        W-->>R: prev
    else
        W->>H: hc run --bg watch pane with herdr labels
        H->>A: labeled terminal
        A->>A: new space and tab, watch pane
        W->>H: hc get (until herdr.* labels set)
        W-->>R: Wall{space, tab, terminal}
        R->>R: save Run.Wall
    end
    L->>H: hc run worker with gv.* and herdr.* labels
    H->>A: worker pane joins the wall tab
    Note over L,A: new task: stop (kill, rm) closes the pane, start adds a new one
```

```mermaid
stateDiagram-v2
    [*] --> None
    None --> Open: ensureWall succeeds
    None --> None: ensureWall fails (warn, sub-agents)
    Open --> Open: agent replaced (watch pane holds the tab)
    Open --> Held: run stops or finishes (watch --hold keeps its frame, blocked agents stay)
    Held --> Open: resume reuses the live wall
    Held --> Closed: run terminal closes (children end, last tab closes the space)
    Held --> Closed: worktree removed (panel closes the space it claimed)
    Open --> None: watch pane lost (next ensureWall opens a new wall)
    Closed --> [*]
```

`watch --hold` keeps the last frame after the run is done and waits for Ctrl-C or a kill. It also renders a failed load
as a one-line error and retries on the next tick instead of exiting, so a brief state write race does not close the
wall. Without `--width`, a held watch on a terminal uses the terminal's width.

**Fallback.** If the spike finds that a labeled child of the run terminal does not get a pane, or that adoption creates
a fresh space per terminal, the wall becomes the run's own tab: `OpenWall` reads `herdr.space` and `herdr.tab` from
`hc get $HC_TERMINAL_ID` and starts no watch pane. Agents then tile beside the run terminal, which shows the plain log
and the check lines. Everything after Phase 1 works the same with either branch, because both write the same `Run.Wall`.

Rejected: letting the panel create the space and pass its id back (it needs a loaded panel and shared state, the gap the
proposal names); `herdr-app do space.new` from the binary (a second CLI dependency, and it starts a shell we would have
to replace); keeping the board and splitting agents beside it (two copies of the panel's data).

### Check rows

The gate reports each check as it starts and ends. The lane keeps one row per configured check on the state the loop
owns and saves on every change, so every reader sees the same rows.

```go
// internal/gate
const Running Status = "running"
Options.Progress func(index int, check CheckResult) // safe for concurrent calls

// internal/orchestrate/state.go
type CheckState struct {
    Name       string `json:"name"`
    State      string `json:"state"` // queued, running, passed, failed, skipped
    StartedAt  string `json:"started_at,omitempty"`
    DurationMS int64  `json:"duration_ms,omitempty"`
    Tail       string `json:"tail,omitempty"` // last 20 lines of a failed check
    Log        string `json:"log,omitempty"`  // verify log name in the run folder
}
Cursor.Checks    []CheckState `json:"checks,omitempty"`
GateState.Checks []CheckState `json:"checks,omitempty"`

func CheckLine(checks []CheckState, now time.Time) string // "lint ✓ 2s · test ● 12s · build ○"
```

`gate.Run` calls `Progress` once for each skipped check before any check runs, once with `Running` when a check starts,
and once with the final result when it ends. `lane.verifyCommands` gains an `into *[]CheckState` argument: the cursor's
rows for task, phase, and integration verifies (`runVerify`), and `Run.Gate.Checks` for the final gate. It seeds every
configured check as `queued`, then on each `Progress` call it takes `r.mu`, updates the row, saves while the lock is
held, releases it, and sends `EventCheck` with a copy of the rows. The rows stay after the verify ends, so the last
result shows until the next verify starts. `Cursor.Verify` and its pills stay as the one-word summary.

```mermaid
stateDiagram-v2
    [*] --> queued: verify seeds rows
    queued --> skipped: paths match no changed file
    queued --> running: check starts (StartedAt)
    running --> passed
    running --> failed: Tail, Log
    running --> canceled: read while the run is not running
```

`canceled` is never saved. `runview` reports a `running` row as `canceled` when the run's status is not `running`, so a
crash mid-verify does not show a check running forever. `runview` also adds the elapsed time of a running row from
`StartedAt` and its clock.

```mermaid
flowchart LR
    Gate[gate.Run] -->|Progress| VC[lane.verifyCommands]
    VC -->|r.mu, save| State[(state.json: checks)]
    VC -->|EventCheck| Dash[dashboard row + plain log line]
    State --> RV[runview: canceled, elapsed]
    RV --> Feed[feed v6: run.checks, lanes.checks, final.checks]
    RV --> Watch[watch / wall pane]
    Feed --> Panel[panel pills]
```

Readers:

- **Feed.** `Check{name, state, duration_seconds, tail, log}`, where `log` is the absolute path, on `Run.Checks`,
  `Lane.Checks`, and `FinalGate.Checks`. `Version` becomes 6, so an old panel asks for `good-vibes herdr setup`.
- **Watch.** The `verify` line becomes the check line. Each failed check adds `<name> failed · <log path>` and up to 8
  lines of its tail. Each running lane and the final gate block get their own check line.
- **Dashboard.** The verify chip gains the check line for the sequential lane and each lane row, fed by `EventCheck`.
  The plain log prints `verify: <check line>` with each verify result.
- **Panel.** One pill per check, with glyph, name, and duration, toned done, working, blocked, or muted. Pills replace
  the sequential strip's `verify` pill (the `verify n/m` failure count stays), each lane card's verify pill, and sit on
  the Final gate card. A lane with no saved rows keeps the one-word pill until its next verify seeds them. A failed pill
  opens its log in the Document view, which gains a `plain` prop that draws the text in a code block instead of as
  markdown.

`CheckLine` is the one formatter for every Go view; the panel draws the same states from the feed.

### Panel and mod

- **The board goes.** Delete `board.js`, `boards.js`, the `Board` view, and the **Board** button. `main.js` renders a
  pane opened with `{ board }` props, which a person may still have in a tab, as one line saying the board is gone and
  the agents are in the run's worktree space, with a Close button (`pane.close`). The panel clears
  `good-vibes.boards` once.
- **Spaces follow the wall.** The feed adds `run.wall` (`{space, tab, terminal}` or null). `syncSpaces` no longer runs
  `space.new` for a running run. When `run.wall.space` is a live space, it records it in `good-vibes.worktree-spaces`
  as claimed, renames it `gv <slug>` once when it is not `named`, and keeps closing it after the worktree is removed.
  The **Worktree** button selects the wall space when it is live, and otherwise keeps today's `space.new` at the
  folder. Lane **Worktree** buttons do not change.
- **Plain-run pointer.** `implement` prints `Agents and checks are in the run's worktree space.` instead of the board
  line.

### Icon

`mod/icon.svg` becomes a one-color shaka glyph. `herdr setup` merges one entry into `programs.json` in the app home:

```json
{ "programs": { "good-vibes": { "name": "good-vibes", "icon": "mods/good-vibes/icon.svg", "tint": true,
  "match": ["good-vibes"] } } }
```

Setup creates the file when it is missing, replaces only `programs["good-vibes"]`, keeps every other key, and warns
and skips when the file is not valid JSON. `herdr remove` deletes only that entry. The run terminal reports
`app=good-vibes`, and the watch pane runs `good-vibes`, so Herdr draws the shaka for both. The panel header draws
`svg("mods/good-vibes/icon.svg")` tinted with the selected run's status tone.

## Verification

`go test ./...`, `golangci-lint run`, `good-vibes docs lint`, and `herdr-app check` on the installed mod.

End to end in the Herdr app, with `herdr.app = "on"` and a small two-phase change whose verify has `lint`, `test`, and
`build`:

- Start a run. A `gv <slug>` space appears under the repo with the watch pane, then a worker pane. The panel, if loaded,
  shows no board.
- Close the panel before starting another run. The wall still opens.
- Let task 1 finish. The worker pane closes and task 2's worker pane appears in the same tab; the space never closes.
  Reviewer panes appear for a reviewed phase.
- During verify, the watch pane, the panel, and `good-vibes watch` in another terminal all show
  `lint ✓ · test ● 12s · build ○`, with the running time moving. Make `test` fail: each view shows it failed, the watch
  pane prints the tail and log path, and the panel's failed pill opens the log as plain text.
- Run with `--ui dashboard`: the verify chip shows the same check line.
- Make an agent block on a permission prompt. The run stops; the agent's pane stays in the wall; answer it there and
  press **Resume**. No second space opens, and `Run.Wall` is unchanged.
- A parallel group with two lanes: both lanes' agents tile in the one wall, named `-phase<n>`, and each lane card has
  its own check pills.
- Reach the final gate with a failing final check: the Final gate card and the watch pane show the gate's rows, not the
  last phase's.
- Kill the good-vibes process mid-check and run `status --json`: the running check reads `canceled`.
- `good-vibes commit <slug>` removes the worktree; the panel closes the wall space.
- Close the run's tab: the watch pane and agents end and the space closes.
- Outside Herdr, and in the legacy multiplexer, runs behave as before and `Run.Wall` stays empty.
- Setup on a home with an existing `programs.json` keeps its other entries; `herdr remove` removes only ours; the run
  terminal and watch pane show the shaka.

Unit coverage: fake-hc argument and reply tests for `OpenWall` (start, read-back of replaced ids, reuse, dead prev,
failure) and for `coreHost.start` with and without a wall; gate `Progress` order in serial and parallel modes,
including skipped and canceled; `verifyCommands` rows for cursor and gate targets; `CheckState` JSON round trip;
`runview` canceled and elapsed mapping; the feed golden file; watch render goldens with checks, failure tail, lanes, and
final gate; dashboard check row; `watch --hold`; the `programs.json` merge and remove cases.

## Risks

- **Herdr adopts children differently than documented.** A labeled child may stay a sub-agent, ids may be replaced, or
  each terminal may get its own space. Phase 1's spike finds this first and picks the run-tab fallback; the read-back
  covers replaced ids. We notice as agents missing from the wall or several `gv` spaces for one run.
- **Adoption steals focus.** If Herdr selects a new space or pane when a labeled terminal joins, every task would yank
  the person away. The spike checks it; if it happens, the run-tab fallback is used, where the person is already
  looking.
- **Keep replaces a crashed agent with a shell.** Adoption turns on core keep, so a lost agent comes back as a shell with
  the same address and no status. The runner already stops with "did not report a status"; the stop reason names the
  agent. The Phase 1 spike found kill-then-rm closes a kept terminal's pane at once and removes it, and that keep only
  replaces a terminal lost to a core crash, so a replaced agent never leaves a stale pane behind.
- **Crowded wall.** Three lanes of a worker and three reviewers make thirteen panes. Herdr owns tiling and we cannot set
  positions; a person zooms the pane they care about. A replaced agent may land in a different tile.
- **Save churn and races.** Each check saves twice. Parallel checks and parallel lanes save concurrently; every write
  must hold `r.mu` while encoding, as `setStep` does. A race shows as a lost row update in tests run with `-race`.
- **Stale views.** The feed version bump blanks an old panel until `good-vibes herdr setup`; the panel already says so.
  A board pane left in a person's tab shows the notice instead of breaking.
- **Overlap with `final-gate-picker`.** It edits `panel.js`, the feed golden file, the watch render, and the board chip.
  `depends_on` makes this change wait, and Phase 3 rebases onto its wording.

## TODO

Effort: hard (Herdr terminal adoption across processes, concurrent check updates under the run lock, and four views that
must agree from one record)

### Phase 1: Open the run wall and place agents in it

- [x] Spike the Herdr facts by hand against the running app and record them, with the `hc` version and date, in the
  header comment of `internal/runner/wall.go`: does a labeled child get a pane, are unknown ids kept, where a new pane
  tiles, whether adoption takes focus, whether children still end with the run terminal, and how kill-then-rm behaves
  for a kept terminal. Pick the worktree-space or run-tab branch from the findings. Add `runner.Wall`, `WallOptions`,
  and `OpenWall` with read-back and reuse, `Run.Wall`, `orchestrate.Options.WatchCommand` set by `implement`, and
  `ensureWall` that warns and falls back to sub-agents. Test with a fake hc.
- [x] Add `herdrrunner.Options.Wall` and the `herdr.*` labels in `coreHost.start`, passed by every lane, so replaced
  agents land back in the wall. Add `watch --hold` (keep the last frame, retry a failed load, use the terminal width).
  Test agent args per lane, replacement, and hold.
- [x] Docs: update `docs/guides/herdr.md` (Run agents, Find the agents, Layout and logs, Worktree spaces) and the
  `watch` entry in `docs/reference/commands.md`.

### Phase 2: Record and show each check

- [x] Add `gate.Running` and `Options.Progress`, `CheckState`, `Cursor.Checks`, `GateState.Checks`, the `into` target
  on `verifyCommands`, `EventCheck`, and `CheckLine`. Test progress order in serial and parallel gates, skipped checks,
  cancel, cursor and final gate targets, the JSON round trip, and concurrent saves under `-race`.
- [x] Map checks through `runview` (canceled, elapsed) and the feed (`Check` on run, lanes, and final gate; version 6;
  golden). Render the check line, failed tails, and log paths in `watch`, and the check row in the dashboard and the
  plain log. Test with render goldens.
- [x] Docs: update `docs/concepts/orchestrated-runs.md` (verify and observing a run) and the watch pane notes in
  `docs/guides/herdr.md`.

### Phase 3: Drop the board and follow the wall in the panel

- [x] Remove `board.js`, `boards.js`, the Board view and button, and clear `good-vibes.boards`; render a leftover board
  pane as a notice with Close. Add `run.wall` to the feed. Make `syncSpaces` claim and rename the wall space instead of
  opening one, and the Worktree button select it. Change the plain-run pointer line. Test the feed field and pass
  `herdr-app check`.
- [x] Draw check pills on the sequential strip, lane cards, and the Final gate card, and open a failed check's log in
  the Document view with the new `plain` prop. Pass `herdr-app check`.
- [x] Docs: in `docs/guides/herdr.md`, delete The run board, and rewrite the telemetry strip, phase card, Final gate
  card, Actions, and Worktree spaces parts for the wall and the check pills.

### Phase 4: Give good-vibes its shaka

Effort: easy (one SVG, a JSON merge that follows the mod install pattern, and one header element)

- [x] Replace `mod/icon.svg` with a one-color shaka. Merge the `programs.json` entry in `herdr setup` and delete it in
  `herdr remove`, keeping other entries and skipping invalid JSON with a warning. Draw the tinted icon in the panel
  header. Test create, merge, invalid, and remove, and update the setup section of `docs/guides/herdr.md`.
