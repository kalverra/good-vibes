# Task 1: One machine port

## Done

- Added `orchestrate.Machine` with `PairHarnesses`, `ModelFor`, and `PairCandidates`, plus a nil-safe `machineFacts`
  helper that keeps today's trust-the-saved-lineup behavior.
- Replaced the three loose machine fields in `StartInput` and `PairInput` with one `Machine` field and updated
  `PlanStart`, `ResolvePairs`, and `usedPairs` to read it once per call.
- Asserted `tui.Catalog` implements `Machine` and passed the catalog from both `cli` call sites (`chooseStart` and
  `printRunPlan`).
- Added the test adapter `fakeMachine` and moved every machine case in `pair_test.go` and `startplan_test.go` onto it.
- Added **Machine** to `GLOSSARY.md` beside **Tier** and **Harness**.

## Deviations

None.

## Open issues

- `PairWarnings` still takes `PairWarningInput` and `tui.Catalog.PairWarnings` still exists. The next task replaces both
  with `(Machine, Pair, risk)` and moves `warnings_test.go` onto `fakeMachine`.
- `fakeMachine.ModelFor` falls back to a role's saved exact model, matching `Catalog.ModelFor`. Tests that relied on a
  nil `Resolve` for exact-model roles still group and check the same way.

## Next-phase notes

- Read the machine through `machineFacts`; a nil interface must stay nil behavior, while a non-nil fake with a nil
  harness map must keep saved lineups.
- Keep `Machine` a fact port. Warnings remain rules in `orchestrate` that read the port.

## Commit

Add one Machine port for start planning

The start plan and its tests assembled three machine facts by hand, so each new fact meant another field on two inputs.
One port lets `tui.Catalog` stand in production and `fakeMachine` stand in tests without changing nil semantics.
