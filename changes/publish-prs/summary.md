---
slug: publish-prs
run: 20261120-204451-publish-prs
outcome: done
generated: 2026-11-20T21:42:19Z
---

# Run summary: publish-prs

## Outcome

- Status: done
- Branch: publish-prs
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-high approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 4
- Checkpoints: 7
- Duration: 39m17s
- Cost: $—
- Fresh input tokens: 971942
- Cache read tokens: 9582497
- Cache write tokens: 0
- Output tokens: 231038

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 10785477 | $— |

## Phases

### Phase 1: Base branch tracking, config, and git remote helpers

Tasks:

- [x] Add `[publish]` config (`provider`, `remote`, `draft = true`, `base`) and `implement.final.land = "pr"` to `internal/config/config.go` and `internal/config/defaults.toml`, with validation and config tests.
- [x] Record `BaseBranch` at run start (`internal/orchestrate/run.go`), add `BaseBranch`, `PublishedHead`, and `PR *PRState` to `orchestrate.Run` (`internal/orchestrate/state.go`), and add `RemoteBranchSHA`, `DefaultBranch`, and `PushBranch` (with `--force-with-lease`) to `internal/gitx/remote.go` with bare-repo unit tests.

Phase totals: 2 checkpoints, 8m56s, $—, 1384992 input / 18820 output / 1239996 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `[publish]` config (`provider`, `remote`, `draft = true`, `base`) and `implement.final.land = "pr"` to `internal/config/config.go` and `internal/config/defaults.toml`, with validation and config tests.

The worker wrote no notes.

### Task 2: Record `BaseBranch` at run start (`internal/orchestrate/run.go`), add `BaseBranch`, `PublishedHead`, and `PR *PRState` to `orchestrate.Run` (`internal/orchestrate/state.go`), and add `RemoteBranchSHA`, `DefaultBranch`, and `PushBranch` (with `--force-with-lease`) to `internal/gitx/remote.go` with bare-repo unit tests.

- Added `BaseBranch`, `PublishedHead`, and `PR *PRState` (with `PRState`) to `orchestrate.Run` in `internal/orchestrate/state.go`, with round-trip assertions in `internal/orchestrate/state_test.go`.
- Recorded `BaseBranch` from `repo.CurrentBranch()` at run start in `internal/orchestrate/run.go` (preserving any pre-set `BaseBranch` and leaving detached `HEAD` empty), with `TestRunRecordsBaseBranch` in `internal/orchestrate/run_test.go`.
- Added `RemoteBranchSHA`, `DefaultBranch`, and `PushBranch` (supporting `--force-with-lease`) to `internal/gitx/remote.go`, with bare-repo unit tests in `internal/gitx/remote_test.go`.

### Phase 2: Provider seam, GitHub adapter, and stack publisher

Tasks:

- [x] Add `change.PRTitle` (`internal/change/prbody.go`) and create `internal/publish` with the `Provider` interface, safe push state machine (`PublishedHead` lease check), base resolution and bottom-to-top stack planner, and `GitHubProvider` driving `gh` (`pr list`, `pr create`, `pr edit`) and `gh stack link` (gracefully handling `ErrStacksUnsupported`). Include unit tests for every push state, draft default vs. ready, idempotent updates, 3-branch stack linking, and cycle/unpushed-base refusals.

Phase totals: 1 checkpoints, 5m32s, $—, 1073315 input / 35925 output / 970206 cache read / 0 cache write tokens

Checkpoints: task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `change.PRTitle` (`internal/change/prbody.go`) and create `internal/publish` with the `Provider` interface, safe push state machine (`PublishedHead` lease check), base resolution and bottom-to-top stack planner, and `GitHubProvider` driving `gh` (`pr list`, `pr create`, `pr edit`) and `gh stack link` (gracefully handling `ErrStacksUnsupported`). Include unit tests for every push state, draft default vs. ready, idempotent updates, 3-branch stack linking, and cycle/unpushed-base refusals.

- Added `change.PRTitle` in `internal/change/prbody.go` (with tests in `internal/change/prbody_test.go`) extracting H1 titles from `ADRBody`, `Proposal`, fallback, or slug.
- Created `internal/publish` with `Provider`, `GitRepo`, `PR`, `PRRequest`, and `ErrStacksUnsupported` in `provider.go`.
- Implemented `PlanPush` and `SafePush` in `internal/publish/push.go` handling up-to-date, fast-forward, `--force-with-lease` against `PublishedHead`, and `ErrRemoteDiverged` refusal.
- Implemented base resolution, topological bottom-to-top stack planning, cycle/unpushed-base checks, and `Publish` orchestration in `internal/publish/plan.go` and `internal/publish/publish.go`.
- Implemented `GitHubProvider` in `internal/publish/github.go` driving `gh` and `gh stack link` (mapping exit code 9 / missing `gh stack` to `ErrStacksUnsupported`), plus unit tests across `push_test.go`, `github_test.go`, and `publish_test.go`.

### Phase 3: Standalone `pr` command and revision-aware PR body

Tasks:

- [x] Make `loadPRBodySource` and `resolvePRBodyLinks` (`internal/cli/prbody.go`) revision-aware (reading from `repo.ShowAt(rev, ...)` and `LastCommitWithPath(rev, ...)` when publishing a branch while keeping `pr-body` unchanged for `HEAD`), add `App.PublishProvider`, and implement `good-vibes pr [slug...]` (`--all`, `--draft`, `--ready`, `--base`, `--remote`, `--dry-run`) in `internal/cli/publish.go` with checkpoint replay, checkpoint ref cleanup, and integration tests covering single, batch, stacked, and idempotent publishes.

Phase totals: 1 checkpoints, 6m8s, $—, 1073315 input / 35925 output / 970206 cache read / 0 cache write tokens

Checkpoints: task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Make `loadPRBodySource` and `resolvePRBodyLinks` (`internal/cli/prbody.go`) revision-aware (reading from `repo.ShowAt(rev, ...)` and `LastCommitWithPath(rev, ...)` when publishing a branch while keeping `pr-body` unchanged for `HEAD`), add `App.PublishProvider`, and implement `good-vibes pr [slug...]` (`--all`, `--draft`, `--ready`, `--base`, `--remote`, `--dry-run`) in `internal/cli/publish.go` with checkpoint replay, checkpoint ref cleanup, and integration tests covering single, batch, stacked, and idempotent publishes.

- Made `loadPRBodySource` and `resolvePRBodyLinks` in `internal/cli/prbody.go` revision-aware via `loadPRBodySourceAt` and `resolvePRBodyLinksAt`, reading from `repo.ShowAt(rev, ...)` and resolving permalinks via `repo.LastCommitWithPath(rev, ...)` when publishing a branch while keeping `good-vibes pr-body` unchanged for `HEAD`/disk.
- Added `App.PublishProvider` in `internal/cli/cli.go` and registered the `pr` command in `groupRuns`.
- Implemented `good-vibes pr [slug...]` (`--all`, `--draft`, `--ready`, `--base`, `--remote`, `--dry-run`) in `internal/cli/publish.go` with checkpoint replay, run state persistence (`PublishedHead`, `PR`), and `refs/good-vibes/<slug>/*` checkpoint ref cleanup while keeping local branches intact.
- Added integration and internal tests in `internal/cli/publish_test.go` and `internal/cli/publish_internal_test.go` covering single publish with replay and cleanup, idempotent updates with `--ready`/`--base`, batch/stacked/`--all` publishing with `ErrStacksUnsupported` fallback, and revision-aware GitHub permalinks while `HEAD` remains on `main`.

### Phase 4: Landing screen `Open PR`, unattended `land = "pr"`, and docs

Tasks:

- [x] Add `LandOpenPR` (`o` hotkey in ready view, routed through `tea.Exec`) to `internal/tui/land.go`, wire it into `landSession` and `implement.final.land = "pr"` (with soft-failure fallback) in `internal/cli/land.go`, and add TUI and CLI tests verifying `Open PR` from the landing screen while main stays on `main`, error recovery on the screen, and unattended soft-fail behavior.
- [x] Docs: amend `ARCHITECTURE.md` (add `publish` to the Code map and show PR publishing in the landing/overview flow), add the `Publish` / `Stack` terms if coined to `GLOSSARY.md`, update `docs/concepts/orchestrated-runs.md`, `docs/concepts/change-lifecycle.md`, `docs/reference/commands.md`, and `docs/reference/config.md`, then run `good-vibes docs generate` and verify `good-vibes docs lint`, `docs names`, and `docs fences`.

Phase totals: 3 checkpoints, 17m54s, $—, 3219945 input / 107775 output / 2910618 cache read / 0 cache write tokens

Checkpoints: task-5, task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Add `LandOpenPR` (`o` hotkey in ready view, routed through `tea.Exec`) to `internal/tui/land.go`, wire it into `landSession` and `implement.final.land = "pr"` (with soft-failure fallback) in `internal/cli/land.go`, and add TUI and CLI tests verifying `Open PR` from the landing screen while main stays on `main`, error recovery on the screen, and unattended soft-fail behavior.

- Added `LandOpenPR`, `LandPRResult`, `OpenPR`, `PRLabel`, and `publishCommand` (`tea.Exec` handoff) to `internal/tui/land.go`, binding `o` in the ready view while keeping `o` as `LandOverwrite` in the recovery view and returning errors to `m.note`.
- Extracted `publishRuns` and `publishSingleRun` in `internal/cli/publish.go` and wired `OpenPR` / `PRLabel` into `landSession` and `config.LandPR` (soft-failing with a warning naming `good-vibes pr <slug>`) into `applyLand` in `internal/cli/land.go`.
- Added TUI tests in `internal/tui/land_test.go` (`TestLandScreenOpenPR`, `TestLandScreenOpenPRErrorKeepsScreen`, `TestLandScreenRecoveryKeepsOForOverwrite`) and CLI tests in `internal/cli/land_test.go` (`TestApplyLandScreenOpenPRAutoClosedKeepsMainOnMain`, `TestApplyLandUnattendedPRAndSoftFail`).

### Task 6: Docs: amend `ARCHITECTURE.md` (add `publish` to the Code map and show PR publishing in the landing/overview flow), add the `Publish` / `Stack` terms if coined to `GLOSSARY.md`, update `docs/concepts/orchestrated-runs.md`, `docs/concepts/change-lifecycle.md`, `docs/reference/commands.md`, and `docs/reference/config.md`, then run `good-vibes docs generate` and verify `good-vibes docs lint`, `docs names`, and `docs fences`.

- Amended `ARCHITECTURE.md` to add `publish` to the Code map and show PR publishing in the overview and git/worktree diagrams, and added `Publish` and `Stack` to `GLOSSARY.md`.
- Updated `docs/concepts/orchestrated-runs.md` (added `internal/publish` to `covers`, documented `implement.final.land = "pr"` and the `o` Open PR landing-screen hotkey, and removed the stale PR automation limit) and `docs/concepts/change-lifecycle.md` (documented `good-vibes pr` and stacked PR publishing).
- Updated `docs/reference/commands.md` and `docs/reference/config.md` for `good-vibes pr`, the `o` landing-screen action, `[publish]` settings, and `implement.final.land = "pr"`, and added `publish` to `docs.names.vocab.config-keys` in `good-vibes.toml`.
- Ran `go run ./cmd/good-vibes docs generate` to refresh the generated command and config tables, added a line-budget override to `docs/reference/commands.md` (and raised `docs/reference/config.md` to 820), and verified `docs generate --check`, `docs lint`, `docs names`, and `docs fences` pass.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Docs checked

- docs/concepts/implement-sessions.md — still true: covers single-phase interactive `implement` sessions, the start screen, and harness/model discovery; does not describe the post-run landing screen. (agy@gemini-4-neon-high)
- docs/guides/herdr.md — still true: covers the Herdr desktop panel, multiplexer sidebar, and agent runner; does not describe the post-run landing screen or PR publishing. (agy@gemini-4-neon-high)
