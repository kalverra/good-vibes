# Design: Give the start and resume plans one set of inputs

## Context

- **Start plan.** `orchestrate.PlanStart(StartInput)` (`internal/orchestrate/startplan.go`) is pure. `StartInput`
  carries config, profiles, the rating brief, two explicit-flag bools, `PairFlag`, the run `Store`, and three machine
  facts: `Harnesses map[string]PairHarness`, `Resolve func(Role) string`, and `Candidates []PairCandidate`. It forwards
  the three to `ResolvePairs(PairInput)` in `pair.go`, which uses them to group used lineups, drop the ones this machine
  cannot run, and rank suggestions. Nil fields mean "trust the saved lineup" and "no suggestions"; a harness absent from
  a non-nil map was never probed, so its lineups stay.
- **Pair warnings.** `orchestrate.PairWarnings(PairWarningInput)` (`warnings.go`) is pure and reads `Candidates` and
  `Harnesses`. Its only production caller is `tui.Catalog.PairWarnings`, which `cli.writePairWarnings` and the start
  screen (`form.go`, `pairWarnings`) both call.
- **Catalog.** `tui.Catalog` (`internal/tui/catalog.go`) is the one adapter over discovery, pricing, and quality. Its
  `PairHarnesses`, `ModelFor`, and `PairCandidates` methods produce the three machine facts. It also carries prices,
  quality scores, labels, and the menu, which only the screen reads. `cli.catalogFor` builds it.
- **Two start copies.** `cli.chooseStart` (`implement.go` 344–410) and `cli.printRunPlan` (887–1001) each build a
  `StartInput` with the same fields (only the screen path sets `Profiles`), each nil the rating brief when
  `flags.overridesRoles()`, and each print warnings for `plan.Default().Pair`. The brief differs: `RunE` loads it with
  `implement.Inspect`, which refuses a finished TODO; `printRunPlan` builds it by hand from `implement.Validate`,
  starting at phase 1 when every task is done, and keeps the `*change.Todo` for its group, count, and next-task lines.
  `implement.InspectResume` yields the same `Phases` and `Ratings` as that hand-built brief.
- **Two resume copies.** `cli.chooseResume` (435–505) and `printRunPlan`'s resume branch (893–918) each call
  `orchestrate.LoadResumePlan`, then `cli.resumePosition` (511), which reads `run.Gate.Stage`, `run.Gate.Round`,
  `run.Group.Integrating`, `run.Group.Round`, and `run.Round` and uses `tui.StageFinalGate` and `tui.StageIntegration`.
  The screen's resume brief (`runview.ChangeCopy`, `implement.InspectResume`, `Brief.Focus`) stays in `cli`: `runview`
  imports `orchestrate`, so `orchestrate` cannot call it.
- **Imports.** `cli` imports `orchestrate`, `tui`, and `runview`; `tui` and `runview` import `orchestrate`;
  `orchestrate` imports `implement`, `change`, and `config`, never `tui` or `cli`. A port the catalog implements must be
  declared in `orchestrate`.
- **Tests.** `TestStartPlanCharacterization` (`internal/cli/start_plan_characterization_test.go`, 1,120 lines, 13 cases)
  drives `implement --print` and the preview hook through the CLI harness and asserts both the print text and every
  start choice. `implement_internal_test.go` has ten `PlanStart` tests that belong in `orchestrate`. `implement_test.go`
  pins the resume print labels (`final gate (fix) round 3`, `integration (api) round 2`).

```mermaid
flowchart TD
  subgraph cli
    RUNE[RunE: implement.Inspect] --> CS[chooseStart]
    PRP[printRunPlan: Validate, hand-built brief]
    CR[chooseResume]
    RP[resumePosition: reads Gate, Group, Round]
    WPW[writePairWarnings]
  end
  subgraph tui
    CAT[Catalog: PairHarnesses, ModelFor, PairCandidates, PairWarnings]
    FORM[form.pairWarnings]
  end
  subgraph orchestrate
    PS[PlanStart] --> RPS[ResolvePairs]
    PW[PairWarnings]
    LRP[LoadResumePlan]
  end
  CS -->|StartInput, 3 facts| PS
  PRP -->|StartInput, 3 facts| PS
  CS --> WPW
  PRP --> WPW
  WPW --> CAT
  FORM --> CAT
  CAT --> PW
  CR --> LRP
  PRP --> LRP
  CR --> RP
  PRP --> RP
```

## Approach

### The machine port

`orchestrate` declares one interface for what this computer can run. Its methods match the catalog's existing names, so
`tui.Catalog` satisfies it unchanged.

```go
// Machine is what this computer can run: the harnesses discovery probed,
// each role's exact model, and the models suggestions rank.
type Machine interface {
	// PairHarnesses holds every probed harness. A harness absent from the
	// map was never probed, so no rule claims it is missing.
	PairHarnesses() map[string]PairHarness
	// ModelFor returns a role's exact model, or "" when it cannot tell.
	ModelFor(Role) string
	// PairCandidates are the installed models suggestions rank.
	PairCandidates() []PairCandidate
}
```

- `StartInput` and `PairInput` replace `Harnesses`, `Resolve`, and `Candidates` with `Machine Machine`. A nil `Machine`
  keeps today's nil behavior: saved lineups are trusted, roles resolve as saved, and nothing is suggested. `pair.go`
  reads the three facts once per call into locals, so the rules below them do not change.
- `PairWarnings` becomes `PairWarnings(m Machine, pair Pair, risk string) []Warning` and `PairWarningInput` goes away. A
  nil `Machine` returns only the rules that need no machine facts (the worker reviewing itself, a lower tier by name,
  and high risk with no reviewer), as the empty input does today.
- `tui.Catalog.PairWarnings` is deleted. `form.pairWarnings` and `cli.writePairWarnings` call `orchestrate.PairWarnings`
  with the catalog. `catalog.go` gains `var _ orchestrate.Machine = Catalog{}`.
- Warnings stay a rule over the port, not a port method. The port holds facts; the catalog holds no policy.
- The second adapter is `fakeMachine` in `internal/orchestrate/machine_test.go`: a map of harnesses, a role-to-model
  map, and a candidate list. Planning, pair, and warning tests use it instead of hand-building three fields.

```mermaid
classDiagram
  class Machine {
    <<interface>>
    PairHarnesses() map~string~PairHarness
    ModelFor(Role) string
    PairCandidates() []PairCandidate
  }
  class Catalog["tui.Catalog"]
  class fakeMachine["orchestrate fakeMachine (tests)"]
  Catalog ..|> Machine
  fakeMachine ..|> Machine
  StartInput --> Machine
  PairInput --> Machine
  PairWarnings ..> Machine : reads
```

### One prepared start

`PrepareStart` gathers a new run's inputs and returns everything both renderings need. `PlanStart` stays the pure core;
`PrepareStart` is the one caller that reads disk for it.

```go
type StartFlags struct {
	Profile   bool   // --profile was passed
	MaxRounds bool   // --max-rounds was passed
	Pair      string // --pair
	SetsRoles bool   // --worker, --reviewer, or --no-reviewers: drop the rating brief
}

type StartRequest struct {
	Config    config.Config            // merged, with the run's profile applied
	Changes   *change.Store
	Slug      string
	Profiles  map[string]config.Config // nil when the start screen will not open
	Flags     StartFlags
	Runs      *Store                   // past runs for used lineups; nil skips history
	Machine   Machine
	AllowDone bool                     // --print plans a finished TODO from phase 1
}

type PreparedStart struct {
	Plan     StartPlan
	Brief    *implement.Brief // full brief: the screen, the ratings line, the warning risk
	Todo     *change.Todo     // --print's groups, task count, and next task
	Warnings []Warning        // for Plan.Default().Pair at the brief's risk
}

func PrepareStart(in StartRequest) (PreparedStart, error)
```

- The brief comes from `implement.Inspect`, or `implement.InspectResume` when `AllowDone`. `implement.Brief` gains a
  `Todo()` accessor for the TODO it already holds, so the change is read once.
- `Flags.SetsRoles` drops the rating brief from `StartInput` here, and only here. `Brief` in the result stays full,
  because the screen and the warning risk read it either way.
- `cli.implementFlags` gains `startFlags()`. `cli.prepareStart` decides whether the screen will open, loads profiles
  only then, builds the catalog, and calls `PrepareStart`. `RunE` calls it where it calls `implement.Inspect` today,
  before `maybeOfferHerdrSetup`, so a finished or invalid change still fails before the Herdr offer. The offer edits
  only `cfg.Herdr`, which no plan field reads.
- `chooseStart` takes the `PreparedStart` and renders it: a `tui.Selection` from `Plan.Default()` plus `Warnings` for
  `--no-pick` without a terminal, or `tui.PickOptions{Start: &prepared.Plan, Brief: prepared.Brief}` for the screen.
- `printRunPlan`'s new-run branch calls `prepareStart` with `AllowDone` and prints the same lines in the same order from
  `Plan`, `Brief`, `Todo`, and `Warnings`.

```mermaid
sequenceDiagram
  participant RunE as cli RunE / printRunPlan
  participant Prep as cli.prepareStart
  participant PS as orchestrate.PrepareStart
  participant Impl as implement
  participant Plan as orchestrate.PlanStart
  participant M as Machine (tui.Catalog)
  RunE->>Prep: config, slug, flags, screen?
  Prep->>Prep: profiles when screen opens, catalogFor
  Prep->>PS: StartRequest
  PS->>Impl: Inspect or InspectResume
  Impl-->>PS: Brief (with Todo)
  PS->>Plan: StartInput (rating brief unless SetsRoles, Machine)
  Plan->>M: PairHarnesses, ModelFor, PairCandidates
  Plan-->>PS: StartPlan
  PS->>M: PairWarnings(Machine, default pair, risk)
  PS-->>RunE: PreparedStart
  alt screen
    RunE->>RunE: chooseStart renders PickOptions
  else no screen
    RunE->>RunE: chooseStart renders Selection and warnings
  else --print
    RunE->>RunE: printRunPlan writes lines
  end
```

### Where a resume stopped

`LoadResumePlan` becomes `LoadResume`, which returns one value. The position moves from `cli` to a method on `Run`,
because it decodes run fields that `orchestrate` owns.

```go
const (
	ResumeStageFinalGate   = "final gate"
	ResumeStageIntegration = "integration"
)

type ResumePosition struct {
	Stage     string // "", ResumeStageFinalGate, or ResumeStageIntegration
	Round     int
	GateStage string // the gate's own stage, "pending" when empty
	Group     string // the integrating group's name
}

func (r *Run) Position() ResumePosition

type Resume struct {
	Run      *Run
	Plan     ResumePlan
	Position ResumePosition
}

func LoadResume(projectDir string, cfg config.Config, slug, runID string, teams, maxRounds int) (Resume, error)
```

- `tui.StageFinalGate` and `tui.StageIntegration` become aliases of the `orchestrate` constants, so `ResumeInfo.Stage`
  and `form.go` keep comparing the same strings.
- `cli.resumePosition` and `runPosition` go away. A small `positionLabel(run, pos)` in `cli` keeps the print wording:
  `final gate (<stage>) round N`, `integration (<group>) round N`, or `phase P task T round R`.
- `chooseResume` and the print branch each make one `LoadResume` call. The screen's resume brief stays in `chooseResume`
  and reads `Position.Stage` to decide whether to focus the saved task.

```mermaid
stateDiagram-v2
  [*] --> FinalGate: Gate set and not approved
  [*] --> Integration: Group integrating
  [*] --> Task: otherwise
  FinalGate: Stage final gate, Round Gate.Round, GateStage or pending
  Integration: Stage integration, Round Group.Round, Group name
  Task: Stage empty, Round run.Round
```

### Tests after the move

- `orchestrate`: table tests for `PrepareStart` over a temp change store and `fakeMachine` carry the characterization
  cases' planning assertions (choices, default roles, roster, final, teams, warnings). `Run.Position` gets a table over
  gate, group, and task states. The ten `PlanStart` tests in `cli/implement_internal_test.go` move here.
- `cli`: `TestStartPlanCharacterization` stays green and unedited through phases 1–3. In phase 4 it shrinks to "the
  preview prints the plan": per case, the exact `--print` text, plus one assertion that the preview hook's
  `Start.Default()` matches what `--print` printed (style, worker, reviewers, roster length). The per-choice field
  matrix leaves, because `PrepareStart` tests now own it. Flag-to-`StartFlags` mapping and the profile loading stay
  covered there because they live in `cli`.

### Rejected options

- **A fifth input field.** Adding the next machine fact to `StartInput` as another loose argument keeps two callers
  assembling it, which is the bug this change removes.
- **One `Prepare` with a resume flag.** Start and resume share the machine and the renderings, not their steps. A mode
  flag would move the `if` from `cli` into `orchestrate` and give each branch a half-used input.
- **Warnings on the port.** `Machine.PairWarnings` would put a rule in the adapter and make the fake reimplement it.
- **Move `Catalog` into `orchestrate`.** It carries prices, quality, labels, and menus that only the screen reads. The
  port takes the three facts planning needs and leaves the rest where it is used.
- **Move the resume brief into `orchestrate`.** It needs `runview.ChangeCopy`, and `runview` imports `orchestrate`.

## Verification

- Standard: `go test ./...`, `golangci-lint run`, `good-vibes check start-plan-inputs`, and `good-vibes docs lint`.
- `TestStartPlanCharacterization` passes unedited at the end of phases 1, 2, and 3. Any diff in its expected text is a
  behavior change and fails the phase.
- Resume print tests in `implement_test.go` keep their labels: `final gate (fix) round 3`,
  `final gate (review) round 1`, `integration (api) round 2`, and the task form.
- `PrepareStart` cases: `--worker` override drops the rating roster but keeps `Brief.Ratings` for the risk warning;
  `AllowDone` on a finished TODO plans from phase 1 while the default refuses with the same error `Inspect` gives; a nil
  `Profiles` yields no profile choices.
- Machine cases with `fakeMachine`: nil machine trusts every used lineup and suggests nothing; a probed harness that is
  not installed drops its lineup; an unprobed harness keeps it; a tier and its exact model share one count; a tier whose
  model is gone drops the lineup. These mirror the `cf473c5` and `6e7689c` tests and must pass with one `Machine`
  argument where they had three.
- Warnings: the start screen's warning line (`TestRoleFormPairWarningsFollowTheReviewLine`), `--print`'s `warning:`
  lines, and the non-terminal run's `warning:` lines all come from `orchestrate.PairWarnings` and match today's text.
- Herdr ordering: a finished change run with `herdr` detected still errors before the setup offer.

## Risks

- **Nil semantics drift.** A nil `Machine` must behave like today's three nil fields, and a non-nil catalog with an
  empty probe must behave like an empty map, not nil. A slip makes `--print` drop or keep used lineups differently. The
  characterization `--print` text and the `fakeMachine` nil case catch it.
- **Brief source drift.** Switching `--print` from a hand-built brief to `InspectResume` adds a handoff read. An
  unreadable handoff would now fail `--print`. The handoff read already runs for every resume, so this is unlikely; a
  failing print test would show it.
- **Error order.** Profiles load before the change is read inside `PrepareStart`, so a run with both a broken profile
  and a broken change reports the profile first. Both still fail before any agent starts.
- **Rating brief nil-ing.** Dropping the rating brief must affect only `StartInput`, not `PreparedStart.Brief`;
  otherwise the risk warning and the screen lose their ratings. The override case in the `PrepareStart` table pins it.
- **Characterization shrink hides a gap.** Removing the per-choice matrix before `PrepareStart` covers every case would
  lose coverage. Phase 4 deletes a case's matrix only after a matching `PrepareStart` case exists.

## TODO

### Phase 1: One machine port

Complexity: medium (replaces three loose inputs across `orchestrate`, `tui`, and `cli` while keeping nil and unprobed
semantics exact)

Risk: low (pure planning code; the characterization test and pair tests catch any drift before a run spends anything)

- [x] Add `orchestrate.Machine` and the test adapter `fakeMachine`. Replace `Harnesses`, `Resolve`, and `Candidates` in
      `StartInput` and `PairInput` with `Machine`, keeping nil behavior. Assert `tui.Catalog` implements it, and pass
      the catalog from both `cli` call sites. Move the `pair_test.go` and `startplan_test.go` machine cases to
      `fakeMachine`. Add **Machine** to `GLOSSARY.md` beside Harness and Tier: what this computer can run, the probed
      harnesses, each role's exact model, and the ranked candidates, which the start plan and pair warnings read through
      one port.
- [x] Make `PairWarnings` take `(Machine, Pair, risk)`, delete `PairWarningInput` and `tui.Catalog.PairWarnings`, and
      point `form.pairWarnings` and `cli.writePairWarnings` at it. Move `warnings_test.go` to `fakeMachine`, including
      the nil-machine case. Docs: in `docs/concepts/implement-sessions.md` "Harnesses and models", one sentence that the
      catalog is the machine the start plan and pair warnings read.

### Phase 2: One prepared start

Complexity: medium (merges two brief builds and two input builds whose finished-TODO and role-override rules differ
subtly)

Risk: low (no persisted state; the unedited characterization test pins every `--print` line and start choice)

- [x] Add `implement.Brief.Todo()`, `orchestrate.StartFlags`, `StartRequest`, `PreparedStart`, and `PrepareStart`, with
      table tests over a temp change store and `fakeMachine` that cover each characterization case's choices, default,
      roster, final, teams, and warnings, plus the role-override, `AllowDone`, and nil-profiles cases. Move the ten
      `PlanStart` tests from `cli/implement_internal_test.go` into `orchestrate`.
- [x] Add `implementFlags.startFlags()` and `cli.prepareStart`, call it from `RunE` before the Herdr offer in place of
      `implement.Inspect`, and make `chooseStart` and `printRunPlan`'s new-run branch render the `PreparedStart`.
      `TestStartPlanCharacterization` passes unedited.

### Phase 3: Resume position in the run

Complexity: low (moves one small decoder next to the fields it reads, following the existing resume plan pattern)

Risk: low (resume print labels and the preview's stage are pinned by existing CLI and form tests)

- [x] Add `orchestrate.ResumePosition`, the stage constants, `Run.Position`, `Resume`, and `LoadResume` in place of
      `LoadResumePlan`, with a table test over gate, integration, and task states. Alias `tui.StageFinalGate` and
      `tui.StageIntegration` to the new constants. Replace `cli.resumePosition` with `positionLabel`, and make
      `chooseResume` and the print branch each make one `LoadResume` call. Resume print tests and the characterization
      test pass unedited.

### Phase 4: Shrink the characterization test

Complexity: low (deletes assertions that phase 2's plain-value tests already own, case by case)

Risk: low (test-only; each removed assertion has a named `PrepareStart` case first)

- [x] Cut `TestStartPlanCharacterization` to "the preview prints the plan": keep each case's `--print` text and one
      check that the preview's `Start.Default()` matches it, and drop the per-choice matrix for every case a
      `PrepareStart` test covers.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
