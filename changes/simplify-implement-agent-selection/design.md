# Design: Simplify implement agent selection

## Context

The CLI builds the effective run styles, phase roster, final lineup, and resume plan before opening the picker.
`internal/tui/picker.go` adapts that data to `roleForm`; `internal/tui/form.go` owns focus, roster edits, and the
returned selection. `roleEditor` chooses one role at a time. The orchestrator consumes the result later; the form does
not execute agents or own run state.

```mermaid
flowchart LR
  CLI[implement CLI] -->|start / resume plan| Form[roleForm]
  Dash[dashboard boundary picker] -->|one phase or final gate| Form
  Form --> Editor[roleEditor]
  Form --> Catalog[Catalog]
  Editor --> Catalog
  Catalog --> Resolve[ModelFor / NameFor / PriceFor / QualityFor]
  Form -->|Roles + Roster + Final + ResumePlan| Selection[Selection]
  Selection --> Orchestrator[orchestrated run]
```

Three existing contracts bound the change:

- An `orchestrate.Role` may persist a `Tier` alias or an exact `Model`. `Catalog.ModelFor` resolves either to the
  concrete model id; `Catalog.NameFor` resolves the id to a published human name. Display changes must not rewrite the
  role.
- A phase lineup owns worker, reviewers, cadence, and an optional effort-profile source. The final gate may instead own
  its worker and reviewers. `recomputeFinal` already updates inherited final agents without replacing explicit choices.
- On a resume, `Selection.Plan` must retain the saved run id, current roles, roster, final lineup, and team count unless
  the person actually edits them. Boundary pickers have no full roster and must remain single-assignment forms.

Agent identity appears in the model menu, role cards, phase rows, final-gate row, and header review summary. Today those
surfaces use a mixture of model names, `Tier` badges, and generic `model` or `default` badges. Compact summaries cannot
resolve models by themselves because `rolePills` has no catalog input.

## Approach

### Use concrete model identity everywhere in the picker

Keep tier aliases in `ModelChoice.Tier` and `orchestrate.Role.Tier`, but remove their text from picker presentation.
Configured models keep their favorite ordering and selection behavior; only `ModelChoice.Label` loses its `(mid)`-style
suffix. A shared catalog-backed role-label path serves both full role cards and compact roster summaries instead of
maintaining a separate tier-badge renderer.

```mermaid
flowchart LR
  Role[Role.Harness + Tier or Model] --> Model[Catalog.ModelFor]
  Model --> Name[Catalog.NameFor]
  Name -->|known| Human[human model name]
  Name -->|unknown| Short[readable model id]
  Role --> Harness[styled harness]
  Harness --> Label[Harness · model name]
  Human --> Label
  Short --> Label
  Label -.->|display only| UI[menu / cards / roster / review summary]
  Role -.->|unchanged| Save[saved roster and run]
```

The primary identity contains only the harness and human model name. Provider, router, exact-id, price, and quality data
remain secondary details where the editor already provides them; they are not badges competing with the identity.
Harness-default roles retain the explicit `Harness · default` label. If a saved tier cannot resolve to a model id, show
`Harness · model unavailable` rather than exposing the alias as if it were a model.

`rolePills` becomes catalog-aware and reuses the same role-label logic as role cards. Do not add parallel naming rules
to phase, final, or header renderers. The live run's `RoleLabel` diagnostics and non-interactive `Role.String` output
keep their existing contracts; this change concerns agent selection and its preview.

### Make Run Assignment the initial scope

Introduce an internal assignment scope for the start screen: **run**, **phase**, or **final gate**. The scope replaces
ambiguous combinations such as “final editing plus current phase” at the editing and rendering seams. A separate
run-edit buffer holds the lineup shown in run scope; it is not a new persisted setting.

For an orchestrated start with a roster, select the new **All phases** row and focus the Agents pane with Worker under
the cursor. The right pane is titled **Run Assignment** and says that its worker and reviewers apply to every phase. For
a one-phase orchestrated run, focus the same worker/reviewer controls without adding a redundant scope row. Single
sessions and phase-boundary pickers retain their existing scope and controls.

```mermaid
stateDiagram-v2
  [*] --> Run: orchestrated roster opens
  Run --> Phase: select one phase
  Phase --> Run: select All phases
  Run --> Final: select Final gate
  Final --> Run: select All phases
  Phase --> Final: select Final gate
  Final --> Phase: select one phase
  Run --> Run: edit worker / reviewers\napply to every phase
  Phase --> Phase: edit one lineup
  Final --> Final: edit final lineup only
```

The left pane remains visible, so this is not a wizard. `tab` moves from the initial agent controls to the phase list;
choosing an individual phase is the clear customization path. The existing cadence control and `A` copy shortcut apply
only in phase scope. Run scope has no cadence control because it changes agents, not review timing. The final row keeps
its current independent editing behavior.

When a run-wide worker or reviewer edit is confirmed, copy the run-edit buffer's worker and reviewer list to every
phase, but preserve each phase's cadence and round budget. Clear each edited phase's effort-profile marker because its
saved agents no longer match that profile. Then use `recomputeFinal` as today:

- inherited final reviewers follow the new run reviewers;
- an inherited final worker follows the new last applicable phase worker;
- an explicitly edited or configured final lineup remains independent.

```mermaid
sequenceDiagram
  participant P as Person
  participant F as roleForm
  participant E as roleEditor
  participant R as phase roster
  participant G as final planner

  P->>F: edit in Run Assignment
  F->>E: open run role snapshot
  P->>E: choose harness + model
  E-->>F: selected Role
  F->>R: replace workers + reviewers on every phase
  Note over R: preserve cadence; clear edited profile source
  F->>G: recomputeFinal(roster)
  alt final agents inherited
    G-->>F: refreshed final worker / reviewers
  else final agents explicitly owned
    G-->>F: retain final lineup
  end
  P->>F: start or resume
  F-->>P: existing Selection with updated roster
```

Run scope is a projection and editing aid, not a second source of truth. On submit, the existing current-phase `Roles`
still comes from the roster entry for the phase about to run. This matters when an unchanged run scope is sitting over a
mixed resume roster.

### Handle mixed and saved rosters without hidden edits

A by-effort new run or a resumed run may already use different agents by phase. Entering or merely displaying run scope
must not unify them. Build the run-edit buffer as a snapshot, and mark worker or reviewer cards **mixed across phases**
when no single saved value represents every phase. Opening an editor from a mixed card starts with the first available
phase role. Its confirmation replaces workers and reviewers across the run, using the run snapshot for the other roles;
an explicit warning states this before editing. Individual phase cards remain available without losing the mixed lineup.

Constructing the form, moving between scopes, receiving asynchronous model discovery, and pressing `s` without an edit
all leave roles, roster entries, profile markers, final ownership, and the resume plan unchanged. Changing styles
rebuilds both the prefilled roster and the run snapshot. When a catalog refresh supplies better human names, only labels
change.

No `PickOptions`, `Selection`, orchestrated-run state, config, or CLI flag changes are needed. A wizard with worker and
reviewer screens was rejected because it hides the roster and adds transitions. Applying the first phase to all phases
at form construction was rejected because it would silently erase effort-based and resumed lineups. A new persisted
run-wide roster was rejected because the existing phase entries already represent the complete plan.

## Verification

Standard gates: `go test ./...`, `go fmt` on changed Go files, `good-vibes docs lint`, `good-vibes docs index` if a doc
is added or renamed, and `good-vibes check simplify-implement-agent-selection`.

Add focused `internal/tui` tests and exercise these behavioral scenarios:

1. **Concrete labels.** A tier-backed role renders its harness and resolved human model name in its card, model menu,
   phase row, final row, and header review summary. No picker label contains the tier name or generic `model` badge.
   Unknown names fall back to readable ids, harness defaults remain clear, unresolved saved tiers say the model is
   unavailable, and exact ids, prices, quality, and provider details still render in their secondary locations.
2. **Common run setup.** A multi-phase orchestrated start opens on All phases with Agents focused and Worker selected.
   Editing the worker and reviewer updates every saved phase lineup and inherited final agents. A second start screen
   can still add, remove, and choose among multiple reviewers from run scope.
3. **Exceptions.** After run-wide selection, editing one phase leaves the others alone and preserves cadence. An
   explicit final worker or reviewer list survives later run-wide edits. Existing `A` and cadence behavior still work in
   phase scope.
4. **Prefilled and saved lineups.** By-effort and mixed resume rosters show mixed values and do not change while
   opening, navigating, refreshing discovery, or submitting unchanged. A confirmed mixed run-wide edit clears stale
   profile source markers. The returned resume plan keeps its run id, current-phase roles, roster, final lineup, and
   teams.
5. **Other picker forms.** Single-session, one-phase, no-reviewer, final-only, phase-boundary, cancel, and validation
   paths behave as before. Duplicate reviewer validation still catches a run-wide lineup that would be invalid.
6. **Rendering.** Wide and narrow layouts retain selection markers, pane titles, scrolling, contextual key hints, and
   readable truncation with longer human model labels. An asynchronous catalog refresh updates labels without changing
   selected roles or closing an editor.

## Risks

- **Silent roster loss:** selecting All phases could accidentally overwrite a mixed by-effort or resumed lineup.
  Separate the run-edit snapshot from the roster and test that navigation, refresh, cancellation, and unchanged
  submission are no-ops.
- **Wrong resume position:** submitting a run-wide buffer as the run's current roles could replace the next phase's
  roles with another phase's snapshot. Build the returned current roles from the roster and assert the complete resume
  plan.
- **Review behavior drift:** bulk editing could copy cadence or override an explicit final gate. Copy agents only,
  preserve cadence, and test both inherited and explicitly owned final lineups.
- **Configuration regression:** hiding tiers could be implemented by converting saved aliases to exact models. Keep
  roles untouched and test that tier-backed selections still resolve to the configured model and retain price and
  quality data.
- **Unreadable compact labels:** human names plus harnesses are longer than tier pills. Reuse the existing width fitting
  and cover phase rows, final rows, multiple reviewers, and narrow layouts with render tests.
- **Scope confusion:** three independent booleans could produce invalid run/phase/final combinations. Use one scope
  state and test focus, selected rows, escape, style switches, and the unchanged boundary-picker path.

## TODO

Effort: medium (the change coordinates catalog-backed display with run, phase, final, and resume editing state, while
preserving existing roster and final-lineup invariants.)

### Phase 1: Show concrete agent identities

- [x] Route model-menu, role-card, phase-row, final-row, and review-summary labels through catalog-backed concrete model
      names; retain tier-based role selection and secondary model telemetry. Add tests for known and unknown names,
      defaults, unresolved tiers, exact ids, multiple reviewers, and narrow rendering.
- [x] Docs: update the implement-session and orchestrated-run descriptions and examples so picker identities contain no
  tier or generic model badges.

### Phase 2: Make run-wide assignment the default

- [x] Add the run/phase/final assignment scope, an initially focused All phases worker-and-reviewer editor, and bulk
      agent updates that preserve cadence and replan inherited final agents. Test the common setup, optional per-phase
      edits, explicit final overrides, reviewer management, focus, and narrow layouts.
- [x] Preserve mixed by-effort and resumed lineups until a person confirms a run-wide edit, keep current-phase result
      roles and resume-plan metadata correct, and leave single-phase and boundary pickers unchanged. Cover style
      changes, discovery refresh, cancellation, unchanged submission, and validation with integration-level picker
      tests.
- [x] Docs: document run-wide agent selection as the default, individual phases and the final gate as exceptions, and
      the behavior of mixed saved rosters; update the implement reference and key hints that describe the old initial
      flow.
