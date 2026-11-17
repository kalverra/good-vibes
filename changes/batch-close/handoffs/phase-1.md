# Phase 1: Phase 1: Close several changes at once

## Done

### Task 1: Split `Store.Done` into `PlanDone` and `Apply`, move the CLI's per-slug checks into the plan, add `OrderDone`, and make `good-vibes done` take several slugs: refuse the whole batch up front with every problem named by slug, close in dependency order, and report `cleanupRun` errors without undoing a close; update `docs/reference/commands.md` and `docs/concepts/change-lifecycle.md`

- Split `change.Store.Done` into `PlanDone` (runs every check and renders the ADR, writes nothing) and
  `DonePlan.Apply` (writes the ADR, removes the change folder). `Done` is now plan-then-apply and behaves as before for
  one slug. `PlanDone` collects every reason a change is not ready into one error instead of stopping at the first.
- Added `change.OrderDone(store, slugs)`: a stable topological sort over `depends_on` entries that name another slug in
  the batch, with ties kept in argument order. A repeated slug or a cycle is refused; the cycle error prints its path,
  such as `a -> b -> a`.
- `good-vibes done` takes `cobra.MinimumNArgs(1)` slugs. It plans every change first and, when any problem exists,
  writes nothing, prints one block per change with every reason, then `nothing closed: N of M changes are not ready`.
  A ready batch applies in dependency order, reports `closed:`/`not closed:` when a write fails, and collects
  `cleanupRun` errors so the rest of the batch still closes before exiting non-zero with the list.
- Added `cli.ErrNothingClosed` and taught `main.printError` to exit quietly for it, since the batch already printed its
  report. A single-slug refusal still returns its plain error, with each reason joined by `; `.
- Docs: `docs/reference/commands.md` (regenerated commands table plus the `done` prose) and
  `docs/concepts/change-lifecycle.md` (step 6 and a new "Closing a batch" section), both `updated`.

## Deviations

### Task 1

- The decision doc type check stays one CLI check before the planning loop instead of moving into a per-slug plan. It
  is project-level, not per change, and it still runs before any write. The design's approach paragraph now says so.
- `change` cannot import `orchestrate` (orchestrate imports change), so the unfinished-run and final-gate checks reach
  `PlanDone` through `DoneOptions.Checks`, a `change.DoneCheck` closure list built in `internal/cli/done.go`. The ADR id
  clash check rides in the same list.
- A refused batch prints to stdout and returns `cli.ErrNothingClosed` rather than one summary-line error, so the binary
  does not print the summary twice. Single-slug output is unchanged.

## Open issues

### Task 1

- Phase 2's `draft: true` check belongs beside `closeoutSections` inside `PlanDone`, so a batch names it per slug and
  `--force` skips it like the other checks. It must join the accumulated reasons, not return early.
- `DonePlan` keeps its fields private (`slug`, `adrPath`, `dir`, `adr`). A later phase that needs the ADR before
  `Apply` (for a preview, say) should add an accessor rather than exporting the bytes.
- `OrderDone` loads each change's proposal a second time after `PlanDone`. It is cheap and keeps the function usable on
  its own, but a future refactor that wants one read should take the plans, not the slugs.

## Next-phase notes

### Task 1

- `PlanDone` is the only place a new per-change refusal should go; the CLI's problem reporting already groups every
  reason by slug, so a new check shows up in batch output with no CLI work beyond the check itself.
- The batch tests in `internal/cli/cli_test.go` (`TestDoneBatch*`, `TestDoneReportsWhatClosedWhenAWriteFails`) close
  changes whose close-outs have no front matter. A `draft: true` check that only fires on the marker leaves them
  passing.
- Phase 3's `closeHint` should read `change.CloseoutFile` and replace `landSession.printDone`; nothing in this task
  touched the landing hint.

## Files touched

- `cmd/good-vibes/main.go`
- `docs/concepts/change-lifecycle.md`
- `docs/reference/commands.md`
- `internal/change/done.go`
- `internal/change/done_test.go`
- `internal/cli/cli.go`
- `internal/cli/cli_test.go`
- `internal/cli/done.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: lint 5.9s, test 50s, docs 1.7s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
