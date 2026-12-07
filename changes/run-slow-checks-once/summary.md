---
slug: run-slow-checks-once
run: 20261207-183248-run-slow-checks-once
outcome: done
generated: 2026-12-07T19:12:49Z
---

# Run summary: run-slow-checks-once

## Outcome

- Status: done
- Branch: run-slow-checks-once
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)
- Final verdict: docs:claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 3 of 3
- Phases: 2
- Checkpoints: 4
- Duration: 36m2s
- Cost: $1.78
- Fresh input tokens: 699681
- Cache read tokens: 43369531
- Cache write tokens: 195223
- Output tokens: 174434

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 1992097 | $1.13 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 42446772 | $0.65 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 17m19s | 48% |
| Worker commands | 10m34s | 29% |
| Worker other | 1m22s | 4% |
| Gate checks | 3m42s | 10% |
| Review | 2m0s | 6% |
| Other | 1m5s | 3% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go test ./internal/gate ./internal/orchestrate ./internal/config` | test | 2 | 1m43s |
| `go test ./internal/gate/ ./internal/config/ ./internal/orchestrate/` | test | 2 | 1m43s |
| `go test ./internal/orchestrate/ -count=1` | test | 2 | 1m33s |
| `go test ./internal/orchestrate/ ./internal/cli/` | test | 1 | 1m0s |
| `gofmt -w internal/gate/gate.go && go test ./internal/gate ./internal/orchestrate` | lint | 1 | 53s |

Duplicate work:

- `go test ./internal/orchestrate/ ./internal/cli/`: 1 run, 1m0s; the gate ran `test-runs` 2 times, 3m25s.
- `go test -short ./...`: 2 runs, 42s; the gate ran `test` 2 times, 1m56s.
- `go run ./cmd/good-vibes docs generate --check`: 2 runs, 5s; the gate ran `docs-generated` 2 times, 8s.
- `go run ./cmd/good-vibes docs names`: 1 run, 3s; the gate ran `docs-names` 2 times, 6s.
- `go run ./cmd/good-vibes docs lint`: 9 runs, 3s; the gate ran `docs` 2 times, 0s.
## Phases

### Phase 1: Nudge the next worker about hand runs

Tasks:

- [x] Nudge a worker that ran a configured check by hand: add `matchHandRun` with exact and family matching, the 60s floor, and extra-flag detection; save the turn's hand runs on the lane cursor as `hand_runs`; render `## Checks you ran by hand` from one writer in the task, gate-fix, phase fix, integration, and final worker prompts, then clear the field once sent. Document `hand_runs` in its struct comments (the run-state reference is generated), and add the nudge to "Worker sessions and prompt context" in `docs/concepts/orchestrated-runs.md`.

Phase totals: 1 checkpoints, 9m26s, $0.20, 13579670 input / 47694 output / 13386716 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Nudge a worker that ran a configured check by hand: add `matchHandRun` with exact and…

- Added `HandRun` and `Cursor.HandRuns` (`hand_runs`), plus exact and family matching in `matchHandRun`. A command equal to a check's full run counts at any duration; a family match needs the 60s floor. The longest family wins, configured `quick` forms are skipped, and extra flags such as `-count=1` are recorded.
- A worker turn saves its hand runs on the lane cursor, and the task, gate-fix, phase fix, integration, and final worker prompts render `## Checks you ran by hand` from one writer. The field is cleared when the prompt is built and the clear rides with the next step save.
- Added tests for matching, grouping, final-only marking, extra-flag detection, and the prompt section, and documented the nudge in `docs/concepts/orchestrated-runs.md`. The generated run-state reference now lists `hand_runs`.

### Phase 2: Let the final gate trust the cache it filled

Tasks:

- [x] Add `fresh` and `fresh_paths` to final verify checks: validate them (final only, `fresh_paths` needs `fresh`); add `gate.Options.FreshRun`, `CheckResult.Mode`, an exported `gate.InputDigest`, and `gate.MemoryStore`, keying a pass by `run` in either mode; give the final gate a per-process memory store and fresh marks that run `fresh` on the first attempt, after a `fresh_paths` change, and after a failure. Log `fresh` and `cached` beside each check. Expand a `{run_cache}` placeholder in final verify env values to a folder under the run's state directory. Reword the final worker's verify hint, update the `fresh`/`-count=1` prose in `internal/config/defaults.toml` that feeds the config reference, and update the "Final gate" section of `docs/concepts/orchestrated-runs.md`.
- [x] Opt this repo in: in `good-vibes.toml`, give the final `race` check `fresh = "go clean -testcache && go test -race ./..."`, give `docs-generated`, `docs-names`, and `docs-fences` `fresh` equal to their `run`, set `GOCACHE = "{run_cache}/go"` under `[implement.final.verify.env]`, and remove the `GOFLAGS = "-count=1"` pin and its comment, replacing it with one that explains the fresh-once rule and the run-scoped cache.

Phase totals: 3 checkpoints, 25m26s, $1.56, 30008708 input / 119178 output / 29345581 cache read / 195223 cache write tokens

Checkpoints: task-2, task-3, final Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Add `fresh` and `fresh_paths` to final verify checks: validate them (final only…

- Added `fresh` and `fresh_paths` to final verify checks, with validation that rejects them on a task gate and rejects `fresh_paths` without `fresh`.
- Added `gate.Options.FreshRun`, `CheckResult.Mode`, exported `gate.InputDigest`, and `gate.MemoryStore`, keying a stored pass by the check's `run` whichever form produced it.
- The final gate now keeps a per-process memory store and fresh marks: a check runs `fresh` on the first attempt, after a `fresh_paths` change, and after a failure, and reuses the pass otherwise.
- Final verify env values expand `{run_cache}` to a folder under the run's state directory, and the verify log prints `fresh` or `cached` beside each live check.
- Reworded the final worker hint, the `fresh`/`-count=1` prose in `internal/config/defaults.toml` (regenerated `docs/reference/config.md`), and the Final gate section of `docs/concepts/orchestrated-runs.md`.

### Task 3: Opt this repo in: in `good-vibes.toml`, give the final `race` check…

- Gave the final `race` check `fresh = "go clean -testcache && go test -race ./..."`, so a fresh pass clears the run's test results and then records new ones.
- Gave `docs-generated`, `docs-names`, and `docs-fences` `fresh` equal to their `run`, so an attempt whose docs and Go inputs did not move reuses them.
- Set `GOCACHE = "{run_cache}/go"` under `[implement.final.verify.env]` and removed the `GOFLAGS = "-count=1"` pin.
- Replaced the pin's comment with one explaining the fresh-once rule and the run-scoped cache.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/configuration.md — still true: the config diff only adds `fresh` and `fresh_paths` to a check, with validation, and updates default prose. The doc covers layer order, env var naming, profiles, and the user file path, and none of that changed. Check keys live in `docs/reference/config.md`, which the change already updated. (docs:claude@claude-sonnet-5-5)
