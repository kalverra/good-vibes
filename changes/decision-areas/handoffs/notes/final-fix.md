# Final fix notes

## Done

- `PlanDone` now rejects an `area` that is not in the declared list, not just an empty one, so a close cannot write an
  ADR that later fails `docs lint` and then delete the change folder.
- `WriteIndex` and `StaleIndexes` share one `orphanAreaMaps` helper that decides which generated area maps are stale.
- Added `area` and `replaces` to the proposal front matter section of the change lifecycle doc, named `area` in the
  `--force` list, and recorded the two fields `done` copies onto the ADR.

## Commit

Reject undeclared areas and unify orphan scan

A proposal that named an area missing from config closed cleanly, wrote an ADR that failed docs lint, and deleted the
change folder, so the close check now names the declared areas. The orphan map walk also lived twice, so the delete and
stale-report paths could disagree about the same folder.
