# Design: Plan a new run's setup in one place

## Context

Three packages share the setup of a new run. Line numbers are as of `00632fe`.

- **`cli/implement.go`** picks the run's profile (`runProfile` :615, from `withRunProfile` :564) before the config
  overlay loads. It then loads every named profile (`effortProfiles` :393, `profileConfigs` :406). Next it builds the
  start choices: `startChoices` :772, `effortChoice` :741, `effortRoster` :706, `mappedProfile` :683, and
  `finalPlanner` :547. `defaultSelection` :632 is the no-screen path and repeats the same steps. `printRunPlan` :1174
  calls `defaultSelection` and fills a missing roster by hand at :1259–1264. `runOrchestrated` :956 has a fallback
  `ResolveRoles` branch at :978 that no caller reaches, because every selection carries roles.
- **`tui/form.go`** turns the chosen style into a roster and keeps the final gate in step with it:
  - `initRoster` :731 and `rebuildRoster` :769 fill the roster.
  - `recomputeFinalAfterEdit` :444 decides which edits win, with the `finalWorkerEdited` and `finalWorkerFromRun` flags.
  - `recomputeResumeFinal` :482 keeps a resumed gate as saved until a run-wide edit.
  - `lastApplicableLineup` :247 repeats `resume.go`'s `lastPhaseWithTasks` and `FindLineup` rule.
  - `applyRunEdit` :898, `storePhase` :828, `applyToAll` :1016, and `submit` :1367 hold the edit and validation rules.
- **`orchestrate`** owns the pieces: `ResolveRoles` (`roles.go:221`), `ResolveFinalRoles`, `PlanFinal`
  (`roster.go:180`), `FinalFallback`, and the pure `PlanResume` (`resume.go:37`) behind `LoadResumePlan`
  (`resume.go:170`).

`tui.StyleChoice` (`preview.go:16`) carries the plan into the form, including a `FinalPlan` closure that the CLI builds
so the form can replan the gate. `tui.Selection` carries the answer back.

```mermaid
flowchart TD
  subgraph cli
    WRP[withRunProfile / runProfile] --> LOAD[loadWith profile]
    CS[chooseStart] --> EP[effortProfiles / profileConfigs]
    CS --> SC[startChoices]
    CS --> DS[defaultSelection]
    SC --> EC[effortChoice] --> ER[effortRoster] --> MP[mappedProfile]
    DS --> EC
    SC --> FP[finalPlanner closure]
    PRP[printRunPlan] --> DS
    PRP --> FILL1[hand roster fill]
  end
  subgraph tui
    NRF[newRoleForm] --> IR[initRoster]
    CHS[changeStyle] --> RBR[rebuildRoster]
    EDIT[savePhaseEdit / applyRunEdit / applyToAll] --> RF[recomputeFinalAfterEdit]
    RF --> RRF[recomputeResumeFinal] --> LAL[lastApplicableLineup]
    RF -->|calls| FP
  end
  subgraph orchestrate
    RR[ResolveRoles]
    PF[PlanFinal]
    PRS[PlanResume] --> LPT[lastPhaseWithTasks]
  end
  SC --> RR
  EC --> RR
  ER --> RR
  FP --> PF
  LAL -.repeats.-> LPT
```

### The round budget fallback

`form.go` falls back to `3` at :146, :153, :318, :562, :852, and :1039, while `defaults.toml:56` sets `max_rounds = 2`.
Traced callers:

- Start screen styles come from `ResolveRoles`, which calls `Roles.Validate` and needs `MaxRounds >= 1`. The single
  session style sets `1`.
- A resume form takes `plan.Roles.MaxRounds`, which `PlanResume` validates.
- Boundary pickers get `RoleRequest.MaxRounds` from `lane.maxRounds()` or `r.maxRounds()`, which come from validated
  roles.
- `PlanFinal` makes sure `FinalLineup.MaxRounds >= 1`.

So no CLI path reaches the `3` today. It is a latent bug: it disagrees with the config default, and any new caller of
`tui.Pick` that leaves `MaxRounds` zero would silently get a budget nobody configured. Tests in `tui_test.go` that leave
the budget unset rely on it.

### Invariants to keep

- The resume plan rules stay as the `resume-plan` ADR describes. `Start` runs a plan as given and rejects one mixed with
  new-run roles.
- A profile entry still reloads config with that profile after the screen closes (`implement.go:157`). Loading is disk
  work and stays in `cli`.
- The planning package stays pure: no disk, no clock, no terminal.
- Output is unchanged for `--print`, `--print --resume`, `--no-pick`, the `Preview` hook's options, and the screen.

## Approach

### Where it lives

The plan goes in `orchestrate/startplan.go`, next to `resume.go`. The two plans share `Roles`, `PhaseLineup`,
`FinalLineup`, `PlanFinal`, and the "last phase with tasks" rule. The `resume-plan` ADR put plan ownership in the
orchestrator for the same reason: a library caller that skips the CLI gets the same rules. A new `runplan` package was
rejected. It would import every one of those types and still need `PlanResume`, or it would move `PlanResume` and churn
the resume code this change does not need to touch.

### Interface

```go
// StartInput is everything a new run's setup reads. Pure: no disk.
type StartInput struct {
    Config   config.Config            // merged, with the run's profile applied
    Profiles map[string]config.Config // each named profile, merged; nil when not loaded
    Brief    *implement.Brief         // nil when flags pin the lineup for every phase
    ExplicitProfile bool              // --profile was passed
}

// StartChoice is one way to start: a single session, by effort, the current
// config, or a named profile.
type StartChoice struct {
    Style, Label, Profile string
    Roles  Roles
    Roster []PhaseLineup // prefilled per phase; empty means fill from Roles
    Final  *FinalLineup
    Teams  int
    cfg    config.Config // plans the final gate for an edited roster
}

// StartPlan lists the choices and the one the screen opens on.
type StartPlan struct {
    Choices []StartChoice
    Initial int
}

func PlanStart(in StartInput) (StartPlan, error)
func (p StartPlan) Default() StartChoice // the --no-pick and --print answer

// RunProfile picks a new run's profile before config loads: the flag, then the
// change's rating through implement.effort, then implement.profile.
func RunProfile(explicit string, cfg config.Config, effort change.Effort) (name, source string)
```

`PlanStart` absorbs `startChoices`, `effortChoice`, `effortRoster`, `mappedProfile`, `defaultSelection`, and
`finalPlanner`. `RunProfile` and the per-phase mapping share one `effortProfile(cfg, level)` lookup, so both rules come
from one place. `PlanStart` resolves each config's roles once, not three or four times.

### The draft: the edit path

```go
// Draft is a run setup being edited. A start screen makes one from a choice
// and the phases ahead; a resume preview makes one from a resume plan.
type Draft struct { /* choice or plan, phases, roster, final, edit flags */ }

func NewDraft(choice StartChoice, phases []change.Phase) Draft
func ResumeDraft(plan ResumePlan, phases []change.Phase) Draft

func (d *Draft) SetPhase(lineup PhaseLineup)       // a person's edit: clears Profile, replans the gate
func (d *Draft) SetAll(roles Roles)                 // run-wide: keeps each cadence, clears Profile
func (d *Draft) SetFinal(worker Role, reviewers []Role, reviewersEdited bool)
func (d *Draft) SetTeams(n int)                     // capped by the widest group ahead
func (d Draft) Roster() []PhaseLineup
func (d Draft) Final() *FinalLineup
func (d Draft) Lineup(phase int) Roles              // effective cadence and the run's budget applied
func (d Draft) Result(current int) (DraftResult, error) // validated Roles, Roster, Final, Teams, Plan
```

The draft holds what the form now spreads over `roster`, `final`, `finalWorkerEdited`, `finalWorkerFromRun`, the round
budget, and the default cadence. Its rules are the ones in `form.go` today:

```mermaid
stateDiagram-v2
  [*] --> Planned: NewDraft (gate from PlanFinal)
  [*] --> Saved: ResumeDraft (gate exactly as saved)
  Planned --> Planned: SetPhase / SetAll replans; edited reviewers and edited worker win
  Planned --> WorkerEdited: SetFinal worker
  WorkerEdited --> WorkerEdited: replans keep worker and budget
  Saved --> Saved: SetPhase leaves the gate alone
  Saved --> Following: SetAll and the gate inherited from the run
  Following --> Following: SetAll moves inherited reviewers and worker to the last task phase
  Saved --> Pinned: SetFinal
  Planned --> Off: the plan has nothing to run
```

The round budget comes from the choice's `Roles.MaxRounds` or the plan's, and both are validated. The draft never
invents one. `tui.Pick` returns an error when a boundary picker gets `MaxRounds < 1`, so a bad caller fails loudly.

### What the form keeps

```mermaid
flowchart LR
  subgraph tui[tui: start screen]
    VIEW[View / render]
    KEYS[keys, focus, scope, cursor, editor]
    MIX[mixed-row display flags]
  end
  subgraph orch[orchestrate]
    PS[PlanStart] --> CH[StartChoice]
    CH --> DR[Draft]
    RP[PlanResume] --> DR
    DR --> RES[DraftResult]
  end
  cli[cli: flags, load, print] --> PS
  cli --> RP
  KEYS -->|SetPhase, SetAll, SetFinal, SetTeams| DR
  VIEW -->|Roster, Final, Lineup| DR
  RES --> SEL[tui.Selection] --> RUN[orchestrate.Start]
```

`tui.StyleChoice` and its `FinalPlan` closure go away. `PickOptions` takes `Start *orchestrate.StartPlan` in place of
`Styles`, `Initial`, `Roster`, `Final`, `Style`, `Profile`, `MaxRounds`, and `Teams` for a start screen. A resume keeps
`Plan`. `tui.Selection` keeps its fields, filled from `DraftResult`, so `runOrchestrated` is unchanged except for the
dead fallback branch it loses.

### How `--print` uses it

`printRunPlan` builds its `StartInput` from `implement.Validate` exactly as today, calls `PlanStart`, then
`NewDraft(plan.Default(), brief.Phases)` and prints the draft's roster and final gate. The hand fill at :1259 goes away,
so `--print` and the screen fill rosters by one rule. The output text is unchanged.

### Rejected options

- **Only extract `PlanStart` and leave the edit rules in the form.** That fixes the CLI side but leaves the run rules
  most likely to drift, final gate inheritance, in the view, along with tests that read private fields.
- **Let the form keep a `FinalPlan` closure from the plan.** Closures hide which config planned the gate and cannot be
  compared in tests. The draft keeps the config inside `StartChoice` instead.
- **One `Draft` type per screen mode.** New runs and resumes share every edit except how the gate follows a run-wide
  edit. One type with a "from resume" origin keeps the edits in one place.

## Verification

Behavior stays the same except the budget fallback, so most checks compare against today's output.

- **Characterization first.** Before code moves, a table test in `cli` records, for a fixture matrix, the full `--print`
  output and the `Preview` hook's `PickOptions`: style list order and labels, initial style and profile, roles, roster
  with `Profile` marks, final lineup with `ReviewersFrom`, and teams. The matrix:
  - plain config;
  - `implement.profile` set;
  - `--profile`;
  - effort mapped for the change, for some phases, and for no phase;
  - `--worker` and `--reviewer` overrides, which suppress the effort roster;
  - `--no-reviewers`;
  - final gate off, verify only, final reviewers set, and reviewers inherited from `change` phases;
  - a design with a parallel group.

  The same matrix must pass unchanged after each phase.

- **`--no-pick` and non-terminal** runs start with the same roles, roster, final, and teams as `Default()`. They are
  checked through the existing `implement_test.go` run assertions.

- **Resume.** `--print --resume`, the resume preview, and `--no-pick --resume` are unchanged. A saved gate stays as
  saved until a run-wide edit. After one, inherited reviewers and worker follow the last task phase, and an edited or
  configured gate stays pinned.

- **Draft table tests** in `orchestrate` cover:
  - a phase edit clears `Profile`, and an unedited phase keeps it;
  - a run-wide edit keeps each cadence;
  - edited final reviewers survive a replan;
  - an edited final worker keeps its budget;
  - a gate turns off when the plan has nothing to run;
  - the team cap;
  - validation errors are returned with the same messages the form shows today.

- **Form tests** assert through `View()` and the returned `Selection`. Tests that only checked planning rules through
  `form.final` or `form.roster` move to the draft tests.

- **Round budget.** `tui.Pick` with a zero budget returns an error. No form path produces `3` unless the config says
  `3`.

- Standard checks: `go test ./...`, lint, `good-vibes docs lint`, `good-vibes check start-plan`.

## Risks

- **Silent drift in edit precedence.** Final gate inheritance has several flags, and a move can flip one case. The
  characterization matrix and a draft test for every `recomputeFinalAfterEdit` and `recomputeResumeFinal` branch catch
  it. Read the old branches next to the new ones in review.
- **Test churn hides a regression.** Moving roughly 150 private-field assertions out of `tui_test.go` could drop
  coverage. Move each assertion to a draft test or to a `Selection` assertion; do not delete one without a home.
- **Hidden reliance on the budget of 3.** A test or caller that left `MaxRounds` zero now fails. That is the point, but
  a fixture that needs a budget must set it to the config value, not to `3` by habit.
- **`Preview` hook shape changes.** Tests that read `seen.Styles` move to `seen.Start.Choices`. The characterization
  test pins the content across the rename.
- **Known misleading line left alone.** The new-run `--print` header writes `effort X → profile Y` even when the profile
  came from `--profile` or `implement.profile`. It is out of scope here. The review-plan wording change should fix it
  with the other wording.

## TODO

Effort: medium (moves existing rules across cli, tui, and orchestrate without changing behavior, which needs the callers
and edit precedence held in mind across three packages)

### Phase 1: One round budget source

Effort: easy (a local change in one file with a traced, closed set of callers)

- [x] Remove the six `3` fallbacks in `tui/form.go`. The form takes its budget from the lineup, the options, or the
      selected style, and `tui.Pick` returns an error when a boundary picker or start screen would end with
      `MaxRounds < 1`. Update tests that left the budget unset to pass the config value, and add one test that a zero
      budget is rejected.

### Phase 2: The start plan

- [x] Add the characterization test for the `--print` output and the `Preview` options across the fixture matrix in
      Verification. Then add `orchestrate.PlanStart`, `StartPlan.Default`, `StartChoice`, and `RunProfile` with one
      shared effort-to-profile lookup. Switch `chooseStart`, `withRunProfile`, and the no-screen path to them, build
      `tui` options from the plan, and delete `startChoices`, `effortChoice`, `effortRoster`, `mappedProfile`,
      `runProfile`, `defaultSelection`, and `finalPlanner` from `cli`. Add table tests for `PlanStart`. Add the "Start
      plan" term to `GLOSSARY.md` next to "Resume plan".
- [x] Make `printRunPlan` render `PlanStart` through `Default()`, with the shared roster fill-in in place of the hand
      fill. Drop the dead `ResolveRoles` fallback in `runOrchestrated`. The characterization test passes unchanged.

### Phase 3: Edits go through a draft

Effort: hard (final gate inheritance and edit precedence are a small state machine spread over form flags, where a
flipped branch changes what a run reviews without failing loudly)

- [x] Add `orchestrate.Draft` with `NewDraft`, `SetPhase`, `SetAll`, `SetFinal`, `SetTeams`, `Lineup`, and `Result` for
      new runs, carrying the `initRoster`, `rebuildRoster`, `storePhase`, `applyRunEdit`, `applyToAll`,
      `recomputeFinalAfterEdit`, and `submit` validation rules, with table tests for each branch. Switch the start
      screen to hold a draft, replace `tui.StyleChoice` and its `FinalPlan` closure with `PickOptions.Start`, and move
      planning assertions from `tui_test.go` to draft tests or `Selection` checks.
- [x] Add `ResumeDraft` with the `recomputeResumeFinal` rule. Share one "last phase with tasks" lookup between
      `resumeFinal` and the draft, and delete the form's `lastApplicableLineup`. Switch the resume preview to the draft,
      with tests for the saved, following, and pinned gate cases. Amend the "Entry and flow" and "Orchestration and
      adapters" sections of `ARCHITECTURE.md`: `orchestrate` owns the start plan and the resume plan, and `tui` renders
      and edits a draft it does not compute.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
