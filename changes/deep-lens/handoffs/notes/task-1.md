# Task 1 notes

## Done

- Added `lens.Set` with `New`, `All`, and `Sections`; `New` sorts by name.
- `lens.Load` now returns a `Set` instead of `[]Lens`.
- `propose` and `design` build scaffold sections with `Sections(stage)`, and `cli.lensSections` is gone.
- `check.LoadLenses` and `cli check` pass `Set.All()` through; `orchestrate` filters `All()` with `lens.For` for now.
- Lens tests cover stage filtering, name order, guidance mapping, and the empty set.
- Fixed the gate's gosec directory-mode finding in `internal/change/record_test.go` (`0o755` to `0o750`).

## Deviations

None.

## Open issues

- `check.Change` and `check.Changes` still take `[]lens.Lens`. The next task should switch them to `lens.Set` when `Set.Unfilled` replaces `lensSectionFindings` and `stripComments`.

## Next-phase notes

- `Set.Unfilled` can filter through the existing `For` helper and should keep `Set` in name order.
- `New` sorts its input, so hand-built test lenses come back in name order even when written unsorted.
- `lens` now imports `templates`; the design already allows that import and there is no cycle.

## Commit

Add lens.Set with Sections and All

`Load` now returns a value that answers the stage question, so callers stop rebuilding scaffold sections by hand.
