# Task 9 handoff

## Done

- `docs/concepts/change-lifecycle.md`, `docs/concepts/orchestrated-runs.md`, `docs/reference/config.md` (`auto_close`), and `docs/reference/commands.md` (`done`) now say the close writes `docs/decisions/<slug>.md` with no declared areas, or `docs/decisions/<area>/<slug>.md` once `docs.areas` declares areas.
- The same passages say close moves every replaced ADR into its own area's `replaced/` folder, and the `done` reference names the `moved <path>` line it prints.
- `docs/reference/doc-front-matter.md` adds `adr-folder` to the lint rules, including the error level for a wrong folder and the existing-level report for a flat ADR before `docs area sync`.
- Corrected the `docs area set` and `rename` paragraph in `docs/reference/commands.md`: phase 3 made them move files, fix links, and rewrite the index, so the old "rewrite only the `area` line" and "run `docs index` after them" text no longer held.

## Deviations

- The task named the flat-path statements only, but the `set` and `rename` paragraph in the same reference was stale after task 7 and no later task names it. It was corrected here rather than left contradicting the command help.
- Both touched references were at their line budgets, so the new prose was tightened to stay under the caps. No budget overrides were added.

## Open issues

- `docs/concepts/orchestrated-runs.md` sits at 1295 concept lines and `docs/reference/commands.md` at 760 reference lines. A later addition needs a trim or a budget override with a reason.
- `docs lint` still reports 129 pre-migration `adr-folder` warnings at the existing level. Phase 4's `docs area sync` clears them.
- `docs/guides/reorganize-adr-areas.md` still describes `set` and `rename` as area-line-only in its steps; phase 4 updates that guide.

## Next-phase notes

- Phase 4 runs `docs area sync` on this repo, which clears the pre-migration warnings and makes the folder layout real for the references updated here.
- Phase 4 also amends the **Area** and **ADR** glossary entries and updates the reorganize guide steps to say `set` and `rename` move files.
- After the migration, a hand-moved ADR into the wrong folder fails `check` with the path and `docs area sync` in the message, as the lint list now says.

## Commit

Document area folders in close-out and done

Close, auto-close, and done now write ADRs under area folders and move replaced ADRs, but the lifecycle, run, config, and command references still described a flat decisions folder. The references now match the layout, and the lint list names the adr-folder rule that enforces it.
