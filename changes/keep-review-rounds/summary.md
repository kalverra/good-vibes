---
slug: keep-review-rounds
run: 20261204-174046-keep-review-rounds
outcome: done
generated: 2026-12-04T17:55:36Z
---

# Run summary: keep-review-rounds

## Outcome

- Status: done
- Branch: keep-review-rounds
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 2 of 2
- Phases: 1
- Checkpoints: 2
- Duration: 12m14s
- Cost: $0.18
- Fresh input tokens: 219162
- Cache read tokens: 9989688
- Cache write tokens: 0
- Output tokens: 44462

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 10253312 | $0.18 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 4m59s | 41% |
| Worker commands | 4m11s | 34% |
| Worker other | 46s | 6% |
| Gate checks | 2m17s | 19% |
| Other | 0s | 0% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go test ./internal/orchestrate/ ./internal/cli/` | test | 1 | 58s |
| `go test ./internal/runview/ ./internal/orchestrate/` | test | 1 | 42s |
| `go test ./internal/runview/ ./internal/orchestrate/ -count=1` | test | 1 | 40s |
| `go test ./internal/runview/ ./internal/orchestrate/ -json 2>/dev/null` | test | 1 | 39s |
| `go test -short ./...` | test | 2 | 31s |

Duplicate work:

- `go test ./internal/orchestrate/ ./internal/cli/`: 1 run, 58s; the gate ran `test-runs` 1 time, 1m40s.
- `go test -short ./...`: 2 runs, 31s; the gate ran `test` 2 times, 1m56s.
- `go run ./cmd/good-vibes docs lint`: 3 runs, 3s; the gate ran `docs` 2 times, 0s.
## Phases

### Phase 1: Number every final review round

Tasks:

- [x] Add `FinalReviews` to the run record, increment and save it at each final review round, and name the verdict, doc re-ask, logs, and diff packet with `r<k>`. Break `runview`'s same-mtime tie on the parsed round, and fix the `laneReview` comment. Docs: update the final gate file names in `docs/concepts/orchestrated-runs.md` and add the `final_reviews` field to `docs/reference/run-state.md`.
- [x] Teach `analyze` the round in final verdict names, so final findings count every round and feed `repeated_next_round`. Docs: say in `docs/guides/analyze-reviews.md` that runs before this change keep only the last final verdict, so their final findings are partial.

Phase totals: 2 checkpoints, 11m14s, $0.16, 9653571 input / 37498 output / 9467848 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `FinalReviews` to the run record, increment and save it at each final review round, and name the verdict, doc re-ask, logs, and diff packet with `r<k>`. Break `runview`'s same-mtime tie on the parsed round, and fix the `laneReview` comment. Docs: update the final gate file names in `docs/concepts/orchestrated-runs.md` and add the `final_reviews` field to `docs/reference/run-state.md`.

- Added `FinalReviews` to the run record. The final gate increments and saves it before each review round, and passes it to `finalReview` instead of the gate's reset-prone `state.Round+1`.
- Named final verdicts, doc re-asks, reviewer logs, and diff packets with `r<k>` (`final-review-r<k>-<n>.md`, `final-review-r<k>-<n>-docs.md`, `final-r<k>`).
- Made `runview` break a same-mtime tie on the parsed final review round, so `r10` beats `r9`, and corrected the `laneReview` name comment.
- Updated `docs/concepts/orchestrated-runs.md` and `docs/reference/run-state.md` with the new names and the `final_reviews` field.
- Updated goldens and added tests for the resume counter, per-round verdict/log files, same-mtime ordering, and a round-2 doc re-ask.

### Task 2: Teach `analyze` the round in final verdict names, so final findings count every round and feed `repeated_next_round`. Docs: say in `docs/guides/analyze-reviews.md` that runs before this change keep only the last final verdict, so their final findings are partial.

- Widened `finalFilePattern` to `^final-review-(?:r(\d+)-)?(\d+)\.md$` and set each final finding's round from the first group, so `final-review-r<k>-<n>.md` verdicts now carry `k`.
- Final findings now take part in `countRepeats`, giving `repeated_next_round` final-scope evidence while legacy `final-review-<n>.md` files stay at round 0 and out of the count.
- Added parser, cluster, and build tests covering new and legacy names, a final round-1 finding that repeats in round 2, and coverage counting every round's verdict file.
- Updated `docs/guides/analyze-reviews.md` to say final rounds count toward repeats and that runs from before this change kept only the last final verdict, so their final findings are partial.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/guides/herdr.md — still true: it names agents (`<slug>-final-reviewer`) and says a review pill opens the newest final verdict. Both hold, because `runview` still picks the newest verdict and the agent names did not change. It names no final verdict file. (claude@claude-sonnet-5-5)
