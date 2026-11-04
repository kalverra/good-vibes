---
slug: resume-plan
status: designed
created: "2026-11-04"
accepted_by:
    - Adam
accepted_at: "2026-11-04T15:01:24Z"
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
