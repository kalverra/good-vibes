# Task 8 handoff

## Done

- `docs.Scan.lintADRFolders` adds the `adr-folder` rule: it compares each ADR's `Rel` with `Place(slug, area, replaced)` using `Scan.ReplacedBy`, and the message names the expected path and `good-vibes docs area sync`.
- A wrong folder is an error even when the path is not in the changed set. A flat ADR in a repo with declared areas is the pre-migration state and reports at the existing level, so `docs lint` stays green until `docs area sync` runs.
- `docs.LintOptions` gains `Decisions`, so a caller supplies the resolver instead of rebuilding the root; both `check.Docs` and `good-vibes docs lint` pass `docs.DecisionsFor`, and the zero value turns the rule off.
- Tests cover a matching folder, a wrong area folder, a flat ADR before the migration, an undeclared area in `unsorted/`, a replaced ADR in `replaced/`, a live ADR misfiled under `replaced/`, a nested ADR in a flat repo, the error level without a changed set, and the off level; a `check.Docs` test proves a wrong folder fails the run.

## Deviations

- The design says the rule is an error, without a migration exception. A flat ADR in a repo with declared areas reports at the existing level instead. This repo declares areas and keeps 130 ADRs at the root until phase 4, so an unconditional error would fail `good-vibes docs lint` on every task before the migration. A wrong folder is still always an error, and the `off` level still silences the rule.
- The rule takes `LintOptions.Decisions` rather than reading config back into a root, so a trial-mode resolver keeps working. The `DecisionsFor` call moved to the two callers.

## Open issues

- `docs lint --all` still reports every unfiled ADR, at the existing level, so a default config warns until phase 4 runs `docs area sync`; `check` passes those warnings.
- An ADR moved back to the decisions root after the migration only warns, because the root is treated as the pre-migration state. A wrong area folder is an error.
- The rule is off when a caller leaves `LintOptions.Decisions` zero. The two production callers set it; a future lint entry point must too.

## Next-phase notes

- Phase 4's `docs area sync` clears all 129 pre-migration warnings in this repo; the two ADRs already changed on this branch currently warn instead of failing.
- The docs task still owns adding `adr-folder` to the lint rules in `docs/reference/doc-front-matter.md` and the folder-layout prose in the commands reference.
- After the migration, a hand-moved ADR into the wrong area folder errors on the next `check`; `docs area sync` moves it back and clears the finding.

## Commit

Add the adr-folder lint rule

A hand edit could put an ADR in a folder its area field does not name, and nothing caught it until an agent read the tree. The new rule names the expected path and the command that repairs it.
