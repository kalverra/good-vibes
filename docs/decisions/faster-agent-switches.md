---
id: adr-faster-agent-switches
title: Cut the dead time between agent turns
type: decision
summary: "Trust a harness's own turn-end record and start the next turn's agent during verify, so a switch costs seconds instead of 20 to 30."
last_verified: "2026-11-11"
---

# Cut the dead time between agent turns

## Context

Every task starts a fresh worker agent. That keeps context small and is cheaper than carrying it (see
`phase-notes-from-tasks` for the numbers). But each switch costs time where nothing useful happens.

In run `20261111-190140-usage-breakdown`, the Herdr runner switched agents nine times. Each switch took 20–30s on top of
any verify time:

- **A fixed 15s quiet window.** After an agent goes idle, the settle guard waits 15s with no new activity before the
  turn counts as done. It does this even when the harness has already said the turn is over.
- **Serial stop, start, and ready.** The next agent is stopped (up to 10s), started, and given 3s of a still screen
  before it gets its prompt. All of that starts only after verify and the checkpoint finish.

```mermaid
flowchart LR
  I[agent idle] --> Q[15s quiet] --> V[verify + checkpoint]
  V --> S[stop old agent] --> N[start new + 3s ready] --> P[send prompt]
```

## Goals and non-goals

**Why now:** the switch cost is paid on every task of every run, for every repo, and it grows with the number of tasks.
Cheap, small tasks, which the flow encourages, pay the most for it.

**Success looks like:**

- A turn whose harness reports a clear end counts as done within a second or two, not 15.
- The next agent is ready to take its prompt the moment verify and the checkpoint finish.
- No turn is settled early: an agent that goes idle and then wakes up is still waited for.

**Non-goals:**

- Changing when sessions start fresh. Task-scoped sessions stay.
- Phase handoffs, which `phase-notes-from-tasks` covers.
- Changing the headless runner, which pays no startup cost.

## Decision

```mermaid
flowchart LR
  subgraph Before
    I1[agent idle] --> Q1[15s quiet] --> V1[verify + checkpoint] --> S1[stop old] --> N1[start new + ready] --> P1[prompt]
  end
  subgraph After
    I2[agent idle] --> E2[harness end signal]:::new --> V2[verify + checkpoint] --> P2[prompt]
    E2 -.-> N2[start next agent during verify]:::new -.-> P2
  end
  classDef new fill:#d4f4dd,stroke:#2a7
```

1. **Trust a harness's own end signal.** Where a harness reports that its turn ended, use that and keep only the
   new-process check. Keep the quiet window as the fallback for harnesses that report nothing.
2. **Warm the next agent during verify.** Start the next task's agent as soon as the turn ends, while the gate runs. If
   verify fails, the current worker gets the fix turn as today, and the warm agent waits for its task.

This beats only shrinking the quiet window, because the window exists to catch harnesses that go idle and then wake up;
a real end signal is safer than a shorter guess. It beats reusing one agent and clearing its conversation, which
`optimize-worker-context` rejected because each harness clears differently. Effort is hard: it changes the runner's
agent lifecycle and turn-end rules, with timing, resume, and blocked-agent cases where a surface fix can lose a turn or
settle one too early.

## Consequences

A turn now settles in about 2s when the harness's own record confirms it ended, instead of always waiting 15s. Harnesses
that report nothing, and any record read that fails, keep the old window, so no turn waits longer than it did before.
The next worker or task-cadence reviewer starts while verify and the checkpoint run, and is adopted by the next fresh
turn when its harness, model, permissions, and start command match. In the target case the idle-to-prompt gap is
measured in seconds rather than 20–30.

The costs moved rather than vanished:

- **A second agent per role.** A spare takes a pane in the wall for the length of verify and review. The panel hides it
  from role pills, but people see it.
- **Wasted starts.** A spare warmed for a lineup that the boundary picker then changes, or for a review that is skipped,
  costs one agent start and sits idle until the run ends.
- **A polling read on the hot path.** The settle guard now runs `opencode session export`, or reads the whole Claude
  Code log, once a second while an agent is idle and unconfirmed. Claude logs can be several megabytes.
- **Fewer tools for orchestrated Claude roles.** `CronCreate`, `CronDelete`, `CronList`, `Monitor`, and `ScheduleWakeup`
  are disallowed so an `end_turn` record is final. Anyone relying on scheduled wakeups in an orchestrated role loses
  them.
- **Two names per role.** A live agent alternates between the base name and a `-b` name instead of always holding one.

We would revisit the OpenCode newest-session assumption first: the ledger and confirmer both read the newest session for
a worktree, so an OpenCode spare that creates a session before its first prompt would be read instead of the prompted
agent. This was not checked against a real spare.

## Alternatives considered

- **Shrink the quiet window for everyone.** The window exists for agents that go idle and then wake without a child
  process. A shorter timer settles them too early; a harness record is evidence, a shorter timer is a guess.
- **Name each task's agent after the task.** It removes the name clash that forces the stop before a fresh start, but it
  changes role naming in the panel and the docs, and a 30-task run leaves 30 names in history. Two alternating names are
  enough.
- **Warm by sending `/clear` to the live agent.** Every harness clears a conversation differently, which is why
  `optimize-worker-context` rejected reusing a session. A spare avoids that per-harness work.
- **Warm agents eagerly for every role and phase.** Warm starts are speculative; starting them without knowing the next
  turn's lineup spends agent starts on guesses. The lane computes exactly the next fresh session and warms only that.
- **Have the settle guard ask the harness on every idle poll regardless of process state.** New descendant processes
  already prove a turn is not over, so the record read waits for a quiet process table.
- **Keep the Claude self-wake tools and skip its confirmer.** That was the designed escape hatch. It was not taken, so
  Claude gets the 2s window at the cost of those tools in orchestrated roles.

## Implementation notes

- **Claude's log does not end at `end_turn`.** A real session writes a `system` `turn_duration` entry and a `cost-state`
  entry afterwards, and sub-agent entries mark a sidechain. The confirmer reads only assistant and user entries,
  skipping sidechains, or every turn would look unfinished.
- **A failed spare start is not stopped.** Stopping a name whose start failed could kill an unrelated agent holding it.
  The spare is left to the next run's startup sweep.
- **Fresh starts always use the base name.** Only spares take the alternate `-b` name, which keeps the name of the next
  turn deterministic after adoption.
- **Resume looks under both names.** A `ResumePending` turn checks the alternate name when the base name is missing, so
  an adopted spare that outlived a process restart still settles its turn.
- **The warm point is one place.** It sits immediately after a settled, unblocked worker turn. Phase fix turns do not
  warm (the last task already did), and an integration round starts the next phase's worker cold.
- **Group lanes warm only inside their own phase.** Another lane owns the next phase, so warming it would plant a spare
  under a name that lane does not adopt.
- **A record read error is permanent for that agent.** Per the design, one failed read puts that agent on the 15s window
  for the rest of the run rather than retrying every poll.
- **`Docs: none` tasks are skipped when picking the next worker,** because they run no worker turn.

Limits a maintainer will hit:

- **The OpenCode newest-session risk is unverified end to end.** A spare that creates a session before its first prompt
  makes the ledger and the confirmer read the spare's session. OpenCode warm starts should not be trusted until this is
  checked against a real spare; if it fails, either read by pin or stop warming OpenCode spares.
- **Claude's disallowed tool list is pinned to Claude Code 2.1.322.** A renamed or new self-wake tool silently reopens
  the early-settle hole.
- **Hooks and skills can still fire after `end_turn` without a child process.** The 2s wake checks are the only defense,
  which is the design's early-settle risk.
- **A single read disables confirmation for a whole agent for the run.** A transient file error during one poll costs
  15s on every later turn for that agent.
- **Spares live until the run ends, not until their lane does.** Group lanes and skipped reviews can hold an unused
  spare alive for the rest of the run.

## Follow-ups

- **Check the OpenCode newest-session assumption against a real warm spare, and read sessions by pin for both the ledger
  and the confirmer.** This is the one designed risk left unverified. If reading by pin is not possible, disable
  OpenCode warm starts.
- **Make the Claude confirmer incremental.** Track a byte offset into the session log and read only new lines, so an
  idle poll does not rescan a multi-megabyte file once a second.
- **Retry a failed record read a few times before disabling confirmation for the agent for the run.**
- **Revisit the disallowed self-wake tool list when Claude Code renames or adds a tool,** or find a way to detect a
  post-`end_turn` wake that a hook or skill causes without a child process.
- **Close a group lane's spare when that lane finishes,** rather than at run end.
- **Stop warming a reviewer spare before a review whose tests and docs tasks will skip it,** or discard that spare when
  the review is skipped.
