# Phase 1: Phase 1: One machine port

## Done

### Task 1: Add `orchestrate.Machine` and the test adapter `fakeMachine`. Replace `Harnesses`, `Resolve`, and `Candidates` in `StartInput` and `PairInput` with `Machine`, keeping nil behavior. Assert `tui.Catalog` implements it, and pass the catalog from both `cli` call sites. Move the `pair_test.go` and `startplan_test.go` machine cases to `fakeMachine`. Add **Machine** to `GLOSSARY.md` beside Harness and Tier: what this computer can run, the probed harnesses, each role's exact model, and the ranked candidates, which the start plan and pair warnings read through one port.

- Added `orchestrate.Machine` with `PairHarnesses`, `ModelFor`, and `PairCandidates`, plus a nil-safe `machineFacts`
  helper that keeps today's trust-the-saved-lineup behavior.
- Replaced the three loose machine fields in `StartInput` and `PairInput` with one `Machine` field and updated
  `PlanStart`, `ResolvePairs`, and `usedPairs` to read it once per call.
- Asserted `tui.Catalog` implements `Machine` and passed the catalog from both `cli` call sites (`chooseStart` and
  `printRunPlan`).
- Added the test adapter `fakeMachine` and moved every machine case in `pair_test.go` and `startplan_test.go` onto it.
- Added **Machine** to `GLOSSARY.md` beside **Tier** and **Harness**.

### Task 2: Make `PairWarnings` take `(Machine, Pair, risk)`, delete `PairWarningInput` and `tui.Catalog.PairWarnings`, and point `form.pairWarnings` and `cli.writePairWarnings` at it. Move `warnings_test.go` to `fakeMachine`, including the nil-machine case. Docs: in `docs/concepts/implement-sessions.md` "Harnesses and models", one sentence that the catalog is the machine the start plan and pair warnings read.

- `orchestrate.PairWarnings` now takes `(Machine, Pair, risk)` and reads harnesses and candidates through
  `machineFacts`, so a nil machine keeps only the fact-free rules.
- Deleted `PairWarningInput` and `tui.Catalog.PairWarnings`; `form.pairWarnings` and `cli.writePairWarnings` call
  `orchestrate.PairWarnings` with the catalog, and `writePairWarnings` now accepts `orchestrate.Machine`.
- Rewrote `warnings_test.go` on `fakeMachine`, adding cases for a nil machine with the high-risk rule and a nil machine
  with no harness facts.
- Added the sentence to "Harnesses and models" in `docs/concepts/implement-sessions.md` naming the catalog as the
  machine the start plan and pair warnings read.

## Deviations

None.

## Open issues

### Task 1

- `PairWarnings` still takes `PairWarningInput` and `tui.Catalog.PairWarnings` still exists. The next task replaces both
  with `(Machine, Pair, risk)` and moves `warnings_test.go` onto `fakeMachine`.
- `fakeMachine.ModelFor` falls back to a role's saved exact model, matching `Catalog.ModelFor`. Tests that relied on a
  nil `Resolve` for exact-model roles still group and check the same way.

## Next-phase notes

### Task 1

- Read the machine through `machineFacts`; a nil interface must stay nil behavior, while a non-nil fake with a nil
  harness map must keep saved lineups.
- Keep `Machine` a fact port. Warnings remain rules in `orchestrate` that read the port.

### Task 2

- Warnings still derive a role's model from its candidate, not `Machine.ModelFor`, so every existing warning string
  stays byte-identical. `ModelFor` remains for planning only.
- Warnings stay rules in `orchestrate`; the catalog and `fakeMachine` supply facts only.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/implement-sessions.md`
- `docs/decisions/decision-record.md`
- `internal/cli/implement.go`
- `internal/orchestrate/machine.go`
- `internal/orchestrate/machine_test.go`
- `internal/orchestrate/pair.go`
- `internal/orchestrate/pair_test.go`
- `internal/orchestrate/startplan.go`
- `internal/orchestrate/startplan_test.go`
- `internal/orchestrate/warnings.go`
- `internal/orchestrate/warnings_test.go`
- `internal/tui/catalog.go`
- `internal/tui/form.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 8.8s, markdown 100ms, test 1m15.1s, tidy 0s, docs 1.3s; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
