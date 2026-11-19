---
slug: commit-messages
run: 20261119-210022-commit-messages
outcome: done
generated: 2026-11-19T21:38:13Z
---

# Run summary: commit-messages

## Outcome

- Status: done
- Branch: commit-messages
- Close-out: written
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 5 of 5
- Phases: 2
- Checkpoints: 6
- Duration: 32m0s
- Cost: $—
- Fresh input tokens: 937367
- Cache read tokens: 13562195
- Cache write tokens: 0
- Output tokens: 136950

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 14636512 | $— |

## Phases

### Phase 1: Standard commit formatter, trailers, and run metadata

Tasks:

- [x] Add `Title`, `ADRPath`, and `Tickets` (`omitempty`) to `orchestrate.Run` and `CommitSubject`/`CommitBody` (`omitempty`) to `orchestrate.Checkpoint` in `internal/orchestrate/state.go`, populate the `Run` metadata from the proposal and `cfg.DecisionsDir` on run start and resume in `internal/orchestrate/run.go`, and add unit tests verifying legacy `state.json` compatibility and metadata snapshotting.
- [x] Rewrite `internal/orchestrate/commit.go` so `CommitPlans` (`task`, `phase`, `squash`, and `final`) strips duplicated `Phase N:` prefixes, normalizes subjects (imperative, capitalized, no backticks or trailing period, <=72 chars), wraps bodies at 72 columns, emits valid git trailers (`Change`, `ADR`, `Phase`, `Ticket`), and falls back deterministically when `CommitSubject`/`CommitBody` are empty; update `internal/orchestrate/commit_test.go` and `internal/cli/commit_test.go` (including a `git interpret-trailers --parse` check).

Phase totals: 2 checkpoints, 10m12s, $—, 1492851 input / 25850 output / 1383209 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `Title`, `ADRPath`, and `Tickets` (`omitempty`) to `orchestrate.Run` and `CommitSubject`/`CommitBody` (`omitempty`) to `orchestrate.Checkpoint` in `internal/orchestrate/state.go`, populate the `Run` metadata from the proposal and `cfg.DecisionsDir` on run start and resume in `internal/orchestrate/run.go`, and add unit tests verifying legacy `state.json` compatibility and metadata snapshotting.

- Added `Title`, `ADRPath`, and `Tickets` (`omitempty`) to `orchestrate.Run` and `CommitSubject` and `CommitBody` (`omitempty`) to `orchestrate.Checkpoint` in `internal/orchestrate/state.go`.
- Added `runner.snapshotRunMetadata` in `internal/orchestrate/run.go` and called it in `runner.setup` right after `implement.Validate` so both new runs and resumed runs populate or backfill `Title`, `Tickets`, and `ADRPath` (via `cfg.DecisionsDir`).
- Added unit and run tests in `internal/orchestrate/state_test.go`, `internal/orchestrate/run_internal_test.go`, and `internal/orchestrate/run_test.go` covering legacy `state.json` loading, `omitempty` serialization, custom/disabled decision dirs, and metadata snapshotting on start and resume.

### Task 2: Rewrite `internal/orchestrate/commit.go` so `CommitPlans` (`task`, `phase`, `squash`, and `final`) strips duplicated `Phase N:` prefixes, normalizes subjects (imperative, capitalized, no backticks or trailing period, <=72 chars), wraps bodies at 72 columns, emits valid git trailers (`Change`, `ADR`, `Phase`, `Ticket`), and falls back deterministically when `CommitSubject`/`CommitBody` are empty; update `internal/orchestrate/commit_test.go` and `internal/cli/commit_test.go` (including a `git interpret-trailers --parse` check).

- Rewrote `internal/orchestrate/commit.go` so `CommitPlans` (`task`, `phase`, `squash`, and final-gate commits) strips repeated `Phase <N>:` prefixes via `cleanPhaseName`, normalizes subjects via `normalizeSubject` (no backticks, no trailing punctuation, capitalized unless Conventional Commits, <=72 runes), wraps bodies at 72 columns via `wrapBody` (preserving fenced/indented code blocks, long tokens, and 2-space hanging list indents), and emits valid `Change`, `ADR`, `Phase`, and deduplicated `Ticket` trailers via `formatTrailers`.
- Implemented deterministic fallback formatting via `fallbackSubject` when `CommitSubject`/`CommitBody` are empty, carrying overflow or additional sentences into the wrapped commit body.
- Updated `internal/orchestrate/commit_test.go` with unit and table-driven tests covering subject normalization, body wrapping, long multi-sentence TODO fallback, legacy runs without metadata, and rich metadata across `task`, `phase`, `squash`, and `final` checkpoints.
- Updated `internal/cli/commit_test.go` for the cleaned phase subjects and added `TestCommitTrailersParseWithGitInterpretTrailers` verifying `Change`, `ADR`, `Phase`, and `Ticket` with `git interpret-trailers --parse`.

### Phase 2: Capture commit prose from worker notes and update living docs

Tasks:

- [x] Add `change.ParseCommitNote`, `FinalFixNoteName`, and `IntegrateNoteName` in `internal/change/handoff.go` (keeping `CheckTaskNote` and `AssembleHandoff` unchanged), add `## Commit` instructions to `writeTaskNotes` and `writePhaseFixNote` in `internal/orchestrate/prompt.go`, and wire `approveTask`, `checkpointPhaseFix`, and parallel `landLane` (`internal/orchestrate/lane.go`, `internal/orchestrate/group.go`) to populate `CommitSubject` and `CommitBody` on checkpoints with unit and run tests.
- [x] Add optional `NotePath` and `## Commit` guidance to `prompts/final-worker.md` and `prompts/integration-worker.md` (`internal/orchestrate/prompt.go`, `internal/orchestrate/final.go`, `internal/orchestrate/integrate.go`) and wire `saveFinalCheckpoint` and `saveIntegrationCheckpoint` to read `## Commit` with deterministic fallbacks, with tests.
- [x] Docs: update `docs/concepts/orchestrated-runs.md` ("Handoffs and commits") and `docs/reference/config.md` ("Commits") to document the commit message format, `## Commit` task note section, fallback behavior, and git trailers (`Change`, `ADR`, `Phase`, `Ticket`).

Phase totals: 4 checkpoints, 21m12s, $—, 12051769 input / 99867 output / 11380936 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, task-5, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `change.ParseCommitNote`, `FinalFixNoteName`, and `IntegrateNoteName` in `internal/change/handoff.go` (keeping `CheckTaskNote` and `AssembleHandoff` unchanged), add `## Commit` instructions to `writeTaskNotes` and `writePhaseFixNote` in `internal/orchestrate/prompt.go`, and wire `approveTask`, `checkpointPhaseFix`, and parallel `landLane` (`internal/orchestrate/lane.go`, `internal/orchestrate/group.go`) to populate `CommitSubject` and `CommitBody` on checkpoints with unit and run tests.

- Added `ParseCommitNote`, `FinalFixNoteName`, and `IntegrateNoteName` in `internal/change/handoff.go`, keeping `CheckTaskNote` and `AssembleHandoff` unchanged, with unit tests in `internal/change/handoff_test.go`.
- Added `## Commit` guidance to `writeTaskNotes` and `writePhaseFixNote` in `internal/orchestrate/prompt.go` via shared `commitNoteGuidance` and updated `TestRenderNotePrompts` in `internal/orchestrate/prompt_checks_test.go`.
- Wired `lane.approve` and `lane.checkpointPhaseFix` in `internal/orchestrate/lane.go` to parse `## Commit` from task and phase-fix notes into `Checkpoint.CommitSubject` and `Checkpoint.CommitBody`.
- Wired `runner.landLane` and `runner.saveCheckpoint` in `internal/orchestrate/group.go` (using `laneCommitSummary`) to set `CommitSubject` to the cleaned phase name and `CommitBody` to a bullet list of the lane's task subjects and why lines, with unit and run tests in `internal/orchestrate/run_internal_test.go` and `internal/orchestrate/run_test.go`.
- Prevented `orchestrate` tests from opening Zed/Herdr windows by setting `cfg.Implement.Runner = config.RunnerHeadless` in `newRunProjectWithDesign` (`internal/orchestrate/run_test.go`) and `environ: []string{}` for the plain-terminal case in `TestEnsureWallStaysQuietOutsideTheDesktopApp` (`internal/orchestrate/wall_test.go`).

### Task 4: Add optional `NotePath` and `## Commit` guidance to `prompts/final-worker.md` and `prompts/integration-worker.md` (`internal/orchestrate/prompt.go`, `internal/orchestrate/final.go`, `internal/orchestrate/integrate.go`) and wire `saveFinalCheckpoint` and `saveIntegrationCheckpoint` to read `## Commit` with deterministic fallbacks, with tests.

- Added optional `NotePath` to `integrationPrompt` and `finalWorkerPrompt` in `internal/orchestrate/prompt.go`, with `## Commit note` guidance in `internal/orchestrate/prompts/integration.md` and `internal/orchestrate/prompts/final-worker.md`.
- Added `finalFixNotePath` and `integrateNotePath` helpers in `internal/orchestrate/lane.go` using `change.FinalFixNoteName` and `change.IntegrateNoteName`.
- Wired `finalWorkerTurn` and `saveFinalCheckpoint` in `internal/orchestrate/final.go`, and `integrateGroup` and `saveIntegrationCheckpoint` in `internal/orchestrate/integrate.go`, to pass `NotePath` and parse `## Commit` into `Checkpoint.CommitSubject` and `Checkpoint.CommitBody` (leaving them empty when absent so `CommitPlans` uses its deterministic fallbacks).
- Added template and end-to-end run tests in `internal/orchestrate/prompt_templates_test.go` and `internal/orchestrate/run_test.go` covering both `## Commit` note capture and omitted-note fallbacks.

### Task 5: Docs: update `docs/concepts/orchestrated-runs.md` ("Handoffs and commits") and `docs/reference/config.md` ("Commits") to document the commit message format, `## Commit` task note section, fallback behavior, and git trailers (`Change`, `ADR`, `Phase`, `Ticket`).

- Updated `docs/concepts/orchestrated-runs.md` (in "The loop" and "Handoffs and commits") to document the optional `## Commit` section in worker, phase-fix, integration, and final-fix notes, parallel lane landing summaries, subject normalization and 72-column body wrapping, deterministic fallbacks for `--per task`, `--per phase`, `--per squash`, and `final` gate checkpoints, and the `Change`, `ADR`, `Phase`, and `Ticket` git trailers.
- Bumped `budget.max_lines` in `docs/concepts/orchestrated-runs.md` from `1200` to `1220` to accommodate the new commit documentation without `budget-lines` errors.
- Updated `docs/reference/config.md` ("Commits") to document the commit message format, `## Commit` note contract, deterministic grouping fallbacks, updated `Address final gate findings for <slug>` fallback subject, and git trailers, linking to `docs/concepts/orchestrated-runs.md#handoffs-and-commits`.
- Ran `good-vibes verify docs` (`go run ./cmd/good-vibes docs lint`): passed with 0 errors.

## Final gate

- Rounds used: 1; verify failures: 1
- Final verify: passed
- Open issues: none

## Docs checked

- docs/concepts/change-lifecycle.md — still true: covers the change lifecycle, proposal front matter, TODO/Reviews grammar, and ADR close-out without describing task note sections or commit message formatting. (agy@gemini-4-neon-medium)
- docs/reference/commands.md — still true: covers `commit` and `sign` flags, replay idempotency, and landing behavior without stating old commit message formats or trailer syntax. (agy@gemini-4-neon-medium)
