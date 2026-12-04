# Close-out

## Overview

Every final review round now writes its own artifacts under a run-wide round number, `final_reviews`. `analyze` reads
all of them; `runview` still shows the newest.

```mermaid
flowchart LR
  subgraph Before
    B1[final round 1: changes] --> BV["final-review-1.md"]
    B2[final round 2: approve] -->|overwrites| BV
    BV --> BA[analyze sees round 2 only]
  end
  subgraph After
    C["run record: final_reviews = k"] --> A1["round 1 verdict, docs, logs, packet<br/>final-review-r1-1.md, final-r1/"]
    C --> A2["round 2 verdict, docs, logs, packet<br/>final-review-r2-1.md, final-r2/"]
    A1 --> AN[analyze counts every round<br/>and repeated_next_round]
    A2 --> AN
    A2 -->|newest| AV[runview, status, watch]
  end
```

## Consequences

- **Easier:** `analyze` sees the findings that forced a fix round, not just the approval that ended it. Final-scope
  findings now feed clusters, counts, and `repeated_next_round`.
- **Easier:** a run folder tells the whole story of its final gate. Each round keeps its verdict, doc re-ask, logs,
  prompt, and diff packet, so a later round cannot erase the evidence for why it exists.
- **Easier:** status readers need no special rule for the final gate. They pick the newest verdict by mtime, with a
  parsed-round tie-break, the same way they handle task and phase reviews.
- **Harder:** readers must accept two name forms for final verdicts. New files carry `r<k>`; legacy `final-review-<n>.md`
  files parse at round 0 and stay out of repeat counts.
- **Harder:** each extra round leaves one more verdict and one more reviewer log in the run folder, a few KB each.
- **Revisit:** whether pre-change runs should be backfilled from worker logs, and whether handoff reviews would need
  round names if they ever gain a round loop.

## Alternatives considered

- **Copy the old verdict aside before round two.** It keeps the data, but every reader needs a second rule to find the
  copy, and the folder no longer matches the task-review naming grammar. Rejected in favor of one round-in-the-name
  scheme.
- **Parse round-one findings out of the final worker log.** The findings are there today, but reading them depends on a
  terminal scrape that truncates at about 500 lines. Rejected as the source of record.
- **Scan the run folder for the highest `k`.** No state needed, but a turn that crashed before archiving would reuse a
  number, and two readers would each derive the same fact. Rejected for a saved counter.
- **Keep the counter on `GateState`.** A resume resets its round and a resync replaces the whole struct, so the counter
  would restart and overwrite packets. Rejected for a field on the run record.
- **Rename handoff verdicts too.** Handoffs run once per phase, outside any round loop, so a rename would touch three
  readers for no recovered data. Rejected; their names and readers stay as they were.

## Implementation notes

- The proposal said the change added no new state, but the gate's `Round` proved unusable: a resume resets it and a
  resync replaces it. The counter landed on the run record and is saved before each review round. A crash between that
  save and the turn can skip a round number, but it cannot reuse one.
- The proposal treated handoff reviews like the final gate. They do not have rounds; they run once per phase. Only the
  final gate's artifacts changed.
- Legacy runs remain readable without a migration. Their old verdict loads as round 0, `runview` still returns it, and
  their earlier rounds cannot be reconstructed from the run folder.
- Doc re-ask files sit outside the repeat count because the analyze pattern requires a whole-review name; the
  `-docs.md` suffix does not match.

## Follow-ups

- Decide whether to recover round-one final findings for pre-change runs from their final worker logs, or declare those
  runs permanently partial. The proposal measured about 170 findings across 52 runs.
- Use the new round record to compare doc findings before and after `docs-for-their-readers` lands, which is the question
  that motivated this change.
- Clear the pre-existing `summary-short` docs lint warning in `docs/decisions/release/build-version.md`.
- Add a `runview` case for a legacy verdict and a new verdict with the same mtime, so the fallback path is pinned.
