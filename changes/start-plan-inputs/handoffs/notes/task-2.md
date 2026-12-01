# Task 2: Warnings read the machine port

## Done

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

None.

## Next-phase notes

- Warnings still derive a role's model from its candidate, not `Machine.ModelFor`, so every existing warning string
  stays byte-identical. `ModelFor` remains for planning only.
- Warnings stay rules in `orchestrate`; the catalog and `fakeMachine` supply facts only.

## Commit

Read pair warnings through the machine port

Warnings hand-built the same three machine facts that planning already reads through `Machine`. One port keeps the
catalog as the only production adapter and lets `fakeMachine` cover warnings without a second input type.
