# Task 4 note

## Done

- Set `max_prose_lines = 10` in the repo's `[docs.high_level.architecture]` table.
- Rewrote the comment above it to say the cap keeps the doc a map, not a second guide.
- `good-vibes docs lint` passes: no error, and only the two pre-existing warnings (short ADR summary, orchestration area size).
- The diff to `good-vibes.toml` touches only that table and its comment.

## Deviations

None.

## Open issues

- The two `docs lint` warnings are outside this change and predate it: `docs/decisions/release/build-version.md` has a
  38-character summary, and the `orchestration` area holds 27 live ADRs over its 25 cap.

## Next-phase notes

- None; this is the last task in the change.

## Commit

docs(config): Lower architecture prose cap to 10 lines

The trimmed architecture now fits a tight per-section limit, so the cap can enforce
the map-only shape instead of leaving room for wrapped paragraphs. A later change
that needs more prose must raise the cap and say why.
