# Design: Keep every review round's verdict

## Context

Three packages touch review verdict files:

- `orchestrate` writes them. Task and phase reviews already carry the round: `lane.go` names them
  `review-t<task>-a<attempt>` and `review-p<phase>-a<attempt>`, with the reviewer number appended. The final gate
  (`final.go`) names each verdict `final-review-<reviewer>.md`, calls `os.Remove` on it before the turn, and reuses the
  name every round. The doc re-ask writes `final-review-<reviewer>-docs.md` the same way. `archiveFile` (`session.go`)
  copies each verdict into the project's `.good-vibes/runs/<id>/`, so a later round overwrites the copy there too.
- `runview` (`review.go`) reads verdicts by prefix and picks the newest by modification time. `finalReview` matches
  `final-review-*.md` and excludes `-docs.md`.
- `analyze` (`finding.go`) parses names with `finalFilePattern` (`^final-review-(\d+)\.md$`). That pattern yields no
  round, so `countRepeats` skips final findings (it needs `Round > 0`).

The gate's `GateState.Round` cannot number files. A resume resets it to 0 (`run.go`), and a resync replaces the whole
`GateState` (`resync.go`, `run.go`). The diff-packet stem `final-r<round>` and the prompt archive `final-r<round>-<n>`
reuse that number today, so a resumed gate can already write over an earlier round's packet.

Handoff reviews (`handoff-p<phase>-<n>.md`) run once per phase, outside any round loop, so nothing is lost there. The
comment on `laneReview` claims a `-r<round>-` handoff name that the code never writes. This change fixes the comment and
leaves the name alone.

```mermaid
flowchart LR
  GATE[final gate round N] -->|os.Remove, then write| WT["worktree: final-review-n.md"]
  WT -->|archiveFile| RUN[".good-vibes/runs/id/final-review-n.md"]
  RUN --> RV[runview: newest by mtime]
  RUN --> AN["analyze: finalFilePattern, round 0"]
```

## Approach

### One run-wide review number

Add a counter to the run record. A resume and a resync leave it alone:

```go
// FinalReviews counts final review rounds started in this run. It numbers
// their verdict files, logs, prompts, and diff packets, and it survives a
// resume and a resync, which reset the gate's own round.
FinalReviews int `json:"final_reviews,omitempty"`
```

At the top of each review round, the `review` closure in `finalGate` increments `r.run.FinalReviews` and saves the run.
It then passes that number to `finalReview` in place of `state.Round+1`. Every final artifact takes the number:

| Artifact | Before | After |
|---|---|---|
| Verdict | `final-review-<n>.md` | `final-review-r<k>-<n>.md` |
| Doc re-ask verdict | `final-review-<n>-docs.md` | `final-review-r<k>-<n>-docs.md` |
| Reviewer log | `final-review-<n>.log` | `final-review-r<k>-<n>.log` |
| Doc re-ask log | `final-review-<n>-docs.log` | `final-review-r<k>-<n>-docs.log` |
| Diff packet and prompt stem | `final-r<gate round>` | `final-r<k>` |

`k` is `FinalReviews`. `n` is the reviewer number. The `r<k>` shape matches the `-r<round>-` that task and phase reviews
already use, so readers keep one grammar.

```mermaid
sequenceDiagram
  participant G as finalGate review closure
  participant R as run record
  participant L as lane.finalReview
  participant A as archive
  G->>R: FinalReviews++ and save
  G->>L: finalReview(..., k)
  L->>L: write final-review-r<k>-<n>.md in the worktree
  L->>A: archiveFile to runs/id/final-review-r<k>-<n>.md
  Note over A: earlier rounds stay on disk
```

`os.Remove` stays. It now clears only a stale file of the same round, which a crashed turn can leave behind.

### Readers

- **`runview`.** `finalReview` already matches the prefix and excludes `-docs.md`, so the newest file by mtime is the
  latest round. Ties break on name, and `r10` sorts below `r9` as a string. Change the tie-break to compare the parsed
  `k`, and fix the `laneReview` comment.
- **`analyze`.** Widen `finalFilePattern` to `^final-review-(?:r(\d+)-)?(\d+)\.md$` and set `reviewMeta.round` from the
  first group. A legacy name parses with round 0, as it does today, so old runs still load and stay out of
  `countRepeats`. `roundKey` already keys on scope and run, so a final finding in round `k` that comes back in `k+1`
  counts toward `repeated_next_round`. Doc re-ask files stay out because the pattern does not match `-docs.md`.

```mermaid
flowchart LR
  F1["final-review-r1-1.md: changes"] --> AN[analyze]
  F2["final-review-r2-1.md: approve"] --> AN
  LEG["final-review-1.md: legacy"] -->|round 0| AN
  AN --> CL[clusters, counts]
  AN --> REP[repeated_next_round: r1 -> r2]
  F2 -->|newest| RV[runview, feed, watch, dashboard]
```

### Rejected

- **Scanning the run folder for the highest `k`.** It needs no state, but a turn that crashed before archiving would
  reuse a number, and two readers would derive the same fact.
- **Keeping the counter on `GateState`.** A resync replaces that struct.
- **Renaming handoff verdicts too.** They have no rounds, so a rename would touch three readers for no data.

## Verification

- `orchestrate`: a run with one rejecting and one approving final review leaves both `final-review-r1-1.md` and
  `final-review-r2-1.md`, with their logs, in the run folder. A resume between the rounds keeps counting and writes
  `r2`, not a second `r1`. A resync before the gate keeps the counter. A doc re-ask in round 2 writes
  `final-review-r2-1-docs.md`. The diff packet for each round sits under `diffs/final-r<k>/`.
- `runview`: with `r9` and `r10` files written at the same mtime, `finalReview` returns `r10`. A folder holding only a
  legacy `final-review-1.md` still returns it.
- `analyze`: a fixture with a rejecting `r1` finding and the same finding in `r2` reports `repeated_next_round` of 1 for
  the final scope. A legacy fixture keeps its current counts. Coverage counts every round's file.
- `state`: a saved run without `final_reviews` loads with 0, and a run that saves it round-trips.
- End to end: run a small change with a final reviewer told to reject once. `good-vibes analyze --change <slug>` reports
  the round-1 finding, and `good-vibes status <slug>` shows the approving verdict.
- `go test ./...`, `golangci-lint run ./...`, `good-vibes docs lint`.

## Risks

- **A reader still on the old name.** Something outside the three packages could glob `final-review-<n>.md` exactly.
  `rg 'final-review' internal` finds only the writers and readers above. The herdr mod reads the status feed, not the
  files.
- **A resumed run started on an older binary.** It has no counter and starts at 1. Its earlier rounds kept the legacy
  name, so nothing collides.
- **More files per run.** It adds one verdict and one log per extra round, a few KB each.

## TODO

### Phase 1: Number every final review round

Complexity: low (follows the round naming task reviews already use, with one counter threaded through the final gate)

Risk: low (run-folder files only; orchestrate, runview, and analyze tests parse every name)

- [x] Add `FinalReviews` to the run record, increment and save it at each final review round, and name the verdict, doc
      re-ask, logs, and diff packet with `r<k>`. Break `runview`'s same-mtime tie on the parsed round, and fix the
      `laneReview` comment. Docs: update the final gate file names in `docs/concepts/orchestrated-runs.md` and add the
      `final_reviews` field to `docs/reference/run-state.md`.
- [x] Teach `analyze` the round in final verdict names, so final findings count every round and feed
      `repeated_next_round`. Docs: say in `docs/guides/analyze-reviews.md` that runs before this change keep only the
      last final verdict, so their final findings are partial.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
