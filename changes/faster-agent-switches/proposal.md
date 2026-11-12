---
slug: faster-agent-switches
status: implementing
created: "2026-11-11"
effort: hard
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
  I[agent idle] --> Q[15s quiet] --> V[verify + checkpoint] --> S[stop old agent] --> N[start new + 3s ready] --> P[send prompt]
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
