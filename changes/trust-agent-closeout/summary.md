---
slug: trust-agent-closeout
run: 20261118-193706-trust-agent-closeout
outcome: done
generated: 2026-11-18T20:21:32Z
---

# Run summary: trust-agent-closeout

## Outcome

- Status: done
- Branch: trust-agent-closeout
- Close-out: drafted
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 7 of 7
- Phases: 3
- Checkpoints: 8
- Duration: 29m16s
- Cost: $—
- Fresh input tokens: 993460
- Cache read tokens: 11172068
- Cache write tokens: 0
- Output tokens: 182404

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 12347932 | $— |

## Phases

### Phase 1: Remove the draft marker gate from change and cli

Tasks:

- [x] Remove `CloseoutDraftKey`, `IsDraft`, `CloseoutIsDraft`, and `closeoutDraftProblem` from `internal/change/closeout.go` and `PlanDone` in `internal/change/done.go`, keeping `closeoutSections` enforcement intact, and update `internal/change/closeout_test.go` and `internal/change/done_test.go`.
- [x] Update `doneCmd`, `--force` help, and `forcedSkips` in `internal/cli/done.go` plus `closeHint` in `internal/cli/land.go` so landing prints `next: good-vibes done <slug>` whenever `closeout.md` exists, and update `internal/cli/cli_test.go` and `internal/cli/land_test.go`.

Phase totals: 2 checkpoints, 4m26s, $—, 366722 input / 8874 output / 283238 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Remove `CloseoutDraftKey`, `IsDraft`, `CloseoutIsDraft`, and `closeoutDraftProblem` from `internal/change/closeout.go` and `PlanDone` in `internal/change/done.go`, keeping `closeoutSections` enforcement intact, and update `internal/change/closeout_test.go` and `internal/change/done_test.go`.

- Stopped without modifying code because removing `CloseoutIsDraft` in Task 1 breaks compilation in `internal/cli` (Phase 1 Task 2) and `internal/orchestrate` (Phase 2 Task 2), which would fail `golangci-lint run ./... --fix` and `go test ./...`.

### Task 2: Update `doneCmd`, `--force` help, and `forcedSkips` in `internal/cli/done.go` plus `closeHint` in `internal/cli/land.go` so landing prints `next: good-vibes done <slug>` whenever `closeout.md` exists, and update `internal/cli/cli_test.go` and `internal/cli/land_test.go`.

- Updated `doneCmd` (`Long` description and `--force` flag help) and removed `draft-close-out` from `forcedSkips` in `internal/cli/done.go`.
- Simplified `closeHint` in `internal/cli/land.go` to return `next: good-vibes done <slug>` whenever `closeout.md` exists and is readable, dropping the `change.CloseoutIsDraft` branch.
- Updated `TestCloseHintNamesTheNextStep` in `internal/cli/land_test.go` so a `closeout.md` with `draft: true` front matter expects `next: good-vibes done rate-limit-api`.
- Updated `TestDoneRefusesDraftCloseout` in `internal/cli/cli_test.go` to assert `forcedSkips` no longer includes `draft-close-out`.

### Phase 2: Update config, orchestration, and prompts to write final close-outs

Tasks:

- [x] Replace `CloseoutConfig.Draft` (`implement.closeout.draft`) with `CloseoutConfig.Enabled` (`implement.closeout.enabled`, default `true`) in `internal/config/config.go` and `internal/config/defaults.toml`, and update `internal/config/config_test.go` and `internal/templates/files/config.toml`.
- [x] Rename `CloseoutDrafted` to `CloseoutWritten` in `internal/orchestrate/state.go`, update `CloseoutLine` and `writeCloseout` / `closeoutRepairPrompt` in `internal/orchestrate/closeout.go` (plus `internal/orchestrate/run.go` and `internal/orchestrate/prompts/closeout.md`) to write `closeout.md` without `draft: true` and keep any pre-existing file when not resuming, and update `internal/orchestrate/closeout_test.go`, `internal/orchestrate/run_test.go`, `internal/cli/implement_test.go`, and `internal/cli/cli_test.go`.

Phase totals: 2 checkpoints, 12m39s, $—, 2469592 input / 39802 output / 2257638 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Replace `CloseoutConfig.Draft` (`implement.closeout.draft`) with `CloseoutConfig.Enabled` (`implement.closeout.enabled`, default `true`) in `internal/config/config.go` and `internal/config/defaults.toml`, and update `internal/config/config_test.go` and `internal/templates/files/config.toml`.

- Replaced `CloseoutConfig.Draft` (`toml:"draft"`) with `CloseoutConfig.Enabled` (`toml:"enabled"`) in `internal/config/config.go` and updated its struct and field comments.
- Updated `[implement.closeout]` in `internal/config/defaults.toml` and `internal/templates/files/config.toml` from `draft = true` to `enabled = true` with updated comments.
- Updated `internal/config/config_test.go` to assert `got.Config.Implement.Closeout.Enabled` and `"implement.closeout.enabled"` in `TestKeysListsSchema`.
- Updated `Closeout.Draft` field references to `Closeout.Enabled` in `internal/orchestrate/closeout.go`, `internal/orchestrate/closeout_test.go`, and `internal/orchestrate/run_test.go` so the repository compiles and passes tests.

### Task 4: Rename `CloseoutDrafted` to `CloseoutWritten` in `internal/orchestrate/state.go`, update `CloseoutLine` and `writeCloseout` / `closeoutRepairPrompt` in `internal/orchestrate/closeout.go` (plus `internal/orchestrate/run.go` and `internal/orchestrate/prompts/closeout.md`) to write `closeout.md` without `draft: true` and keep any pre-existing file when not resuming, and update `internal/orchestrate/closeout_test.go`, `internal/orchestrate/run_test.go`, `internal/cli/implement_test.go`, and `internal/cli/cli_test.go`.

- Renamed `CloseoutDrafted` (`"drafted"`) to `CloseoutWritten` (`"written"`) in `internal/orchestrate/state.go` and updated `CloseoutState` and `Run.Closeout` comments.
- Updated `CloseoutLine`, `writeCloseout` (renamed from `draftCloseout`), `closeoutRepairPrompt`, `closeoutTurn`, `runCloseout`, and related messages in `internal/orchestrate/closeout.go` and `internal/orchestrate/run.go` to render `"written"` / `"not written"`, drop `draft: true` instructions, and keep any pre-existing `closeout.md` when `!resuming`.
- Updated `internal/orchestrate/prompts/closeout.md` to instruct the worker to write `# Close-out` without `draft: true` front matter.
- Updated `internal/orchestrate/closeout_test.go`, `internal/orchestrate/run_test.go`, `internal/cli/implement_test.go`, and `internal/cli/cli_test.go` (`TestStatusShowsTheCloseoutState`) for `CloseoutWritten`, `"written"` / `"not written"`, and non-draft close-out fixtures.

### Phase 3: Update skills, templates, living docs, and amended high-level docs

Tasks:

- [x] Update `internal/change/closeout_guide.md`, `internal/templates/files/skills/close/SKILL.md`, `internal/templates/files/agents.md`, `.agents/skills/gv-close/SKILL.md`, and `AGENTS.md` so `gv-close` writes or fixes `closeout.md` and runs `good-vibes done <slug>` without waiting for human sign-off, and verify `internal/templates` tests pass.
- [x] Update `GLOSSARY.md` (remove `Close-out draft` and cover run-written close-outs under `Close-out`) and `README.md` (drop close-out review from human responsibilities under `Philosophy`), fulfilling `amends: [glossary, readme]`.
- [x] Docs: regenerate `docs/reference/config.md` via `good-vibes docs generate` and update prose in `docs/reference/config.md`, `docs/reference/commands.md`, `docs/concepts/change-lifecycle.md`, `docs/concepts/orchestrated-runs.md`, and `docs/guides/getting-started.md`, then run `good-vibes docs index`, `good-vibes docs lint`, `good-vibes docs names`, and `good-vibes docs fences`.

Phase totals: 4 checkpoints, 11m26s, $—, 8580337 input / 125126 output / 7959441 cache read / 0 cache write tokens

Checkpoints: task-5, task-6, task-7, final Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Update `internal/change/closeout_guide.md`, `internal/templates/files/skills/close/SKILL.md`, `internal/templates/files/agents.md`, `.agents/skills/gv-close/SKILL.md`, and `AGENTS.md` so `gv-close` writes or fixes `closeout.md` and runs `good-vibes done <slug>` without waiting for human sign-off, and verify `internal/templates` tests pass.

- Updated `internal/change/closeout_guide.md`, `internal/templates/files/skills/close/SKILL.md`, and `.agents/skills/gv-close/SKILL.md` so `gv-close` checks and fixes any existing `closeout.md` and runs `good-vibes done <slug>` without `draft: true` or human sign-off.
- Updated step 5 (`Close`) in `internal/templates/files/agents.md` and `AGENTS.md` to drop the `draft: true` and human approval wording.
- Verified `go test -v ./internal/templates/...` passes (`TestCloseSkillHoldsCloseoutGuide`, `TestRootAgentsBlockMatchesTemplate`, `TestTemplatesPassMarkdownLint`, and all template tests).

### Task 6: Update `GLOSSARY.md` (remove `Close-out draft` and cover run-written close-outs under `Close-out`) and `README.md` (drop close-out review from human responsibilities under `Philosophy`), fulfilling `amends: [glossary, readme]`.

- Removed the `Close-out draft` section from `GLOSSARY.md` and updated `Close-out` to cover both orchestrated-run and `gv-close`-written `closeout.md` files.
- Removed close-out review from human responsibilities under `Philosophy` in `README.md`.
- Verified `good-vibes docs lint` passes (`ok`).

### Task 7: Docs: regenerate `docs/reference/config.md` via `good-vibes docs generate` and update prose in `docs/reference/config.md`, `docs/reference/commands.md`, `docs/concepts/change-lifecycle.md`, `docs/concepts/orchestrated-runs.md`, and `docs/guides/getting-started.md`, then run `good-vibes docs index`, `good-vibes docs lint`, `good-vibes docs names`, and `good-vibes docs fences`.

The worker wrote no notes.

## Final gate

- Rounds used: 2; verify failures: 0
- Final verify: passed
- Open issues: none

## Docs checked

- docs/guides/agent-access.md — still true: the diff only drops draft and sign-off wording from the embedded `agents.md` block and the `close` skill. The doc describes `guide`, the stubs, and install/remove, and never mentions drafts or a review gate. It treats those templates as printed text, so the new wording flows through unchanged. (claude@claude-sonnet-5-5)
