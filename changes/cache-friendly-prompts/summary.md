---
slug: cache-friendly-prompts
run: 20261206-022012-cache-friendly-prompts
outcome: done
generated: 2026-12-06T02:55:41Z
---

# Run summary: cache-friendly-prompts

## Outcome

- Status: done
- Branch: cache-friendly-prompts
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)
- Final verdict: docs:claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 3 of 3
- Phases: 3
- Checkpoints: 4
- Duration: 30m4s
- Cost: $1.69
- Fresh input tokens: 406895
- Cache read tokens: 16356292
- Cache write tokens: 228397
- Output tokens: 110952

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 3003912 | $1.37 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 14098624 | $0.31 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 8m26s | 28% |
| Worker commands | 10m46s | 36% |
| Worker other | 1m49s | 6% |
| Gate checks | 5m22s | 18% |
| Review | 2m23s | 8% |
| Other | 1m17s | 4% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go test ./internal/orchestrate/` | test | 3 | 2m20s |
| `go test -race ./internal/orchestrate ./internal/runner ./internal/config` | test | 1 | 1m21s |
| `go test ./...` | test | 1 | 1m3s |
| `rumdl check internal/orchestrate/prompts/final-worker.md` | lint | 1 | 51s |
| `gofmt -w internal/orchestrate/prompt.go internal/orchestrate/review_test.go internal/orchestrate/prompt_checks_test.go internal/orchestrate/prompt_templates_test.go && go test ./internal/orchestrate/` | lint | 1 | 51s |

Duplicate work:

- `go test -short ./...`: 2 runs, 42s; the gate ran `test` 3 times, 2m21s.
- `go run ./cmd/good-vibes fix --fast --no-checks`: 2 runs, 1s; the gate ran `gv-fix` 6 times, 10s.
## Phases

### Phase 1: Suppress Herdr sender tags on orchestrator sends

Tasks:

- [x] Pass `--no-notify` on `hc run` in `coreHost.startWith` (`internal/runner/core.go`), add an `envWithout` helper, and strip `HC_TERMINAL_ID` from `cmd.Env` in `execHC` for `send` and `wait` calls while keeping it for `run` and all other commands. Add unit tests covering `--no-notify` on `startWith` and `HC_TERMINAL_ID` stripping vs. preservation.

Phase totals: 1 checkpoints, 4m12s, $0.25, 1234059 input / 10477 output / 1133287 cache read / 43924 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Pass `--no-notify` on `hc run` in `coreHost.startWith` (`internal/runner/core.go`), add…

- Added `--no-notify` to the `hc run` argument list in `coreHost.startWith`, so child agents no longer cause herdr-core to type parent notes into the run terminal.
- Added `envWithout` and a small `hcEnviron` selector; `execHC` now strips `HC_TERMINAL_ID` for `hc send` and `hc wait` while keeping it for `run`, `get`, `read`, `kill`, `rm`, `ls`, `label`, and empty arg lists.
- Added unit tests for the `--no-notify` flag, for `envWithout` removing every matching entry, and for the per-command `HC_TERMINAL_ID` strip/preserve decision.
- Updated the two existing exact-argument `hc run` assertions.

### Phase 2: Reorder reviewer prompts stable-first and drop redundant metadata

Tasks:

- [x] Reorder `internal/orchestrate/prompts/reviewer.md`, `final-reviewer.md`, `handoff-reviewer.md`, `final-docs.md`, and `final-reviewer-docs.md` so static rules, review standards, `## Proposal`, `## Design`, handoffs, and diff index precede the per-session output section (`## Before you stop` with `{{.VerdictPath}}` / `{{.OutputPath}}`). Drop `{{.Number}}`, `{{.Reviewer}}`, `reviewer:` in YAML examples, and `{{.Diff.PromptPath}}` from the embedded templates while keeping those fields populated on the Go structs. Update existing tests and add prefix-sharing tests (two parallel reviewers sharing a byte-identical prefix through `## Design` / `## Diff`) plus a `ParseVerdict` test with no `reviewer:` front-matter line.

Phase totals: 1 checkpoints, 7m53s, $0.09, 4511763 input / 25916 output / 4403194 cache read / 0 cache write tokens

Checkpoints: task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Reorder `internal/orchestrate/prompts/reviewer.md`, `final-reviewer.md`…

- Reordered the five reviewer templates so static rules, review standards, proposal, design, handoffs, verify, and the
  diff index come first, with only the per-session `## Before you stop` tail last.
- Removed `{{.Number}}`, `{{.Reviewer}}`, the `reviewer:` line in verdict examples, and `{{.Diff.PromptPath}}` from
  `reviewer.md`, `final-reviewer.md`, `handoff-reviewer.md`, `final-docs.md`, and `final-reviewer-docs.md`, while leaving
  every field populated on the Go template structs.
- Moved `{{.VerdictPath}}` and `{{.OutputPath}}` into the final `## Before you stop` section so the verdict path no longer
  breaks the shared prefix.
- Added tests that two parallel reviewers share a byte-identical prefix through `## Design`, that none of the five
  templates render the reviewer number, reviewer name, saved prompt path, or `reviewer:` line, and that `ParseVerdict`
  falls back to the given reviewer when front matter omits `reviewer:`.
- Updated existing tests that asserted the removed metadata or the old top-of-prompt verdict section.

### Phase 3: Put static rules and checks first in worker prompts

Tasks:

- [x] Reorder `renderWorker` and `renderPhaseFix` (`internal/orchestrate/prompt.go`) and `internal/orchestrate/prompts/final-worker.md` so static rules, note instructions, and project checks precede the change slug and `DesignPath`, followed by `## Proposal`, `## Design`, and handoffs, with per-turn `## TODO`, working set, feedback / `## Problem`, and `## Current task` / `## Current fix` last. Update existing prompt tests and add prefix-stability tests covering consecutive tasks in a run and two runs with different slugs sharing the leading rules-and-checks prefix.

Phase totals: 2 checkpoints, 16m53s, $1.31, 10715285 input / 65467 output / 10346543 cache read / 184473 cache write tokens

Checkpoints: task-3, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Reorder `renderWorker` and `renderPhaseFix` (`internal/orchestrate/prompt.go`) and…

- Reordered `renderWorker` and `renderPhaseFix` so the static intro, rules, note instructions, and checks come first, then
  a `## Change` header with the slug and design path, then proposal, design, and handoff.
- Kept the per-turn parts last in both builders: TODO, earlier task notes, working set, feedback, and
  `## Current task` / `## Current fix`.
- Reordered `final-worker.md` so rules, checks, and commit-note guidance lead, followed by the change header, proposal,
  design, and phase handoffs, with the verify failures under `## Problem` and the note path last.
- Added prefix tests: consecutive worker tasks share bytes through `## Design`, and two runs with different slugs share
  the leading rules, note, and checks prefix.
- Added a final-worker ordering test and updated the phase-fix note assertion.

## Final gate

- Rounds used: 2; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: main ca89a1d → 4d3ee4f
- Recipe: ask

## Docs checked

- docs/concepts/configuration.md — still true: the fix to `internal/config/defaults.toml` only re-wraps comment lines and makes `reviewer:` optional in the verdict-format comment. It adds no key, default, or layer rule. The doc covers the config layers, their order, env naming, and profile overlay, and all of that is unchanged. (docs:claude@claude-sonnet-5-5)
- docs/guides/herdr.md — updated
