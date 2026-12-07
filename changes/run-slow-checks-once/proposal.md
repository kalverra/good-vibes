---
slug: run-slow-checks-once
status: implementing
created: "2026-12-05"
summary: Steer workers to run gate checks through the binary so the gate can reuse their passes, and let later final-gate attempts trust the test cache their own first fresh run filled.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-05T18:36:33Z"
area: review
complexity: medium
risk: medium
---

# Run each slow check once per real change

## Context

The `hold-blocked-turns` run (2026-12-05) took 1h34m. Commands the worker ran took 59m of it (43%), and gate checks took
another 11m. Much of that was the same suites run again with nothing to show for it.

**Workers run the gate's suites by hand.** The slowest commands of the run were all the worker's own:
`go test -race ./internal/orchestrate/ -count=1` twice (17m) and
`go test ./internal/orchestrate/ ./internal/cli/ -count=1` once (12m). These match the `race` and `test-runs` checks,
but the worker ran them raw instead of through `good-vibes verify`. So the gate recorded no pass and ran the suites
again. The `-count=1` the worker added also skipped Go's test cache, so every package ran even when the worker had
edited only one. The final worker said it "verified with ... go test -race ./..." before the gate ran the same `race`
check again.

**Every final attempt runs the whole race suite from scratch.** The final gate pins `GOFLAGS=-count=1`, so Go's cache
can't hand it a stale pass. That is right for the first attempt. But the final gate ran 9 attempts, and each one re-ran
every package under `-race`: about 1m40s each, 15m in total, with no reuse. Most fixes between attempts touched one or
two packages, or only docs.

```mermaid
flowchart LR
  W[worker runs suite raw, -count=1] -->|result lost| G[gate runs the same check]
  F1[final attempt 1: fresh race run] --> F2[attempt 2: full fresh run again]
  F2 --> F3[... attempt 9: full fresh run again]
```

## Goals and non-goals

Goals:

- When a worker runs a gate check, the gate reuses that pass if the inputs have not changed since.
- A worker uses a check's quick form, or `good-vibes verify`, instead of a raw full suite with the cache turned off.
- After the first fresh final attempt, later attempts run only the packages a fix affected, unless an input the test
  cache can't see has changed.
- On a run like `hold-blocked-turns`, worker command time and final-gate check time each drop by at least half.

Non-goals:

- Cutting the number of final-gate rounds. `converge-review-loop` does that.
- Making the test suites themselves faster. `fast-test-suites` covered that.
- Blocking raw commands. A worker may still run what it needs to debug a failure.

## Decision

Make the cheap path the obvious one for the worker, and let the final gate trust only the cache it filled itself.

```mermaid
flowchart LR
  subgraph Before
    B1[worker: raw suite, -count=1] -.->|lost| B2[gate reruns check]
    B3[every final attempt] --> B4[fresh full run]
  end
  subgraph After
    A1[worker: good-vibes verify or quick form]:::new --> A2[(recorded pass)]
    A2 -->|inputs unchanged| A3[gate reuses]
    A5[raw full-suite command seen]:::new -->|next prompt names the verify command| A1
    A6[final attempt 1: fresh run fills cache] --> A7[later attempts: cache in same environment]:::new
    A7 -->|input the cache can't see changed| A6
  end
  classDef new stroke-width:3px
```

**Workers.** The worker prompt names `good-vibes verify <check>` for each slow check and says the gate already runs the
full suite. When a transcript shows a raw command that matches a configured check, the binary already sees it in the
run's command record. The next worker prompt says what it cost and which verify command records the pass. The end-of-run
summary already lists this duplicate work, so the same detection drives the nudge.

**Final gate.** The first attempt of a final gate runs every check fresh, as the pin does today. After that the gate
runs in the same fixed environment, so the cache holds only results from this tree in this environment. Later attempts
use the cache, and Go reruns only the packages a fix affected. If a fix changes a file the check depends on but the test
cache can't see, the next attempt runs fresh again. Config says which checks may do this, so a project keeps the pin for
a check that reads outside state.

**Why this way.**

- Dropping `-count=1` from the final gate would bring back the stale-pass risk the pin was added for.
- Blocking raw test commands would stop a worker from debugging a failure.
- Only cutting rounds leaves each round paying for a full fresh suite.

**Why `medium` complexity.** It touches the worker prompt, the run's command record, and the final gate's attempt state.
The cache rule has to tell inputs the tool tracks from inputs it doesn't, per check.

**Why `medium` risk.** A wrong cache rule could let a stale pass through the final gate, the last automated check before
landing. The first fresh attempt and the per-check opt-out limit that, and fixture tests can force each path.
