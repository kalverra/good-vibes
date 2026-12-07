---
slug: agent-effort-levels
run: 20261207-215101-agent-effort-levels
outcome: done
generated: 2026-12-07T22:49:18Z
---

# Run summary: agent-effort-levels

## Outcome

- Status: done
- Branch: agent-effort-levels
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)
- Final verdict: docs:claude@claude-sonnet-5-5 requested changes (issues: 0)

## Totals

- Tasks: 5 of 5
- Phases: 2
- Checkpoints: 6
- Duration: 53m17s
- Cost: $1.97
- Fresh input tokens: 975258
- Cache read tokens: 36468300
- Cache write tokens: 187466
- Output tokens: 203972

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 3234210 | $1.26 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 34600786 | $0.71 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 19m48s | 37% |
| Worker commands | 16m31s | 31% |
| Worker other | 5m18s | 10% |
| Gate checks | 7m51s | 15% |
| Review | 2m12s | 4% |
| Other | 1m38s | 3% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go test -race ./...` | test | 2 | 5m0s |
| `go run ./cmd/good-vibes verify --exec -- go test -race ./...` | other | 1 | 2m17s |
| `gofmt -w internal/orchestrate/turn.go internal/orchestrate/lane.go internal/orchestrate/closeout.go internal/orchestrate/policy.go internal/config/config.go internal/tui/catalog.go internal/tui/model_display.go internal/tui/form.go internal/tui/dashboard_render.go internal/cli/implement.go && go test ./internal/orchestrate ./internal/tui ./internal/config ./internal/cli -run 'Test'` | lint | 1 | 1m50s |
| `go run ./cmd/good-vibes verify test-runs` | other | 1 | 1m45s |
| `go test -short ./...` | test | 2 | 1m17s |

Duplicate work:

- `go test -race ./...`: 2 runs, 5m0s; the gate ran `race` 2 times, 4m38s.
- `go test -short ./...`: 2 runs, 1m17s; the gate ran `test` 5 times, 5m48s.
- `go run ./cmd/good-vibes docs names`: 4 runs, 13s; the gate ran `docs-names` 3 times, 9s.
- `go run ./cmd/good-vibes docs lint`: 13 runs, 11s; the gate ran `docs` 2 times, 5s.
- `go run ./cmd/good-vibes fix --fast --no-checks`: 2 runs, 9s; the gate ran `gv-fix` 7 times, 16s.
- `go run ./cmd/good-vibes docs generate --check`: 2 runs, 7s; the gate ran `docs-generated` 3 times, 12s.
- `go run ./cmd/good-vibes docs fences`: 2 runs, 7s; the gate ran `docs-fences` 3 times, 12s.
## Phases

### Phase 1: Role effort parsing, resolution, and adapter forwarding

Tasks:

- [x] Export shared effort-level validation (`low`, `medium`, `high`, `xhigh`, `max`) in `internal/config`, add `Effort` to `orchestrate.Role` with `#<effort>` parsing and formatting in `ParseRole`/`Role.String`, and expose `effort` on `feed.Role`, with unit tests for parsing, invalid suffixes, reviewer deduplication, equality, and JSON round-trips.
- [x] Add `harness.SupportsEffort` and forward `Request.Effort` in `internal/harness`: map OpenCode batch effort onto `--model <model>#<effort>` (resolving `OpencodeDefaultModel` when `Model` is empty and warning when unavailable or interactive), add `{effort}` to `generic`, keep Claude's `--effort`, and keep `agy` ignoring separate effort, with adapter unit tests.
- [x] Wire `Role.Effort` through every orchestrated turn builder (worker, task/phase reviewers, final worker, final reviewers and docs pass with `implement.final.effort` fallback, close-out, and `warmRole`), add `--effort` for single-session `good-vibes implement`, honor `Role.Effort` precedence in `good-vibes consult`, add orchestrator and CLI tests, and update `internal/config/defaults.toml` comments and `docs/concepts/implement-sessions.md` for role effort syntax and adapter behavior.

Phase totals: 3 checkpoints, 20m46s, $0.28, 9914665 input / 80617 output / 9506402 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Export shared effort-level validation (`low`, `medium`, `high`, `xhigh`, `max`) in…

- Exported `config.EffortLevels` and `config.ValidateEffort` and routed config validation through them.
- Added `Effort` to `orchestrate.Role` with `#<effort>` parsing in `ParseRole` and formatting in `Role.String`.
- Added `Effort` to `feed.Role` and copied it from resolved worker and reviewer roles.
- Added tests for role parsing (valid, invalid, and empty suffixes), formatting, effort equality, reviewer deduplication, JSON round-trips, feed output, and shared config validation.

### Task 2: Add `harness.SupportsEffort` and forward `Request.Effort` in `internal/harness`: map…

- Added `harness.SupportsEffort`, true for `claude`, `opencode`, and `generic`, false for `agy` and unknown names.
- OpenCode batch maps `Request.Effort` onto `--model <model>#<effort>`, falls back to `OpencodeDefaultModel` when the role names no model, warns when no model is available, and leaves a model id that already names a variant alone. Interactive mode warns that effort is ignored.
- Added `{effort}` to the generic adapter's placeholders; Claude keeps its `--effort`; Antigravity still ignores separate effort and relies on its model slugs.
- Added adapter tests for batch and interactive OpenCode effort, default-model resolution, missing-model and existing-variant cases, generic `{effort}` (set and empty), Antigravity ignoring effort, and `SupportsEffort`.

### Task 3: Wire `Role.Effort` through every orchestrated turn builder (worker, task/phase…

- Added `roleEffort` and a `turnRequest` fallback so worker, task/phase reviewer, handoff reviewer, final worker, final
  reviewer, final docs pass, docs re-ask, and close-out turns send their role's effort; final reviewers fall back to
  `implement.final.effort`, and `warmRole` pre-warms with the role's effort.
- Added `--effort` to `good-vibes implement` for a single session, with `--effort` winning over the selected role's
  effort. An orchestrated run, resume, or orchestrated `--print` rejects it with a message pointing at `#<effort>` on
  roles.
- Made `good-vibes consult` resolve effort as `--effort` > role `#<effort>` > `plan.advisor_effort`, and routed its
  check through `config.ValidateEffort`.
- Updated `internal/config/defaults.toml` comments and the implement session, orchestrated run, config, and command
  references for role effort syntax and adapter forwarding.
- Added orchestrator tests for per-turn effort, the final effort fallback, warm spares, and a resume that changes only a
  role's effort, plus CLI tests for single-session effort precedence, the orchestrated rejection, level validation, and
  consult precedence.

### Phase 2: Launchpad, Model Picker, Phase Customizer, and dashboard effort UI

Tasks:

- [x] Add `e` effort cycling (`default → low → medium → high → xhigh → max`) to `roleEditor` in `internal/tui/form.go` when `harness.SupportsEffort` is true, clear effort when switching to a harness without effort support (such as `agy`), preserve effort through catalog and custom model selection, and render the active effort and hint in the picker with Bubble Tea tests.
- [x] Render non-empty role effort on Launchpad rows, Phase Customizer cells, boundary picker rows, and dashboard component rows, with TUI tests covering new runs, resumed runs, mixed-effort run buffers, and narrow widths.

Phase totals: 3 checkpoints, 31m48s, $1.68, 27451712 input / 118935 output / 26725060 cache read / 187466 cache write tokens

Checkpoints: task-4, task-5, final Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Add `e` effort cycling (`default → low → medium → high → xhigh → max`) to `roleEditor`…

- Added an `effort` field to `roleEditor`, seeded from `Role.Effort` only when `harness.SupportsEffort` accepts the
  selected harness.
- Added `e` cycling through `default → low → medium → high → xhigh → max → default` and routed it as a no-op for
  harnesses such as `agy`.
- Cleared a role's effort when switching to a harness that cannot apply it, while keeping it through catalog refreshes,
  catalog model confirmation, and custom model entry.
- Rendered the active effort and an `e effort` hint in the picker, and surfaced
  `OpencodeInteractiveEffortWarning` alongside the existing OpenCode model warning.
- Added Bubble Tea tests for cycling, the `agy` no-op and clear, effort preservation through catalog and custom model
  selection, and the OpenCode effort warning.

### Task 5: Render non-empty role effort on Launchpad rows, Phase Customizer cells, boundary picker…

- Appended each role's non-empty effort to its label in `styledRoleLabel`, `RolePills`, and `launchpadModelName`, so the
  Launchpad controls and schedule, boundary picker, and Phase Customizer cells all name the level.
- Appended effort in `RoleLabel` and the dashboard's `roleDisplayName`, so `COMPONENTS` rows and activity lines show the
  same name the pickers do.
- A harness-default role with an effort reads `harness · <effort>` instead of repeating `default`; `agy` and unknown
  harnesses hide a separate effort because their labels or model slugs cannot apply it.
- Added TUI tests for a new run, a resumed roster, mixed-effort run buffers, customizer overrides, boundary rows,
  dashboard component rows, and narrow widths.
- Updated the implement-session, command, and config references to describe effort on rows and the picker's `e` key.

## Final gate

- Rounds used: 2; verify failures: 1
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/configuration.md — still true: the fix only reworded the `FinalConfig.Effort` comment in `config.go` and the final-gate prose in `defaults.toml`. The doc covers config merge order and names no effort or role keys, so nothing in it changed. (docs:claude@claude-sonnet-5-5)
- docs/guides/herdr.md — updated
