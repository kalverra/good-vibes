# Design: Make the final gate pickable, and make review plans readable

## Context

Three seams matter, and the change touches each one.

**The boundary picker.** `orchestrate.RolePicker` takes a `RoleRequest` and returns `*Roles`; nil keeps the lineup.
`runner.selectRoles` (`internal/orchestrate/run.go`) calls it at each phase start and writes the answer back through
`applyRoles` and `storeLineup`. `pickGroupLineups` (`group.go`) calls it for a parallel group before any lane starts.
The picker is non-nil only when `wantsPhasePicker` in `internal/cli/implement.go` is true: a terminal, no `--no-pick`,
no `--worker`/`--reviewer`/`--no-reviewers`, and either `--pick-phases` or no saved roster. Two implementations exist:
`Dashboard.SelectRoles` opens `newRoleForm` over the dashboard (`openPick`), and `tui.PickForPhase` runs a standalone
Bubble Tea program for the plain UI. Both build the same `roleForm`.

**The final gate.** `runner.complete` runs `beginFinalGate` (saves `Gate` so a crash resumes inside it), then
`finalGate`. A resume with a saved `Gate` goes straight to `complete`. `finalGate` reads `run.Final` (a
`FinalLineup`: worker, reviewers, `MaxRounds`, `ReviewersFrom`) and calls `useFinalRoles`, which clears sessions when the
agents differ from the lane's. Nothing asks a person about `run.Final` after the start screen.

**The start screen render.** `roleForm` in `internal/tui/form.go` draws the header (`renderHeader`), the phase rows
(`renderPhases`, `renderRowBlock`), the final row (`renderRoster`), and the agent pane (`renderAgentConfig`). Review
wording comes from `orchestrate.CadenceLabel` and `ReviewLabel`, which the feed (`review_label` in its JSON), `--print`
and `status` output, the watch view, and the herdr board chip also use. None of them match on the string; they print it.

```mermaid
flowchart LR
  subgraph orchestrate
    SR[selectRoles / pickGroupLineups] -->|RoleRequest| RP[RolePicker]
    C[complete] --> BG[beginFinalGate] --> FG[finalGate] --> UF[useFinalRoles]
  end
  RP --> D[Dashboard.SelectRoles]
  RP --> P[tui.PickForPhase]
  D --> F[roleForm]
  P --> F
  S[start screen Pick] --> F
```

Today the picker is wired to `SR` only. `C` never reaches it.

Constraints that stay true:

- `FinalLineup.MaxRounds` and final verify commands belong to run settings. A picker never edits them.
- Sessions belong to the agents that made them. `resolveRoles` already clears them on a lineup change, so the gate needs
  no session code of its own.
- Saved reviewers on a change-cadence phase stay in the roster so they return when the cadence changes.

Scope of the wording change: every surface. The labels change at their source, so the start screen, both pickers, the
feed, `--print`, `status`, the watch view, and the herdr board all say the same thing. PoC status allows the break.

## Approach

### 1. Ask for the gate lineup

`RoleRequest` gains a `Final bool`. When set, `Phase` and `PhaseName` are zero and `Current` is `run.Final.Roles()`. No
new picker type, no new callback: the existing `RolePicker` answers both kinds of boundary.

`complete` gets one step between `beginFinalGate` and `finalGate`:

```go
func (r *runner) complete(ctx context.Context) error {
	if err := r.beginFinalGate(); err != nil { return err }
	if err := r.selectFinalRoles(ctx); err != nil { return err }
	if err := r.finalGate(ctx); err != nil { return err }
	...
}
```

`selectFinalRoles` returns early when `SelectRoles` is nil, `run.Gate` is nil, the stage is approved, or `run.Final` is
nil. Otherwise it asks, and a non-nil answer replaces `Final.Worker` and `Final.Reviewers` and saves. It keeps
`MaxRounds`. It sets `ReviewersFrom` to `final` when the reviewers differ from the saved ones, because they are now
explicit and no longer follow the run. A nil answer or an unchanged answer writes nothing.

Asking after `beginFinalGate` matters. The gate is already saved, so a dismissed or crashed picker resumes into the
gate and asks again. Asking before it would let a crash lose the position.

A resume into a gate that stopped mid-stage asks too. The saved stage and feedback stay; `finalGate` then calls
`useFinalRoles`, which clears the final sessions only if the agents changed. This is the proposal's "a resume into the
gate behaves the same way". It does not add a picker between fix rounds.

An answer that leaves no reviewers, with no final verify commands, leaves the gate nothing to run. `finalGate` already
returns early for that case, so the run finishes without a review. The form warns about this (see 3).

```mermaid
sequenceDiagram
  participant R as runner.complete
  participant P as RolePicker
  participant S as run state
  participant G as finalGate
  R->>S: beginFinalGate (save Gate)
  R->>P: RoleRequest{Final: true, Current: run.Final}
  alt picker nil, no Final, or approved
    R->>G: run with saved lineup
  else dismissed (nil)
    P-->>R: nil
    R->>G: run with saved lineup
  else confirmed
    P-->>R: *Roles
    R->>S: set Final worker + reviewers, ReviewersFrom, save
    R->>G: run with new lineup
  end
  G->>G: useFinalRoles (clears sessions if agents differ)
```

### 2. Gate mode in the form

`formOptions` gains `gate bool`. `newRoleForm` with `gate` set builds a single-lineup form, like the per-phase picker,
with these differences:

- the right pane title is `Final Gate Assignment`;
- the reviewer section reads `Final reviewers (n)`;
- a muted line under the title says `Reviews the whole change after the last phase.`;
- the cadence key does nothing, and the cadence hint is not shown;
- with no reviewers and no verify commands, the reviewer section says `none · the gate has nothing to run` in the
  warning tone. The form needs to know that, so `RoleRequest` also carries `FinalVerify bool` (true when final verify
  commands exist).

`Dashboard.openPick` and `PickForPhase` read `request.Final` and set `gate`. `PickOptions` gains the same flag. The CLI
closure in `implement.go` passes it through.

### 3. One rule for the screen: show a role where it does work

A pure helper in `internal/orchestrate/roster.go` computes the run's review plan from the roster and the final lineup:

```go
// ReviewPlan says where review happens.
type ReviewPlan struct {
	Phases []int // phases reviewed after the phase
	Tasks  []int // phases reviewed after every task
	Total  int   // phases in the run
	Final  bool  // the final gate has a reviewer
}

func PlanReview(defaultCadence string, roster []PhaseLineup, final *FinalLineup) ReviewPlan
func (p ReviewPlan) None() bool // no review anywhere
```

It reuses the rule `ReviewLabel` already has: a change-cadence phase is reviewed only if the final gate has a reviewer.
`NeedsFinalReview` stays where it is.

The form renders from it:

| Surface | Change cadence | Phase or task cadence | No review |
| --- | --- | --- | --- |
| Header line 2 | `Review: once, at the final gate · [top]` | `Review: after every phase · [top]`; mixed: `Review: phases 2–3 per phase · final gate reviews all` | `Review: none · verify only`, warning tone |
| Phase row, line 3 | `build [mid] · final review` | `build [mid] · review [top] per phase` (or `per task`) | `build [mid] · no review`, warning tone |
| Detail pane | `Reviewers` section is one line: `The final gate reviews this phase ([top]). Press c to review it on its own.` The agent cursor skips reviewers and the `+ Add reviewer` row. | Unchanged: reviewer cards and `+ Add reviewer`. | `Reviewers` shows `none · verify still runs`. |

The header's second line is part of the same bordered box, which already takes extra lines for a resume. The phase row
becomes three lines for every phase, so the screen reads the same in every mode:

```text
Phase 2: Fetch ticket context   effort med (from change)
  0/2 tasks
  build [mid] · final review
```

The final gate row becomes the one place that names the final reviewers:

```text
Final gate
  fix [mid] · review [top]
  reviewers from run
```

Line 3 appears only when the reviewers come from the run. When `ReviewersFrom` is `final`, it is absent. The row uses the
warning tone when the gate has no reviewer. Pill labels (`build`, `fix`, `review`) replace the bare `[mid] + [top]` pair,
so a pill is never anonymous.

`lineupTiers` today joins pills with ` + ` and hides reviewers on a change row. It becomes `lineupPills(lineup, labels)`,
returning labeled pills. A change-cadence row shows only the worker pill, as now.

Detail-pane suppression applies to `renderAgentConfig`, `itemCount`, `addIndex`, and the `a` and `d` keys, which all
read the reviewer list. A change-cadence lineup in the form hides its reviewers from every one of them. The reviewers
stay in `roles.Reviewers`, so `savePhaseEdit` and the cadence cycle keep them.

The boundary picker (no master pane) follows the same rule for its phase. It has no phase pane to press `c` in, so
`cycleCadence` is allowed from the agents pane when the form is a boundary picker. That is the only way a person can
turn on per-phase review at a boundary, and it is the cadence key the start screen already has.

### 4. Effort says what it is

`Effort:` stays on the header. The repo calls the rating *effort* in config (`implement.effort`), the design line, the
proposal key, and the docs; the screen uses the same word everywhere and never says "difficulty".

Each phase row's title line ends with `effort med`, `effort easy`, or `effort hard` through `effortBadge`. A phase with
its own `Effort:` line renders in full tone, and hard in the warning tone. A phase that inherits the design's rating
renders muted with `(from change)`. A phase with no rating anywhere shows nothing. `renderRowBlock` already receives
`effort` and `inherited`, so only the text changes.

### 5. One vocabulary on every surface

The labels change where they are made, in `internal/orchestrate/roster.go`:

| Today | New | Meaning |
| --- | --- | --- |
| `review at end` | `final review` | a change-cadence phase; the final gate reviews it |
| `review none` | `no review` | nothing reviews this phase, and no final reviewer will |
| `review per phase` | `review per phase` | unchanged |
| `review per task` | `review per task` | unchanged |

`CadenceLabel` and `ReviewLabel` return the new strings, so the feed, `--print` and `status` lines (`LineupSummary`), the
watch view, the herdr chip, and the start screen follow with no per-surface code. `final review` reads the same on a
phase row, in a status line, and on a chip, because it names the review rather than a time that depends on where it is
printed. The start screen prefixes its pills (`build [mid] · final review`); the other surfaces print the label alone.

What moves with it: the `review_label` values in `internal/feed/testdata/document.golden.json`, the expectations in
`internal/cli/implement_test.go`, `internal/tui/tui_test.go`, `internal/feed/feed_test.go`, and
`internal/watch/render_test.go`, the comments in `feed.go` and `panel.js`, and the docs that quote the old strings.
`docs/decisions/` is history and stays as written.

### Rejected inside the design

- **Keep the old labels on the other surfaces.** The start screen would say `final review` while `status` said
  `review at end`. One concept with two names is the confusion this change removes.
- **A phase-relative label only on the start screen.** Same split, and a second string table to keep in step.
- **Hide change-cadence reviewers by dropping them from the roster.** They would not return when the cadence changes.
- **A separate `FinalRolePicker`.** Two callbacks mean two wirings in `implement.go`, the dashboard, and the plain
  picker, all of which would drift. One picker with a `Final` flag keeps one path.

## Verification

Standard checks: `go test ./...`, `golangci-lint run`, `good-vibes docs lint`.

Final gate picker, with a fake `RolePicker`:

- Run to the gate with the picker set. The request has `Final: true` and `Current` equal to `run.Final.Roles()`.
- Confirm a different final reviewer. `run.Final.Reviewers` changes, `ReviewersFrom` becomes `final`, the state file
  holds it, and the gate's review turn uses the new agent.
- Confirm the same lineup. Nothing is saved and no sessions clear.
- Dismiss (nil). The saved lineup runs unchanged.
- Picker nil (`--no-pick`, non-terminal). No request is made and the run behaves as today.
- No `run.Final` (no verify commands, no reviewers). No request is made.
- Stop in the gate's fix stage, then resume with the picker on. The request is made, the saved stage and feedback
  survive, and a changed worker starts a fresh final worker conversation while an unchanged worker keeps its session.
- Crash after `beginFinalGate`, before the answer. A resume asks again.
- Clear the reviewers with no final verify commands. The form shows the warning, the gate has nothing to run, and the
  run finishes.
- `--pick-phases` and a parallel group. Group lineups are still picked before lanes start, and the gate asks once at the
  end.

Labels: no source, fixture, or doc outside `docs/decisions/` contains `review at end` or `review none`. `--print`,
`status`, the watch view, the feed JSON, and the herdr chip each show `final review` for a change-cadence phase and
`no review` for an unreviewed one.

Start screen and pickers, with render tests at 120 columns and at 80x24:

- Default run: header says `Review: once, at the final gate · [top]`, every phase row shows `build [mid] · final review`,
  the final row shows `fix [mid] · review [top]` and `reviewers from run`, and selecting a phase shows no reviewer cards.
- Press `c` on a phase. The row changes to `review [top] per phase`, the reviewer cards come back with their saved
  agents, and the header line becomes the mixed form.
- Edit the final reviewers on the start screen. `reviewers from run` disappears.
- Clear every reviewer. The header, the phase rows, and the final row all show the warning tone.
- Effort: a phase with its own line shows `effort hard` in the warning tone; an inheriting phase shows
  `effort med (from change)` muted; a change with no rating shows neither the header item nor the phase tags.
- The `by effort` style prefill, a resume, and the single-session style render without a reviewer section or a review
  line that does not apply.
- Gate form: title `Final Gate Assignment`, the whole-change line, no cadence hint, and `esc` keeps the saved lineup.
- At 80x24 the selected phase row and the final gate row both stay visible.

## Risks

- **Three-line rows cost height.** Six phases plus the final row is 21 lines. The phase window is sized from
  `f.height`, and the final row is always shown. A render test at 80x24 catches a clipped row.
- **Hidden reviewers surprise someone.** A person who set reviewers on a change-cadence phase no longer sees them. The
  detail line points at `c`, and the saved reviewers return on the first press. A test covers the round trip.
- **A consumer outside this repo matches the old string.** The feed's `review_label` is JSON a script could read. The
  repo's own readers (`panel.js`, the watch view) print it and never compare it, and the PoC rules allow the break.
  `rg` over the repo for `review at end` and `review none` must return only `docs/decisions/` and the change folder
  (`changes/`), where the design and proposal quote the old strings as history.
- **Cadence key in the boundary picker.** It is new behavior for a form that had no phase pane. If `cycleCadence` is
  called with a nil roster it must not touch `savePhaseEdit`. A test covers the boundary-picker path.
- **A resume now prompts at the gate.** A person who relied on a silent resume into the gate sees a form. The rule
  matches phases: the picker opens only when it is on, and `--no-pick` keeps the silent path.
- **Asking for the lineup after `beginFinalGate`.** A bug here could save a half-edited `run.Final`. The write is one
  assignment followed by one `save`, and the crash case is in Verification.

## TODO

Effort: medium (touches the runner, both pickers, and the form's render and key paths across three packages, and holds
one saved-state invariant: a gate that resumes with its stage intact)

### Phase 1: Ask for the final gate lineup

Effort: medium (one new runner step, one flag through two picker implementations, and the resume and session rules)

- [x] Add `RoleRequest.Final` and `FinalVerify`, and `runner.selectFinalRoles` between `beginFinalGate` and `finalGate`.
  An answer replaces the final worker and reviewers and sets `ReviewersFrom`; nil, unchanged, no picker, no `Final`,
  and an approved gate write nothing. Test confirm, edit, dismiss, resume mid-stage, crash after `beginFinalGate`,
  and no-reviewer answers with a fake picker.
- [x] Add `formOptions.gate` and `PickOptions.gate`. The form gets the `Final Gate Assignment` title, the
  `Final reviewers` section, the whole-change line, no cadence key, and the no-reviewer warning. Wire
  `Dashboard.openPick`, `tui.PickForPhase`, and the `implement.go` closure to set it from `request.Final`. Test the
  form in gate mode and the dashboard path.
- [x] Docs: update `docs/concepts/orchestrated-runs.md` (Picking agents, Final gate), `docs/reference/config.md`,
  `docs/reference/commands.md`, and `docs/guides/herdr.md` so the final gate is one more boundary the picker covers.

### Phase 2: Name review the same everywhere

Effort: easy (one string table, then the fixtures, tests, and docs that quote it)

- [x] Change `CadenceLabel` and `ReviewLabel` to `final review` and `no review`. Update the feed golden JSON, the
  expectations in the CLI, TUI, feed, and watch tests, and the comments in `feed.go` and `panel.js`. Check that `rg`
  finds no old label outside `docs/decisions/`.
- [x] Docs: replace the old labels in `docs/concepts/orchestrated-runs.md`, `docs/reference/commands.md`, and
  `docs/guides/herdr.md`.

### Phase 3: Show the review plan

Effort: medium (a pure planning helper plus a render change that reaches the header, rows, detail pane, and keys)

- [ ] Add `orchestrate.PlanReview` and `ReviewPlan`, and draw the header's `Review:` line from it. Cover default,
  phase, task, mixed, and no-review rosters with table tests, and the header render in each.
- [ ] Redraw the phase rows as three lines (`build [mid] · final review`, `review [top] per phase`, `no review`), the final
  row as `fix [..] · review [..]` with `reviewers from run`, and the effort tag as `effort med` with `(from change)`
  when inherited. Replace `lineupTiers` with labeled pills, size the phase window from the form height, and test at
  120 columns and 80x24.
- [ ] Hide a change-cadence phase's reviewers in the detail pane and in `itemCount`, `addIndex`, and the `a`/`d` keys. Show
  the one-line pointer to the final gate, and allow `c` from the agents pane in a boundary picker. Test the cadence
  round trip and the saved reviewers.
- [ ] Docs: update the start screen paragraphs in `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md`, the
  start screen paragraph in `docs/reference/commands.md`, and `GLOSSARY.md` if the labels need an entry.
