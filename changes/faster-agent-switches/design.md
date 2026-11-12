# Design: Cut the dead time between agent turns

## Context

The Herdr runner hosts each role as one interactive agent. The orchestrate loop does not know about agents; it hands
each turn to a wrapped `harness.Adapter` and gets back a `harness.Result` with a session token.

```mermaid
flowchart LR
  lane[orchestrate lane] -->|Run req| ra[runner.roleAdapter]
  ra -->|ensure: stop + start| host[coreHost / legacyHost]
  ra -->|prompt| host
  host -->|hc run, send --wait, wait, get, kill, rm| hc[(herdr-core)]
  host --> guard[settleGuard]
  guard -->|ps -A| ps[(process table)]
  ra -->|SessionUsage| ledger[harness Ledger]
```

What a switch costs today, in order:

1. **Settle.** `coreHost.prompt` waits for `hc send --wait` to end the turn, then `settleGuard.settle` holds it until
   the agent has had no new descendant processes and no new turn for `defaultQuiet` (15s), polling once a second.
   Herdr's `idle` already comes from the harness itself (OpenCode's plugin reports `session.status` idle over the Herdr
   socket), so the 15s is not waiting for the harness. It guards against an agent that goes idle and wakes up again
   without a child process (a timer, a queued message).
2. **Verify and checkpoint** run in the lane. Nothing happens in Herdr meanwhile.
3. **Stop.** The next turn arrives with an empty session, so `roleAdapter.ensure` calls `host.stop`: `hc kill`, poll
   until the terminal is not live (bounded at 10s), then `hc rm`. The name must be free because agents are addressed by
   a fixed name per role: `<change>-<role>-phase<n>`.
4. **Start and ready.** `coreHost.start` runs `hc run --bg`, then `awaitReady` waits for 3s of an unchanged screen
   (bounded at 30s). A startup dialog reports `blocked` and returns at once.
5. **Prompt**, with `sendTurn`'s delivery check.

Measured in run `20261111-190140-usage-breakdown`: idle to next prompt was 20–30s per switch, about 15s of it the quiet
window and 9–10s stop, start, and ready.

Constraints:

- A role's agent name is fixed per phase. `hc` has no rename. The panel joins agents to roles by the `gv.run`,
  `gv.role`, and `gv.team` labels, not by name.
- Worker sessions are task-scoped: `approve` deletes `Sessions["worker"]`, so the next task's turn always starts a new
  agent. Fix rounds pass the session back and keep the agent.
- Session tokens live in runner memory. A Herdr resume clears saved sessions; only a `ResumePending` turn adopts a live
  agent.
- `harness.Ledger` already reads each harness's own record. OpenCode's record has an explicit turn end: an `idle`
  session message with `outcome: succeeded`, after an assistant message with `finish: stop`. Claude Code's session log
  ends a turn with an assistant entry whose `stop_reason` is `end_turn`. Antigravity has no known end record.
- The legacy multiplexer host has no PID or turn counter, and its settle guard never runs. It stays as it is.
- Orchestrate tests cannot build a Herdr runner, so the lane must reach new runner behavior through a small interface it
  can fake.
- The runner has no shutdown hook today. Desktop-app agents die with the run's terminal; a crashed process leaves them.

## Approach

### 1. Harness turn-end confirmation

Add an optional harness interface beside `Ledger`:

```go
// TurnEnder reads a hosted session's own record to confirm its turn ended
// after since. ok is false when the record says nothing either way.
type TurnEnder interface {
    TurnEnded(dir, session string, since time.Time) (ended, ok bool, err error)
}
```

`roleAdapter` registers a confirmer with the settle guard before each prompt, keyed by agent name, with the prompt's
send time and the session pin. `settleGuard.watch` then uses two quiet windows:

- `confirmedQuiet` (2s) once Herdr reports idle, no new processes are pending, and the confirmer returns `ended && ok`.
- `defaultQuiet` (15s) otherwise, exactly as today.

The confirmer can only shorten the wait. A false, unknown, or failed confirmation falls back to the 15s window, so no
harness waits longer than it does now. The wake checks (status back to `working`, turn counter moved) still run during
the short window, and a wake restarts the whole settle as today. The confirmer is called once when the agent first reads
idle and again each poll until it confirms; a read error warns once per agent and disables confirmation for that agent.

```mermaid
stateDiagram-v2
  [*] --> Working: prompt sent
  Working --> IdleUnconfirmed: Herdr reports idle
  IdleUnconfirmed --> IdleConfirmed: harness record shows turn end, no new processes
  IdleUnconfirmed --> Working: status working or turn moved
  IdleConfirmed --> Working: status working or turn moved
  IdleUnconfirmed --> Waiting: new descendant processes
  IdleConfirmed --> Waiting: new descendant processes
  Waiting --> IdleUnconfirmed: processes gone
  IdleConfirmed --> Settled: quiet for confirmedQuiet (2s)
  IdleUnconfirmed --> Settled: quiet for defaultQuiet (15s)
  Working --> Blocked: Herdr reports blocked
  IdleUnconfirmed --> Blocked
  Blocked --> [*]
  Settled --> [*]
```

Per harness:

| Harness | Turn end record | Confirmation |
|---|---|---|
| opencode | newest session for the dir has an `idle` message after `since`, with `outcome: succeeded`, and its last assistant message has `finish: stop` | yes |
| claude | the pinned session log's newest conversational entry after `since` is an assistant entry with `stop_reason: end_turn` | yes, only with self-wake tools off (see below) |
| agy, generic | none known | no; 15s window |

A real Claude Code log writes a `system` `turn_duration` entry and a `cost-state` entry after the assistant's
`end_turn`. The confirmer reads only assistant and user entries, so those bookkeeping lines do not reopen the turn.
A sidechain entry belongs to a sub-agent's conversation and is skipped too.

Claude Code can wake itself without a child process (scheduled wakeups, monitors). Its start command for orchestrated
roles adds those tools to the disallowed list, so an `end_turn` record is final. If the person prefers to keep those
tools, the Claude confirmer is left out and Claude keeps the 15s window.

OpenCode reads through the same CLI the ledger uses (`opencode session export`). The ledger already resolves "newest
session in dir"; the confirmer reuses that lookup and the warm-agent rule below (a warm OpenCode agent has not created a
session yet), so the newest session is still the prompted agent's.

### 2. Warm the next agent during verify

Start the agent for the next fresh session as soon as a worker turn settles, so its start and ready overlap verify,
review, and the checkpoint.

```mermaid
sequenceDiagram
  participant L as lane
  participant W as Warmer (runner)
  participant H as hc
  L->>L: worker turn settles
  L->>W: Warm(next worker spec)
  W-->>H: hc run --bg (spare name, gv.warm=1)
  W-->>W: awaitReady in background
  L->>L: verify, review, approve, checkpoint
  L->>W: Run(next task, empty session)
  W->>W: spare matches spec and is ready?
  W->>H: hc kill + rm old agent (background)
  W->>H: hc label spare gv.warm=0
  W->>H: send prompt to spare
```

**Seam.** The lane gets a `warmer` interface, implemented by `*runner.Runner` and faked in orchestrate tests:

```go
type warmer interface {
    Warm(ctx context.Context, role string, inner harness.Adapter, req harness.Request)
    Close(ctx context.Context) error
}
```

`Warm` never fails the run. It starts at most one spare per role name, in a goroutine bounded by the start limit, and
records the outcome. `Close` stops every spare and waits for the stops.

**Spare names.** A role's agent alternates between two names: the base name and the base name with `-b`, shortened by
the same rule as `agentName` so both fit in 32 characters. The adapter keeps the name of its live agent; a spare takes
the other one. Labels carry `gv.warm=1` while the agent is a spare, and the runner sets `gv.warm=0` when it adopts it.
The panel ignores `gv.warm=1` agents in role pills, so a spare never shows as the role's agent.

**What the lane warms.** After a worker turn settles and is not blocked, the lane computes the next worker turn that
will start a fresh session:

- another task in this phase: the same role, lineup, and name pair;
- the first task of the next sequential phase: that phase's roster lineup (`FindLineup`) and its phase role name;
- nothing for the final gate, a parallel group's start, or the last phase. Group lanes warm inside their own lane by the
  same rule.

Reviewers are warmed the same way when the phase cadence is `task` and the next review starts a new reviewer session.
With `change` cadence, no per-task reviewer runs, so nothing is warmed for reviewers.

**Adoption.** `roleAdapter.ensure`, when it would start a fresh agent, first asks the runner for a spare under this
role. It adopts the spare only when all of these match the request: harness, model, permissions, and the start command
the `Starter` builds. On adoption it takes the spare's pin, sets a new session token, resets the usage baseline, stops
the old agent in the background (bounded, warns on failure), and prompts the spare. On a mismatch it stops the spare and
starts fresh as today. A spare still starting when the turn arrives is awaited, not duplicated.

```mermaid
stateDiagram-v2
  [*] --> Starting: Warm
  Starting --> Ready: screen settled
  Starting --> BlockedSpare: startup dialog
  Starting --> Failed: start error or limit
  Ready --> Adopted: next fresh turn, spec matches
  Ready --> Discarded: spec mismatch, lineup changed, run ends
  BlockedSpare --> Adopted: next fresh turn (reported as an unprompted block)
  BlockedSpare --> Discarded: run ends
  Failed --> [*]: next turn starts fresh as today
  Adopted --> [*]
  Discarded --> [*]: hc kill + rm
```

**Failure and lifecycle cases:**

- **Verify or review fails.** The fix turn passes the session back, so `ensure` keeps the current agent. The spare stays
  ready for the task after approval.
- **Blocked spare.** A startup dialog on a spare does not stop the run during verify. Herdr already raises its own note.
  When the spare is adopted while still blocked, the turn returns an unprompted block, the same result a fresh blocked
  start gives today, and the run stops with the spare's name.
- **Run ends, stops, or Ctrl-C.** The run's shutdown path calls `Close` with a fresh 15s context (the run context may
  already be canceled), which stops every spare. No spare outlives the process on a clean exit.
- **Crash.** A spare can survive a killed process. `runner.New` sweeps `hc ls --label gv.run=<id> --label gv.warm=1` and
  stops what it finds before the run continues.
- **Resume.** Saved sessions are already cleared on a Herdr resume. A `ResumePending` turn settles in the live agent as
  today, and the sweep has removed old spares, so no spare is adopted across processes.
- **Legacy multiplexer.** `Warm` is a no-op; the host keeps today's behavior.

### Rejected options

- **Shrink the quiet window for everyone.** It exists for agents that wake without a process; a shorter guess settles
  those too early. A harness record is evidence, a shorter timer is not.
- **Name agents per task.** It removes the name clash but changes the panel's and the docs' naming everywhere, and a run
  with 30 tasks leaves 30 names in history. Two alternating names are enough.
- **Warm by sending `/clear` to the live agent.** Rejected in `optimize-worker-context`: every harness clears
  differently.

## Verification

- `go test ./internal/runner/... ./internal/harness/... ./internal/orchestrate/...`, `golangci-lint run ./...`,
  `good-vibes docs lint`, and `herdr-app check internal/herdr/mod`.
- Settle guard with a fake host and fake confirmer: confirmed idle settles after `confirmedQuiet`; an unknown or failed
  confirmation waits the full window; a wake during the short window restarts the settle; new processes hold the turn in
  both windows; a blocked status returns at once.
- OpenCode confirmer against a fixture export: `idle` after `since` with `finish: stop` confirms; an `idle` before
  `since`, a last message with `finish: tool-calls`, or no `idle` record does not.
- Claude confirmer against a fixture log captured from a real session: `end_turn` after `since` confirms; a later
  `tool_use` or `user` entry does not. The orchestrated start command carries the disallowed self-wake tools.
- Runner with a fake `hc`: `Warm` starts a spare under the alternate name with `gv.warm=1`; adoption relabels it,
  prompts it, and stops the old agent; a spec mismatch stops the spare and starts fresh; a spare still starting is
  awaited once; a blocked spare yields an unprompted block on adoption; `Close` stops every spare; `New` sweeps leftover
  spares by label.
- Lane with a fake warmer: warms after a settled worker turn, not after a blocked one; warms the next phase's roster
  lineup at the last task of a phase; warms nothing before the final gate; keeps the current agent for a fix round;
  calls `Close` on stop, on finish, and on context cancel.
- End to end in the Herdr desktop app with OpenCode: a three-task, two-phase change. From the OpenCode records and the
  run log, idle to next prompt is under 5s at every switch after verify, against 20–30s before. Ctrl-C during verify
  leaves no `gv.warm=1` terminal in `hc ls`. A run killed with `kill -9` during verify, then resumed, sweeps its spare.

## Risks

- **A turn settles early.** A harness writes its end record and then wakes without a process. Caught by the wake checks
  only during the 2s window. Notice: a worker transcript that continues after verify started, or a verify failure on
  files the agent was still writing. Mitigation: the confirmer is per harness and can be removed for one harness without
  touching the rest.
- **Newest-session confusion for OpenCode.** If a warm OpenCode agent creates a session before its first prompt, the
  ledger and the confirmer read the spare's empty session. Notice: a turn with zero usage, or confirmation that never
  arrives. The implementation checks this against a real spare before relying on it; if it fails, OpenCode spares are
  not started until the ledger can read by pin.
- **Orphan agents.** A crash between `Warm` and `Close` leaves a spare running and spending nothing but memory. The
  startup sweep removes it on resume; a run never resumed leaves it until the run's terminal closes.
- **Wasted warm starts.** A spare started for a lineup the boundary picker then changes is discarded. The cost is one
  agent start, a few seconds of CPU.
- **Two agents per role on screen.** In a wall layout a spare takes a pane while it warms. The panel hides it from role
  pills; the pane itself is visible for the length of a verify.

## TODO

Effort: hard (agent lifecycle, settle timing, and resume paths where a surface fix can settle a turn early or leak an
agent)

### Phase 1: Settle on the harness's own turn-end record

- [x] Add `harness.TurnEnder` and an OpenCode implementation that confirms a turn from its `idle` record and final
      `finish: stop` after the prompt time. Teach `settleGuard` a per-agent confirmer and the 2s confirmed window, with
      the 15s window as fallback, and register the confirmer from `roleAdapter` before each prompt. Test the guard's
      windows, wakes, processes, and blocked states with fakes, and the OpenCode confirmer against fixture exports.
      Docs: the settle paragraph in `docs/concepts/orchestrated-runs.md`.
- [x] Add the Claude Code confirmer from the pinned session log's `end_turn` entry, and add Claude's self-wake tools to
  the disallowed list in the orchestrated start command. Test against a fixture log captured from a real session.
  Docs: the per-harness table in `docs/concepts/orchestrated-runs.md`.

### Phase 2: Warm the next agent during verify

- [x] Add `Runner.Warm` and `Runner.Close`: a spare per role under the alternate name with `gv.warm=1`, adoption in
      `ensure` when harness, model, permissions, and start command match, background stop of the old agent, mismatch
      discard, a blocked spare reported as an unprompted block, and a startup sweep of leftover spares in `New`. Test
      each path with a fake `hc`.
- [x] Have the lane warm the next fresh worker after a settled worker turn, using the current lineup within a phase and
      the next phase's roster lineup at a phase's last task, and warm task-cadence reviewers the same way. Call `Close`
      on every way a run ends. Test with a fake warmer: warm points, fix rounds, the final gate, and stop paths. Docs:
      the runners section of `docs/concepts/orchestrated-runs.md`.
- [x] Hide `gv.warm=1` agents from the panel's role pills and note the spare pane in `docs/guides/herdr.md`. Validate
  with `herdr-app check internal/herdr/mod`.
