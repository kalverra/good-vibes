# Task 6

## Done

- `ARCHITECTURE.md`'s code map now labels `docs` as `tree, lint, index, and the ADR record`, and its paragraph says
  `docs` owns the ADR record that `check`, `change`, and `cli` ask for.
- Re-checked `docs/reference/doc-front-matter.md`: its area and `closed` rules still match the code, so it is unchanged.
- Re-checked `docs/reference/commands.md`: its area wording still matches, and `--since` now says it drops a malformed
  `closed` as well as a missing one.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- The architecture paragraph names `check`, `change`, and `cli` as the ADR-record callers. `closing` reaches the record
  through `change`, so the map's `CLOSING --> DOCS` edge is unchanged.
- `doc-front-matter.md` describes the area rule as behavior, not as the exact message, so the shared sentence needs no
  doc edit there.

## Commit

Document docs as the owner of the ADR record

The field rules moved into docs, so the architecture map needs docs to own the ADR record that its callers ask for.
