# Task 5: Docs: update `docs/concepts/orchestrated-runs.md` ("Handoffs and commits") and `docs/reference/config.md` ("Commits") to document the commit message format, `## Commit` task note section, fallback behavior, and git trailers (`Change`, `ADR`, `Phase`, `Ticket`).

## Done

- Updated `docs/concepts/orchestrated-runs.md` (in "The loop" and "Handoffs and commits") to document the optional `## Commit` section in worker, phase-fix, integration, and final-fix notes, parallel lane landing summaries, subject normalization and 72-column body wrapping, deterministic fallbacks for `--per task`, `--per phase`, `--per squash`, and `final` gate checkpoints, and the `Change`, `ADR`, `Phase`, and `Ticket` git trailers.
- Bumped `budget.max_lines` in `docs/concepts/orchestrated-runs.md` from `1200` to `1220` to accommodate the new commit documentation without `budget-lines` errors.
- Updated `docs/reference/config.md` ("Commits") to document the commit message format, `## Commit` note contract, deterministic grouping fallbacks, updated `Address final gate findings for <slug>` fallback subject, and git trailers, linking to `docs/concepts/orchestrated-runs.md#handoffs-and-commits`.
- Ran `good-vibes verify docs` (`go run ./cmd/good-vibes docs lint`): passed with 0 errors.

## Deviations

- Bumped `budget.max_lines` in `docs/concepts/orchestrated-runs.md` from `1200` to `1220` because the doc was already at 1200 body lines before this task.

## Open issues

- None.

## Next-phase notes

- None.

## Commit

Document commit message format, note capture, fallbacks, and trailers

Living docs in orchestrated-runs and config still described the old
final-gate commit subject and lacked documentation for `## Commit`
notes, normalization, grouping fallbacks, and git trailers. Updating
both docs keeps the external contract and run loop documentation in sync
with the implementation.
