---
slug: trim-high-level-docs
run: 20261209-180416-trim-high-level-docs
outcome: done
generated: 2026-12-09T18:25:44Z
---

# Run summary: trim-high-level-docs

## Outcome

- Status: done
- Branch: trim-high-level-docs
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)
- Final verdict: docs:claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 4 of 4
- Phases: 2
- Checkpoints: 5
- Duration: 16m15s
- Cost: $1.07
- Fresh input tokens: 307419
- Cache read tokens: 9305466
- Cache write tokens: 146078
- Output tokens: 98182

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 1640050 | $0.83 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 8217095 | $0.25 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 8m7s | 50% |
| Worker commands | 1m53s | 12% |
| Worker other | 1m53s | 12% |
| Gate checks | 2m32s | 16% |
| Review | 1m2s | 6% |
| Other | 47s | 5% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go test ./internal/orchestrate/ ./internal/runview/ ./internal/gate/ ./internal/testkit/` | test | 1 | 1m1s |
| `go run ./cmd/good-vibes verify lint` | other | 1 | 13s |
| `go test -race ./internal/gate/` | test | 1 | 7s |
| `go run ./cmd/good-vibes check` | other | 1 | 7s |
| `go run ./cmd/good-vibes docs generate --check && go run ./cmd/good-vibes docs names && go run ./cmd/good-vibes docs fences && go run ./cmd/good-vibes docs lint` | other | 1 | 6s |

Duplicate work:

- `go run ./cmd/good-vibes docs lint`: 7 runs, 4s; the gate ran `docs` 3 times, 1s.
## Phases

### Phase 1: Cut and shorten the glossary

Tasks:

- [x] Remove the twelve code-only terms from `GLOSSARY.md` (Turn guard, May-touch policy, Whole-run test, Failure fingerprint, Checkpoint kind, Materialize, Time ledger, Usage rollup, Run policy, Phase state, In-flight, Review plan). Before each removal, make sure the code comment beside its type or function holds the fact, using the table in the design, and add comment lines where it does not. Re-search each term in living docs first; keep and shorten any term that turns out to be in use, and say so in the handoff.
- [x] Shorten every remaining glossary definition to at most three sentences plus its `_Avoid:_` line, longest entries first, following the shortening rules in the design. Keep every heading and `_Avoid:_` line unchanged. Leave `GLOSSARY.md` under 3,000 words.

Phase totals: 2 checkpoints, 9m34s, $0.15, 5220350 input / 55786 output / 5035134 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Remove the twelve code-only terms from `GLOSSARY.md` (Turn guard, May-touch policy…

- Removed all twelve code-only terms from `GLOSSARY.md`: Turn guard, May-touch policy, Whole-run test, Failure
  fingerprint, Checkpoint kind, Materialize, Time ledger, Usage rollup, Run policy, Phase state, In-flight, and Review
  plan. The term count is now 87.
- Added the missing facts to four code comments: `turnGuard` (runs on every outcome, a guard stop ends the run, a
  repaired turn warns), `checkpointKind` (the ten kinds and what a kind decides), `Run.Usage` (the one rollup with the
  unknown-cost, in-flight, and landed-lane rules), and `ReviewPlan` (the four status labels). `PhaseState` now names its
  three values.
- Checked the other seven comments named in the design; each already held its term's fact, so they were left alone.
- Every edit under `internal/` is a comment line, apart from `//nolint:gosec` directives in `internal/fsx/fsx.go` that
  silence a new lint finding on the package's deliberate 0644 and 0755 modes.
- Removed the broken link to this change's proposal from the cross-file-anchors ADR, since the change folder is
  temporary and rumdl fails on a link that points at it.

### Task 2: Shorten every remaining glossary definition to at most three sentences plus its…

- Cut every surviving definition to three sentences or fewer, longest first. Conflict forecast, Hold, Follow-up,
  Managed copy, Blocker, Gate, Fence check, and Base sync lost the most.
- `GLOSSARY.md` is 2,940 words, down from 4,265, and still holds 87 terms.
- Kept every heading, every `_Avoid:_` line, and the intro's rule about adding and removing terms. Only the definition
  prose changed.
- Dropped config fallbacks, file layouts, lock rules, and edge cases. The owning concept and reference docs or the code
  comments still state those facts.

### Phase 2: Trim the architecture prose and tighten its cap

Tasks:

- [x] Rewrite the prose under each `ARCHITECTURE.md` section to the keep column of the design's table, linking the orchestrated runs concept, the change lifecycle concept, and the Herdr guide where the table says. Leave every diagram and heading unchanged and total prose under 550 words.
- [x] Set `max_prose_lines = 10` in the `[docs.high_level.architecture]` table of `good-vibes.toml` and rewrite the comment above it to say the cap keeps the doc a map. Touch nothing else in that file. `good-vibes docs lint` passes.

Phase totals: 3 checkpoints, 4m48s, $0.88, 2992128 input / 27332 output / 2775682 cache read / 146078 cache write tokens

Checkpoints: task-3, task-4, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Rewrite the prose under each `ARCHITECTURE.md` section to the keep column of the…

- Cut `ARCHITECTURE.md` prose from 907 words to 514, under the design's 550 target, while leaving every heading and
  diagram untouched.
- Each section now states only the rules a diagram cannot draw: entry and flow keeps `cli`, `check`/`fix`, `closing`,
  and `upgrade`; invariants keeps every ownership rule, the `done` gate, run worktree truth, and the amends guard.
- Dropped ship's steps, publish's forge links, pre-check timing, the blocker and hold paragraph, interview and template
  detail, review-standards stacking, sync mechanics, and the Herdr banner actions.
- Linked the orchestrator loop to [orchestrated runs](docs/concepts/orchestrated-runs.md), the lens sections to
  [change lifecycle](docs/concepts/change-lifecycle.md#lenses), and kept the [Herdr](docs/guides/herdr.md) link.
- `good-vibes docs lint` reports no finding on `ARCHITECTURE.md`; `rumdl` finds no issue.

### Task 4: Set `max_prose_lines = 10` in the `[docs.high_level.architecture]` table of…

- Set `max_prose_lines = 10` in the repo's `[docs.high_level.architecture]` table.
- Rewrote the comment above it to say the cap keeps the doc a map, not a second guide.
- `good-vibes docs lint` passes: no error, and only the two pre-existing warnings (short ADR summary, orchestration area size).
- The diff to `good-vibes.toml` touches only that table and its comment.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/orchestrated-runs.md — still true: the fix only extends the `Result.Fingerprint` doc comment in `internal/gate/gate.go` to name the dropped durations, `ok <pkg> 0.3s` timing lines, and `(cached)` markers. No behavior changed. The concept still says a run stops on three identical verify failures, and it does not describe how the fingerprint is normalized. (docs:claude@claude-sonnet-5-5)
- docs/guides/herdr.md — still true: the only change under its `internal/runview` coverage is a comment on `PhaseState` that names its three values (done, active, queued). No behavior changed. The guide's panel, banner, **Open**, **Resume**, and dashboard text still matches the code, and it still owns the banner detail that ARCHITECTURE.md now drops and links to. (docs:claude@claude-sonnet-5-5)
