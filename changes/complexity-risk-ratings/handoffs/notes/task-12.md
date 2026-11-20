# Task 12

## Done

- Amended `GLOSSARY.md` (replaced `Effort` with `Complexity` and `Risk`, and updated `Start plan` to `by-rating roster`) and `README.md` (updated the `Key features` routing bullet).
- Updated living docs across `docs/reference/` (`config.md`, `change-files.md`, `commands.md`), `docs/concepts/` (`change-lifecycle.md`, `orchestrated-runs.md`, `implement-sessions.md`), and `docs/guides/` (`getting-started.md`, `herdr.md`) from `effort` to `complexity` and `risk`.
- Regenerated `docs/reference/config.md` (`docs generate`), `docs/llms.txt` (`docs index`), and `docs/decisions/llms.txt`.
- Verified `docs lint`, `docs names`, `docs fences`, `docs generate --check`, and `good-vibes check` all pass with 0 errors.

## Deviations

None.

## Open issues

None.

## Next-phase notes

All Phase 5 tasks are complete; the change is ready for the final gate.

## Commit

Update living docs for complexity and risk ratings

Documentation across the glossary, README, reference pages, concepts, and guides still described the legacy single-axis effort model and `implement.effort` config. Updating the living docs and regenerating the config reference and docs index aligns the documentation with the two-axis complexity and risk implementation so all doc checks and `good-vibes check` pass.
