---
id: adr-implement-preview
title: Preview the plan and agents before implement starts
type: decision
summary: Always show a preview and selection screen before an implementation session starts, on a terminal.
area: orchestration
closed: "2026-11-02"
---

# Preview the plan and agents before implement starts

## Context

`good-vibes implement <slug>` runs whichever phase is next with whichever harness is configured. The first thing a
person sees is the harness taking over the terminal. They get no chance to read the phase, its tasks, or the latest
handoff before an agent starts editing files.

The orchestrated path has a picker, but only when a mode is set and no agent flags are passed. The default path has no
picker at all. So the same command behaves in two very different ways, and the fast path is the one with the least
visibility. A person cannot confirm what `implement` is about to do, or change who does it, without already knowing the
flags.

## Goals and non-goals

Always show a preview and selection screen before an implementation session starts on an interactive terminal.
Non-goals: replacing scripted flags or building an external GUI.

## Decision

Always show a preview and selection screen before an implementation session starts, on a terminal. It shows the plan for
the next phase, including the tasks and the latest handoff, and lets a person choose how to run it: one interactive
session, or an orchestrated mode with a worker and reviewers. The agents and harnesses are listed with dropdowns to
change them. A person can confirm, cancel, or adjust before any agent starts. `--print` and `--no-pick` keep their
current jobs for scripts and deliberate skips.

The screen applies to both the single-session path and the orchestrated path, so `implement` feels the same whichever
way it runs.

## Consequences

Both start paths now pause on the same screen. Before an agent touches the tree, a person sees the phase, its tasks, the
latest handoff, and the lineup, and can change the style, harness, tier, or model. A resume shows why the run stopped
and where it was before it restarts. `--print`, `--no-pick`, and non-terminal runs keep the old paths, so scripts and
the E2E test are unaffected.

Easier: one place to confirm or change a start, no flag knowledge needed to pick a harness, and a resume that explains
itself. The single-session path gains the model choice the orchestrated picker already had.

Harder: every interactive start now pauses, and the change is inspected twice, once for the screen and once at start. A
long phase is windowed around the next task, so not every task is on screen. A new start resolves every configured mode,
so one broken custom mode blocks the screen. Editing the lineup on resume starts that role fresh and drops its pending
turn.

Revisit: whether the screen should scroll the whole plan instead of windowing, and whether modes should resolve lazily
so an unrelated broken mode cannot block a start.

## Alternatives considered

- **Print the plan and start, with no screen.** Rejected: it shows the plan but cannot change who runs it, which is half
  the problem.
- **Keep the picker on the orchestrated path only.** Rejected: it leaves the fast path blind and keeps the two paths
  behaving differently, which is the friction this change removes.
- **Add a separate `preview` command or a `--preview` flag.** Rejected: the default should be safe, and a flag only
  helps people who already know to pass it.
- **Rebuild the per-phase picker as a plan screen.** Rejected: it runs at every phase boundary inside the dashboard,
  where there is no start to confirm. Passing no brief keeps it exactly as it was.
- **Compare whole `Roles` on resume.** Rejected: a config-only round-budget change would look like a lineup change and
  discard a pending turn. Comparing worker and reviewers keeps the conversation unless the agents actually changed.
- **Read only the main tree on resume.** Rejected: a run's work lives in its worktree. The preview uses the worktree and
  falls back to the main tree only when the worktree's change folder is gone.

## Implementation notes

- The design named `run_test.go` for the display test, but that file is an external test package. The `newDisplay` test
  lives in `internal/orchestrate/display_test.go` instead.
- Tasks render as `[ ]` and `[x]` boxes, and the hint line is joined compactly. A live check at 80 columns showed the
  original hint line clipped.
- A phase with more than twelve tasks shows a window around the next task with earlier/more notes, and a long handoff is
  cut. `--print` remains the full plan.
- The single-session style carries `MaxRounds: 1` to satisfy role validation. The screen does not show it and the single
  path ignores it.
- `--worker`, `--reviewer`, `--no-reviewers`, or `--ui` remove the single option, so the screen cannot offer a choice
  those flags contradict.
- `defaultSelection` resolves only the chosen style for `--no-pick` and non-terminal starts. Resolving every mode would
  let a broken custom mode block a single-session start.
- `--harness` applies on resume only when the run has no saved roles. A saved lineup wins, and the screen is where it
  changes.
- On resume, an unchanged lineup keeps the saved round budget and pending conversations; a changed lineup adopts the
  mode's budget and clears that role's session.
- A stale brief cannot start stale work: `Prepare` or `Start` validates again and fails with the existing error.
- The E2E Go test runs without a TTY, so it exercises the non-terminal path and never the screen. The screen needs a
  manual check with `mise run test:implement`, and the resume screen needs a stopped run.

## Follow-ups

- Add an end-to-end check that drives the start screen on a pseudo-terminal, so the interactive path has the same
  coverage as the scripted one.
- Let the screen scroll the whole plan and handoff instead of windowing them.
- Resolve modes lazily, so a broken custom mode blocks only a start that selects it.
- Offer a one-key way to open the full plan from the screen, not just through `--print`.
