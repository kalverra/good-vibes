---
slug: shared-check-slots
status: designed
created: "2026-11-11"
depends_on:
    - reuse-check-results
area: review
complexity: high
risk: medium
---

# Share the machine's check capacity across runs

## Context

The run claim stops two processes from driving one change. Nothing coordinates runs of different changes, or lanes of
one run, that share a machine. Each one runs its gate and its agents' checks as if it had the machine to itself.

In run `20261111-190140-usage-breakdown`, a second run (in another project) was going for the whole hour. The same
checks on the same code took two to three times longer when they overlapped:

| Check | Fast run | Slow run |
|---|---|---|
| orchestrate tests | 50s | 99s |
| herdr tests | 24s | 82s |
| one herdr test alone | 1.6s | 90s |

Test runners like `go test` already use every core. Two at once make no more progress than one at a time; they just both
finish late. With `implement.teams` above `1`, one run does this to itself, because lanes run their gates in parallel.

```mermaid
flowchart LR
  A[run A gate] --> CPU[(all cores)]
  B[run B gate] --> CPU
  AW[run A agent tests] --> CPU
  BW[run B agent tests] --> CPU
```

## Goals and non-goals

**Why now:** parallel runs and teams are how the flow scales, and today scaling up makes each run slower without a clear
signal why.

**Success looks like:**

- Heavy checks from every good-vibes run on one machine share a small, configurable number of slots.
- A check that waits for a slot says so, `queued behind <change>`, in every view, and the wait does not count toward the
  check's time or the agent's timeout.
- A crashed process never holds a slot. The slot frees when its process exits, as the run claim does.
- Agents' checks run through the binary (from `reuse-check-results`) and take the same slots, so worker test runs count
  too.

**Non-goals:**

- Coordinating across machines or with CI.
- Limiting raw commands an agent runs outside the binary.
- Rate limiting model calls. Model time was not the bottleneck in the sampled run.
- Scheduling by priority or fairness beyond first come, first served.

## Decision

```mermaid
flowchart LR
  subgraph After
    A[run A gate] --> P{{machine check slots}}:::new
    B[run B gate] --> P
    AW[run A agent check via binary] --> P
    BW[run B agent check via binary] --> P
    P --> CPU[(all cores)]
  end
  classDef new fill:#d4f4dd,stroke:#2a7
```

Add a machine-wide pool of check slots in the user's state directory, built on the same claim mechanism as the run lock.
Every check that the gate or the agent check command runs takes a slot, and fast checks can opt out so a doc lint never
waits behind a test suite. The slot count is a user setting with a default of one heavy check at a time. Views show who
holds each slot.

This beats lowering each tool's own parallelism (such as `GOMAXPROCS` or `-p`), which is language-specific and leaves
the machine idle when only one run is going. It beats an OS-level priority, which still lets checks thrash each other.
It depends on `reuse-check-results` because that change routes agent checks through the binary, and without that the
pool would cover only half the load. Effort is medium: the claim mechanism already exists, but waiting, timeouts, and
reporting a queued check touch the gate and every view, and stale slots must never block a run.
