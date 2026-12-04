---
slug: empty-gate-guard
run: 20261204-201108-empty-gate-guard
outcome: done
generated: 2026-12-04T20:43:02Z
---

# Run summary: empty-gate-guard

## Outcome

- Status: done
- Branch: empty-gate-guard
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)
- Final verdict: docs:claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 2 of 2
- Phases: 1
- Checkpoints: 3
- Duration: 23m39s
- Cost: $1.92
- Fresh input tokens: 385223
- Cache read tokens: 20631825
- Cache write tokens: 423631
- Output tokens: 102144

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 3480674 | $1.60 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 18062149 | $0.32 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 7m46s | 33% |
| Worker commands | 5m24s | 23% |
| Worker other | 1m12s | 5% |
| Gate checks | 4m29s | 19% |
| Review | 2m48s | 12% |
| Other | 2m0s | 8% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go test ./internal/orchestrate/ ./internal/cli/ ./internal/tui/ ./internal/config/ -count=1` | test | 2 | 1m31s |
| `gofmt -w internal/orchestrate/gatecheck_test.go && go test ./internal/orchestrate/ ./internal/cli/` | lint | 1 | 1m3s |
| `cat >> internal/orchestrate/prepare_test.go <<'EOF' func TestPrepareStartReportsGateProblem(t *testing.T) { t.Parallel() tests := []struct { name string toml string flags map[string]string want bool }{ {name: "no checks", toml: startPlainTOML, want: true}, { name: "verify has a check", toml: startPlainTOML + ` [[implement.verify.checks]] name = "test" run = "go test ./..." `, }, { name: "only the final gate has a check", toml: startPlainTOML + ` [[implement.final.verify.checks]] name = "test" run = "go test ./..." `, }, { name: "the switch turns it off", toml: startPlainTOML, flags: map[string]string{"implement.require_checks": "false"}, }, } for _, tt := range tests { t.Run(tt.name, func(t *testing.T) { t.Parallel() cfg := startConfig(t, tt.toml, "", tt.flags) prepared, err := PrepareStart(StartRequest{ Config: cfg, Changes: startChangeStore(t, startDesign), Slug: "rate-limit-api", Machine: startMachine(), }) require.NoError(t, err) if !tt.want { assert.Nil(t, prepared.Gate) return } require.NotNil(t, prepared.Gate) assert.Contains(t, prepared.Gate.Text, "no project checks") }) } } EOF gofmt -w internal/orchestrate/prepare_test.go internal/orchestrate/gatecheck_test.go && go test ./internal/orchestrate/ ./internal/tui/ ./internal/cli/` | other | 1 | 56s |
| `go test -short ./...` | test | 2 | 27s |
| `gofmt -w internal/orchestrate/startplan.go internal/orchestrate/gatecheck_test.go internal/cli/implement.go internal/cli/start_plan_characterization_test.go internal/tui/form.go internal/tui/picker.go internal/tui/tui_test.go && go test ./internal/orchestrate/ ./internal/tui/ ./internal/cli/` | lint | 1 | 13s |

Duplicate work:

- `go test -short ./...`: 2 runs, 27s; the gate ran `test` 2 times, 57s.
- `go run ./cmd/good-vibes docs lint`: 3 runs, 2s; the gate ran `docs` 2 times, 1s.
- `go run ./cmd/good-vibes fix --fast --no-checks`: 1 run, 0s; the gate ran `gv-fix` 5 times, 6s.
## Phases

### Phase 1: Refuse a new orchestrated run with no project checks

Tasks:

- [x] Add `implement.require_checks` (default `true`) to config and `defaults.toml`, add `orchestrate.GateChecksProblem` and a `project checks` built-in check that `Start` runs before the recipe checks for new runs only, with tests. Set `require_checks = false` in the shared test config helper where fixtures start runs without checks. Add the row to the built-in check table in `docs/concepts/orchestrated-runs.md` and the key to `docs/reference/config.md`.
- [x] Add `PreparedStart.Gate`, print it as a `blocked:` line in `printRunPlan`, and render it on the start screen for orchestrated and profile choices, with characterization and form tests. Mention the refusal and `gv-configure` in step 5 of `docs/guides/getting-started.md`.

Phase totals: 3 checkpoints, 22m59s, $1.90, 21282762 input / 97913 output / 20495205 cache read / 423631 cache write tokens

Checkpoints: task-1, task-2, final Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `implement.require_checks` (default `true`) to config and `defaults.toml`, add `orchestrate.GateChecksProblem` and a `project checks` built-in check that `Start` runs before the recipe checks for new runs only, with tests. Set `require_checks = false` in the shared test config helper where fixtures start runs without checks. Add the row to the built-in check table in `docs/concepts/orchestrated-runs.md` and the key to `docs/reference/config.md`.

- Added `implement.require_checks` (default `true`) to `ImplementConfig`, `ProfileConfig`, and `defaults.toml`.
- Added `orchestrate.GateChecksProblem` and a `project checks` built-in check that `Start` runs for new runs only, before the recipe checks.
- Added config and orchestrate tests, including refusal with no run record, claim, or worktree, a combined configured pre-check failure, and resume/opt-out success.
- Set `require_checks = false` in the shared orchestrate fixture and the CLI test harness environment.
- Added the `project checks` row to the built-in check table in `docs/concepts/orchestrated-runs.md` and regenerated the key row in `docs/reference/config.md`.

### Task 2: Add `PreparedStart.Gate`, print it as a `blocked:` line in `printRunPlan`, and render it on the start screen for orchestrated and profile choices, with characterization and form tests. Mention the refusal and `gv-configure` in step 5 of `docs/guides/getting-started.md`.

- Added `PreparedStart.Gate`, set from `GateChecksProblem(in.Config)`.
- `printRunPlan` writes `blocked: <remedy>` after the final plan lines when the gate would refuse a new run.
- The start screen renders the gate warning with `⛔` under the Review line, before pair warnings, for every non-single choice.
- Added `PickOptions.GateWarning` and `formOptions.gateWarning` to carry the warning to the form.
- Added tests: `PrepareStart` gate cases, start-plan characterization with the gate on, and form rendering for orchestrated, profile, and single choices. Step 5 of `docs/guides/getting-started.md` now names the refusal and `gv-configure`.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/configuration.md — still true: it describes the layer order, env naming, and profile overlay, and names no key. `implement.require_checks` is a plain bool that rides those rules, and the key list lives in `reference/config.md`, which this change updated. (docs:claude@claude-sonnet-5-5)
- docs/concepts/implement-sessions.md — not judged
- docs/guides/herdr.md — still true: it covers the panel, wall, and runner, and the start screen only in passing (`enter` starts the run, choose a mode and press `s`). The new `⛔` gate warning under the Review line adds a header line and changes no behavior the guide states. The refusal and its built-in check are documented in `concepts/orchestrated-runs.md`, which the change updated. (docs:claude@claude-sonnet-5-5)
