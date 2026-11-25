# Design: Share the machine's check capacity across runs

## Context

- **Run claim.** `orchestrate.Store.Lock` (`internal/orchestrate/lock_unix.go`) opens `<runs>/<slug>.lock`, takes a
  non-blocking `flock(LOCK_EX)`, and writes a JSON `LockOwner` (pid, host, start) into the file in place. The kernel
  drops the lock when the process exits, so a crash never leaves a stale claim. The file is never removed, so two
  processes cannot lock two files at one path. `lock_other.go` refuses runs on non-Unix systems. Files opened with
  `os.OpenFile` are close-on-exec, so a check's child processes never inherit the claim.
- **Gate.** `gate.Run` (`internal/gate/gate.go`) runs the `fix` commands in order, then every check whose `paths` match
  a changed file, serially or one goroutine per check when `Parallel` is set. `runCheck` reports `Running` through
  `Options.Progress`, starts the clock, runs `sh -c`, and reports the result. A canceled context turns a check into
  `Failed` with output `canceled`. The gate has no timeout of its own; `implement.call_timeout` bounds harness turns
  only.
- **Callers.** Every gate goes through `lane.verifyCommands` (`internal/orchestrate/lane.go`): task verify, phase review
  fix, integration after a parallel group, and the final gate. With `teams > 1`, several lanes call it at once.
- **Check rows.** `CheckState` (`internal/orchestrate/state.go`) holds `queued` (seeded, not started), `running`,
  `passed`, `failed`, `skipped`. `seedChecks` writes queued rows and `checkProgress` maps each gate report onto a row.
  Readers: `CheckLine`/`checkGlyph` (every Go view), `runview.checkRows` (marks a `running` row `canceled` when the run
  is not running), the feed wire for `status --json`, `watch/render.go` (line color), the TUI verify chip, and
  `checkPills`/`checkGlyph` in `internal/herdr/mod/panel.js`.
- **Config.** `config.VerifyConfig` has `Fix`, `Checks`, `MaxFails`, `Parallel`. `config.CheckConfig` has `Name`, `Run`,
  `Quick`, `Paths`. User config lives at `~/.config/good-vibes/config.toml` on macOS and Linux. There is no user state
  directory helper yet; caches use `os.UserCacheDir`.
- **Dependency.** `reuse-check-results` adds a binary command that agents use to run a configured check, through the
  same runner as the gate, and a result store that can answer a check without running it. This design calls that command
  "the agent check command".

```mermaid
flowchart LR
  subgraph Run A
    LA[lane verifyCommands] --> GA[gate.Run] --> SA[sh -c check]
    WA[worker shell] --> RA[raw go test]
  end
  subgraph Run B
    LB[lane verifyCommands] --> GB[gate.Run] --> SB[sh -c check]
  end
  SA --> CPU[(cores)]
  SB --> CPU
  RA --> CPU
```

## Approach

### Claim primitive

Extract the flock-and-owner code from the run lock into a small package, `internal/claim`:

```go
// Try takes an exclusive, non-blocking claim on path. ok is false when a live
// process holds it; owner is then whatever that process wrote.
func Try(path string, owner any) (c *Claim, ok bool, err error)
func Read(path string, owner any) error // reads without claiming
func (c *Claim) Release() error
```

`orchestrate.Store.Lock` becomes a thin wrapper and keeps its error text. One flock implementation serves the run lock
and the slots.

### Slot pool

New package `internal/slots`. A pool is a directory and a count:

```go
type Holder struct {
    PID     int    `json:"pid"`
    Host    string `json:"host"`
    Project string `json:"project"` // project root
    Change  string `json:"change"`
    Run     string `json:"run"`
    Role    string `json:"role"`    // "gate", "final gate", "worker"
    Check   string `json:"check"`
    Started string `json:"started"`
}

type Pool struct{ Dir string; Count int }

// Acquire blocks until a slot is free and this caller is first in line, or ctx
// ends. waiting is called when it starts waiting and again when the holder it
// waits behind changes.
func (p Pool) Acquire(ctx context.Context, me Holder, waiting func(Holder)) (*Slot, error)
func (s *Slot) Release() error
```

The directory is `<state>/good-vibes/slots/`, where `<state>` is `$XDG_STATE_HOME` or `~/.local/state` on macOS and
Linux, through a new `config.UserStateDir` helper. A state directory, not a cache directory, because a cache cleaner
that deletes a held slot file would let a second process claim a new file at the same path.

Slots are files `slot-0` to `slot-<Count-1>`. A holder claims one with `claim.Try` and writes its `Holder`. The kernel
frees it on exit.

Waiting is first come, first served. A waiter writes a ticket file `wait-<unix-nanos>-<pid>` and claims it. It may take
a free slot only when no older ticket is held by a live process. A ticket whose `claim.Try` succeeds belongs to a dead
process, so the scanner removes it. Polling runs every 250ms. Context cancel releases and removes the ticket. Each
caller holds at most one slot, and an acquire never happens while holding a slot, so there is no deadlock.

```mermaid
sequenceDiagram
  participant A as Run A check
  participant P as slots dir
  participant B as Run B check
  A->>P: claim slot-0, write holder
  B->>P: write + claim wait-1001-B
  B->>P: slot-0 busy, older tickets: none
  B-->>B: waiting(holder = A)
  A->>P: release slot-0
  B->>P: claim slot-0, write holder
  B->>P: remove wait-1001-B
```

On a non-Unix build the pool is a no-op that always grants. Runs already refuse to start there.

### Config

```toml
[implement]
check_slots = 1          # machine-wide heavy checks at once; 0 turns the pool off
check_slot_agent_wait = "60s"

[[implement.verify.checks]]
name = "docs"
run = "good-vibes docs lint"
light = true             # runs without a slot
```

- `check_slots` belongs in user config, because it describes the machine. A project may set it, and the docs say why not
  to. Two processes with different counts each look at their own range of slot files, so the effective limit is the
  larger count. That is acceptable and documented.
- `light` is a `CheckConfig` field. A light check never waits. The default is heavy, so an unknown check is treated as
  expensive.
- The `fix` step holds one slot for all its commands, because fix commands are usually formatters or linters over the
  whole tree.

### Gate hook

`gate` stays free of the pool. `gate.Options` gets one hook:

```go
// Acquire is called before a check or the fix step runs. It returns a release
// func, or an error when ctx ends. waiting reports the holder in front.
Acquire func(ctx context.Context, check config.CheckConfig, waiting func(holder string)) (release func(), err error)
```

`gate.Waiting` joins the statuses. `runCheck` reports `Waiting` with `Holder` set when the hook says it is waiting,
reports `Running` only once it holds a slot, and starts `Duration` there. `CheckResult` gains `Waited time.Duration` and
`Holder string`. The verify log line reads `test (passed, 57s, waited 1m12s behind weekly-pick-flow)`. An error from
`Acquire` makes the check `Failed` with output `canceled`, as a canceled check is today. A light check calls no hook.

`lane.verifyCommands` builds the hook from the run's pool and a `Holder` naming the project, change, run, role (`gate`
or `final gate`), and check. Task verify, integration, and the final gate all pass through it, so lanes and the final
gate share the pool with no extra code. A parallel gate asks once per heavy check. With one slot, those checks run one
after another, and light checks run at once.

```mermaid
stateDiagram-v2
  [*] --> queued: seedChecks
  queued --> skipped: no path matches
  queued --> running: light check
  queued --> waiting: heavy, slot busy
  queued --> running: heavy, slot free
  waiting --> waiting: holder changes
  waiting --> running: slot acquired
  waiting --> failed: canceled (Ctrl-C, stop)
  running --> passed
  running --> failed
  waiting --> canceled: read while run not running
  running --> canceled: read while run not running
```

### Rows and views

`CheckState` gains `WaitingOn string` (`json:"waiting_on,omitempty"`), set while `State` is `waiting`. The text names
the holder as `<change> · <check>`, with the project's base name in front when it is a different project
(`parlay-club/weekly-pick-flow · test`), and `worker` in place of the check when an agent holds it.

- `CheckLine` draws a waiting row as `test ◌ behind weekly-pick-flow · test`. `◌` joins the shared glyph alphabet in Go
  and in `panel.js`.
- `runview.checkRows` marks a `waiting` row `canceled` when the run is not running, as it does for `running`.
- The feed carries `waiting_on`. The panel pill shows `◌ test` with the holder in its tooltip text; the watch line
  colors waiting yellow, like running.
- The run summary and the reviewer summary print the wait next to the check when it was over one second.

### Agent check command

The agent check command from `reuse-check-results` takes the same pool with role `worker`. Two differences from the
gate:

- A reused result answers without a slot.
- It waits at most `check_slot_agent_wait`. Harnesses kill long tool calls on their own clocks (some at two minutes), so
  an agent cannot wait as long as the binary can. When the wait runs out, the command runs the check without a slot and
  prints `ran without a check slot: busy behind <holder>`. The gate, which is the check of record, always waits.

Because that wait is bounded, it stays inside the agent's turn and counts toward `call_timeout`. That replaces the
proposal's "the wait does not count toward the agent's timeout": excluding it would mean a pausable deadline fed by a
child process, for at most a minute of saving.

### Rejected options

- **Blocking `flock` per slot.** It cannot be canceled by a context and gives no order between waiters.
- **A daemon that schedules checks.** One more process to start, crash, and upgrade, for what files and the kernel
  already do.
- **Lowering tool parallelism per run.** Language-specific, and it idles the machine when only one run is going.

## Verification

- Pool: one slot and two acquirers run in order; three waiters are served oldest first; a canceled waiter's ticket is
  gone and the next waiter proceeds; a holder process killed with `SIGKILL` frees its slot; a dead waiter's ticket is
  skipped and removed; `Count = 0` always grants.
- Run lock: existing lock tests pass unchanged after the move to `internal/claim`, including the error text.
- Gate with a fake hook: two parallel heavy checks run one after another; a light check runs at once; `Duration`
  excludes the wait and `Waited` records it; cancel while waiting yields `canceled`; progress reports `waiting` with the
  holder, then `running`.
- Two runs end to end: two temp projects, each gate with one heavy check `sleep 2`, started together with
  `check_slots = 1`. The second run's row shows `waiting` behind the first, each check reports about 2s, and the pair
  finishes in about 4s. With `check_slots = 2` both finish in about 2s.
- Lanes: a `teams = 2` fixture shows one lane waiting behind the other's gate.
- Ctrl-C during a wait stops the run and leaves no ticket or held slot.
- Views: `CheckLine`, `runview` (waiting read as canceled on a stopped run), the feed golden, the watch line, and
  `herdr-app check` on the panel all show the new state.
- Agent command: a busy slot past `check_slot_agent_wait` runs the check anyway and prints the notice; a reused result
  takes no slot.
- Standard: `go test ./...`, `golangci-lint run ./...`, `good-vibes docs lint`.

## Risks

- **A wedged holder blocks every run.** A check that hangs keeps its slot for as long as it hangs. The waiting row names
  the holder, so a person can find and stop it. If this bites, add a per-check timeout later; it is out of scope here.
- **Slower single runs.** With one slot, a parallel gate's heavy checks now run one after another. In this repo that
  adds lint's 4s to each verify. Marking fast checks `light` recovers it, and the docs say so.
- **Mismatched counts.** Projects that set different `check_slots` values share the larger limit. Documented; a
  user-level setting avoids it.
- **Deleted state directory.** Removing `~/.local/state/good-vibes/slots` while a check holds a slot lets a second
  holder in. Rare, and the next acquire recreates the directory.
- **Harness tool timeouts.** An agent whose shell tool times out mid-wait loses that call. The bounded wait keeps this
  rare; the agent sees the timeout and the gate still runs the check.

## TODO

### Phase 1: A machine-wide slot pool

Complexity: high (cross-process FIFO locking, cancellation, and crash cleanup)

Risk: high (a subtle locking bug blocks every run on the machine)

- [ ] Move the run lock's flock-and-owner code into `internal/claim` with `Try`, `Read`, and `Release`, and make
      `orchestrate.Store.Lock` a wrapper that keeps its behavior and error text. Existing lock tests pass unchanged.
- [ ] Add `config.UserStateDir` and `internal/slots`: `Pool.Acquire` with FIFO wait tickets, a `waiting` callback that
      names the holder, cancel by context, stale ticket cleanup, and a no-op pool on non-Unix and at `Count = 0`. Test
      ordering, cancel, a `SIGKILL`ed holder, a dead waiter, and the zero count.

### Phase 2: Gates wait for a slot

Complexity: medium (wires slot pool into gate, lanes, and views)

Risk: medium (changes check gate and feed/runview state)

- [ ] Add `implement.check_slots` and the `light` check field to config, defaults, and validation. Give `gate.Options`
      the `Acquire` hook and the `Waiting` status, start `Duration` after the slot is held, record `Waited` and `Holder`
      in the result and the verify log, and hold one slot for the fix step. Wire the hook in `lane.verifyCommands` so
      task, integration, and final gates share the pool. Test parallel heavy checks in order, a light check at once, the
      wait kept out of `Duration`, cancel while waiting, and a two-run end-to-end test with `sleep` checks. Docs: the
      new keys in `docs/reference/config.md` and the verify paragraph in `docs/concepts/orchestrated-runs.md`.
- [ ] Add the `waiting` row state with `waiting_on`: `◌` in `CheckLine` and the panel glyphs, `runview` reading a
      waiting row as canceled on a stopped run, the feed field, the watch color, and the wait in the run and reviewer
      summaries. Refresh the feed golden and run `herdr-app check` on the panel. Docs: the check line in
      `docs/concepts/orchestrated-runs.md` and the check pills in `docs/guides/herdr.md`.

### Phase 3: Agent checks share the pool

Complexity: low (reuses the Phase 1-2 slot pool for agent checks)

Risk: low (falls back to running without a slot past wait)

- [ ] Make the agent check command from `reuse-check-results` take a slot as role `worker`, skip the slot for a reused
      result, and add `implement.check_slot_agent_wait`: past it, run without a slot and print the notice. Test a busy
      slot past the wait, a reused result, and a holder line naming the worker. Docs: the agent check command's slot
      behavior and the new key.
