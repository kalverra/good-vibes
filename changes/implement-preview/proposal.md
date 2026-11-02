---
slug: implement-preview
status: designed
created: "2026-11-02"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-11-02T18:25:06Z"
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
