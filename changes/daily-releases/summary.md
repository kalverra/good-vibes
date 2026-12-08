---
slug: daily-releases
run: 20261208-010818-daily-releases
outcome: done
generated: 2026-12-08T01:13:02Z
---

# Run summary: daily-releases

## Outcome

- Status: done
- Branch: daily-releases
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)
- Final verdict: docs:claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 2 of 2
- Phases: 1
- Checkpoints: 2
- Duration: 4m30s
- Cost: $0.67
- Fresh input tokens: 255422
- Cache read tokens: 6316460
- Cache write tokens: 102773
- Output tokens: 36425

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 660064 | $0.52 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 6051016 | $0.15 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 3m49s | 81% |
| Worker commands | 15s | 5% |
| Gate checks | 2s | 1% |
| Review | 38s | 14% |
| Overlap | 14s | 5% |

Buckets overlap by this much because lanes ran in parallel; the Duration counts each lane once.

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go build ./... && go test ./internal/config/ ./internal/orchestrate/ -short -count=1` | build | 1 | 6s |
| `gofmt -w internal/config/config.go internal/config/config_test.go internal/orchestrate/state.go internal/orchestrate/policy.go internal/orchestrate/policy_test.go internal/orchestrate/policy_internal_test.go && go test ./internal/config/ ./internal/orchestrate/ -run 'TestLoadReviewBlockingDefaults` | lint | 1 | 6s |
| `gofmt -w internal/orchestrate/policy_internal_test.go && go test ./internal/config/ ./internal/orchestrate/ -run 'TestLoadReviewBlockingDefaults` | lint | 1 | 3s |
| `rg -n "hand-dispatched` | other | 1 | 0s |
| `git status --short && git diff --stat` | other | 1 | 0s |

## Phases

### Phase 1: Switch cut-release to a daily schedule with auto-computed bump

Tasks:

- [x] Update `.github/workflows/cut-release.yml` to run daily at 14:00 UTC (`0 14 * * *`), add `auto` as the default `bump` for scheduled runs and `workflow_dispatch` (keeping `patch` and `minor` as explicit overrides), add the `Resolve bump` step using `good-vibes release notes --to HEAD` (skipping notes before the first `v*` tag and refusing breaking ranges on explicit `patch`), update the scheduled CI skip summary to `"Skipped today."`, and verify with `actionlint`.
- [x] Update `docs/runbooks/release.md` and `AGENTS.md` to document the daily schedule, `auto` bump default and overrides, automatic `minor` bumps for breaking changes, and the ~2-day stalled-schedule check, then verify with `good-vibes docs lint` and `rumdl check`.

Phase totals: 2 checkpoints, 3m34s, $0.65, 6372501 input / 31738 output / 6055224 cache read / 102773 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Update `.github/workflows/cut-release.yml` to run daily at 14:00 UTC (`0 14 * * *`)…

- Changed `cut-release.yml` to run daily at 14:00 UTC (`0 14 * * *`).
- Added `auto` as the `workflow_dispatch` bump option and default, keeping `patch` and `minor` as explicit overrides.
- Added a `Resolve bump` step that maps the requested mode to `patch` or `minor`: `auto` takes `minor` when
  `good-vibes release notes --to HEAD` contains `## Breaking changes`, an explicit `patch` fails on the same range, and
  both skip the notes before the first `v*` tag.
- Fed the resolved bump to `tools/nexttag` and kept the existing no-op exit for a `HEAD` that already carries the tag.
- Changed the scheduled CI-gate skip summary to `"Skipped today."` and removed the old `Refuse a breaking patch` step,
  whose guard now lives in `Resolve bump`.

### Task 2: Update `docs/runbooks/release.md` and `AGENTS.md` to document the daily schedule…

- Rewrote `docs/runbooks/release.md` for the daily 14:00 UTC schedule, including the bump-resolution step that takes
  `minor` on a breaking range and `patch` otherwise.
- Documented `auto` as the dispatch default, with `patch` and `minor` as explicit overrides and the explicit `patch`
  guard against shipping a breaking change.
- Updated the breaking-change section, the daily CI-gate skip wording, and the stalled-schedule check from ~8 days to
  ~2 days with a `bump=auto` recovery dispatch.
- Replaced the `AGENTS.md` rule so a breaking change bumps the next scheduled or dispatched release to `minor`
  automatically.
- Regenerated `docs/llms.txt` after changing the runbook summary.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
