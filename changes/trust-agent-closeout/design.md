# Design: Trust the agent's close-out

## Context

Three packages enforce the human review step on `closeout.md` today: `internal/change`, `internal/orchestrate`, and
`internal/cli`.

```mermaid
flowchart TD
  CFG[config: implement.closeout.draft] --> ORCH[orchestrate: closeout turn]
  ORCH -->|writes draft: true| CO[closeout.md]
  SKILL[gv-close skill & CloseoutGuide] -->|asks person to delete draft: true| CO
  CO -->|CloseoutIsDraft?| LAND[cli: closeHint]
  CO -->|closeoutDraftProblem| DONE[change: PlanDone]
  DONE -->|refuses draft: true unless --force| ADR[docs/decisions/slug.md]
```

Today:

- `internal/change/closeout.go` defines `CloseoutDraftKey`, `IsDraft`, `CloseoutIsDraft`, and `closeoutDraftProblem`.
  `PlanDone` calls `closeoutDraftProblem` before `closeoutSections`, refusing any `closeout.md` with `draft: true`
  unless `DoneOptions.Force` is set.
- `internal/orchestrate/closeout.go` checks `cfg.Implement.Closeout.Draft`, reads `internal/orchestrate/prompts/closeout.md`
  (which instructs the worker to emit `draft: true` front matter), skips the turn when an existing `closeout.md` lacks
  `draft: true` ("a person's work"), and replaces an existing file that still has `draft: true`.
- `internal/cli/land.go` inspects `change.CloseoutIsDraft` in `closeHint` to tell the person to read `closeout.md` and
  delete `draft: true` before running `good-vibes done <slug>`.
- `internal/cli/done.go` documents the draft refusal in `doneCmd` and lists `draft-close-out` in `forcedSkips`.
- `internal/change/closeout_guide.md` is embedded as `change.CloseoutGuide` and asserted to match
  `internal/templates/files/skills/close/SKILL.md` in `internal/templates/templates_test.go`.

## Approach

Remove the `draft: true` marker and its human-approval gate end-to-end while keeping close-out generation and required
section validation intact.

```mermaid
flowchart TD
  CFG[config: implement.closeout.enabled] --> ORCH[orchestrate: closeout turn]
  ORCH -->|writes valid closeout.md, no draft marker| CO[closeout.md]
  SKILL[gv-close skill & CloseoutGuide] -->|writes or fixes, runs done| CO
  CO -->|exists?| LAND[cli: closeHint -> done]
  CO -->|closeoutSections| DONE[change: PlanDone]
  DONE -->|writes ADR & deletes change| ADR[docs/decisions/slug.md]
```

### Key seams and choices

1. **`internal/change` (close-out validation).** Remove `CloseoutDraftKey`, `IsDraft`, `CloseoutIsDraft`, and
   `closeoutDraftProblem`. `PlanDone` checks only `closeoutSections(c, opts.Force)` so any `closeout.md` with the four
   required non-empty sections (`Consequences`, `Alternatives considered`, `Implementation notes`, `Follow-ups`) closes
   immediately.
2. **`internal/config` (`CloseoutConfig`).** Replace `CloseoutConfig.Draft` (`implement.closeout.draft`) with
   `CloseoutConfig.Enabled` (`implement.closeout.enabled`, default `true`). Because `good-vibes` is a PoC, dropping the
   `draft` key instead of keeping a misleading name or alias keeps config, `good-vibes docs names`, and generated docs
   consistent.
3. **`internal/orchestrate` (close-out turn and state).**
   - Rename `CloseoutDrafted` (`"drafted"`) to `CloseoutWritten` (`"written"`), and have `CloseoutLine` print
     `"written"`, `"not written (<reason>)"`, `"not written"`, or `"pending"`.
   - Remove `draft: true` instructions from `internal/orchestrate/prompts/closeout.md` and `closeoutRepairPrompt`. The
     turn still writes only `closeout.md` under `guardCloseoutTree` and folds into the last checkpoint.
   - Pre-existing `closeout.md` handling: when `!resuming` and `closeout.md` already exists in the worktree, keep it and
     mark `state.Status = CloseoutWritten` without starting a turn (preserving the existing behavior when a person or
     earlier step already wrote the file). On a resumed blocked turn (`resuming == true`), continue the worker session
     as today.
4. **`internal/cli` (`done` and `land`).**
   - `closeHint` in `internal/cli/land.go` simplifies to two branches: if `closeout.md` is missing/unreadable, suggest
     writing it with the `gv-close` skill; otherwise print `next: good-vibes done <slug>`.
   - `doneCmd` and `forcedSkips` in `internal/cli/done.go` drop all draft-marker wording.
5. **Templates, skills, and docs.**
   - Update `internal/change/closeout_guide.md` and `internal/templates/files/skills/close/SKILL.md` (plus the repo's
     installed `.agents/skills/gv-close/SKILL.md` and `AGENTS.md` from `internal/templates/files/agents.md`) so the
     close skill fixes or writes `closeout.md` and runs `good-vibes done <slug>` without waiting for human sign-off.
   - Update `GLOSSARY.md` (drop `Close-out draft` and describe run-written close-outs under `Close-out`) and `README.md`
     (drop close-out review from human responsibilities under `Philosophy`), matching `amends: [glossary, readme]`.
   - Regenerate `docs/reference/config.md` key tables via `good-vibes docs generate`, rename `## Close-out draft` /
     `### Close-out draft` anchors to `Close-out`, and update `docs/` references.

### Trade-offs

- **Replacing `implement.closeout.draft` with `implement.closeout.enabled`:** breaks any existing user config that sets
  `draft = false`, in exchange for clear naming with no "draft" baggage; accepted per the repo's PoC policy.
- **Keeping any existing `closeout.md` on a fresh run:** if a change completes a second run after a prior run wrote
  `closeout.md`, the second run leaves the existing file alone unless removed first. Rejected re-writing unconditionally
  because a person may have written or edited `closeout.md` beforehand; the `gv-close` skill remains available to update
  it.

## Verification

- Standard checks: `go test ./...`, `go test -race ./...`, `golangci-lint run ./...`, `good-vibes docs lint`,
  `good-vibes docs generate --check`, `good-vibes docs names`, and `good-vibes docs fences` all pass.
- Behavioral checks:
  - Orchestrated run writes `changes/<slug>/closeout.md` with no `draft: true` front matter, sets `Closeout.Status` to
    `written`, and records `Close-out: written` in `summary.md` and `good-vibes status`.
  - Pre-existing `closeout.md` skips the close-out turn when `!resuming`; a resumed blocked turn completes it; a failed
    close-out turn resets the worktree and records `not written (<reason>)` while leaving the run `done`.
  - Landing a run with `closeout.md` prints `next: good-vibes done <slug>`.
  - `good-vibes done <slug>` closes a valid `closeout.md` (even if an older file happens to carry `draft: true`), and
    still refuses a missing or incomplete `closeout.md` unless `--force` is passed.
  - `internal/templates` tests pass, confirming `closeout_guide.md` and the `close` skill match.

## Risks

- **Doc anchor and name drift:** renaming `implement.closeout.draft` and `#close-out-draft` can leave stale anchors or
  config names in `docs/`. `good-vibes docs lint`, `docs names`, `docs fences`, and `docs generate --check` catch any
  mismatch automatically.
- **Unreviewed close-outs reaching ADRs:** without a human check before `good-vibes done`, a low-quality close-out lands
  directly in `docs/decisions/<slug>.md`. Mitigated by `closeoutSections` validation, the repair turn, and the ability
  to edit the ADR afterward.

## TODO

Effort: medium (spans five packages—change, config, orchestrate, cli, templates—plus generated and amended docs, requiring consistent contracts across run state, prompts, landing hints, and doc checks)

### Phase 1: Remove the draft marker gate from change and cli

Effort: easy (local removal of the draft check and branch across change and cli with matching test updates)

- [x] Remove `CloseoutDraftKey`, `IsDraft`, `CloseoutIsDraft`, and `closeoutDraftProblem` from
  `internal/change/closeout.go` and `PlanDone` in `internal/change/done.go`, keeping `closeoutSections` enforcement
  intact, and update `internal/change/closeout_test.go` and `internal/change/done_test.go`.
- [x] Update `doneCmd`, `--force` help, and `forcedSkips` in `internal/cli/done.go` plus `closeHint` in
  `internal/cli/land.go` so landing prints `next: good-vibes done <slug>` whenever `closeout.md` exists, and update
  `internal/cli/cli_test.go` and `internal/cli/land_test.go`.

### Phase 2: Update config, orchestration, and prompts to write final close-outs

- [x] Replace `CloseoutConfig.Draft` (`implement.closeout.draft`) with `CloseoutConfig.Enabled`
  (`implement.closeout.enabled`, default `true`) in `internal/config/config.go` and `internal/config/defaults.toml`, and
  update `internal/config/config_test.go` and `internal/templates/files/config.toml`.
- [x] Rename `CloseoutDrafted` to `CloseoutWritten` in `internal/orchestrate/state.go`, update `CloseoutLine` and
  `writeCloseout` / `closeoutRepairPrompt` in `internal/orchestrate/closeout.go` (plus `internal/orchestrate/run.go` and
  `internal/orchestrate/prompts/closeout.md`) to write `closeout.md` without `draft: true` and keep any pre-existing
  file when not resuming, and update `internal/orchestrate/closeout_test.go`, `internal/orchestrate/run_test.go`,
  `internal/cli/implement_test.go`, and `internal/cli/cli_test.go`.

### Phase 3: Update skills, templates, living docs, and amended high-level docs

Effort: easy (prose, template, and generated doc updates verified by templates tests and docs checks)

- [x] Update `internal/change/closeout_guide.md`, `internal/templates/files/skills/close/SKILL.md`,
  `internal/templates/files/agents.md`, `.agents/skills/gv-close/SKILL.md`, and `AGENTS.md` so `gv-close` writes or
  fixes `closeout.md` and runs `good-vibes done <slug>` without waiting for human sign-off, and verify `internal/templates`
  tests pass.
- [x] Update `GLOSSARY.md` (remove `Close-out draft` and cover run-written close-outs under `Close-out`) and `README.md`
  (drop close-out review from human responsibilities under `Philosophy`), fulfilling `amends: [glossary, readme]`.
- [x] Docs: regenerate `docs/reference/config.md` via `good-vibes docs generate` and update prose in
  `docs/reference/config.md`, `docs/reference/commands.md`, `docs/concepts/change-lifecycle.md`,
  `docs/concepts/orchestrated-runs.md`, and `docs/guides/getting-started.md`, then run `good-vibes docs index`,
  `good-vibes docs lint`, `good-vibes docs names`, and `good-vibes docs fences`.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
