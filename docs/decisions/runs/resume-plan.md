---
id: adr-resume-plan
title: Compute one resume plan for the preview and the run
type: decision
summary: The orchestrator exports one resume plan built from the saved run, the config, and the person's overrides.
area: runs
closed: "2026-11-05"
---

# Compute one resume plan for the preview and the run

## Context

When a person resumes a run, `good-vibes implement` shows a preview of the roles, team count, and final gate lineup.
After the person confirms, the orchestrator works out the same three things again with its own code, and the two can
disagree:

- **Roles.** The preview and the orchestrator each rebuild the saved roles. Only the orchestrator ignores a saved worker
  with no harness.
- **Final gate lineup.** For an older run, the preview bases the final lineup on the run's saved roles. The orchestrator
  bases it on the last phase's lineup. The preview can show one final worker while the run uses another.
- **Team count.** The order of precedence (flag, then saved value, then config) is written in the CLI and again in the
  orchestrator's run settings.

The role editor in the TUI form rebuilds the plan from these pieces too. Its tests can only check rendered text.

## Goals and non-goals

**Goals:**

- One function works out what a resume will run: roles, team count, and final gate lineup.
- The preview, the TUI role editor, and the orchestrator all use it, so the preview always matches the run.
- The plan rules get direct table tests.

**Success looks like:** for any saved run, config, and flags, the preview and the started run use the same worker,
reviewers, team count, and final lineup. A table test covers each precedence case.

**Non-goals:**

- Changing the precedence rules, apart from making both paths agree.
- Redesigning the TUI form's look or keys.
- Changing how a brand-new run (not a resume) picks its roles.

## Decision

The orchestrator exports one resume plan built from the saved run, the config, and the person's overrides. The plan is a
plain value. The CLI preview shows it, the TUI role editor edits it, and the run starts from the edited plan instead of
working it out again.

The orchestrator owns the plan because it owns the saved run and is the final word on what runs. Keeping the logic in
the CLI and passing the result down would leave the orchestrator's own resume code in place for callers that skip the
CLI. Both paths need the same rules, so the rules belong next to the run record.

## Consequences

- A resume preview and the run it starts are now the same value. The screen, `--print --resume`, `--no-pick`, and the
  orchestrator cannot disagree about the worker, reviewers, roster, final lineup, or team count.
- The resume form no longer rewrites a saved lineup just because the catalog changed. A saved harness that discovery
  does not list stays the row's default and can still be changed by hand.
- Callers that skip the CLI have one entry point: `LoadResumePlan` then `Start` with the plan. `Start` rejects a plan
  mixed with new-run roles, roster, final lineup, or team count, so a caller cannot pass values it would ignore.
- A resume now always saves its team count. An old run with no saved count stops reading config after its first resume.
- Planning still happens before the run lock. A stale plan can overwrite newer roster edits, the same race today's
  `Options.Roster` has.

## Alternatives considered

- **Keep the rules in the CLI and pass the answer down.** Rejected because a library caller that skipped the CLI would
  keep the old orchestrator resume code, which is the disagreement this change removes.
- **Let `Start` recompute and compare with the plan.** Rejected because two computations remain and every field needs a
  comparison policy. Running the plan as given is simpler.
- **Keep `Options.Resume` and `RunID` and build a plan when `Plan` is nil.** Rejected because it keeps two resume entry
  points. `LoadResumePlan` is one call for any caller.
- **Split `roleForm` into a plan model and a view.** Worth doing, but it is a form redesign the proposal rules out.
  Seeding from and returning the plan gives the tests a value to check without moving the rendering code.

## Implementation notes

- `Options.Plan` and the plan pass-through through `tui.Selection` landed in the first phase rather than the second. The
  new start path could not stay green while both `Resume`/`RunID` and the plan existed.
- `applyRunRoles` branches on `Plan`, not a separate resume flag. A non-nil plan is the only resume signal.
- `status` shows the final gate through `PlanResume` with a nil TODO. It is the closest match to the deleted CLI helper
  without reading the worktree again.
- The form still returns `Roles`, `Roster`, `Final`, and `Teams` for new runs; resume callers read only `Plan`.
- A saved agent whose harness is no longer installed stays in the form as the default. The run then fails on its first
  turn with the harness error, which the person can avoid by picking another agent before starting.
- An older run with no saved final worker inherits the last task phase's worker, not the phase where it stopped. The
  preview shows that worker because it is the one the gate runs.

## Follow-ups

- Split `roleForm` into a plan model and a view now that resumes carry a plan value. The form's duplicate new-run fields
  and the skipped normalization on resume would fold into that model.
- Add a plan source to `good-vibes status --json` if the panel needs the resume preview's final lineup without running
  the CLI preview.
