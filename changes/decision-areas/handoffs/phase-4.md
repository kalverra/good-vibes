# Phase 4: Phase 4: Add the reorganize skill and use it here

## Done

### Task 7: Add the embedded `areas` skill, install it with `init` and `update`, test it is listed and names both commands, and refresh the repo's installed skills with `good-vibes update`. Docs: a guide, `guides/reorganize-adr-areas.md`, for when to reorganize and how to run the flow; `guides/agent-access.md` where it lists the skills.

- Added the embedded `areas` skill at `internal/templates/files/skills/areas/SKILL.md`. It walks the status, proposal,
  config edit, `docs area set` / `docs area rename`, hand-set `replaces`, and `docs index` / `docs lint` flow.
- `init` and `update` install it through the existing `templates.SkillNames` walk. A test runs both and checks the
  installed bytes; another checks the skill is listed and names both area commands.
- Refreshed the repo's own installed skills with the local binary: `.agents/skills/gv-areas/SKILL.md` now exists and
  matches the embedded copy.
- Added `docs/guides/reorganize-adr-areas.md` for when the area list needs work and how to run the flow, and registered
  it in `docs/llms.txt` with `docs index`.
- Added `gv-areas` to the skill lists in `docs/guides/agent-access.md` and `docs/reference/commands.md`.

### Task 8: Run the skill on this repo. Propose an area list with a one-line summary each and ask a person to approve it (a blocker in an orchestrated run) before writing anything. Then declare it in `good-vibes.toml`, assign every ADR with `docs area set`, set `replaces` on each ADR whose prose says it replaces another, set `area` on every open change and on this change's own proposal, and run `good-vibes docs index`. `docs lint`, `check`, and `docs index` pass, and the top map is under 40 lines. Docs: rewrite the decisions line in `README.md` only if it names a flat list.

- Proposed nine areas with one-line summaries in a blocker and got a person's approval before writing. Declared them
  in `good-vibes.toml`: `runs`, `orchestration`, `review`, `docs`, `changes`, `agents`, `herdr`, `tui`, and `release`.
- Assigned all 119 ADRs with `good-vibes docs area set`; `docs area` reports no unsorted or undeclared ADRs.
- Set `replaces: [adr-herdr-app]` on `adr-agy-reviewer-permissions` and `replaces: [adr-herdr-board]` on
  `adr-live-run-view`, the two ADRs whose prose says it supersedes an earlier one.
- Added `area` to the eight open proposals: `docs` for `adr-front-matter`, `decision-areas`, and
  `review-and-security-docs`; `changes` for `design-accept`; `runs` for `land-batch` and `stacked-runs`; `review` for
  `review-prs` and `shared-check-slots`.
- Ran `good-vibes docs index`. The top map is 15 lines with one line per area, and each area has its own map under
  `docs/decisions/areas/`.

## Deviations

### Task 7

- The task named only the new guide and `agent-access.md`, but `docs/reference/commands.md` prints the valid `guide`
  names and the installed skill set. I added `areas` there too so the reference matches the binary.
- The new guide does not list `internal/templates/files/skills/areas` in `covers`, because the same-type `covers` entry
  overlaps `agent-access.md`'s skills folder. The guide points at the skill in prose instead.
- `docs index` rewrote `docs/llms.txt` and `docs/decisions/llms.txt`. The decisions map is still the flat map because
  this repo declares no areas yet; Phase 4 backfills that.

### Task 8

- The installed `good-vibes` on `PATH` predated this branch and failed on `area` in the proposal and on
  `docs.areas.*` in config. I refreshed it with `mise run install:local` (`fedf6b0-dirty`) before the final checks. The
  repo changes themselves match the approved plan.
- `README.md` was left alone because its decisions line does not name a flat list.

## Open issues

### Task 7

- The repo still declares no `[docs.areas.<name>]` tables, so every ADR is unsorted and the decisions map is flat until
  the backfill step lands. `docs area` currently reports the whole decision folder as unsorted.
- The `.agents/skills` copies are written by `update`, not by hand. A later edit to the embedded skill needs another
  `good-vibes update` to reach the repo copy.

### Task 8

- `adr-herdr-app` and `adr-herdr-board` still carry their original prose. The map marks them replaced; nothing edits the
  old ADR, as the design requires.
- The proposal `area` key is hand-written here because no CLI command edits proposal front matter. Future proposals get
  it from `propose --area`.
- `docs/decisions/areas/` is generated output. Editing an area map by hand loses the next `docs index`.
- The binary must be at least as new as this repo, as the design's rollout order says. `~/go/bin/good-vibes` was
  refreshed here, but another machine reading this checkout with an older binary gets the strict front-matter error.

## Next-phase notes

### Task 7

- The skill test lives in `TestAreasSkillWalksReorganizeFlow` in `internal/templates/templates_test.go`; the install test
  is `TestInitAndUpdateInstallAreasSkill` in `internal/cli/update_test.go`.
- `TestSkillsInstallWritesStubs` now expects nine embedded skills. Any future skill makes that count stale.
- The guide's config example is `[docs.areas.herdr]`, the smallest useful table. It mirrors the shape in
  `docs/reference/config.md#adr-areas` without repeating the key table.

### Task 8

- There is no task after this one in Phase 4. The close-out can cite the 15-line top map and the clean `docs area`
  report.
- `docs lint`, `good-vibes check`, `docs index`, `rumdl check .`, and the `docs`, `cli`, `change`, `closing`, and `check`
  package tests all pass on the final tree.
- Keep the `[docs.areas.*]` tables in `good-vibes.toml` in sync with the `area` values. `docs area` names any mismatch;
  `docs area rename` and `set` fix the ADRs, and config is edited by hand.

## Files touched

- `.agents/skills/gv-areas/SKILL.md`
- `changes/adr-front-matter/proposal.md`
- `changes/design-accept/proposal.md`
- `changes/land-batch/proposal.md`
- `changes/review-and-security-docs/proposal.md`
- `changes/review-prs/proposal.md`
- `changes/shared-check-slots/proposal.md`
- `changes/stacked-runs/proposal.md`
- `docs/decisions/activity-view.md`
- `docs/decisions/adr-close-out.md`
- `docs/decisions/agent-access.md`
- `docs/decisions/agy-reviewer-permissions.md`
- `docs/decisions/areas/agents.txt`
- `docs/decisions/areas/changes.txt`
- `docs/decisions/areas/docs.txt`
- `docs/decisions/areas/herdr.txt`
- `docs/decisions/areas/orchestration.txt`
- `docs/decisions/areas/release.txt`
- `docs/decisions/areas/review.txt`
- `docs/decisions/areas/runs.txt`
- `docs/decisions/areas/tui.txt`
- `docs/decisions/artificial-analysis.md`
- `docs/decisions/auto-close.md`
- `docs/decisions/batch-close.md`
- `docs/decisions/change-dependencies.md`
- `docs/decisions/change-record.md`
- `docs/decisions/change-review-cadence.md`
- `docs/decisions/ci-check-snippet.md`
- `docs/decisions/close-step.md`
- `docs/decisions/commit-messages.md`
- `docs/decisions/complexity-risk-ratings.md`
- `docs/decisions/concise-docs.md`
- `docs/decisions/configure-skill.md`
- `docs/decisions/deep-lens.md`
- `docs/decisions/default-implement.md`
- `docs/decisions/discover-models.md`
- `docs/decisions/doc-coverage.md`
- `docs/decisions/doc-impact-review.md`
- `docs/decisions/doc-name-check.md`
- `docs/decisions/doc-principles.md`
- `docs/decisions/doc-shape.md`
- `docs/decisions/docs-for-code.md`
- `docs/decisions/docs-index-worktree.md`
- `docs/decisions/effort-criteria.md`
- `docs/decisions/effort-ratings.md`
- `docs/decisions/fast-test-suites.md`
- `docs/decisions/faster-agent-switches.md`
- `docs/decisions/final-gate-picker.md`
- `docs/decisions/final-gate.md`
- `docs/decisions/fixing-checks.md`
- `docs/decisions/generated-docs.md`
- `docs/decisions/github-host-port.md`
- `docs/decisions/handoff-artifact-names.md`
- `docs/decisions/handoff-checkpoint.md`
- `docs/decisions/harness-adapters.md`
- `docs/decisions/herdr-agent-grid.md`
- `docs/decisions/herdr-agent-list.md`
- `docs/decisions/herdr-agent-names.md`
- `docs/decisions/herdr-app.md`
- `docs/decisions/herdr-board.md`
- `docs/decisions/herdr-display.md`
- `docs/decisions/herdr-mmdc-path.md`
- `docs/decisions/herdr-native-inspector.md`
- `docs/decisions/herdr-panel-consolidate.md`
- `docs/decisions/herdr-panel-redesign.md`
- `docs/decisions/herdr-panel.md`
- `docs/decisions/herdr-runner-usage.md`
- `docs/decisions/herdr-runner.md`
- `docs/decisions/high-level-docs.md`
- `docs/decisions/hook-snippets.md`
- `docs/decisions/implement-blockers.md`
- `docs/decisions/implement-prechecks.md`
- `docs/decisions/implement-preview.md`
- `docs/decisions/implement-profiles.md`
- `docs/decisions/implement-teams-per-run.md`
- `docs/decisions/land-ux.md`
- `docs/decisions/lane-ownership.md`
- `docs/decisions/lane-recorder.md`
- `docs/decisions/link-tickets.md`
- `docs/decisions/live-run-view.md`
- `docs/decisions/living-docs.md`
- `docs/decisions/llms.txt`
- `docs/decisions/macos-config-path.md`
- `docs/decisions/markdown-lint.md`
- `docs/decisions/optimize-implement.md`
- `docs/decisions/optimize-review-loop.md`
- `docs/decisions/optimize-worker-context.md`
- `docs/decisions/optional-accept-link.md`
- `docs/decisions/orchestrator.md`
- `docs/decisions/parallel-phases.md`
- `docs/decisions/phase-notes-from-tasks.md`
- `docs/decisions/phase-progress-view.md`
- `docs/decisions/phase-roster.md`
- `docs/decisions/pr-body-quality.md`
- `docs/decisions/pr-body.md`
- `docs/decisions/publish-prs.md`
- `docs/decisions/readme-doc-checks.md`
- `docs/decisions/release-pipeline.md`
- `docs/decisions/repo-lenses.md`
- `docs/decisions/resume-final-gate.md`
- `docs/decisions/resume-plan.md`
- `docs/decisions/reuse-check-results.md`
- `docs/decisions/review-analysis.md`
- `docs/decisions/review-cadence.md`
- `docs/decisions/review-diff-files.md`
- `docs/decisions/review-gate-checks.md`
- `docs/decisions/reviewer-feedback.md`
- `docs/decisions/reviewer-prompt-templates.md`
- `docs/decisions/round-loop.md`
- `docs/decisions/run-branch-materialize.md`
- `docs/decisions/run-checkpoints.md`
- `docs/decisions/run-lock.md`
- `docs/decisions/run-pairs.md`
- `docs/decisions/run-policy.md`
- `docs/decisions/run-select.md`
- `docs/decisions/run-view.md`
- `docs/decisions/run-watch.md`
- `docs/decisions/ship-runs.md`
- `docs/decisions/sign-commits-on-land.md`
- `docs/decisions/simplify-implement-agent-selection.md`
- `docs/decisions/site-starters.md`
- `docs/decisions/skill-prefix.md`
- `docs/decisions/start-plan.md`
- `docs/decisions/stop-stalled-turns.md`
- `docs/decisions/temp-outside-tree.md`
- `docs/decisions/tested-examples.md`
- `docs/decisions/trust-agent-closeout.md`
- `docs/decisions/tui-hybrid-views.md`
- `docs/decisions/tui-implement-view.md`
- `docs/decisions/tui-master-detail.md`
- `docs/decisions/tui-run-view.md`
- `docs/decisions/update-command.md`
- `docs/decisions/usage-breakdown.md`
- `docs/decisions/usage-rollup.md`
- `docs/decisions/verify-gate.md`
- `docs/decisions/worktree-lifecycle.md`
- `docs/decisions/wrapped-todo-tasks.md`
- `docs/guides/agent-access.md`
- `docs/guides/reorganize-adr-areas.md`
- `docs/llms.txt`
- `docs/reference/commands.md`
- `good-vibes.toml`
- `internal/cli/skills_test.go`
- `internal/cli/update_test.go`
- `internal/templates/files/skills/areas/SKILL.md`
- `internal/templates/templates_test.go`

## Run log

- Mode: 
- Checkpoints: task-7, task-8
- Verify: verify passed: markdown 200ms, docs 600ms; skipped: lint (no matching files), test (no matching files), mod (no matching files), tidy (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 1
