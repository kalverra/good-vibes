---
slug: simplify-implement-agent-selection
run: 20261113-135715-simplify-implement-agent-selection
outcome: done
generated: 2026-11-13T14:42:22Z
---

# Run summary: simplify-implement-agent-selection

## Outcome

- Status: done
- Branch: simplify-implement-agent-selection
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 5 of 5
- Phases: 2
- Checkpoints: 6
- Duration: 37m18s
- Cost: $0.91
- Fresh input tokens: 1111689
- Cache read tokens: 48894962
- Cache write tokens: 0
- Output tokens: 235307

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 50241958 | $0.91 |

## Phases

### Phase 1: Show concrete agent identities

Tasks:

- [x] Route model-menu, role-card, phase-row, final-row, and review-summary labels through catalog-backed concrete model
      names; retain tier-based role selection and secondary model telemetry. Add tests for known and unknown names,
      defaults, unresolved tiers, exact ids, multiple reviewers, and narrow rendering.
- [x] Docs: update the implement-session and orchestrated-run descriptions and examples so picker identities contain no
      tier or generic model badges.

Phase totals: 2 checkpoints, 7m30s, $0.28, 13028445 input / 52268 output / 12563016 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Route model-menu, role-card, phase-row, final-row, and review-summary labels through catalog-backed concrete model names; retain tier-based role selection and secondary model telemetry. Add tests for known and unknown names, defaults, unresolved tiers, exact ids, multiple reviewers, and narrow rendering

- Role cards, phase rows, final rows, header review summaries, and the model menu now show the concrete model identity:
  `harness · human name`, with a readable id as fallback.
- `rolePills` and `lineupPills` are catalog-aware methods that reuse `styledRoleLabel`, so compact summaries cannot
  drift from role cards.
- `ModelChoice.Label` no longer carries the `(mid)` suffix; the model menu drops the tier tag but keeps provider,
  router, exact-id, price, and quality details.
- Harness defaults read `harness · default`, and unresolved saved tiers read `harness · model unavailable`.
- Updated the picker docs and the `models` command test, and added focused tests for known/unknown names, defaults,
  unresolved tiers, exact ids, multiple reviewers, and narrow truncation.

### Task 2: Docs: update the implement-session and orchestrated-run descriptions and examples so picker identities contain no tier or generic model badges

- `docs/concepts/implement-sessions.md` now says picker identities never print a tier alias or a generic `model` badge,
  alongside the concrete role, phase, final-row, and review-summary names.
- `docs/concepts/orchestrated-runs.md` states that role cards, phase and final rows, and the review summary show the
  concrete model identity rather than a tier alias or generic badge.
- The orchestrated-run example now describes the model editor accurately: configured favorites by concrete model name,
  discovered models, a harness-default row, and a custom model-id field.

### Phase 2: Make run-wide assignment the default

Tasks:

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

Phase totals: 4 checkpoints, 29m48s, $0.63, 36978206 input / 183039 output / 36331946 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, task-5, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add the run/phase/final assignment scope, an initially focused All phases worker-and-reviewer editor, and bulk agent updates that preserve cadence and replan inherited final agents. Test the common setup, optional per-phase edits, explicit final overrides, reviewer management, focus, and narrow layouts

- Added one `assignmentScope` state to `roleForm` for run, phase, and final editing. A multi-phase orchestrated start
  now opens on the **All phases** row with the Agents pane focused and the worker under the cursor; a one-phase run
  focuses the same controls without a redundant row. Single-session and boundary pickers keep their existing flow. Run
  scope uses a `runRoles` snapshot and, on a confirmed edit, copies the worker and reviewers to every phase while
  preserving each phase's cadence, clearing its profile marker, and replanning the inherited final gate.
- Scoped cadence and `A` to phase scope only. The final row keeps its independent editing behavior. Submitting builds
  the current roles from the roster entry for the phase about to run, so an unchanged run scope cannot replace a mixed
  resume lineup.
- Made the start-screen footer wrap at the terminal width so the longer run-scope hints stay readable in narrow layouts.
- Added tests for the common run setup, bulk worker/reviewer updates, inherited final replanning, per-phase edits,
  explicit final overrides, reviewer add/remove, duplicate validation, one-phase layout, focus order, and narrow
  rendering. Existing layouts and picker tests were updated to the new initial focus and tab order.

### Task 4: Preserve mixed by-effort and resumed lineups until a person confirms a run-wide edit, keep current-phase result roles and resume-plan metadata correct, and leave single-phase and boundary pickers unchanged. Cover style changes, discovery refresh, cancellation, unchanged submission, and validation with integration-level picker tests

- Run scope now detects when saved phases do not share one worker or reviewer list and marks the **All phases** row and
  role cards **mixed across phases**. It snapshots the first available phase for editing, warns before an edit, and an
  editor opened from a mixed card says the confirmation applies the run lineup to every phase.
- Constructing the form, moving between scopes, receiving discovery, canceling, and submitting unchanged leave the mixed
  roster alone. A style change deliberately rebuilds a fresh prefilled roster and run snapshot. A confirmed run-wide
  edit replaces workers and reviewers on every phase, preserves cadence, clears profile markers, and replans the new
  run's inherited final gate.
- A resumed run now replans an inherited final gate after a confirmed run-wide edit: the worker follows the last
  applicable phase and the reviewers follow the run. Explicit final workers or reviewer lists stay independent. The
  returned resume plan keeps its run id, current-phase roles, roster, final lineup, final verify, and teams.
- Added integration-level picker tests for mixed run display and preservation, mixed edits, editor cancellation,
  duplicate-reviewer validation, resume unchanged submission, resume final replanning, explicit final survival,
  current-phase roles when phase 2 is next, discovery refresh with an open editor, style changes, cancellation, and
  single-phase/boundary forms.

### Task 5: Docs: document run-wide agent selection as the default, individual phases and the final gate as exceptions, and the behavior of mixed saved rosters; update the implement reference and key hints that describe the old initial flow

- Documented run-wide agent selection as the default: a multi-phase orchestrated run opens on **All phases** with the
  agents pane focused and the worker under the cursor, the right pane reads **Run Assignment**, and `tab` moves from the
  agent controls to the phase list.
- Documented individual phases and the final gate as the exceptions: a phase edit changes only that phase and keeps `c`
  and `A`, while an explicit final worker or reviewer list stays independent of later run-wide edits. A one-phase run
  focuses the same controls without a redundant All phases row.
- Documented mixed by-effort and resumed rosters: the run row and cards read `mixed across phases`, opening, navigating,
  refreshing discovery, canceling, and starting unchanged leave the saved lineup alone, and a confirmed run-wide edit
  replaces every phase's agents, keeps cadence, clears profile markers, and replans an inherited final gate.
- Updated the implement reference, config reference, session and orchestrated-run concepts, and README key hints that
  still said `tab` moved between phases and `A` was the primary way to edit the run.

## Final gate

- Rounds used: 2; verify failures: 0
- Final verify: passed
- Open issues: none
