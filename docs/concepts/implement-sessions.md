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

`good-vibes implement <slug>` starts one interactive session for the next phase of a designed change. The binary does
the setup; the harness does the work.

## Picking the phase

The session always runs the first phase with an unfinished task. Tasks within a phase run in order. The binary refuses
to start when the change has no confirmed design, when the TODO breaks the grammar, or when every task is done.

A real run marks the proposal `implementing`. `--print` writes the prompt and changes nothing, so it is safe to read the
context before committing to a session.

## What the prompt carries

- The phase name and its tasks, with their checkbox state.
- The rules: tick tasks only after tests pass, stop at the phase end, write the handoff, and run `good-vibes check`.
- The whole design, verbatim.
- The latest `phase-<n>.md` handoff, or a note that this is the first session.

The whole design is included because the flow keeps it to one page. The agent gets the approach and the risks without a
second file lookup.

## Harness adapters

`internal/harness` hides how a harness takes a prompt. An adapter receives the project directory, the prompt, the mode,
a model, a session id, the permission level, and the terminal streams. It blocks until the session ends.

The default `implement` flow uses interactive mode: Claude Code runs `claude <prompt>` and the terminal stays attached.
Batch mode runs one turn and exits, which is what orchestrated runs need. `claude -p` is print mode; the default flow
does not use it.

This release ships four adapters:

| Name | Interactive | Batch |
|---|---|---|
| `claude` | `claude <prompt>` | `claude -p --output-format json <prompt>` |
| `opencode` | `opencode --prompt <prompt>` | `opencode run --format json <prompt>` |
| `agy` | `agy --prompt-interactive <prompt>` | `agy -p --output-format json <prompt>` |
| `generic` | the configured argv template | the same template |

`--harness` and `default_harness` choose the adapter; an unknown name fails before anything starts. Models come from the
config tiers, and permissions map to each harness's own flags: Claude and Antigravity have a read-only mode, and
OpenCode needs a configured read-only agent. Batch output is copied to the caller's streams and scanned for a session
id, so the next call can resume the conversation.

The generic adapter runs `harness.generic.command`, an argv template with `{prompt}`, `{dir}`, `{model}`, `{session}`,
`{permissions}`, and `{mode}`. It is the escape hatch for a harness good-vibes does not know.

## Orchestrated runs

`good-vibes implement <slug> --mode <name>` replaces the single session with a worker and reviewer loop in a worktree.
The binary then owns verification, checkbox ticking, checkpoints, and resume. See
[orchestrated runs](orchestrated-runs.md).

## What the binary owns

In the default session, the binary owns the status, the phase choice, and later closing the change. The session owns the
edits and ticks its own task boxes, because it is the only thing that knows when a task works. It writes the phase
handoff at the end.

Orchestrated runs move checkbox ticking, verification, and commits into the binary. The default session is provisional
and deliberately smaller than that loop.

## Limits

The default session is one session, one phase. It has no reviewers, no verify loop, no worktree, and no resume. A
stopped session leaves the change `implementing`; run `implement` again to start from the same phase. Orchestrated runs
provide the rest.
