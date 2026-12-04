## Done

- Added `StartChoice.Gate`, set by `StartChoice.gateProblem()` from the choice's `cfg` with its `FinalConfig`
  applied, for pair, orchestrated, and profile choices.
- `printRunPlan` prints `choice.Gate` for the default choice, so it agrees with the final-gate config it just applied.
- `renderHeader` reads the selected choice's `Gate`, so switching profiles updates the `⛔` line.
- Dropped `PreparedStart.Gate` and `PickOptions.GateWarning`.
- Added `PrepareStart` cases for a risk overlay and a profile that add a final-verify check, a characterization fixture
  whose risk overlay supplies the check and prints no `blocked:` line, and a form test that clears `⛔` on a profile with
  checks.

## Commit

fix(orchestrate): gate each start choice

The gate was evaluated against the base config while `Start` ran with the choice's own final-gate config, so a risk
overlay or profile check made the plan and screen warn about a refusal that never happened. Evaluating per choice keeps
all three surfaces on the config the run uses.
