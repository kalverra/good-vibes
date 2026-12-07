---
id: adr-run-slow-checks-once
title: Run each slow check once per real change
type: decision
summary: Steer workers to run gate checks through the binary so the gate can reuse their passes, and let later final-gate attempts trust the test cache their own first fresh run filled.
area: review
touched:
    - good-vibes.toml
    - internal/config
    - internal/gate
    - internal/orchestrate
    - internal/orchestrate/prompts
related:
    - config
    - configuration
    - orchestrated-runs
    - run-state
closed: "2026-12-07"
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

## Overview

A worker that repeats a gate's slow suite now gets told what it cost and which form records or warms a pass, and a final
gate that proved a check fresh once trusts that cache for later attempts in the same process. This repo opted in: `race`
and the three docs checks carry `fresh`, Go's cache is scoped to the run, and the `GOFLAGS = "-count=1"` pin is gone.

```mermaid
flowchart LR
  subgraph Before
    B1[worker runs suite raw] -.->|no recorded pass| B2[gate runs it again]
    B3[every final attempt] --> B4[full fresh suite]
  end
  subgraph After
    A1[slow hand run seen] --> A2[next prompt names cost and verify form]
    A2 --> A3[good-vibes verify records a pass<br/>--exec warms the run cache]
    A4[final attempt 1: fresh once] --> A5[(in-process store + run cache)]
    A5 --> A6[later attempt: reuse or cached run]
    A6 -->|fresh_paths moved or a check failed| A4
  end
```

## Consequences

- **Easier:** Later final attempts stop paying a full fresh race suite. A fix that touches one package lets Go rerun
  that package and its importers, and the verify log names `fresh` or `cached` so a person can see what a pass rests on.
- **Easier:** A worker that ignored the old hint now sees the exact command, run count, elapsed time, and the verify
  form to use in the next prompt, including `-count=1` as an extra flag to drop.
- **Easier:** A project can opt a check into reuse without touching the binary, and a check that reads outside state
  stays always-fresh by leaving `fresh` unset.
- **Harder:** The final gate now carries per-process state: a memory store, fresh marks, and two config keys with
  validation rules. Maintainers must reason about which inputs the tool's cache can and cannot see for each opted-in
  check.
- **Harder:** The run-scoped Go cache costs one cold race build on the first final attempt and a few hundred MB under
  `.good-vibes/runs/<id>/cache/go` until the run's state is cleaned up.
- **Revisit:** The hand-run nudge is still advice. If a run's summary keeps showing the same duplicate suites, the next
  step is a hard guard, which this change deliberately avoided.

## Alternatives considered

- **Pass the run's file store to the final gate.** Rejected: task-gate passes run in a different environment, and a pass
  saved before a resume would skip the fresh proof a resume owes.
- **Let `good-vibes verify race` record a final pass from the worker.** Rejected: the worker's shell is not the gate's
  fixed environment, so trusting it reopens the stale-pass gap the pin closed. `--exec` warms the cache without
  recording.
- **Run `go clean -testcache` against the shared `GOCACHE`.** Rejected: it avoids the cold build but wipes the test
  results of every other worktree and project on the machine.
- **Give each final gate its own `GOCACHE`.** Rejected: it pays the cold build on every gate entry, including each
  resume, rather than once per run.
- **Infer a check's family by tool, so every `go test` belongs to `test`.** Rejected as language-specific. Matching from
  the configured command's path boundary stays language-agnostic.
- **Drop `-count=1` from the final gate without a fresh-once rule.** Rejected: it brings back the stale-pass risk the
  pin existed to prevent.
- **Block raw test commands.** Rejected: a worker must still be able to run what it needs to debug a failure.
- **Only cut the number of final rounds.** Rejected as incomplete: it leaves every surviving round paying for a full
  fresh suite.

## Implementation notes

- **Fresh runs had to prove themselves twice over.** The design had a check with `fresh` still consult the store when
  its inputs matched. Round-1 review found two holes: a resync could reuse a cached pass against a moved base, and a
  `fresh_paths` change could still hit a matching stored pass. A fresh run now skips the store lookup but records its
  pass, and resync passes every opted-in check to `freshRunAll` with no store. A gate test fails if only the plain
  command can pass.
- **The design did not name the marker that separates a task gate from a fresh-once gate.** The implementation uses a
  non-nil `gate.Options.FreshRun`; under that map a check without `fresh` gets no store at all. A future caller that
  passes a store without `FreshRun` gets task-gate semantics, so the marker is a maintainer-facing invariant.
- **`finalVerify` was split out of `finalGate`.** That gave a test a seam to drive fresh, then reused, then fresh again
  on a new runner, which is the resume rule. The split is worth keeping.
- **A custom `implement.prompts.final_worker` template only gets the hand-run section if it includes
  `{{.HandRunsText}}`.** The other worker prompts are built in Go and always carry it.
- **Final verify `env` pins also reach the built-in `gv-fix` check**, not just the project's checks. The run-cache
  `GOCACHE` therefore applies to that check too.
- **The plan's end-to-end observation was not made.** Implementation exercised config load and `config show --origin`; a
  second real final attempt logging `race (passed, cached, …)` is still unobserved. Gate tests cover every transition,
  but the first real cached attempt will be the proof that Go's cache behaves as expected in this repo.
- **`docs/concepts/orchestrated-runs.md` hit its 250-line cap**, so it carries a `budget` block with a reason instead of
  dropping the fresh-once explanation.

## Follow-ups

- Observe a real second final attempt on this repo and confirm `race (passed, cached, …)`; if Go still rebuilds broadly,
  add `fresh_paths` for the inputs it misses or narrow the `fresh` command.
- Make run-scoped caches visible and reclaimable: report `.good-vibes/runs/<id>/cache` size in run status or cleanup so
  a few hundred MB per run does not accumulate unnoticed.
- Make the hand-run nudge unconditional for custom final-worker templates, or validate at config load that a custom
  template includes `{{.HandRunsText}}`.
- Remove the `inherit = true` footgun by making final-only config validation structural, so a new
  `VerifyConfig.validate` call site cannot accept `fresh` on a task gate by omission.
- If duplicate hand runs persist in end-of-run summaries after this lands, propose the hard guard the proposal deferred.
- Split or re-budget `docs/concepts/orchestrated-runs.md` so the next change does not need another budget exception.

## Docs checked

- docs/concepts/configuration.md — still true: the config diff only adds `fresh` and `fresh_paths` to a check, with
  validation, and updates default prose. The doc covers layer order, env var naming, profiles, and the user file path,
  and none of that changed. Check keys live in `docs/reference/config.md`, which the change already updated.
  (docs:claude@claude-sonnet-5-5)
