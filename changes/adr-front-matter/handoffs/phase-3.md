# Phase 3: Phase 3: Backfill this repo

## Done

### Task 5: Add `good-vibes docs dates` with `--check`: write `closed` on every ADR that lacks one from the first commit that added its file, skip an ADR with no history, and never overwrite an existing date. Docs: `reference/commands.md`.

- Added `good-vibes docs dates`, which fills `closed` on every ADR that lacks one from the UTC author date of the commit
  that first added the file. `gitx.Repo.FirstAddedDate` follows renames and reports a path with no add commit as absent.
- `docs dates --check` prints `would date <path> <date>` lines and exits `1` without writing while a date is available,
  and exits `0` when the only undated ADRs are ones git cannot date.
- An ADR with no history (uncommitted, unborn HEAD, or outside a git repository) is reported as skipped and the command
  still succeeds. An ADR that already carries a date is never listed or rewritten.
- `docs.Scan.SetClosedDates` reads every target before writing any and changes only the `closed` key, so a read failure
  leaves the tree alone and the body and other keys stay byte for byte.
- Added gitx and CLI tests for UTC conversion, a later edit, a rename, an uncommitted ADR, an outside path, a non-repo,
  never overwriting an existing date, the before/after `--check` exit codes, and the skipped output. Updated
  `reference/commands.md` prose and regenerated its command table.

### Task 6: Run it on this repo. Run `docs lint --fix` for the summaries cut at a list marker, rewrite by hand each summary that `summary-short` names so it says what changed, run `good-vibes docs index`, and confirm `docs lint --all`, `check`, and `docs index` pass with the maps newest first.

- Backfilled `closed` on every committed ADR with `good-vibes docs dates`, including the one file whose add exists only
  in a merge result. `docs dates --check` now reports `no missing dates`.
- Let `docs lint --fix` repair the five summaries that failed the summary rule, then rewrote by hand the ten summaries
  `summary-short` named plus the three fixed summaries that came back malformed.
- Regenerated `docs/llms.txt`, `docs/decisions/llms.txt`, and the nine `docs/decisions/areas/*.txt` maps. Each list is
  newest first with the date on the line.
- Added `--diff-merges=first-parent --no-patch` to `gitx.Repo.FirstAddedDate` so a path first carried by a merge commit
  still gets a date, with a regression test for that shape.
- Added the missing `area: review` to `changes/review-doc-suggestions/proposal.md`, which was the only thing keeping
  `good-vibes check` red. `docs lint --all` and `check` both pass.

## Deviations

### Task 5

The design says `--check` "lists ADRs that lack one and exits `1`". It exits `1` only when it can date a missing ADR.
Its own verification has an uncommitted ADR left over and expects `--check` to exit `0` afterward, and failing on a date
no command can supply would leave the check permanently red. Undatable ADRs are printed as skipped in both modes.

### Task 6

`docs dates` skipped `docs/decisions/tui-master-detail.md` as "no git history". Its original proposal path was added in
a merge commit `8f6da94` that neither parent carried, and plain `git log --diff-filter=A` hides merge diffs, so the add
was invisible. The command now asks for first-parent merge diffs, which dates the file from that merge. The design's
description of the first-add lookup still holds.

Three summaries that `docs lint --fix` rewrote did not read as sentences: `concise-docs` ended at "comment vs.",
`herdr-app` led with "1. **Status.**", and `faster-agent-switches` was a good sentence the rule misread because it ended
in "30.". They are hand-written now, as are the ten `summary-short` ones.

## Open issues

### Task 5

`closed` is written through `setFrontMatterKey`, whose YAML scalar encoder quotes date-like strings, so backfilled ADRs
carry `closed: "2026-01-02"`. `RenderDecision` quotes the same value at close, so the format matches new ADRs; existing
hand-written dates without quotes still parse.

### Task 6

`endsWithListMarker` treats any trailing number as a list marker, so a good summary ending in "20 to 30." fails the
summary rule and `--fix` replaces it. The rule and the design deliberately allow multi-digit markers, so a future change
should decide whether a trailing number is a marker or a value.

The backfilled dates are quoted (`closed: "2026-11-13"`) because they go through the same scalar encoder as a new ADR.
Hand-written dates without quotes still parse.

## Next-phase notes

### Task 5

The repo still has 134 `closed` warnings. The next task runs `docs dates` here, then `docs lint --fix`, hand rewrites for
`summary-short`, and `docs index`. `docs dates` writes files only; it never refreshes the generated maps.

### Task 6

Phase 3 is complete; the backfill leaves no `closed`, `summary`, or `summary-short` finding. `docs/decisions/areas/` is
new and untracked until the run commits it. Any later doc edit needs another `good-vibes docs index` before the final
gate.

## Files touched

- `changes/review-doc-suggestions/proposal.md`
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
- `docs/reference/commands.md`
- `internal/cli/docs_cmds.go`
- `internal/cli/docs_dates_test.go`
- `internal/docs/closedate.go`
- `internal/gitx/history.go`
- `internal/gitx/history_test.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: lint 8.4s, markdown 0s, test 1m7.1s, tidy 0s, docs 1.3s; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
