# Task 7 note

## Done

- `writeDeclaredAreas` now takes the requested `--area` value and returns early when it names a declared area. An empty or undeclared area still prints the declared list and summaries.
- Added `TestProposeAreaListOnlyWhenUndeclared`, covering a declared area (no list), an undeclared area (list), and leaving the existing no-area and no-declared-areas tests in place.
- Updated the `propose` long help and the commands reference paragraph, then regenerated `docs/reference/commands.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- The `propose` help text now states the exact print condition; any further change to the area list should update that sentence and rerun `good-vibes docs generate commands`.

## Commit

feat(cli): List areas only when propose needs one

A declared `--area` already says which area the author chose, so repeating the whole area list after every proposal was noise. The list still prints when no area was picked or the name is undeclared, which is when it helps.
