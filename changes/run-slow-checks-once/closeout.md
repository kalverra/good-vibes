# Close-out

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
