# Phase 3: Phase 3: Keep folders in step with the area field

## Done

### Task 7: Have `docs area set` and `rename` relocate the ADRs they rewrite, and have close relocate each ADR its `replaces` names into `replaced/`, reporting moved paths in `closing.Result`, the `done` output, and the close commit body.

- `docs area set` and `rename` now rescan after writing the area line, plan moves for the ids they changed, relocate the files, rewrite relative links, and regenerate the maps.
- Close plans a move into each replaced ADR's own area `replaced/` folder for every slug in the proposal's `replaces`, applies it after writing the new ADR, and keeps the existing worktree rollback around it.
- `closing.Result` gains `Moved`, `done` prints a `moved` line per path, and the close commit body names the moved ADRs.
- `docs.Scan.RelocateSources` is the one source-set helper for the CLI and close, so both rewrite the same docs, changes files, and root-level Markdown.

### Task 8: Add the `adr-folder` lint rule (error, names the expected path and `docs area sync`), so `check` fails when a folder and an `area` field disagree.

- `docs.Scan.lintADRFolders` adds the `adr-folder` rule: it compares each ADR's `Rel` with `Place(slug, area, replaced)` using `Scan.ReplacedBy`, and the message names the expected path and `good-vibes docs area sync`.
- A wrong folder is an error even when the path is not in the changed set. A flat ADR in a repo with declared areas is the pre-migration state and reports at the existing level, so `docs lint` stays green until `docs area sync` runs.
- `docs.LintOptions` gains `Decisions`, so a caller supplies the resolver instead of rebuilding the root; both `check.Docs` and `good-vibes docs lint` pass `docs.DecisionsFor`, and the zero value turns the rule off.
- Tests cover a matching folder, a wrong area folder, a flat ADR before the migration, an undeclared area in `unsorted/`, a replaced ADR in `replaced/`, a live ADR misfiled under `replaced/`, a nested ADR in a flat repo, the error level without a changed set, and the off level; a `check.Docs` test proves a wrong folder fails the run.

### Task 9: Docs: update `docs/concepts/change-lifecycle.md`, `docs/concepts/orchestrated-runs.md`, `docs/reference/config.md` (`auto_close`), and `docs/reference/commands.md` (`done`) where they say the ADR lands at `docs/decisions/<slug>.md`, and add `adr-folder` to the lint rules in `docs/reference/doc-front-matter.md`.

- `docs/concepts/change-lifecycle.md`, `docs/concepts/orchestrated-runs.md`, `docs/reference/config.md` (`auto_close`), and `docs/reference/commands.md` (`done`) now say the close writes `docs/decisions/<slug>.md` with no declared areas, or `docs/decisions/<area>/<slug>.md` once `docs.areas` declares areas.
- The same passages say close moves every replaced ADR into its own area's `replaced/` folder, and the `done` reference names the `moved <path>` line it prints.
- `docs/reference/doc-front-matter.md` adds `adr-folder` to the lint rules, including the error level for a wrong folder and the existing-level report for a flat ADR before `docs area sync`.
- Corrected the `docs area set` and `rename` paragraph in `docs/reference/commands.md`: phase 3 made them move files, fix links, and rewrite the index, so the old "rewrite only the `area` line" and "run `docs index` after them" text no longer held.

## Deviations

### Task 7

- The design names `Result.Moved []string` but not whether it holds sources or destinations. It holds each destination path, sorted, because that is what the `done` line and commit body need to name.

### Task 8

- The design says the rule is an error, without a migration exception. A flat ADR in a repo with declared areas reports at the existing level instead. This repo declares areas and keeps 130 ADRs at the root until phase 4, so an unconditional error would fail `good-vibes docs lint` on every task before the migration. A wrong folder is still always an error, and the `off` level still silences the rule.
- The rule takes `LintOptions.Decisions` rather than reading config back into a root, so a trial-mode resolver keeps working. The `DecisionsFor` call moved to the two callers.

### Task 9

- The task named the flat-path statements only, but the `set` and `rename` paragraph in the same reference was stale after task 7 and no later task names it. It was corrected here rather than left contradicting the command help.
- Both touched references were at their line budgets, so the new prose was tightened to stay under the caps. No budget overrides were added.

## Open issues

### Task 7

- `Result.Moved` reports destinations only; the old paths stay inside the close plan. A caller that needs both would need a richer result type.
- A `replaces` slug with no ADR in the scan is skipped during close, matching the existing `check` finding. Duplicate ADR ids still fail the close because the move target is ambiguous.
- `set` and `rename` move only the ADRs they rewrote. An ADR hand-moved to the wrong folder still needs `docs area sync`, which is the next task's lint message.

### Task 8

- `docs lint --all` still reports every unfiled ADR, at the existing level, so a default config warns until phase 4 runs `docs area sync`; `check` passes those warnings.
- An ADR moved back to the decisions root after the migration only warns, because the root is treated as the pre-migration state. A wrong area folder is an error.
- The rule is off when a caller leaves `LintOptions.Decisions` zero. The two production callers set it; a future lint entry point must too.

### Task 9

- `docs/concepts/orchestrated-runs.md` sits at 1295 concept lines and `docs/reference/commands.md` at 760 reference lines. A later addition needs a trim or a budget override with a reason.
- `docs lint` still reports 129 pre-migration `adr-folder` warnings at the existing level. Phase 4's `docs area sync` clears them.
- `docs/guides/reorganize-adr-areas.md` still describes `set` and `rename` as area-line-only in its steps; phase 4 updates that guide.

## Next-phase notes

### Task 7

- The `adr-folder` rule can compare `doc.Rel` with `Place(slug, area, replaced)` using `Scan.ReplacedBy`; close has already moved replaced ADRs by the time lint runs after a close.
- The docs task still owns the `done` paragraphs in `commands.md`, the lifecycle and run concepts, and the guide steps that say `set` and `rename` touch only the `area` line.
- The area command help text now says the commands move files and fix links; the documentation set should follow it in the docs task.

### Task 8

- Phase 4's `docs area sync` clears all 129 pre-migration warnings in this repo; the two ADRs already changed on this branch currently warn instead of failing.
- The docs task still owns adding `adr-folder` to the lint rules in `docs/reference/doc-front-matter.md` and the folder-layout prose in the commands reference.
- After the migration, a hand-moved ADR into the wrong area folder errors on the next `check`; `docs area sync` moves it back and clears the finding.

### Task 9

- Phase 4 runs `docs area sync` on this repo, which clears the pre-migration warnings and makes the folder layout real for the references updated here.
- Phase 4 also amends the **Area** and **ADR** glossary entries and updates the reorganize guide steps to say `set` and `rename` move files.
- After the migration, a hand-moved ADR into the wrong folder fails `check` with the path and `docs area sync` in the message, as the lint list now says.

## Files touched

- `docs/concepts/change-lifecycle.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `docs/reference/doc-front-matter.md`
- `internal/check/check.go`
- `internal/check/check_test.go`
- `internal/cli/docs_area_test.go`
- `internal/cli/docs_cmds.go`
- `internal/cli/done.go`
- `internal/closing/commit.go`
- `internal/closing/prepare.go`
- `internal/closing/prepare_test.go`
- `internal/closing/state_test.go`
- `internal/docs/areas.go`
- `internal/docs/areas_test.go`
- `internal/docs/lint.go`
- `internal/docs/relocate.go`

## Run log

- Mode: 
- Checkpoints: task-7, task-8, task-9
- Verify: verify passed: markdown 100ms, docs 400ms; skipped: lint (no matching files), test (no matching files), mod (no matching files), tidy (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
