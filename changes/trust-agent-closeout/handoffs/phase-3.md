# Phase 3: Phase 3: Update skills, templates, living docs, and amended high-level docs

## Done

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

## Deviations

None.

## Open issues

### Task 5

- Remaining `docs/`, `GLOSSARY.md`, `README.md`, and `internal/change` draft-gate cleanup are still pending in later tasks.

### Task 6

- `docs/` updates (regenerating `docs/reference/config.md`, renaming `#close-out-draft` anchors, and updating `docs/` references) and `internal/change` draft-gate cleanup remain for later tasks.

## Next-phase notes

### Task 5

- None.

## Files touched

- `.agents/skills/gv-close/SKILL.md`
- `AGENTS.md`
- `GLOSSARY.md`
- `README.md`
- `docs/concepts/change-lifecycle.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/guides/getting-started.md`
- `docs/llms.txt`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/change/closeout_guide.md`
- `internal/templates/files/agents.md`
- `internal/templates/files/skills/close/SKILL.md`

## Run log

- Mode: 
- Checkpoints: task-5, task-6, task-7
- Verify: verify passed: docs 1.9s; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
