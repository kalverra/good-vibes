# Task 2 notes

## Done

- `docs/concepts/implement-sessions.md` now says picker identities never print a tier alias or a generic `model` badge,
  alongside the concrete role, phase, final-row, and review-summary names.
- `docs/concepts/orchestrated-runs.md` states that role cards, phase and final rows, and the review summary show the
  concrete model identity rather than a tier alias or generic badge.
- The orchestrated-run example now describes the model editor accurately: configured favorites by concrete model name,
  discovered models, a harness-default row, and a custom model-id field.

## Deviations

None.

## Open issues

- The picker docs landed in Task 1's doc pass, so this task refined and completed the wording rather than introducing
  the first concrete-name examples.
- Historical ADRs in `docs/decisions/` still quote the old `[mid]` and `[top]` pills; they describe past changes and
  were left alone.

## Next-phase notes

- Keep picker docs tied to `styledRoleLabel` and `rolePills`; run-scope work must not add a second naming path or print
  a tier alias in a new summary.
