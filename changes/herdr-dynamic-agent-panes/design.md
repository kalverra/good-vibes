# Design: Dynamically open and close Herdr agent panes as agents activate

## Context

In the Herdr desktop app (`HC_TERMINAL_ID` set), `internal/orchestrate/wall.go` calls `runner.OpenWall` once at run
start, which calls `startWall` in `internal/runner/wall.go` to split 2 to 6 persistent placeholder panes (`slot 0`,
`slot 1`, ...) beside the run terminal. `internal/runner/grid.go` (`Grid`) then maps each role to a slot via `Grid.Show`
(`terminal.show` with focus snapshot/restore) and frees the role's claim via `Grid.Release` while leaving the
placeholder pane open.

```mermaid
flowchart LR
  ORCH[orchestrate/wall.go<br/>ensureWall] -->|OpenWall| WALL[runner/wall.go<br/>pre-splits 2..6 placeholders]
  WALL --> GRID[runner/grid.go<br/>static slot table]
  RUNNER[runner/runner.go<br/>roleAdapter.Run] -->|place -> Show| GRID
  WARM[runner/warm.go<br/>stopRole] -->|Release| GRID
```

Key Herdr behaviors (`~/.config/herdr-app/AGENTS.md` and `herdr.d.ts`):

- `herdr-app do pane.split {pane, direction, argv}` splits an explicit `pane` ID (even when the user is viewing another
  space or tab) without stealing focus and returns `{"pane", "terminal"}`.
- `herdr-app do terminal.show {terminal, pane}` shows a live sub-agent inside `pane` in place of its placeholder (moving
  focus, which `snapshot`/`restoreFocus` puts back). Calling `terminal.show {pane}` without `terminal` detaches the
  override and reverts the pane to its placeholder.
- Killing a pane's own placeholder terminal (`hc kill` + `hc rm`) closes that pane automatically in Herdr without
  killing a detached live sub-agent, so a worker's conversation can stay alive as a hidden sub-agent between fix rounds.

## Approach

### 1. Zero-slot startup in `OpenWall`

Simplify `Wall` in `internal/runner/wall.go` by recording `RunPane string` alongside `Space`, `Tab`, `RunTab`, and
`Slots` (where `Slots` now holds only **currently open** ephemeral panes):

```go
type Wall struct {
    Space   string `json:"space"`
    Tab     string `json:"tab"`
    RunTab  bool   `json:"run_tab,omitempty"`
    RunPane string `json:"run_pane,omitempty"`
    Slots   []Slot `json:"slots,omitempty"`
}
```

When `OpenWall(ctx, opts, prev)` runs:

1. If `prev != nil && len(prev.Slots) > 0`, best-effort clean up any leftover ephemeral placeholder terminals from an
   earlier crashed run (identifying them by `gv.run` + `gv.role=slot` labels so live agents or user terminals are never
   touched).
2. Call `locateRunPane(ctx, app, opts.Terminal)` to find `{Space, Tab, Pane}`.
3. Return `Wall{Space: loc.Space, Tab: loc.Tab, RunTab: true, RunPane: loc.Pane}` with
   `Slots: nil`—**zero panes opened at startup**.

Remove `wallSlotCount`, `runTabShape`, `shape`, `splitNeighbor`, `liveNeighbor`, and the multi-row static slot repair
logic from `internal/runner/wall.go` and `internal/orchestrate/wall.go`.

### 2. Open-on-active, close-on-inactive `Grid`

```mermaid
stateDiagram-v2
  [*] --> Hidden: run starts (run terminal full width)
  Hidden --> Shown: Show(role, terminal) on turn start<br/>split runPane right (or last active pane down) + terminal.show
  Shown --> Shown: Show(role, newTerminal) warm-spare swap<br/>terminal.show in same pane
  Shown --> Blocked: turn returns statusBlocked<br/>keep pane open for person
  Blocked --> Hidden: Answered settles cleanly -> Hide(role)
  Shown --> Hidden: turn finishes cleanly -> Hide(role)<br/>unshow + kill placeholder (agent stays alive)
  Hidden --> [*]: run ends (0 panes open)
```

In `internal/runner/grid.go`:

- **`Show(ctx, role, terminal)`:**
  1. If `role` already has an active slot showing `terminal`, return `nil` (memo hit).
  2. If `role` already has an active slot showing a different terminal, snapshot focus, call `app.showTerminal` into
     that pane, restore focus, update memo, and return.
  3. If `len(g.wall.Slots) >= maxWallSlots` (6), skip opening a new pane (overflow concurrent agents remain hidden
     sub-agents) and return `nil`.
  4. Snapshot focus (`app.snapshot`).
  5. Pick the split anchor:
     - When `len(g.wall.Slots) == 0`: split `g.wall.RunPane` with direction `"right"`. If `splitPane` fails because the
       saved `RunPane` is stale, re-locate via `locateRunPane` once and retry.
     - When `len(g.wall.Slots) > 0` (rare concurrent case): split the last active slot's pane with direction `"down"`.
  6. Label the ephemeral placeholder terminal (`gv.run`, `gv.change`, `gv.role=slot`), call
     `app.showTerminal(ctx, terminal, res.Pane)`, restore focus, append
     `Slot{Role: role, Pane: res.Pane, Terminal: res.Terminal}` to `g.wall.Slots`, and persist via `g.save`.
- **`Hide(ctx, role)`:**
  1. Find `role` in `g.wall.Slots`. If absent, delete any memo and return.
  2. Best-effort detach the live agent from the pane (`app.unshowTerminal(ctx, slot.Pane)` -> `terminal.show` with only
     `{"pane": slot.Pane}`), then kill and remove ONLY the ephemeral placeholder terminal
     (`cleanupTerminals(ctx, g.hc, []string{slot.Terminal})`). Herdr closes the pane while the live agent continues
     running as a hidden sub-agent.
  3. Remove the slot from `g.wall.Slots`, clear `g.shown[role]`, and persist `g.wall` via `g.save`.
- **`Release(role)`** calls `Hide(context.Background(), role)` (with a short bounded timeout) so stopping a role also
  closes its pane if still open.
- **`Close(ctx)`** hides every remaining open slot when a run completes cleanly.

### 3. Turn-lifecycle hooks in `internal/runner` and `internal/orchestrate`

```mermaid
sequenceDiagram
  participant L as Orchestrate Lane
  participant A as roleAdapter (runner.go)
  participant H as coreHost / Grid
  participant App as herdr-app / hc

  L->>A: Run(ctx, req)
  A->>H: ensure + place(role, terminal)
  H->>App: snapshot -> pane.split right -> terminal.show -> restoreFocus
  A->>App: prompt & settle turn
  alt Turn finishes cleanly
    A->>H: hide(role)
    H->>App: terminal.show {pane} -> hc kill/rm placeholder
    Note over A,App: Pane closes; worker sub-agent stays alive for fix rounds
  else Turn returns statusBlocked
    Note over A,App: Pane stays open so person can answer directly
    L->>A: Answered(ctx, req)
    A->>H: hide(role) once settled cleanly
  end
```

- `coreHost` adds `hide(ctx, role string)` delegating to `h.grid.Hide(ctx, role)`.
- `roleAdapter.finish` and `roleAdapter.Answered` call `hide(ctx, a.role)` whenever the turn settles without
  `statusBlocked`. When `statusBlocked` is returned, the pane intentionally stays open (and `blocked` paths do not hide
  it) so the person sees the prompt immediately beside the dashboard.
- On clean run completion (`orchestrate` finish path, when not stopped on a blocker), call `grid.Close(ctx)` to ensure
  no ephemeral panes linger.

### Trade-offs and rejected options

- **Use `terminal.keep {terminal, place: "right"}` and `terminal.park {terminal}` directly (rejected):** `terminal.keep`
  with `place: "right"` acts on the currently focused pane/tab rather than an explicit pane ID, so if the user switches
  to another tab while a run works in the background, agents would split into the wrong tab. Using `pane.split` with the
  explicit `RunPane` ID guarantees agent panes always open in the run's tab.
- **Maintain a 2-column matrix for concurrent panes (rejected):** Concurrent active agents are rare, so simple vertical
  stacking (`right` for first active pane, `down` for any concurrent active pane, capped at 6) eliminates all matrix
  shape and dead-slot neighbor-repair complexity.

## Verification

- Standard suite and checks: `go test -short ./...`, `go test ./internal/orchestrate/ ./internal/cli/`,
  `golangci-lint run ./...`, and `good-vibes docs lint`.
- Unit tests in `internal/runner/wall_test.go` and `internal/runner/grid_test.go` with fake `herdr-app` and `hc`
  clients:
  - `OpenWall` opens zero panes, saves `{Space, Tab, RunTab: true, RunPane}`, and cleans up stale ephemeral placeholders
    from a prior crashed `Wall`.
  - `Grid.Show` splits `RunPane` `"right"` for the first active agent, splits `"down"` for a second concurrent agent,
    swaps in-place on warm-spare adoption, snapshots and restores focus, and caps at 6 without failing.
  - `Grid.Hide` detaches `terminal.show`, kills only the ephemeral placeholder terminal (leaving the agent terminal
    alive), removes the slot from `Wall`, and persists via `save`.
  - `roleAdapter.Run` / `Answered` tests in `internal/runner/core_test.go`: verifies clean turn hides the pane on exit,
    blocked turn keeps the pane open until `Answered` settles cleanly, and warm spares never open panes before adoption.
- Manual desktop Herdr verification pass: run a single-agent change through work -> verify -> review -> fix -> approve,
  confirming the pane opens on the right during work/review, closes during verify and on completion, and stays open when
  an agent blocks.

## Risks

- **Real `herdr-app` `terminal.show` detach / pane close behavior:** Automated tests use fake `herdr-app`/`hc` clients;
  if `terminal.show {pane}` without `terminal` behaves differently than documented, killing the placeholder terminal
  while a sub-agent is shown could either leave a ghost pane or affect the sub-agent. Mitigated by verifying against the
  live Herdr desktop app during manual testing and isolating all pane errors as non-fatal warnings so the run continues
  as hidden sub-agents.
- **Brief focus flicker on pane open:** `terminal.show` still moves focus before `restoreFocus` puts it back, now once
  per turn activation instead of once per agent swap. Mitigated by keeping the existing `snapshot`/`restoreFocus` path
  and skipping `Show` when already shown.
- **Panel Worktree button compatibility:** The Herdr panel checks `wall.run_tab` and `wall.space`/`wall.tab` to jump to
  the run tab; keeping those fields populated in `Wall` preserves the button even when `Slots` is empty.

## TODO

### Phase 1: Zero-slot `OpenWall` and dynamic `Grid` open/close

Complexity: medium (replaces static placeholder grid topology with dynamic ephemeral split/unshow/cleanup lifecycle,
focus restoration, and crash-resume placeholder cleanup in `internal/runner`)

Risk: high (interacts with external Herdr desktop-app pane and terminal lifecycle verified only through fake clients in
unit tests)

- [x] Update `Wall` (`RunPane`) and `OpenWall` in `internal/runner/wall.go` to locate the run pane without pre-opening
      placeholder slots, clean up any stale ephemeral placeholders from a prior `Wall`, and remove unused static-grid
      shape/repair code and `wallSlotCount` in `internal/orchestrate/wall.go`, with tests.
- [x] Update `Grid` in `internal/runner/grid.go` so `Show` dynamically splits `RunPane` right (or the last active pane
      down for concurrent agents) and shows the agent with focus restoration, and add `Hide`/`Close` (and update
      `Release`) to detach `terminal.show` and kill only the ephemeral placeholder terminal so the pane closes while the
      live agent survives, with tests.

### Phase 2: Wire turn activation, deactivation, and blocked retention

Complexity: medium (coordinates turn start, clean settle, blocked hold/answer, and run completion hooks across
`internal/runner` and `internal/orchestrate`)

Risk: high (bugs could close a blocked agent's pane prematurely or leak orphan panes across retries, and real desktop
behavior is only partially covered by fake-host tests)

- [x] Wire `coreHost.hide` in `internal/runner/runner.go` and `internal/runner/core.go` so `roleAdapter.Run` opens the
      pane on activation, closes it when a turn settles cleanly, keeps it open when `statusBlocked` is returned, and
      closes it once `Answered` settles cleanly, plus call `Grid.Close` on clean run finish in `internal/orchestrate`,
      with tests.
- [x] Update `docs/guides/herdr.md` to document dynamic open-on-active / close-on-inactive agent panes (replacing the
      static placeholder-slot wall description) and verify `good-vibes docs lint`.
