---
slug: conventional-commits
run: 20261203-220226-conventional-commits
outcome: done
generated: 2026-12-03T23:02:13Z
---

# Run summary: conventional-commits

## Outcome

- Status: done
- Branch: conventional-commits
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 7
- Duration: 54m44s
- Cost: $1.08
- Fresh input tokens: 700466
- Cache read tokens: 22229280
- Cache write tokens: 108967
- Output tokens: 182173

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 1824790 | $0.54 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 21396096 | $0.54 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 16m33s | 30% |
| Worker commands | 25m15s | 46% |
| Worker other | 1m34s | 3% |
| Gate checks | 9m37s | 18% |
| Review | 1m42s | 3% |
| Other | 2s | 0% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go test -race ./...` | test | 3 | 5m26s |
| `go test -short ./...` | test | 2 | 2m40s |
| `go test ./internal/orchestrate/ -count=1` | test | 2 | 1m42s |
| `go run ./cmd/good-vibes verify --exec -- go test ./internal/orchestrate/ ./internal/cli/ ./internal/ship/` | other | 1 | 1m29s |
| `gofmt -w internal/orchestrate/commit_test.go && go test ./internal/orchestrate/ ./internal/gitx/ ./internal/ship/ ./internal/cli/` | lint | 1 | 1m16s |

Duplicate work:

- `go test -race ./...`: 3 runs, 5m26s; the gate ran `race` 3 times, 4m57s.
- `go test -short ./...`: 2 runs, 2m40s; the gate ran `test` 6 times, 9m8s.
- `go run ./cmd/good-vibes docs fences`: 2 runs, 9s; the gate ran `docs-fences` 3 times, 22s.
- `go run ./cmd/good-vibes docs generate --check`: 2 runs, 9s; the gate ran `docs-generated` 3 times, 22s.
- `go run ./cmd/good-vibes docs lint`: 1 run, 7s; the gate ran `docs` 4 times, 1s.
## Phases

### Phase 1: Recognise the header and the breaking footer

Tasks:

- [x] Add the `Header` model with `ParseHeader` and `String`, limited to the ten types, and make `normalizeSubject` normalize type case, treat an unknown prefix as prose, and cap only the description; remove `conventionalPrefixRe`.
- [x] Lift `BREAKING CHANGE:` paragraphs out of the body into a footer before the provenance trailers and set `!` on the header, deduped across phase and squash constituents.
- [x] Add the type, scope, and breaking rule to `commitNoteGuidance`, `prompts/final-worker.md`, and `prompts/integration.md`, and update the commit section of `docs/concepts/orchestrated-runs.md`.

Phase totals: 3 checkpoints, 14m41s, $0.16, 4107153 input / 63462 output / 3919302 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add the `Header` model with `ParseHeader` and `String`, limited to the ten types, and make `normalizeSubject` normalize type case, treat an unknown prefix as prose, and cap only the description; remove `conventionalPrefixRe`.

- Added `internal/orchestrate/header.go` with `CommitType`, the ten type constants, `Header`, `ParseHeader`, and
  `String`. Parsing accepts `type(scope)!: description`, lowercases a known type, and leaves an unknown or malformed
  prefix as plain prose.
- Reworked `normalizeSubject` to parse the header, capitalize only untyped descriptions, and cap the description alone
  so the whole subject fits 72 runes. `conventionalPrefixRe` is gone.
- Added table tests for every type, uppercase types, scopes, `!`, prose fallbacks, and `String` round trips, plus a
  typed-subject capping case through `CommitPlans`.

### Task 2: Lift `BREAKING CHANGE:` paragraphs out of the body into a footer before the provenance trailers and set `!` on the header, deduped across phase and squash constituents.

- Pulled paragraphs that start with `BREAKING CHANGE:` or `BREAKING-CHANGE:` out of every task, final, close, phase, and
  squash body. Each one becomes a single canonical `BREAKING CHANGE:` line in the final block, directly above the
  provenance trailers.
- Set `!` on a typed subject whenever a footer is present and shortened the description again so the whole subject still
  fits 72 runes. A subject that already carries `!` stays marked, and an untyped subject keeps its prose.
- Deduped footers across phase and squash constituents, and carried a constituent's `!` up to the aggregate header.
- Left a token inside a fenced code block in the body, and left an empty `BREAKING CHANGE:` paragraph as prose.
- Added formatter tests for a typed task, an untyped task, duplicate spellings, subject recapping, a phase, a squash, and
  a fenced code block.

### Task 3: Add the type, scope, and breaking rule to `commitNoteGuidance`, `prompts/final-worker.md`, and `prompts/integration.md`, and update the commit section of `docs/concepts/orchestrated-runs.md`.

- Added the typed-subject rule to `commitNoteGuidance`, so task and phase-fix workers learn the ten types, optional
  scope, `!`, and the `BREAKING CHANGE:` paragraph.
- Added the same rule to the `## Commit note` blocks in `internal/orchestrate/prompts/final-worker.md` and
  `internal/orchestrate/prompts/integration.md`.
- Updated the commit section of `docs/concepts/orchestrated-runs.md` to describe the worker rule, recognized-header
  normalization, the description-only 72-rune cap, and the breaking-change footer sharing the trailer block.
- Added "the Conventional Commits header and breaking-footer rules" to the doc's budget reason and raised its line cap
  from 1332 to 1365.

### Phase 2: Type commits from their diff and their tasks

Tasks:

- [x] Add `ClassifyPaths`, `gitx.ChangedPaths` on `Repo` and `Worktree`, and the `ChangedPaths` input to `CommitPlans`, wired from `Materialize` and passed nil from the ship commit count; type task, close, and final commits by path, then by note, with `revert` kept from the note.
- [x] Aggregate phase and squash types when every constituent is typed, keeping a shared scope and any breaking flag, and change the close default subject to `docs: close <slug> into ADR`. Update the commit section of `docs/concepts/orchestrated-runs.md`.

Phase totals: 2 checkpoints, 18m58s, $0.18, 8520482 input / 54789 output / 8299148 cache read / 0 cache write tokens

Checkpoints: task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Add `ClassifyPaths`, `gitx.ChangedPaths` on `Repo` and `Worktree`, and the `ChangedPaths` input to `CommitPlans`, wired from `Materialize` and passed nil from the ship commit count; type task, close, and final commits by path, then by note, with `revert` kept from the note.

- Added pure `ClassifyPaths` with docs, test, ci, and build classes, specificity from test to ci to build to docs, and leading-`./` cleanup.
- Added `gitx.ChangedPaths` on both `Repo` and `Worktree`, reading `diff-tree` with `--no-renames` and raw NUL paths.
- Added the `ChangedPaths` input to `CommitPlans` and classified every checkpoint against the tree before it, starting from `Run.Base`.
- Typed task, final-gate, and close commits by path first, then by note, while a note type of `revert` always wins.
- Wired the path reader from `Materialize` and passed `nil` from the ship commit count.

### Task 5: Aggregate phase and squash types when every constituent is typed, keeping a shared scope and any breaking flag, and change the close default subject to `docs: close <slug> into ADR`. Update the commit section of `docs/concepts/orchestrated-runs.md`.

- Aggregated each phase commit's type from every constituent's effective header, taking the most significant type,
  keeping a scope only when all constituents share it, and marking breaking when any does.
- Aggregated the squash commit from its tasks and final gate while leaving out the close checkpoint, which is always
  docs.
- Changed the close fallback subject to `docs: close <slug> into ADR`.
- Documented path-first typing, phase and squash aggregation, and the new close default in the commit section of
  `docs/concepts/orchestrated-runs.md`.

### Phase 3: Type the pull request title

Tasks:

- [x] Add `RunHeader` and `change.PRTitleTyped`, and use them in `publish` so a typed run's pull request title carries the aggregate type, scope, and `!`; document the title rule in the publish section of `docs/reference/commands.md`.

Phase totals: 2 checkpoints, 20m7s, $0.72, 9929720 input / 56478 output / 9570304 cache read / 108967 cache write tokens

Checkpoints: task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 6: Add `RunHeader` and `change.PRTitleTyped`, and use them in `publish` so a typed run's pull request title carries the aggregate type, scope, and `!`; document the title rule in the publish section of `docs/reference/commands.md`.

- Added `orchestrate.RunHeader`, which returns the squash aggregate header: the most significant type, the shared scope, and the breaking flag, with path types applied and the auto-close checkpoint skipped.
- Added `change.PRHeader` and `change.PRTitleTyped`, and wired `renderPRForRevision` to prefix the ADR/proposal title with the run's aggregate header.
- Documented the typed-title rule in the publish section of `docs/reference/commands.md`.
- Added unit tests for `RunHeader` and `PRTitleTyped`, plus a publish render test covering a typed run, an untyped run, and a nil run.

## Final gate

- Rounds used: 1; verify failures: 1
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/change-lifecycle.md — still true: its pull request text says the title comes from the same record as `pr-body`. It does not state the title text, and `docs/reference/commands.md` owns the typed-title rule. (claude@claude-sonnet-5-5)
- docs/reference/run-state.md — still true: the change adds no run record, cursor, or checkpoint fields. Subjects are shaped at replay from the stored `CommitSubject` and `CommitBody`. (claude@claude-sonnet-5-5)
