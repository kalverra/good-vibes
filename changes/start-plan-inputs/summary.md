---
slug: start-plan-inputs
run: 20261201-014443-start-plan-inputs
outcome: done
generated: 2026-12-01T02:24:00Z
---

# Run summary: start-plan-inputs

## Outcome

- Status: done
- Branch: start-plan-inputs
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 4
- Checkpoints: 7
- Duration: 36m1s
- Cost: $0.85
- Fresh input tokens: 688824
- Cache read tokens: 20238790
- Cache write tokens: 79933
- Output tokens: 150628

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 20127310 | $0.50 |
| claude-sonnet-5-5 | 1030865 | $0.35 |

## Phases

### Phase 1: One machine port

Tasks:

- [x] Add `orchestrate.Machine` and the test adapter `fakeMachine`. Replace `Harnesses`, `Resolve`, and `Candidates` in `StartInput` and `PairInput` with `Machine`, keeping nil behavior. Assert `tui.Catalog` implements it, and pass the catalog from both `cli` call sites. Move the `pair_test.go` and `startplan_test.go` machine cases to `fakeMachine`. Add **Machine** to `GLOSSARY.md` beside Harness and Tier: what this computer can run, the probed harnesses, each role's exact model, and the ranked candidates, which the start plan and pair warnings read through one port.
- [x] Make `PairWarnings` take `(Machine, Pair, risk)`, delete `PairWarningInput` and `tui.Catalog.PairWarnings`, and point `form.pairWarnings` and `cli.writePairWarnings` at it. Move `warnings_test.go` to `fakeMachine`, including the nil-machine case. Docs: in `docs/concepts/implement-sessions.md` "Harnesses and models", one sentence that the catalog is the machine the start plan and pair warnings read.

Phase totals: 2 checkpoints, 9m29s, $0.11, 4387947 input / 29552 output / 4237028 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 2: One prepared start

Tasks:

- [x] Add `implement.Brief.Todo()`, `orchestrate.StartFlags`, `StartRequest`, `PreparedStart`, and `PrepareStart`, with table tests over a temp change store and `fakeMachine` that cover each characterization case's choices, default, roster, final, teams, and warnings, plus the role-override, `AllowDone`, and nil-profiles cases. Move the ten `PlanStart` tests from `cli/implement_internal_test.go` into `orchestrate`.
- [x] Add `implementFlags.startFlags()` and `cli.prepareStart`, call it from `RunE` before the Herdr offer in place of `implement.Inspect`, and make `chooseStart` and `printRunPlan`'s new-run branch render the `PreparedStart`. `TestStartPlanCharacterization` passes unedited.

Phase totals: 2 checkpoints, 14m34s, $0.20, 9960975 input / 66456 output / 9743056 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `implement.Brief.Todo()`, `orchestrate.StartFlags`, `StartRequest`, `PreparedStart`, and `PrepareStart`, with table tests over a temp change store and `fakeMachine` that cover each characterization case's choices, default, roster, final, teams, and warnings, plus the role-override, `AllowDone`, and nil-profiles cases. Move the ten `PlanStart` tests from `cli/implement_internal_test.go` into `orchestrate`.

- Added `implement.Brief.Todo()` so the brief hands back the TODO it already parsed, and asserted it in
  `TestInspectReturnsNextPhase`.
- Added `orchestrate.StartFlags`, `StartRequest`, `PreparedStart`, and `PrepareStart`, which reads the brief through
  `implement.Inspect` or `InspectResume`, drops the rating brief only when `SetsRoles` is set, plans through
  `PlanStart`, and returns warnings for the default pair at the brief's risk.
- Added `TestPrepareStart`, a table over a temp change store and `fakeMachine` that carries the characterization cases'
  choice matrix, default choice, roster, final gate, teams, and warnings.
- Covered the extra cases: a role override that keeps `Brief.Ratings` for the risk warning, `AllowDone` refusing a
  finished TODO and then planning it from phase 1, a plain config with nil profiles, a max-rounds flag that beats the
  complexity default, and a machine warning.
- Moved the ten `PlanStart` tests and their `ratingStartConfig` helper from `cli/implement_internal_test.go` into
  `orchestrate/startplan_test.go`.

### Task 4: Add `implementFlags.startFlags()` and `cli.prepareStart`, call it from `RunE` before the Herdr offer in place of `implement.Inspect`, and make `chooseStart` and `printRunPlan`'s new-run branch render the `PreparedStart`. `TestStartPlanCharacterization` passes unedited.

- Added `implementFlags.startFlags()` to map `--profile`, `--max-rounds`, `--pair`, and the role overrides onto
  `orchestrate.StartFlags`.
- Added `cli.prepareStart` and the small `startInputs` wrapper. It loads profiles only when the screen will open,
  builds the catalog for the machine facts, and calls `orchestrate.PrepareStart`.
- `RunE` now calls `prepareStart` where it called `implement.Inspect`, before `maybeOfferHerdrSetup`, and `chooseStart`
  renders the prepared start: a `tui.Selection` plus `Warnings` without a screen, or `PickOptions` with the prepared
  `Plan` and full `Brief` for the screen.
- `printRunPlan`'s new-run branch calls `prepareStart` with `AllowDone` and prints from `Plan`, `Brief`, `Todo`, and
  `Warnings`. The hand-built brief, its `PlanStart` call, and `pairRisk` are gone; `writeWarnings` renders the prepared
  list and `writePairWarnings` now delegates to it for resumes.
- `TestStartPlanCharacterization` passes unedited, and the `cli` and `orchestrate` packages pass.

### Phase 3: Resume position in the run

Tasks:

- [x] Add `orchestrate.ResumePosition`, the stage constants, `Run.Position`, `Resume`, and `LoadResume` in place of `LoadResumePlan`, with a table test over gate, integration, and task states. Alias `tui.StageFinalGate` and `tui.StageIntegration` to the new constants. Replace `cli.resumePosition` with `positionLabel`, and make `chooseResume` and the print branch each make one `LoadResume` call. Resume print tests and the characterization test pass unedited.

Phase totals: 1 checkpoints, 3m56s, $0.04, 1666875 input / 10678 output / 1600838 cache read / 0 cache write tokens

Checkpoints: task-5 Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Add `orchestrate.ResumePosition`, the stage constants, `Run.Position`, `Resume`, and `LoadResume` in place of `LoadResumePlan`, with a table test over gate, integration, and task states. Alias `tui.StageFinalGate` and `tui.StageIntegration` to the new constants. Replace `cli.resumePosition` with `positionLabel`, and make `chooseResume` and the print branch each make one `LoadResume` call. Resume print tests and the characterization test pass unedited.

- Added `orchestrate.ResumePosition`, the `ResumeStageFinalGate` and `ResumeStageIntegration` constants, and
  `(*Run).Position()`, which decodes the saved gate, integration group, or task round.
- Replaced `LoadResumePlan` with `LoadResume`, returning one `Resume` value that carries the run, its plan, and its
  position.
- Aliased `tui.StageFinalGate` and `tui.StageIntegration` to the `orchestrate` constants.
- Replaced `cli.resumePosition` and `runPosition` with `positionLabel(run, pos)`. `chooseResume` and the `--print`
  resume branch each make one `LoadResume` call.
- Added a `TestRunPosition` table over the gate, approved-gate, integration, landed-group, task, and nil-run states.
  Resume print tests and `TestStartPlanCharacterization` pass unedited.

### Phase 4: Shrink the characterization test

Tasks:

- [x] Cut `TestStartPlanCharacterization` to "the preview prints the plan": keep each case's `--print` text and one check that the preview's `Start.Default()` matches it, and drop the per-choice matrix for every case a `PrepareStart` test covers.

Phase totals: 2 checkpoints, 6m44s, $0.45, 3959997 input / 33974 output / 3721690 cache read / 79933 cache write tokens

Checkpoints: task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 6: Cut `TestStartPlanCharacterization` to "the preview prints the plan": keep each case's `--print` text and one check that the preview's `Start.Default()` matches it, and drop the per-choice matrix for every case a `PrepareStart` test covers.

- Cut `TestStartPlanCharacterization` from 1,120 to 549 lines. Each case keeps only its name, TOML, design, args, and
  exact `--print` text.
- Dropped the per-choice matrix and the per-case style, profile, roles, roster, final, and teams expectations. Every
  case has a named `PrepareStart` case that now owns them.
- Added one check, `assertPreviewMatchesPrint`, that reads the style, worker, reviewers, and roster length out of the
  printed text and compares them to the preview hook's `Start.Default()`. The roster is filled from the preview brief's
  phases, the same way the print path fills it.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/orchestrated-runs.md — still true: pair warning text, the `--print` resume wording (`final gate` and `integration` stages), and the catalog-with-no-data behavior are unchanged. (claude@claude-sonnet-5-5)
- docs/guides/herdr.md — still true: it covers Herdr setup and run telemetry, and the finished-change refusal still comes before the Herdr offer. (claude@claude-sonnet-5-5)
- docs/reference/commands.md — still true: flags, the dependency gate before the screen, and `--print` behavior are unchanged. (claude@claude-sonnet-5-5)
- docs/reference/run-state.md — still true: saved run fields are unchanged. `Run.Position` only decodes fields the doc already describes. (claude@claude-sonnet-5-5)
