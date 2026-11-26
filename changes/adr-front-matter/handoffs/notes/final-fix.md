# Final fix

## Done

- Narrowed the list-marker rule so a trailing number or single letter only counts when it follows a colon or is the
  whole summary. `summaryProblem` and `FirstSentence` share the new `listMarkerBefore` test, so "Cap retries at 3." and
  "Plan B. Next." pass while the cut-off "…ADRs: 1." shape still fails.
- Added table cases for both shapes in the summary lint tests and `FirstSentence`.
- Updated `docs/concepts/change-lifecycle.md`: the proposal front matter now lists `summary`, and the ADR paragraph names
  the proposal summary fallback plus the `closed`, `tickets`, and `builds_on` fields close writes. Added a span-budget
  override with a reason, since naming those fields pushes the concept doc past its default cap.

## Commit

Narrow the list-marker rule to cut-off lists

A trailing number or single letter usually ends a real sentence, so the broad marker test rejected valid ADR summaries
and let `--fix` replace them with the title. The rule now only counts a marker that follows a colon or stands alone,
which still catches the cut-off "…ADRs: 1." shape. The lifecycle doc now describes the proposal summary and the extra
fields close writes.
