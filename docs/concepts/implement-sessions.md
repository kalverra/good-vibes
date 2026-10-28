---
id: implement-sessions
title: Implement sessions
type: concept
summary: implement picks the next phase, builds a prompt, and starts one harness session.
tags: [implement, harness]
related: [change-lifecycle]
sources: ["internal/implement/*.go", "internal/harness/*.go", "internal/cli/implement.go"]
last_verified: 2026-10-28
---
# Implement sessions

`good-vibes implement <slug>` starts one interactive session for the next phase of a designed change.
The binary does the setup; the harness does the work.

## Picking the phase

The session always runs the first phase with an unfinished task. Tasks within a phase run in order.
The binary refuses to start when the change has no confirmed design, when the TODO breaks the grammar,
or when every task is done.

A real run marks the proposal `implementing`. `--print` writes the prompt and changes nothing, so it is
safe to read the context before committing to a session.

## What the prompt carries

- The phase name and its tasks, with their checkbox state.
- The rules: tick tasks only after tests pass, stop at the phase end, write the handoff, and run
  `good-vibes check`.
- The whole design, verbatim.
- The latest `phase-<n>.md` handoff, or a note that this is the first session.

The whole design is included because the flow keeps it to one page. The agent gets the approach and the
risks without a second file lookup.

## Harness adapters

`internal/harness` hides how a harness takes a prompt. An adapter receives the project directory, the
prompt, and the terminal streams, and blocks until the session ends. The Claude Code adapter runs
`claude <prompt>`, which opens an interactive session. `claude -p` is print mode and exits, so it is not
used here.

This release ships the Claude Code adapter only. `--harness` and `default_harness` choose it; an unknown
name fails before anything starts. More adapters arrive with orchestrated runs.

## What the binary owns

The binary owns the status, the phase choice, and later the archive. The session owns the edits and ticks
its own task boxes, because it is the only thing that knows when a task works. It writes the phase
handoff at the end.

Orchestrated runs will move checkbox ticking, verification, and commits into the binary. This default
session is provisional and deliberately smaller than that loop.

## Limits

One session, one phase. There are no reviewers, no verify loop, no worktree, and no resume. A stopped
session leaves the change `implementing`; run `implement` again to start from the same phase.
