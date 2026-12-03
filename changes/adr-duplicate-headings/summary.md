---
slug: adr-duplicate-headings
run: 20261203-213601-adr-duplicate-headings
outcome: done
generated: 2026-12-03T21:53:52Z
---

# Run summary: adr-duplicate-headings

## Outcome

- Status: done
- Branch: adr-duplicate-headings
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 2 of 2
- Phases: 1
- Checkpoints: 3
- Duration: 12m0s
- Cost: $0.46
- Fresh input tokens: 175822
- Cache read tokens: 4469609
- Cache write tokens: 70771
- Output tokens: 47344

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 992789 | $0.34 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 3770757 | $0.12 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 4m6s | 34% |
| Worker commands | 2m34s | 21% |
| Worker other | 1m4s | 9% |
| Gate checks | 2m49s | 23% |
| Review | 1m27s | 12% |
| Other | 1s | 0% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go test -short ./...` | test | 1 | 1m58s |
| `go run ./cmd/good-vibes fix --fast --no-checks && go run ./cmd/good-vibes docs generate --check && go run ./cmd/good-vibes docs names && go run ./cmd/good-vibes docs fences` | other | 1 | 8s |
| `go run ./cmd/good-vibes docs generate --check && go run ./cmd/good-vibes docs names && go run ./cmd/good-vibes docs fences` | other | 1 | 6s |
| `go test -race ./internal/change/ -count=1` | test | 2 | 5s |
| `go run ./cmd/good-vibes docs lint` | other | 3 | 3s |

Duplicate work:

- `go test -short ./...`: 1 run, 1m58s; the gate ran `test` 1 time, 2m38s.
- `go run ./cmd/good-vibes docs lint`: 3 runs, 3s; the gate ran `docs` 2 times, 0s.
- `go run ./cmd/good-vibes fix --fast --no-checks`: 1 run, 2s; the gate ran `gv-fix` 5 times, 5s.
## Phases

### Phase 1: Merge or refuse a repeated ADR heading

Tasks:

- [x] Hold back a proposal section that a later close step writes, merge it into the close-out or `Docs checked` section of the same name with the proposal text first, and fail the close with an error that names the heading and `proposal.md` when any other heading repeats, ignoring case. Tests cover the merge, a case-only difference, a `Docs checked` collision, a `--force` close that keeps the proposal's section, an unmerged duplicate, an all-comment proposal section, and a lens section that keeps its place. Docs: the `Decisions` paragraph of `docs/concepts/change-lifecycle.md` and the section-copy sentence in the `done` text of `docs/reference/commands.md`.
- [x] Merge the two `Alternatives considered` sections in `docs/decisions/docs/fix-command.md` into one at the close-out's position, proposal text first, dropping no line, so `rumdl check` and `good-vibes fix` pass on it.

Phase totals: 3 checkpoints, 11m18s, $0.44, 4341252 input / 42763 output / 4121279 cache read / 70771 cache write tokens

Checkpoints: task-1, task-2, final Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Hold back a proposal section that a later close step writes, merge it into the close-out or `Docs checked` section of the same name with the proposal text first, and fail the close with an error that names the heading and `proposal.md` when any other heading repeats, ignoring case. Tests cover the merge, a case-only difference, a `Docs checked` collision, a `--force` close that keeps the proposal's section, an unmerged duplicate, an all-comment proposal section, and a lens section that keeps its place. Docs: the `Decisions` paragraph of `docs/concepts/change-lifecycle.md` and the section-copy sentence in the `done` text of `docs/reference/commands.md`.

- A proposal extra whose heading matches a close-out or `Docs checked` heading is held back and merged into that
  later section, keeping the proposal text first.
- The merge uses the later step's canonical heading and position, so the ADR order stays the standard three, other
  proposal sections, then the close-out sections and `Docs checked`.
- A repeated heading anywhere else fails the close with an error naming the heading and `proposal.md`, before any ADR
  write or change-folder removal.
- A `--force` close with no close-out leaves the proposal's own section in place.
- Docs updated in `docs/concepts/change-lifecycle.md` (Decisions) and `docs/reference/commands.md` (done).
- Tests cover the merge, a case-only difference, a `Docs checked` collision, a `--force` close, two repeated extra
  headings, an all-comment proposal section, and the existing lens test still keeps its place.

### Task 2: Merge the two `Alternatives considered` sections in `docs/decisions/docs/fix-command.md` into one at the close-out's position, proposal text first, dropping no line, so `rumdl check` and `good-vibes fix` pass on it.

- `docs/decisions/docs/fix-command.md` now has one `## Alternatives considered` section at the close-out's position.
- The section opens with the proposal's four alternatives, restored from git history, and ends with the close-out's
  eight, with no line dropped.
- The heading is back to the close-out's canonical text; the earlier `Implementation alternatives` name is gone.
- `rumdl check .`, `good-vibes fix --fast --no-checks`, and `good-vibes docs lint` all pass.

## Final gate

- Rounds used: 2; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
