# Phase 1: Phase 1: Lens answers the scaffold and check questions

## Done

### Task 1: Add `lens.Set`, `New`, `All`, and `Sections`; make `Load` return a `Set`; switch `propose` and `design` to `Sections` and delete `cli.lensSections`, with lens tests for stage filtering and name order

- Added `lens.Set` with `New`, `All`, and `Sections`; `New` sorts by name.
- `lens.Load` now returns a `Set` instead of `[]Lens`.
- `propose` and `design` build scaffold sections with `Sections(stage)`, and `cli.lensSections` is gone.
- `check.LoadLenses` and `cli check` pass `Set.All()` through; `orchestrate` filters `All()` with `lens.For` for now.
- Lens tests cover stage filtering, name order, guidance mapping, and the empty set.
- Fixed the gate's gosec directory-mode finding in `internal/change/record_test.go` (`0o755` to `0o750`).

### Task 2: Add `Set.Unfilled` and `Gap`, moving the filled rule and comment stripping from `check`; `check` maps gaps to today's findings behind its status gate, and its tests build lenses with `lens.New`

- Added `lens.Gap` and `Set.Unfilled(stage, body)`, which reports missing and comment-only sections in name order.
- Moved `stripComments` and the `htmlComment` regex from `check` into `lens`.
- `check.Change` and `check.Changes` now take a `lens.Set`; `lensSectionFindings` only maps gaps to today's two messages.
- Both status gates (proposal while proposed, design while accepted or designed) stay in `check`.
- Lens tests cover missing, comment-only, unclosed-comment, "Not relevant: why", case-insensitive titles, stage filtering, and the empty set; check tests build lenses with `lens.New`.

## Deviations

None.

## Open issues

### Task 1

- `check.Change` and `check.Changes` still take `[]lens.Lens`. The next task should switch them to `lens.Set` when `Set.Unfilled` replaces `lensSectionFindings` and `stripComments`.

### Task 2

- `orchestrate` still filters `Set.All()` with `lens.For`; `ReviewGuidance` and the `reviewContextError` change are the next task's work.
- `lens.For` stays exported until `orchestrate` stops calling it.

## Next-phase notes

### Task 1

- `Set.Unfilled` can filter through the existing `For` helper and should keep `Set` in name order.
- `New` sorts its input, so hand-built test lenses come back in name order even when written unsorted.
- `lens` now imports `templates`; the design already allows that import and there is no cycle.

### Task 2

- `Set.Unfilled` filters through `For`, so it inherits the name order `New` and `Load` establish.
- The zero-value `lens.Set{}` works as an empty set, but the check tests use `lens.New()` to keep the "build a set" habit.

## Files touched

- `internal/change/record_test.go`
- `internal/check/check.go`
- `internal/check/check_test.go`
- `internal/cli/change_cmds.go`
- `internal/lens/lens.go`
- `internal/lens/lens_test.go`
- `internal/orchestrate/prompt_templates.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 7s, test 1m0.9s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 1
