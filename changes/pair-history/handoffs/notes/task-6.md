## Done

- `docs/concepts/orchestrated-runs.md` now says a used lineup is offered only while its harness and model are
  available, naming the three cases that still keep it: a harness never probed, an empty model list, and a bare role.
- The same paragraph notes that a tier and its exact-model spelling share a count.
- Raised the doc's `max_lines` budget from 1290 to 1295 and extended its reason, because the paragraph already sat at
  the cap and the note needed two more prose lines.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `docs/reference/config.md` and the `source` row in `docs/reference/run-state.md` are unchanged by this task; the
  earlier docs tasks left them describing `used` and `history`, which still matches the code.

## Commit

Document when a used lineup is dropped

A used lineup now survives only while its harness is installed and its model is listed, so the pair list note says which lineups disappear and which are kept on missing discovery data.
