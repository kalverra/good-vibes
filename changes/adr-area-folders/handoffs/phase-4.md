# Phase 4: Phase 4: Migrate this repo

## Done

### Task 10: Run `good-vibes docs area sync` on this repo, then `docs index`, and confirm `check`, `status`, `docs for internal/change --git`, and `pr-body` on a closed slug still work. Commit the move as its own commit.

- Ran `good-vibes docs area sync` on this repo. It moved all 129 ADRs into their area folders, sent the two replaced
  Herdr ADRs to `docs/decisions/herdr/replaced/`, and rewrote the relative links in the moved files.
- Ran `good-vibes docs index`; it regenerated `docs/llms.txt`, `docs/decisions/llms.txt`, and the nine area maps with
  the new paths.
- A second `docs area sync --dry-run` reports `would move 0`, so the migration is idempotent.
- `good-vibes check`, `good-vibes docs lint`, `good-vibes status`, `good-vibes docs for internal/change --git`, and
  `good-vibes pr-body commit-provenance` all succeed. The docs lookup and PR body show the nested ADR paths.
- Reflowed the three long lines that the longer links created in `changes/conventional-commits/proposal.md`, so the
  markdown check passes.

### Task 11: Docs: amend the glossary entries **Area** (drop "a field, not a folder, so an ADR keeps one path") and **ADR** (an ADR lives in its area's folder under `docs/decisions/`), pending `amends: [glossary]` on the proposal, and update the `docs/guides/reorganize-adr-areas.md` steps to say `set` and `rename` move files.

- Added `amends: [glossary]` to the proposal front matter so the glossary edit is allowed under the guard.
- **ADR** now says it lives in its area's folder under `docs/decisions/`, or in `unsorted/` when it has no declared
  area.
- **Area** drops "a field, not a folder" and says `docs area set`, `rename`, and `sync` file each ADR under its area
  folder.
- Guide step 5 now says `set` and `rename` move each ADR into its area folder and fix relative links, not that they
  rewrite only the `area` line.

## Deviations

### Task 10

- None.

### Task 11

- The guide's **Agent flow** paragraph repeated the same stale "touches only the `area` and `replaces` front matter
  lines" claim. It was corrected in place, because no later task names it and it would otherwise contradict step 5.

## Open issues

### Task 10

- `docs/guides/getting-started.md` still says a new ADR lands at `docs/decisions/rate-limit-api.md`. The guide is
  written for a repo without declared areas, but this repo now has them, so its example is stale. No task names it.
- `README.md` states the same flat path in its workflow summary and `done` example. It also describes the default
  fresh-repo layout, which has no areas, so it was left alone.
- Several ADRs mention old ADR paths in prose or code spans, for example `docs/decisions/herdr-app.md`. The design keeps
  path mentions as written, so those stay.
- Nine untracked area directories and the deleted root files are not yet staged; the next binary commit needs to pick
  them up as renames.

### Task 11

- `.agents/skills/gv-areas/SKILL.md` and its source `internal/templates/files/skills/areas/SKILL.md` still say both
  commands "rewrite only the `area` line" and "Touch only the `area` and `replaces` front matter lines". No task names
  the skill, so it was left alone; `agents install` would ship the stale advice.

## Next-phase notes

### Task 10

- The migration is complete; the next docs task can change the **Area** and **ADR** glossary entries and the
  `docs/guides/reorganize-adr-areas.md` steps without describing a pending move.
- Consider whether the getting-started guide and README quickstart should show the area path, or stay flat because they
  describe a fresh repo that declares no areas.
- `docs area sync` is a safe repair command now: a hand-moved ADR is reported by `check` and moved back by a rerun.

### Task 11

- The glossary and guide now describe the folder layout, so the docs side of the change is consistent.
- `docs/guides/getting-started.md`, `README.md`, and the areas skill still show flat ADR paths where an area repo now
  uses folders. Each is outside this task.

## Files touched

- `GLOSSARY.md`
- `changes/conventional-commits/proposal.md`
- `docs/decisions/agents/agent-access.md`
- `docs/decisions/agents/agy-reviewer-permissions.md`
- `docs/decisions/agents/artificial-analysis.md`
- `docs/decisions/agents/configure-skill.md`
- `docs/decisions/agents/discover-models.md`
- `docs/decisions/agents/harness-adapters.md`
- `docs/decisions/agents/harness-folder-access.md`
- `docs/decisions/agents/macos-config-path.md`
- `docs/decisions/agents/skill-prefix.md`
- `docs/decisions/agents/update-command.md`
- `docs/decisions/areas/agents.txt`
- `docs/decisions/areas/changes.txt`
- `docs/decisions/areas/docs.txt`
- `docs/decisions/areas/herdr.txt`
- `docs/decisions/areas/orchestration.txt`
- `docs/decisions/areas/release.txt`
- `docs/decisions/areas/review.txt`
- `docs/decisions/areas/runs.txt`
- `docs/decisions/areas/tui.txt`
- `docs/decisions/changes/change-dependencies.md`
- `docs/decisions/changes/change-record.md`
- `docs/decisions/changes/close-step.md`
- `docs/decisions/changes/commit-messages.md`
- `docs/decisions/changes/deep-lens.md`
- `docs/decisions/changes/link-tickets.md`
- `docs/decisions/changes/optional-accept-link.md`
- `docs/decisions/changes/phase-notes-from-tasks.md`
- `docs/decisions/changes/repo-lenses.md`
- `docs/decisions/changes/trust-agent-closeout.md`
- `docs/decisions/changes/wrapped-todo-tasks.md`
- `docs/decisions/docs/adr-close-out.md`
- `docs/decisions/docs/adr-front-matter.md`
- `docs/decisions/docs/commit-provenance.md`
- `docs/decisions/docs/concise-docs.md`
- `docs/decisions/docs/decision-areas.md`
- `docs/decisions/docs/decision-record.md`
- `docs/decisions/docs/doc-coverage.md`
- `docs/decisions/docs/doc-impact-review.md`
- `docs/decisions/docs/doc-name-check.md`
- `docs/decisions/docs/doc-principles.md`
- `docs/decisions/docs/doc-shape.md`
- `docs/decisions/docs/docs-for-code.md`
- `docs/decisions/docs/docs-index-worktree.md`
- `docs/decisions/docs/generated-docs.md`
- `docs/decisions/docs/high-level-docs.md`
- `docs/decisions/docs/living-docs.md`
- `docs/decisions/docs/markdown-lint.md`
- `docs/decisions/docs/readme-doc-checks.md`
- `docs/decisions/docs/tested-examples.md`
- `docs/decisions/herdr/herdr-agent-grid.md`
- `docs/decisions/herdr/herdr-agent-list.md`
- `docs/decisions/herdr/herdr-agent-names.md`
- `docs/decisions/herdr/herdr-display.md`
- `docs/decisions/herdr/herdr-mmdc-path.md`
- `docs/decisions/herdr/herdr-native-inspector.md`
- `docs/decisions/herdr/herdr-panel-consolidate.md`
- `docs/decisions/herdr/herdr-panel-redesign.md`
- `docs/decisions/herdr/herdr-panel.md`
- `docs/decisions/herdr/herdr-runner-usage.md`
- `docs/decisions/herdr/herdr-runner.md`
- `docs/decisions/herdr/replaced/herdr-app.md`
- `docs/decisions/herdr/replaced/herdr-board.md`
- `docs/decisions/orchestration/checkpoint-writer.md`
- `docs/decisions/orchestration/default-implement.md`
- `docs/decisions/orchestration/faster-agent-switches.md`
- `docs/decisions/orchestration/implement-blockers.md`
- `docs/decisions/orchestration/implement-prechecks.md`
- `docs/decisions/orchestration/implement-preview.md`
- `docs/decisions/orchestration/implement-profiles.md`
- `docs/decisions/orchestration/implement-teams-per-run.md`
- `docs/decisions/orchestration/lane-ownership.md`
- `docs/decisions/orchestration/lane-recorder.md`
- `docs/decisions/orchestration/optimize-implement.md`
- `docs/decisions/orchestration/optimize-worker-context.md`
- `docs/decisions/orchestration/orchestrator.md`
- `docs/decisions/orchestration/parallel-phases.md`
- `docs/decisions/orchestration/phase-roster.md`
- `docs/decisions/orchestration/role-turn.md`
- `docs/decisions/orchestration/round-loop.md`
- `docs/decisions/orchestration/simplify-implement-agent-selection.md`
- `docs/decisions/orchestration/stop-stalled-turns.md`
- `docs/decisions/release/ci-check-snippet.md`
- `docs/decisions/release/github-host-port.md`
- `docs/decisions/release/hook-snippets.md`
- `docs/decisions/release/pr-body-quality.md`
- `docs/decisions/release/pr-body.md`
- `docs/decisions/release/publish-prs.md`
- `docs/decisions/release/release-pipeline.md`
- `docs/decisions/release/site-starters.md`
- `docs/decisions/review/change-review-cadence.md`
- `docs/decisions/review/complexity-risk-ratings.md`
- `docs/decisions/review/effort-criteria.md`
- `docs/decisions/review/effort-ratings.md`
- `docs/decisions/review/fast-test-suites.md`
- `docs/decisions/review/final-gate-picker.md`
- `docs/decisions/review/final-gate.md`
- `docs/decisions/review/fixing-checks.md`
- `docs/decisions/review/optimize-review-loop.md`
- `docs/decisions/review/reuse-check-results.md`
- `docs/decisions/review/review-analysis.md`
- `docs/decisions/review/review-cadence.md`
- `docs/decisions/review/review-diff-files.md`
- `docs/decisions/review/review-gate-checks.md`
- `docs/decisions/review/reviewer-feedback.md`
- `docs/decisions/review/reviewer-prompt-templates.md`
- `docs/decisions/review/verify-gate.md`
- `docs/decisions/runs/auto-close.md`
- `docs/decisions/runs/batch-close.md`
- `docs/decisions/runs/handoff-artifact-names.md`
- `docs/decisions/runs/handoff-checkpoint.md`
- `docs/decisions/runs/land-ux.md`
- `docs/decisions/runs/landing-module.md`
- `docs/decisions/runs/pair-history.md`
- `docs/decisions/runs/resume-final-gate.md`
- `docs/decisions/runs/resume-plan.md`
- `docs/decisions/runs/run-branch-materialize.md`
- `docs/decisions/runs/run-checkpoints.md`
- `docs/decisions/runs/run-lock.md`
- `docs/decisions/runs/run-pairs.md`
- `docs/decisions/runs/run-policy.md`
- `docs/decisions/runs/run-select.md`
- `docs/decisions/runs/ship-runs.md`
- `docs/decisions/runs/sign-commits-on-land.md`
- `docs/decisions/runs/start-plan-inputs.md`
- `docs/decisions/runs/start-plan.md`
- `docs/decisions/runs/temp-outside-tree.md`
- `docs/decisions/runs/usage-breakdown.md`
- `docs/decisions/runs/usage-rollup.md`
- `docs/decisions/runs/worktree-lifecycle.md`
- `docs/decisions/tui/activity-view.md`
- `docs/decisions/tui/live-run-view.md`
- `docs/decisions/tui/phase-progress-view.md`
- `docs/decisions/tui/run-view.md`
- `docs/decisions/tui/run-watch.md`
- `docs/decisions/tui/tui-hybrid-views.md`
- `docs/decisions/tui/tui-implement-view.md`
- `docs/decisions/tui/tui-master-detail.md`
- `docs/decisions/tui/tui-run-view.md`
- `docs/guides/reorganize-adr-areas.md`

## Run log

- Mode: 
- Checkpoints: task-10, task-11
- Verify: verify passed: markdown 0s, docs 200ms; skipped: lint (no matching files), test (no matching files), mod (no matching files), tidy (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
