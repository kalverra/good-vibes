---
id: adr-phase-roster
title: Set every phase's agents before a run starts
type: decision
summary: Turn the start screen's single lineup into a phase roster.
area: orchestration
closed: "2026-11-03"
---

# Set every phase's agents before a run starts

## Context

An orchestrated run asks for agents twice: once on the start screen, which sets the lineup for the next phase, and again
at every phase boundary. The boundary picker blocks the run until a person answers it. That is useful when someone is
watching, but it defeats the point of a walk-away run: leave the desk after phase one and the run stops at the phase-two
boundary with a picker on screen.

The only way to avoid the stop today is `--no-pick`, which keeps one lineup for every phase. A person who wants a cheap
worker for mechanical phases and a stronger reviewer for risky phases must stay nearby and answer each boundary. There
is also no screen that shows what every phase will use before the run starts, so the first time a person sees a phase's
lineup is when the run reaches it.

## Goals and non-goals

Let a person see and edit every phase's worker and reviewers on the start screen, before any task runs. Each phase
starts from the mode's lineup and may override it. Confirming the roster makes the whole run unattended: phase
boundaries use the saved lineup and never wait for a person. A resume keeps the saved roster, and `--print` shows it.

Success looks like: start a four-phase run, leave, and come back to a finished or stopped-for-a-real-reason run rather
than a run waiting on an agent picker.

Non-goals:

- Per-task agents. A phase is the smallest unit; splitting a phase that needs two lineups is the escape hatch.
- Choosing models automatically from task difficulty, cost, or past results.
- Changing the worker and reviewer loop, verification, checkpoints, handoffs, or round limits.
- Changing the single interactive session, which still runs one phase with one harness.
- Managing modes or config from the roster screen.
- Guessing a lineup for a phase the design adds after the run starts.

## Decision

Turn the start screen's single lineup into a phase roster. It lists the phases the run will cover, in order, with the
agents each one will use. Every phase starts with the mode's lineup, inherited from the phase above it, and a person can
edit any phase or apply one lineup to all of them. The roster is saved with the run when the start screen is confirmed.

The runner then reads the roster at each phase boundary instead of opening a picker. An old run or a phase with no entry
keeps the current lineup, so existing runs still resume and a phase added mid-run has a sane default. The per-phase
picker stays available as an explicit choice for someone who wants to stay interactive, but it is off by default once a
roster is saved.

This beats the alternatives. Keeping one lineup for all phases is simpler, but it is exactly the limitation the user
wants gone. Editing a config mode per phase is slow, has no knowledge of the design's phases, and writes project config
for one run. Prompting at each boundary is fine while someone watches, but it is the reason a run cannot be left alone
today. A pre-run roster pays that cost once, up front, and makes the rest of the run deterministic.

## Consequences

A person can now set every phase's worker and reviewers before an orchestrated run starts, then leave it alone. The
start screen lists the phases in order, edits one phase at a time, and has a shortcut to copy one lineup to all of them.
The roster is saved with the run, so phase boundaries do not stop for a picker. `--print` and `status` show the same
plan before and after the run starts.

A resume keeps the saved roster, and an edited lineup on resume still starts fresh conversations for the roles that
changed. A run started before rosters existed keeps its old boundary picker. A phase the design adds mid-run has no
entry and silently keeps the current lineup.

The cost is more state and a taller start screen. The roster is a second source of truth beside `Run.Roles`, so every
place that changes the current lineup writes both. The form windows the phase list to six rows, but a long TODO still
needs `tab` to inspect every phase. Editing a roster for a non-interactive or scripted start still has no CLI surface.

## Alternatives considered

- **One lineup for every phase.** Simplest, and it was already available with `--no-pick`, but it is the limitation the
  change removes: a mechanical phase and a risky phase often want different reviewers.
- **A config mode per phase.** Slow to edit, has no knowledge of the design's phase list, and writes project config for
  one run.
- **Keep the boundary picker and wait.** Fine while someone watches, but it is exactly why a run could not be left
  alone.
- **A separate roster command or file.** More surface to learn, and it separates the phase list from the start screen
  that already knows the design.
- **Ask at every boundary but prefill a roster.** This is now available as `--pick-phases`; making it the default would
  not fix the walk-away problem.

## Implementation notes

- A roster entry is the plan. When a picker is supplied, it starts from the plan and writes any change back to that
  phase's entry. The CLI supplies a picker only with `--pick-phases`, or for a run with no saved roster.
- The mode still owns `max_rounds`. The roster changes agents only.
- The start screen builds a roster only for an orchestrated new run with more than one phase, or for a resume that
  already has one. A single session and a one-phase run stay on the old path.
- `printRunPlan` and `status` print the whole saved roster, including phases a resume has already passed. That is the
  plan, not just the remaining work.
- The `--print` roster for a new run uses the mode's lineup for every upcoming phase. `--print` cannot take per-phase
  edits because it never opens the start screen.

## Follow-ups

- Add a non-interactive way to set a roster, such as a `--roster` flag or a config file, so scripts and remote starts
  can use different agents per phase.
- Show the next phase's roster entry in the live dashboard, not only the current agents and a footer hint.
- Consider per-task agent overrides for a phase that genuinely needs two lineups. It is out of scope for this change.
