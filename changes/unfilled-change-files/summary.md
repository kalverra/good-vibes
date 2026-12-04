---
slug: unfilled-change-files
run: 20261204-155035-unfilled-change-files
outcome: done
generated: 2026-12-04T17:23:30Z
---

# Run summary: unfilled-change-files

## Outcome

- Status: done
- Branch: unfilled-change-files
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 2 of 2
- Phases: 1
- Checkpoints: 3
- Duration: 10m6s
- Cost: $0.42
- Fresh input tokens: 173328
- Cache read tokens: 6954592
- Cache write tokens: 76959
- Output tokens: 36434

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 639747 | $0.29 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 6601566 | $0.13 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 3m50s | 38% |
| Worker commands | 44s | 7% |
| Worker other | 48s | 8% |
| Gate checks | 4m1s | 40% |
| Review | 43s | 7% |
| Other | 1s | 0% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go test ./...` | test | 1 | 1m4s |
| `go test -short ./...` | test | 2 | 20s |
| `go test ./internal/cli/... ./internal/check/... ./internal/change/... ./internal/templates/...` | test | 1 | 17s |
| `set -o pipefail` | other | 1 | 15s |
| `go test -short ./internal/cli/` | test | 1 | 10s |

Duplicate work:

- `go test -short ./...`: 2 runs, 20s; the gate ran `test` 2 times, 1m53s.
- `go run ./cmd/good-vibes docs names`: 1 run, 6s; the gate ran `docs-names` 3 times, 10s.
- `go run ./cmd/good-vibes docs generate --check`: 1 run, 2s; the gate ran `docs-generated` 3 times, 21s.
- `go run ./cmd/good-vibes fix --fast --no-checks`: 1 run, 2s; the gate ran `gv-fix` 5 times, 4s.
- `go run ./cmd/good-vibes docs lint`: 2 runs, 1s; the gate ran `docs` 2 times, 1s.
## Phases

### Phase 1: Name and enforce unfilled change files

Tasks:

- [x] Move the comment-only test from `lens` into `docshape.Empty` and add `docshape.StarterPhase` and `docshape.StarterTask`, with a `templates_test` case that the design template's TODO holds exactly those strings. Add `Proposal.UnfilledSections`, `Design.UnfilledSections`, `Todo.StarterTodo`, and `change.UnfilledError` with unit tests, and report them from `check.Change` as `unfilled` errors with tests. Update the check rules in `docs/reference/change-files.md` and add an "Unfilled section" term to `GLOSSARY.md`.
- [x] Refuse in `accept`, the `design` confirm path, and `implement.Validate` through `change.UnfilledError`, with lens gaps joined in `accept` and `design`. Fill the template-built fixtures in CLI and implement tests through one helper. Fix the `propose` `Next:` line to print the real slug and assert it. Update `accept` and `design` in `docs/reference/commands.md` and the step text in `docs/concepts/change-lifecycle.md` and `docs/guides/getting-started.md`.

Phase totals: 3 checkpoints, 9m24s, $0.40, 6940693 input / 32371 output / 6716998 cache read / 76959 cache write tokens

Checkpoints: task-1, task-2, final Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Move the comment-only test from `lens` into `docshape.Empty` and add `docshape.StarterPhase` and `docshape.StarterTask`, with a `templates_test` case that the design template's TODO holds exactly those strings. Add `Proposal.UnfilledSections`, `Design.UnfilledSections`, `Todo.StarterTodo`, and `change.UnfilledError` with unit tests, and report them from `check.Change` as `unfilled` errors with tests. Update the check rules in `docs/reference/change-files.md` and add an "Unfilled section" term to `GLOSSARY.md`.

- Moved the comment-only rule into `docshape.Empty`, and added `docshape.StarterPhase` and `docshape.StarterTask`; `lens.Set.Unfilled` now calls the shared rule.
- Added `Proposal.UnfilledSections`, `Design.UnfilledSections` (TODO skipped), `Todo.StarterTodo`, and `change.UnfilledError`, with unit tests covering rendered templates, aliases, unclosed comments, and starter text.
- `check.Change` now reports `unfilled` errors for each present core section that holds only its guidance comment, and for a TODO that still holds the starter phase or task.
- A `templates_test` case renders the design template, parses its TODO, and asserts it holds exactly `StarterPhase` and `StarterTask`.
- Updated the check rules in `docs/reference/change-files.md` and added the "Unfilled section" glossary term.

### Task 2: Refuse in `accept`, the `design` confirm path, and `implement.Validate` through `change.UnfilledError`, with lens gaps joined in `accept` and `design`. Fill the template-built fixtures in CLI and implement tests through one helper. Fix the `propose` `Next:` line to print the real slug and assert it. Update `accept` and `design` in `docs/reference/commands.md` and the step text in `docs/concepts/change-lifecycle.md` and `docs/guides/getting-started.md`.

- `accept` now refuses a proposal whose core sections or proposal-stage lens sections hold only guidance comments, lists each gap by section title, and writes nothing.
- The `design` confirm path refuses an empty proposal or design section, a missing or empty design lens section, and a starter TODO before it changes the status.
- `implement.Validate` refuses the same proposal and design gaps through `change.UnfilledError`, so sessions, orchestrated starts, `--print`, and the start screen all stop.
- CLI and implement fixtures now fill template-built proposals and designs through `fillChange`, with `fillProposal` and `fillDesign` kept for targeted cases.
- `propose` prints the real slug in its `Next:` line, and `accept`, `design`, the lifecycle steps, and getting started describe the new refusals.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/implement-sessions.md — updated
- docs/guides/agent-access.md — still true: it describes the `Next:` hint lines after scaffolding and confirming, and the hint behavior is unchanged. The `propose` hint now prints the real slug, and the doc never claimed a literal `<slug>`. The design skill gained only a refusal sentence. (claude@claude-sonnet-5-5)
- docs/guides/git-hooks.md — still true: it says `check` catches a broken proposal and malformed TODO, and the hook runs the same check. The new `unfilled` errors are more of the same, and `--fast` skips none of them. (claude@claude-sonnet-5-5)
