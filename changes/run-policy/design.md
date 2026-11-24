# Design: One effective run policy for the loop and every view

## Context

A run saves the settings a resume must keep in `RunSettings` (`orchestrate/state.go`): reviewer session, review cadence,
review context, prompts, final verify config, land mode, and team count. The round budget lives on the saved `Roles`,
the final round budget on the saved `FinalLineup`, and per-phase cadence on the saved `Roster`. A run saved before a
field existed has a zero value there and falls back to config.

Today the fallback rules live in five places:

| Reader | Where | What it re-derives |
| --- | --- | --- |
| loop | `applyRunSettings` (state.go), called from `Run` (run.go) and `PlanResume` | copies saved settings over `opts.Config` |
| loop | `lane.maxVerifyFails`, task and phase-review `roundSpec` (lane.go), integration `roundSpec` (integrate.go) | `max(1, cfg.Implement.Verify.MaxFails)`, four times |
| loop | `lane.cadence`, `runner.teams`, `finalGate`, `beginFinalGate`, final worker prompt, `loadReviewPrompts`, reviewer-session checks | read the mutated config |
| resume plan | `PlanResume` (resume.go) | team count chain: flag, saved, config, 1 |
| run view | `positionOf`, `buildLanes`, `cadenceFor`, `maxRoundsFor`, `finalMaxRoundsFor`, `finalGateOf` (runview.go) | budgets, cadence, and final gate presence |
| feed | `buildRun` (feed.go) | `max(1, cfg.Implement.Verify.MaxFails)`, ignoring `Position.MaxVerifyFails` |
| CLI | `landMode` (cli/land.go), `status` final plan (cli/change_cmds.go) | land mode chain; final verify fallback |

`implement.verify.max_fails` is not saved. A live loop holds the config it loaded at start, while `runview` and the feed
re-read config on every frame, so the two disagree after a config edit. `finalGateOf` also tests the live
`implement.final.verify` next to the saved one, so it can show a gate the loop will not run.

```mermaid
flowchart TD
  SAVED[Run: Settings, Roles, Final, Roster] --> APPLY[applyRunSettings mutates cfg]
  CFG[config.Config] --> APPLY
  APPLY --> LANE[lane / integrate / final read cfg fields]
  APPLY --> PR[PlanResume teams chain]
  SAVED --> RV[runview helpers]
  CFG --> RV
  CFG --> FEED[feed buildRun]
  SAVED --> LAND[cli landMode]
  CFG --> LAND
```

Invariants to keep: `runview` is the only reader that assembles run state (run-view ADR); `PlanResume` stays pure; an
older run's fallback behavior stays exactly as it is; `orchestrate` never imports `runview` or `cli`.

## Approach

Add a **run policy** to `orchestrate`: a value type built by one pure function from a run and the fallback config.

```go
// Policy is a run's effective limits and choices: the saved run settings, with
// config filling any setting the run saved before it existed.
type Policy struct {
	MaxRounds       int    // saved Roles budget, else ResolveRoles(cfg), else implement.max_rounds
	FinalMaxRounds  int    // saved Final budget, else implement.final.max_rounds, else MaxRounds
	MaxVerifyFails  int    // >= 1: saved, else implement.verify.max_fails
	Cadence         string // run-wide: saved, else implement.review_cadence
	ReviewerSession string
	ReviewContext   []string
	Prompts         config.PromptConfig
	FinalVerify     config.VerifyConfig
	Land            string // never empty: saved, else implement.final.land, else ask
	Teams           int    // >= 1: saved, else implement.teams
}

// PolicyFor is pure. A nil run gets the config's values.
func PolicyFor(run *Run, cfg config.Config) Policy

// FinalMaxVerifyFails is max(1, FinalVerify.MaxFails).
func (p Policy) FinalMaxVerifyFails() int

// PhaseCadence is the roster entry's cadence, else the run-wide one.
func (p Policy) PhaseCadence(roster []PhaseLineup, phase int) string
```

`PolicyFor` copies today's `applyRunSettings` rules field by field. When `Settings.hasSettings()` is false every field
comes from config. When it is true, reviewer session, review context, prompts, and final verify come from the run
unconditionally, and cadence, land, teams, and the new verify budget come from the run only when set.

`RunSettings` gains `VerifyMaxFails int` (`json:"verify_max_fails,omitempty"`). `settingsFromConfig` fills it. A run
saved before it has zero and falls back to config, as cadence and teams do.

The roster stays out of `Policy`. The roster changes at phase boundaries while lanes run, so `PhaseCadence` takes it as
an argument and the policy itself is safe to snapshot.

```mermaid
flowchart TD
  SAVED[Run: Settings incl. VerifyMaxFails NEW, Roles, Final] --> PF[PolicyFor NEW]
  CFG[config.Config fallback] --> PF
  PF --> RUNNER[runner.policy snapshot]
  RUNNER --> LANE[lane: verify budget, cadence, reviewer session]
  RUNNER --> INT[integrate: verify budget]
  RUNNER --> FIN[final gate: FinalVerify, FinalMaxVerifyFails]
  RUNNER --> PROMPTS[loadReviewPrompts: Prompts, ReviewContext]
  PF --> PR[PlanResume: Teams, cadence for FinalFallback]
  PF --> RV[runview: Position, lanes, cadence, final gate]
  RV --> FEED[feed: Position.MaxVerifyFails]
  PF --> CLI[cli: landMode, status final plan]
```

The runner builds the policy once in `Run`, after the resume plan sets the team count on `run.Settings`, and stores it
on the runner. Settings do not change during a run, so one snapshot is safe for lanes running in parallel. `opts.Config`
stops being mutated; it stays the fallback and the source of keys the policy does not own (verify checks, env, commit
mode, runner, permissions, lenses, close-out). The `--teams` path for a new run still sets the config before the run is
claimed, so `settingsFromConfig` saves it.

The loop's round budgets keep reading the lane lineup and `run.Final`, since those are the saved records the pickers
edit mid-run. `Policy.MaxRounds` and `FinalMaxRounds` serve views and match those records whenever they are set.

`loadReviewPrompts` and `reviewContextError` take the policy's prompts and review context instead of reading them from
`cfg`. `FinalFallback` takes the run-wide cadence as an argument instead of reading `cfg.Implement.ReviewCadence`.
`PlanResume` builds the policy and reads `Teams` and `FinalVerify` from it; its role rules do not change.

`runview` builds the policy once in its build step and passes it to the helpers. `finalGateOf` tests
`policy.FinalVerify.Empty()`, so it agrees with the loop. The feed reads `view.Position.MaxVerifyFails`.

```mermaid
sequenceDiagram
  participant P as person
  participant L as loop (started with max_fails 5)
  participant V as runview / feed
  P->>P: edits implement.verify.max_fails to 2
  V->>V: PolicyFor(run, cfg) -> saved 5
  L->>L: runner.policy -> 5
  Note over L,V: before: view says 2, loop uses 5
  P->>L: stop and resume
  L->>L: PolicyFor -> saved 5 (resume keeps it)
```

Rejected options:

- **Keep `applyRunSettings` and have views call it.** A mutated config hides which value came from the run, and views
  would need a full config copy per frame to get two numbers.
- **Methods on `Run`.** The fallback needs config, and `Run` is a record with no config dependency.
- **Only save the verify budget.** It fixes one symptom; the next saved field would drift the same way.

## Verification

- Table tests for `PolicyFor`: nil run; run with no settings (pre-settings run); run with settings and each optional
  field empty (cadence, land, teams, verify budget) falls back to config; set fields win over a different config; land
  falls back to `ask`; teams and verify budget floor at 1; `FinalMaxRounds` falls back through config then `MaxRounds`.
  `PhaseCadence` with a roster entry, without one, and with an entry whose cadence is empty.
- An existing `applyRunSettings` test, if any, moves to `PolicyFor` with the same cases, so the old rules are pinned.
- A runview test: a run saved with verify budget 5, config edited to 2; `Position.MaxVerifyFails` and every lane's
  `MaxVerifyFails` are 5. A pre-field run with the same config shows 2.
- A runview test: a run with settings whose saved final verify is empty, config with final verify commands, and no final
  reviewers has no final gate in the view.
- The feed golden shows the same budget as the view; a feed test with an edited config proves it.
- A resume test: a stopped run whose saved verify budget differs from config stops on the saved budget.
- `landMode` tests keep their cases through the policy.
- `go test ./...`, lint, and `good-vibes docs lint` pass.

## Risks

- **A changed fallback for an older run.** A run saved before a field could resume with a different cadence, land mode,
  or team count. The table tests pin every case `applyRunSettings` handles today; review compares them line by line.
- **A missed config read.** If a loop site still reads a field the policy now owns from `opts.Config`, it reads the
  unmutated config and silently uses the current config instead of the saved value. The phase that removes
  `applyRunSettings` greps for every `Implement.ReviewerSession`, `ReviewContext`, `Prompts`, `ReviewCadence`,
  `Final.Verify`, `Final.Land`, `Teams`, and `Verify.MaxFails` read in `orchestrate` and moves it.
- **Prompt drift.** Prompts loaded from config instead of the saved copy would change a resumed run's reviewer prompts.
  The prompt template tests cover rendering; a resume test with a saved prompt override catches the source.
- **A data race.** The policy is a value set once before lanes start; lanes only read it.

## TODO

### Phase 1: Add the run policy and save the verify budget

Complexity: medium (spans orchestrate, runview, and the feed, and must copy every old-run fallback rule exactly) Risk:
medium (adds a field to the saved run record and changes what the dashboard and panel show, covered by table tests and
the feed golden)

- [x] Add `Policy`, `PolicyFor`, `FinalMaxVerifyFails`, and `PhaseCadence` in `orchestrate` with table tests that pin
      today's `applyRunSettings` and `landMode` rules. Add `VerifyMaxFails` to `RunSettings`, fill it in
      `settingsFromConfig`, and have the task, phase-review, integration, and `lane.maxVerifyFails` budgets read it
      through the policy, with a resume test that keeps the saved budget after a config edit. Add the "Run policy" term
      to `GLOSSARY.md`.
- [x] Make `runview` build the policy once and read round budget, final round budget, verify budget, cadence, and final
      gate presence from it, deleting `maxRoundsFor`, `finalMaxRoundsFor`, and `cadenceFor`. Make the feed read
      `Position.MaxVerifyFails`. Add the runview and feed tests for an edited config and the empty saved final verify.
      Update `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md` to say a resume keeps
      `implement.verify.max_fails`.

### Phase 2: Replace the config copy with the policy everywhere

Complexity: medium (removes a mutation many loop sites depend on implicitly, so the worker must find every read of a
policy-owned field) Risk: medium (a missed read changes resumed runs silently; resume, prompt, land, and final gate
tests cover most paths)

- [x] Store the policy on the runner and move every loop read of reviewer session, review context, prompts, cadence,
      final verify, and teams to it, including `loadReviewPrompts`, `reviewContextError`, the final gate, and
      `FinalFallback`. Make `PlanResume` read teams and final verify from the policy. Delete `applyRunSettings`, with a
      resume test that a saved prompt override survives a config change.
- [x] Make `cli` read the land mode and the `status` final verify fallback from the policy, deleting `landMode`.
- [x] Docs: update the run-record and resume passages in `docs/concepts/orchestrated-runs.md` so they name the run
      policy as the one place saved settings meet config.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
