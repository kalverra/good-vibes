---
slug: complexity-risk-ratings
run: 20261120-175321-complexity-risk-ratings
outcome: done
generated: 2026-11-20T19:19:13Z
---

# Run summary: complexity-risk-ratings

## Outcome

- Status: done
- Branch: complexity-risk-ratings
- Close-out: written
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 12 of 12
- Phases: 5
- Checkpoints: 13
- Duration: 1h14m
- Cost: $—
- Fresh input tokens: 2291298
- Cache read tokens: 36908813
- Cache write tokens: 0
- Output tokens: 466098

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 39666209 | $— |

## Phases

### Phase 1: Add complexity and risk parsing, config schema, and check rules

Tasks:

- [x] Add `change.Level`, `change.Ratings`, `Meta.Complexity`/`Meta.Risk`, per-phase `Complexity:`/`Risk:` parsing (plus `Todo.DesignRatingLines`, `MaxRatings`, `EffectiveRatings`), `prbody` meta-paragraph prefixes, and `check` validation rules with unit tests in `internal/change` and `internal/check`.
- [x] Add `implement.complexity` (`worker`, `max_rounds`) and `implement.risk` (`reviewers`, `review_cadence`, `final`) tables, validation, and `# docgen:keys` entries in `internal/config`, with tests verifying layering and omitted vs explicit empty `reviewers = []`.

Phase totals: 2 checkpoints, 8m13s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `change.Level`, `change.Ratings`, `Meta.Complexity`/`Meta.Risk`, per-phase `Complexity:`/`Risk:` parsing (plus `Todo.DesignRatingLines`, `MaxRatings`, `EffectiveRatings`), `prbody` meta-paragraph prefixes, and `check` validation rules with unit tests in `internal/change` and `internal/check`.

- Added `change.Level`, `change.Ratings`, `ParseLevel`, `Badge`, `Rank`, `MaxLevel`, and `parseRatingLine` in `internal/change/rating.go` with unit tests in `internal/change/rating_test.go`.
- Added `Meta.Complexity` and `Meta.Risk` to `internal/change/proposal.go` (decoded and normalized via `ParseLevel`), keeping `Meta.Effort` intact for the staged cutover.
- Added per-phase `Complexity:`/`Risk:` parsing, `Todo.DesignRatingLines`, `Phase.Ratings()`, `Todo.MaxRatings()`, and `EffectiveRatings()` in `internal/change/todo.go` with unit tests in `internal/change/todo_test.go`.
- Added `"complexity is"`, `"risk is"`, and `"complexity and risk"` prefixes to `isDecisionMetaParagraph` in `internal/change/prbody.go` with a unit test in `internal/change/prbody_test.go`.
- Added proposal/phase `complexity` and `risk` validation and design-level rating rejection in `internal/check/check.go` with unit tests in `internal/check/check_test.go`.

### Task 2: Add `implement.complexity` (`worker`, `max_rounds`) and `implement.risk` (`reviewers`, `review_cadence`, `final`) tables, validation, and `# docgen:keys` entries in `internal/config`, with tests verifying layering and omitted vs explicit empty `reviewers = []`.

- Added `ComplexityConfig` (`worker`, `max_rounds`) and `RiskConfig` (`reviewers`, `review_cadence`, `final`) plus `ImplementConfig.Complexity` and `ImplementConfig.Risk` maps in `internal/config/config.go`.
- Added `validateComplexity`, `validateRisk`, `validateRatingLevel`, and shared `FinalConfig.validate` in `internal/config/config.go`, keeping `ImplementConfig.Effort` intact for the staged cutover.
- Added commented `[implement.complexity.*]` / `[implement.risk.*]` examples and `# docgen:keys` rows (`implement.complexity.<level>.*`, `implement.risk.<level>.*`) in `internal/config/defaults.toml`.
- Added unit tests in `internal/config/config_test.go` verifying schema keys, loading, validation errors, omitted (`nil`) vs explicit empty (`reviewers = []`) slices, and multi-layer config merging.

### Phase 2: Compose complexity and risk in start planning and CLI implement

Tasks:

- [x] Add `Ratings` to `implement.Brief`, compose `implement.complexity` and `implement.risk` directly in `orchestrate.PlanStart` (`by rating` choice, per-phase worker/reviewers/cadence, max-complexity `MaxRounds`, and max-risk `FinalConfig` overlay), simplify `RunProfile`, and cover precedence and `Draft` replanning in `internal/orchestrate` tests.
- [x] Wire `internal/cli/implement.go` to the rating-based `PlanStart` (passing explicit `--max-rounds` flag state, dropping `changeEffort`/`effortProfiles`, and printing complexity/risk in `--print` and `--resume --print`) with CLI characterization and implement tests.

Phase totals: 2 checkpoints, 22m5s, $—, 10311414 input / 120518 output / 9890602 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `Ratings` to `implement.Brief`, compose `implement.complexity` and `implement.risk` directly in `orchestrate.PlanStart` (`by rating` choice, per-phase worker/reviewers/cadence, max-complexity `MaxRounds`, and max-risk `FinalConfig` overlay), simplify `RunProfile`, and cover precedence and `Draft` replanning in `internal/orchestrate` tests.

- Added `Ratings change.Ratings` to `implement.Brief`, populated via `change.EffectiveRatings(todo, proposal.Meta)` in `inspect`.
- Added `ExplicitMaxRounds` to `orchestrate.StartInput` and simplified `orchestrate.RunProfile` to `--profile` then `implement.profile` (removing `effortProfile` and `mappedProfile`).
- Replaced `buildEffortRoster` with `buildRatingRoster` in `orchestrate.PlanStart` to emit a `"by rating"` `StartChoice` composing per-phase `implement.complexity` worker and `implement.risk` reviewers/cadence (with bare-tier reviewers inheriting the phase's resolved worker harness and `reviewers = []` clearing reviewers), max-complexity `MaxRounds` (unless `ExplicitMaxRounds`), and max-risk `FinalConfig` overlay.
- Updated `internal/cli/implement.go` (`withRunProfile`), `internal/cli/implement_internal_test.go`, `internal/cli/implement_test.go`, and `internal/cli/start_plan_characterization_test.go` for the simplified `RunProfile` and rating-based `PlanStart`.
- Updated `internal/orchestrate/startplan_test.go` and `internal/orchestrate/draft_test.go` to cover rating composition, precedence (`--profile`, `ExplicitMaxRounds`, omitted vs empty reviewers), error cases, and `Draft` replanning with overlaid `FinalConfig`.

### Task 4: Wire `internal/cli/implement.go` to the rating-based `PlanStart` (passing explicit `--max-rounds` flag state, dropping `changeEffort`/`effortProfiles`, and printing complexity/risk in `--print` and `--resume --print`) with CLI characterization and implement tests.

- Wired `ExplicitMaxRounds: flags.maxRoundsSet` and dropped `effortProfiles` from `chooseStart` and `printRunPlan` in `internal/cli/implement.go`, skipping profile loading when `--no-pick` or `--print` runs without a screen.
- Updated `--print` and `--resume --print` in `internal/cli/implement.go` to print `complexity <level>, risk <level>` (omitting empty axes) and `[c:<badge> r:<badge>]` per-phase roster badges via `writeRatingRoster`, keeping `writeSavedRoster` for `internal/cli/change_cmds.go` until Phase 3 and removing the unused `todoEfforts` helper.
- Updated `selectInitialChoice` in `internal/orchestrate/startplan.go` so an explicit `--profile` without preloaded `Profiles` selects the `"orchestrated"` choice rather than `"by rating"`.
- Updated `internal/cli/start_plan_characterization_test.go` and `internal/cli/implement_test.go` for complexity/risk `--print`, `--resume --print`, and `--max-rounds` precedence over `implement.complexity.<level>.max_rounds`.

### Phase 3: Surface complexity and risk in runview, feed v9, watch, CLI status, and Herdr panel

Tasks:

- [x] Update `internal/runview` to expose `View.Ratings`, per-phase `Complexity`/`Risk` and reasons (without inheritance), and independent per-axis `Segment` sharing, with `runview` tests.
- [x] Bump `internal/feed` to `Version = 9` with `complexity`, `risk`, and reason fields (updating fixtures and golden JSON), and update `internal/herdr/mod/feed.js` (`FEED_VERSION = 9`) and `panel.js` (`ratingChips` with hover reasons) with feed and embedded-mod tests.
- [x] Update `internal/cli/change_cmds.go` (`status` table, single-change view, and roster output) and `internal/watch/render.go` to display complexity and risk badges, with CLI and watch tests.

Phase totals: 3 checkpoints, 12m24s, $—, 15467121 input / 180777 output / 14835903 cache read / 0 cache write tokens

Checkpoints: task-5, task-6, task-7 Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Update `internal/runview` to expose `View.Ratings`, per-phase `Complexity`/`Risk` and reasons (without inheritance), and independent per-axis `Segment` sharing, with `runview` tests.

- Added `View.Ratings` (`change.Ratings`) populated via `change.EffectiveRatings(todo, meta)` in `internal/runview`.
- Added `Complexity`, `ComplexityReason`, `Risk`, and `RiskReason` to `runview.Phase` from each design phase with no inheritance (leaving lane-only phases unrated).
- Added `Complexity`, `ComplexityReason`, `Risk`, and `RiskReason` to `runview.Segment` with independent per-axis sharing via `sharedRating`.
- Updated the `parallel-change` fixture and added `runview` tests covering per-phase ratings, proposal fallback, lane-only phases, and independent per-axis segment sharing.

### Task 6: Bump `internal/feed` to `Version = 9` with `complexity`, `risk`, and reason fields (updating fixtures and golden JSON), and update `internal/herdr/mod/feed.js` (`FEED_VERSION = 9`) and `panel.js` (`ratingChips` with hover reasons) with feed and embedded-mod tests.

- Bumped `internal/feed.Version` to `9` and replaced `effort`/`effort_inherited`/`effort_reason` with `complexity`, `complexity_reason`, `risk`, and `risk_reason` on `Change` (levels only), `Phase`, and `Segment`.
- Updated the `internal/feed/testdata` fixtures (`designed-change` and `running-change`) and regenerated `internal/feed/testdata/document.golden.json` for schema v9.
- Updated `TestBuildEffort` to `TestBuildRatings` and updated `TestBuildSegments` in `internal/feed/feed_test.go`.
- Bumped `FEED_VERSION = 9` in `internal/herdr/mod/feed.js` and replaced `effortChip` in `internal/herdr/mod/panel.js` with `ratingChips` rendering `C:<badge>` and `R:<badge>` chips with `high` warning tone (`t.ansi3`) and hover reason tooltips.

### Task 7: Update `internal/cli/change_cmds.go` (`status` table, single-change view, and roster output) and `internal/watch/render.go` to display complexity and risk badges, with CLI and watch tests.

- Replaced the `EFFORT` column in `internal/cli/change_cmds.go` `status` table with `COMPLEXITY` and `RISK` columns backed by `view.Ratings`.
- Updated single-change `status <slug>` in `internal/cli/change_cmds.go` to print `complexity <level>, risk <level>` (omitting empty axes) via `formatRatings` and per-phase `[c:<badge> r:<badge>]` badges via `writeRatingRoster` and `viewRatings`, and removed the obsolete `writeSavedRoster` and `viewEfforts` helpers.
- Updated `internal/watch/render.go` to render `c:<badge> r:<badge>` badges (omitting empty axes) on the header, current phase line, and group lane rows via `phaseRatings` and `formatRatingBadges`.
- Replaced `TestStatusShowsEffort` with `TestStatusShowsRatings` in `internal/cli/implement_test.go` and `TestRenderEffortBadges` with `TestRenderRatingBadges` in `internal/watch/render_test.go`.

### Phase 4: Show complexity, risk, and phase reasons in TUI start screen and dashboard

Tasks:

- [x] Update `internal/tui/form.go` and `internal/tui/picker.go` to render complexity/risk badges on the header and phase rows and display the selected phase's `Complexity` and `Risk` reasons in the detail pane (`renderPlan`), updating `tui` tests.
- [x] Update `internal/tui/dashboard_render.go` to display complexity and risk badges on the dashboard header, focus summary, active phase header, and phase rows, with dashboard rendering tests.

Phase totals: 2 checkpoints, 10m11s, $—, 8610481 input / 110838 output / 8123808 cache read / 0 cache write tokens

Checkpoints: task-8, task-9 Review fixes: 0 Integration checks: 0

#### Done

### Task 8: Update `internal/tui/form.go` and `internal/tui/picker.go` to render complexity/risk badges on the header and phase rows and display the selected phase's `Complexity` and `Risk` reasons in the detail pane (`renderPlan`), updating `tui` tests.

- Replaced header `Effort:` badge and phase-row `effort <badge>` tags in `internal/tui/form.go` with compact `c:<badge> r:<badge>` badges (`ratingBadges`, `ratingBadge`, `ratingBadgesText`), highlighting `high` in `warnStyle` and removing `(from change)` inheritance labels.
- Updated `renderPlan` in `internal/tui/form.go` via `renderPhaseRatingLine` to display the selected phase's `Complexity: <level> — <reason>` and `Risk: <level> — <reason>` lines directly above the task list, fitted to the pane width.
- Updated `PickOptions.ProfileName` comment in `internal/tui/picker.go` from `by effort` to `by rating`.
- Updated `internal/tui/tui_test.go` (`TestRoleFormRatingBadgesTone`, `TestRoleFormRatingRosterAndBadges`, `TestRoleFormStyleChangeUsesRatingRoster`) and added `TestRoleFormRenderPlanShowsPhaseRatingsAndReasons`.

### Task 9: Update `internal/tui/dashboard_render.go` to display complexity and risk badges on the dashboard header, focus summary, active phase header, and phase rows, with dashboard rendering tests.

- Updated `renderHeader`, `renderFocusSummary`, `renderCompactPlan`, and `renderPhaseLine` in `internal/tui/dashboard_render.go` to render `c:<badge> r:<badge>` complexity and risk badges via `ratingBadges`, `ratingBadgesText`, `changeRatings`, and `phaseRatings`.
- Removed the legacy `changeEffort` helper from `internal/tui/dashboard_render.go` and `effortBadge` from `internal/tui/form.go`.
- Replaced `TestDashboardShowsEffortBadges` with `TestDashboardShowsRatingBadges` in `internal/tui/tui_test.go`, covering the dashboard header, focus summary, active phase header, and phase rows.

### Phase 5: Remove legacy effort, migrate active changes, and update templates, skills, and docs

Tasks:

- [x] Remove legacy `effort` types, fields, parsing, config keys, validation, and tests across `internal/change`, `internal/config`, `internal/check`, `internal/implement`, and `internal/tui`, and migrate active `changes/*/proposal.md` and `changes/*/design.md` files from `effort` to `complexity` and `risk` so `good-vibes check` passes.
- [x] Update proposal/design templates (`internal/templates/files/proposal.md`, `design.md`) and embedded/installed propose and design skills (`internal/templates/files/skills/{propose,design}/SKILL.md`, `.agents/skills/gv-{propose,design}/SKILL.md`) with complexity and risk rubrics anchored in agent failure modes and automated verification coverage.
- [x] Docs: amend `GLOSSARY.md` (replace `Effort` with `Complexity` and `Risk`; update `Start plan` to `by-rating roster`), amend `README.md` (update the `Key features` routing bullet), update living docs in `docs/` (`config`, `change-files`, `commands`, `change-lifecycle`, `orchestrated-runs`, `implement-sessions`, `getting-started`, `herdr`), and regenerate `docs/reference/config.md` and `docs/llms.txt`.

Phase totals: 4 checkpoints, 20m24s, $—, 2243848 input / 39636 output / 1982716 cache read / 0 cache write tokens

Checkpoints: task-10, task-11, task-12, final Review fixes: 0 Integration checks: 0

#### Done

### Task 10: Remove legacy `effort` types, fields, parsing, config keys, validation, and tests across `internal/change`, `internal/config`, `internal/check`, `internal/implement`, and `internal/tui`, and migrate active `changes/*/proposal.md` and `changes/*/design.md` files from `effort` to `complexity` and `risk` so `good-vibes check` passes.

- Removed legacy `effort` types, fields, parsing, validation, and tests from `internal/change`, `internal/config` (including `defaults.toml`), `internal/check`, `internal/implement`, and `internal/tui` test comments.
- Removed the remaining `Effort` fields, helpers, and legacy effort tests from `internal/runview` and `internal/cli` (`implement_internal_test.go`, `implement_test.go`) that depended on the removed types.
- Migrated all active `changes/*/proposal.md` and `changes/*/design.md` files from `effort` to `complexity` and `risk` (removing design-level `Effort:` lines and adding per-phase `Complexity:` and `Risk:` ratings).
- Regenerated the `config-keys` region in `docs/reference/config.md` to match the updated `internal/config/defaults.toml`.

### Task 11: Update proposal/design templates (`internal/templates/files/proposal.md`, `design.md`) and embedded/installed propose and design skills (`internal/templates/files/skills/{propose,design}/SKILL.md`, `.agents/skills/gv-{propose,design}/SKILL.md`) with complexity and risk rubrics anchored in agent failure modes and automated verification coverage.

- Updated `internal/templates/files/proposal.md` to replace `# effort: easy | medium | hard` with `# complexity: low | medium | high` and `# risk: low | medium | high`, and updated the `## Decision` prompt comment to explain both axes.
- Updated `internal/templates/files/design.md` to instruct authors to rate each phase with `Complexity:` and `Risk:` under its heading rather than at the design level.
- Updated both embedded and installed propose skills (`internal/templates/files/skills/propose/SKILL.md` and `.agents/skills/gv-propose/SKILL.md`) with `complexity` and `risk` rubrics anchored in agent failure modes and automated verification coverage.
- Updated both embedded and installed design skills (`internal/templates/files/skills/design/SKILL.md` and `.agents/skills/gv-design/SKILL.md`) with per-phase `Complexity:` and `Risk:` rubrics and explicit guidance against design-level ratings.

### Task 12: Docs: amend `GLOSSARY.md` (replace `Effort` with `Complexity` and `Risk`; update `Start plan` to `by-rating roster`), amend `README.md` (update the `Key features` routing bullet), update living docs in `docs/` (`config`, `change-files`, `commands`, `change-lifecycle`, `orchestrated-runs`, `implement-sessions`, `getting-started`, `herdr`), and regenerate `docs/reference/config.md` and `docs/llms.txt`.

- Amended `GLOSSARY.md` (replaced `Effort` with `Complexity` and `Risk`, and updated `Start plan` to `by-rating roster`) and `README.md` (updated the `Key features` routing bullet).
- Updated living docs across `docs/reference/` (`config.md`, `change-files.md`, `commands.md`), `docs/concepts/` (`change-lifecycle.md`, `orchestrated-runs.md`, `implement-sessions.md`), and `docs/guides/` (`getting-started.md`, `herdr.md`) from `effort` to `complexity` and `risk`.
- Regenerated `docs/reference/config.md` (`docs generate`), `docs/llms.txt` (`docs index`), and `docs/decisions/llms.txt`.
- Verified `docs lint`, `docs names`, `docs fences`, `docs generate --check`, and `good-vibes check` all pass with 0 errors.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Docs checked

- docs/guides/agent-access.md — still true: covers `good-vibes guide` and `skills install`/`remove` mechanics without describing proposal/design rating rubrics. (agy@gemini-4-neon-medium)
- docs/guides/git-hooks.md — still true: covers hook snippets and `good-vibes check` / `check --fast` invocation without listing individual rating check rules. (agy@gemini-4-neon-medium)
