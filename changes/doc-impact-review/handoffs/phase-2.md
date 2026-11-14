# Phase 2: Phase 2: Retire sources and last_verified

## Done

### Task 3: Remove `Scan.Stale`, `LastChangeFunc`, `check.Options.LastChange`, `gitx.Repo.LastChangeDate`, and the `docs stale` command; add the `retired` lint rule and `docs lint --fix`; stop templates and `RenderDecision` from writing `last_verified`; update `docs/reference/doc-front-matter.md`, `docs/reference/commands.md`, and `docs/concepts/living-docs.md`

- Deleted `Scan.Stale`, `LastChangeFunc`, `check.Options.LastChange`, `gitx.Repo.LastChangeDate`, the `docs stale`
  command, the source-glob lint, and the now-unused `docs.DateLayout`/`ValidDate`.
- Kept `sources` and `last_verified` in `FrontMatter` so old docs still load under strict decoding. Lint reports a
  `retired` finding at the configured level, and `docs lint --fix` removes both keys line-by-line without touching other
  keys, comments, or spacing.
- Stopped `RenderDecision`, the five doc templates, the architecture template, and the glossary template from writing
  `last_verified`. Removed the date plumbing that existed only for that field: `Decision.Date`, `DoneOptions.Today`, and
  the `docs template` date.
- Updated `docs/reference/doc-front-matter.md`, `docs/reference/commands.md`, and `docs/concepts/living-docs.md`, plus
  `README.md` and `docs/guides/git-hooks.md`, which also described the retired behavior.
- Ran `good-vibes docs lint --fix` over the repo, including every ADR and both high-level docs. `good-vibes check` now
  reports no `stale` or `retired` finding.

### Task 4: Run `good-vibes docs lint --fix` over this repo's docs and ADRs, then `good-vibes docs index` and `good-vibes check`

- Built this worktree's binary and ran `good-vibes docs lint --fix` over the repo. It reported `ok` and fixed nothing:
  Task 3 already removed `sources` and `last_verified` from every doc and ADR.
- Ran `good-vibes docs index`. It rewrote `docs/llms.txt` with no content change, so the index is current.
- Ran `good-vibes check`. It reports `ok`, with no `stale` or `retired` findings.
- Ran `good-vibes docs lint --all` as a stronger sweep. Every doc, including ADRs and the high-level docs, passes.

## Deviations

### Task 3

- The design said to run `--fix` over `docs/`. The scan also includes high-level docs, so cleaning `ARCHITECTURE.md` and
  `GLOSSARY.md` trips the high-level guard. The proposal now lists `amends: [architecture, glossary]`; their content is
  unchanged apart from the retired key.
- The design did not name `Decision.Date` or `DoneOptions.Today`. Both existed only to fill `last_verified`, so they were
  removed with the write, along with the `renderADR` date parameter and the CLI call that passed it.
- `README.md` and `docs/guides/git-hooks.md` were outside the three named docs. Both named `docs stale`, `sources`, or
  `last_verified`, so leaving them would have described a system that no longer exists.

### Task 4

None. The task was a verification pass; the sweep had no work left because Task 3 did it alongside the code.

## Open issues

### Task 3

- `sources` and `last_verified` still parse on purpose. A later change can drop them from `FrontMatter` once projects
  have run `docs lint --fix`.
- `docs lint --fix` computes the changed set before rewriting, so a migration does not turn an old doc's unrelated
  warnings into errors just because the fix touched it.

### Task 4

- The installed `good-vibes` on `PATH` is an older build that rejects `docs lint --fix`. The commands above ran from a
  binary built out of this worktree. Anyone verifying these steps needs a fresh build, or must wait for an install.

## Next-phase notes

### Task 3

- `good-vibes docs lint --all`, `good-vibes check`, `go test ./...`, and `golangci-lint run ./...` pass in this tree.
- No code or current doc mentions `docs stale`, `Scan.Stale`, or a stale scan. The only remaining `last_verified` prose
  is in the historical ADR `docs/decisions/adr-close-out.md`, which stays as written.

### Task 4

- `sources` and `last_verified` still parse on purpose so old projects load. The repo itself carries neither, and
  `docs lint --all` confirms it.
- The only remaining `last_verified` prose is in the historical ADR `docs/decisions/adr-close-out.md`, which stays as
  written.

## Files touched

- `ARCHITECTURE.md`
- `GLOSSARY.md`
- `README.md`
- `docs/concepts/change-lifecycle.md`
- `docs/concepts/implement-sessions.md`
- `docs/concepts/living-docs.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/decisions/activity-view.md`
- `docs/decisions/adr-close-out.md`
- `docs/decisions/agent-access.md`
- `docs/decisions/agy-reviewer-permissions.md`
- `docs/decisions/artificial-analysis.md`
- `docs/decisions/change-dependencies.md`
- `docs/decisions/change-review-cadence.md`
- `docs/decisions/ci-check-snippet.md`
- `docs/decisions/default-implement.md`
- `docs/decisions/discover-models.md`
- `docs/decisions/docs-index-worktree.md`
- `docs/decisions/effort-criteria.md`
- `docs/decisions/effort-ratings.md`
- `docs/decisions/fast-test-suites.md`
- `docs/decisions/faster-agent-switches.md`
- `docs/decisions/final-gate-picker.md`
- `docs/decisions/final-gate.md`
- `docs/decisions/handoff-artifact-names.md`
- `docs/decisions/handoff-checkpoint.md`
- `docs/decisions/harness-adapters.md`
- `docs/decisions/herdr-agent-grid.md`
- `docs/decisions/herdr-agent-list.md`
- `docs/decisions/herdr-agent-names.md`
- `docs/decisions/herdr-app.md`
- `docs/decisions/herdr-board.md`
- `docs/decisions/herdr-display.md`
- `docs/decisions/herdr-panel-consolidate.md`
- `docs/decisions/herdr-panel-redesign.md`
- `docs/decisions/herdr-panel.md`
- `docs/decisions/herdr-runner-usage.md`
- `docs/decisions/herdr-runner.md`
- `docs/decisions/high-level-docs.md`
- `docs/decisions/hook-snippets.md`
- `docs/decisions/implement-preview.md`
- `docs/decisions/implement-profiles.md`
- `docs/decisions/implement-teams-per-run.md`
- `docs/decisions/land-ux.md`
- `docs/decisions/lane-ownership.md`
- `docs/decisions/link-tickets.md`
- `docs/decisions/live-run-view.md`
- `docs/decisions/living-docs.md`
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
- `docs/decisions/release-pipeline.md`
- `docs/decisions/resume-plan.md`
- `docs/decisions/reuse-check-results.md`
- `docs/decisions/review-cadence.md`
- `docs/decisions/reviewer-feedback.md`
- `docs/decisions/reviewer-prompt-templates.md`
- `docs/decisions/run-checkpoints.md`
- `docs/decisions/run-lock.md`
- `docs/decisions/run-select.md`
- `docs/decisions/run-view.md`
- `docs/decisions/run-watch.md`
- `docs/decisions/simplify-implement-agent-selection.md`
- `docs/decisions/site-starters.md`
- `docs/decisions/tui-hybrid-views.md`
- `docs/decisions/tui-implement-view.md`
- `docs/decisions/tui-master-detail.md`
- `docs/decisions/tui-run-view.md`
- `docs/decisions/usage-breakdown.md`
- `docs/decisions/usage-rollup.md`
- `docs/decisions/verify-gate.md`
- `docs/decisions/worktree-lifecycle.md`
- `docs/decisions/wrapped-todo-tasks.md`
- `docs/guides/agent-access.md`
- `docs/guides/docs-site.md`
- `docs/guides/getting-started.md`
- `docs/guides/git-hooks.md`
- `docs/guides/herdr.md`
- `docs/guides/install.md`
- `docs/guides/markdown.md`
- `docs/guides/tickets.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `docs/reference/doc-front-matter.md`
- `docs/runbooks/release.md`
- `internal/change/done.go`
- `internal/change/done_test.go`
- `internal/check/check.go`
- `internal/check/check_test.go`
- `internal/cli/check.go`
- `internal/cli/cli.go`
- `internal/cli/cli_test.go`
- `internal/cli/docs_cmds.go`
- `internal/cli/done.go`
- `internal/cli/init.go`
- `internal/docs/decision.go`
- `internal/docs/doc.go`
- `internal/docs/docs_test.go`
- `internal/docs/lint.go`
- `internal/docs/retired.go`
- `internal/docs/stale.go`
- `internal/gitx/gitx.go`
- `internal/gitx/gitx_test.go`
- `internal/templates/files/architecture.md`
- `internal/templates/files/docs/concept.md`
- `internal/templates/files/docs/decision.md`
- `internal/templates/files/docs/guide.md`
- `internal/templates/files/docs/reference.md`
- `internal/templates/files/docs/runbook.md`
- `internal/templates/files/glossary.md`
- `internal/templates/templates_test.go`
- `internal/templates/testdata/golden/architecture.md`
- `internal/templates/testdata/golden/docs/concept.md`
- `internal/templates/testdata/golden/docs/decision.md`
- `internal/templates/testdata/golden/docs/guide.md`
- `internal/templates/testdata/golden/docs/reference.md`
- `internal/templates/testdata/golden/docs/runbook.md`
- `internal/templates/testdata/golden/glossary.md`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: lint reused, test reused, mod 3.6s, docs 300ms
- Rounds used: 1 of 2; verify failures: 0
