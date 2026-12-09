---
id: implement-sessions
title: Implement sessions
type: concept
summary: implement picks the next phase, builds a prompt, and starts one harness session.
tags: [implement, harness]
related: [change-lifecycle]
covers:
  - internal/implement
  - internal/harness
  - internal/discover
  - internal/pricing
  - internal/quality
  - internal/tui/catalog.go
  - internal/tui/model_display.go
  - internal/tui/picker.go
---

# Implement sessions

`good-vibes implement <slug>` starts one interactive session for the next phase of a designed change. The binary does
the setup; the harness does the work.

## Overview

```mermaid
flowchart LR
  C[Change and config] --> P[Pick the next phase]
  P --> S[Start screen]
  S --> H[Harness turn]
  H --> V[Verify gate]
  V --> T[Tick tasks and hand off]
```

## Before it starts

On a terminal, `implement` opens a start screen. It shows the change, its progress, and the lineup the run will use, and
lets a person change the preset, the worker and reviewers, the review cadence, and the team count, run-wide or per
phase. The same screen opens on a resume, with the run's saved plan, position, and stop reason. The binary computes the
plan once, so the screen and the run use the same lineup. Its keys and layout live in the
[`implement` reference](../reference/commands.md#good-vibes-implement), and
[orchestrated runs](orchestrated-runs.md#picking-agents) covers the lineup choices.

`--no-pick` skips the screen and uses the flags and config. `--print` writes the prompt or run plan and exits. A start
without a terminal skips the screen too, so scripts behave as before.

Before it writes the plan or opens the screen, `implement` compares the repo's managed copies with the binary. A stale
copy prints a `note: managed-older: ...` line on stderr that names the update. The note never blocks a start.

The screen opens at once. Harness and model discovery runs in the background and fills the lists when it lands. A failed
discovery keeps the configured tiers, and a harness that is configured but not installed is marked `(not installed)`.
See [harnesses and models](#harnesses-and-models).

## Picking the phase

The session always runs the first phase with an unfinished task. Tasks within a phase run in order. The binary refuses
to start when the change has no confirmed design, when the TODO breaks the grammar, when a proposal or design core
section is unfilled or the TODO still holds its starter phase, or when every task is done.

A real run marks the proposal `implementing` once pre-checks pass. `--print` changes nothing, so it is safe for reading
the context before committing to a session.

## Pre-checks

After the change and phase checks pass, the session runs every enabled `[implement.pre_checks.<name>]` command in name
order from the project root. Each check is a read-only readiness command with its own timeout and a remedy. A failure
stops the session before it resolves the harness or marks the proposal `implementing`. The remaining checks still run,
so one error lists every unready condition. `--print` never runs a check.

A check with `each_turn = true` has no effect in a session, because a session has no round loop and runs checks only at
start. The [configuration reference](../reference/config.md#pre-checks) covers the fields and merges.

## What the prompt carries

- The phase name and its tasks, with their checkbox state.
- The rules: tick tasks only after tests pass, stop at the phase end, write the handoff, and run `good-vibes check`.
- The whole proposal and the whole design, verbatim, so the agent has the problem, goals, approach, and risks without a
  second file lookup.
- The latest `phase-<n>.md` handoff, or a note that this is the first session.

The design already carries what the session needs from the living docs, so the prompt adds no doc reading. The session
edits only the docs a task names. A concept rewrite can be a task, but a mechanical reference belongs to a generator and
a local why belongs in a code comment. The rest of the doc tree waits for the run's docs pass, or for the close step's
one `good-vibes docs impact` pass.

## Harness adapters

`internal/harness` hides how a harness takes a prompt. Every adapter gets the same request: project directory, prompt,
mode, model, session id, permission level, system text, reasoning effort, and terminal streams. It blocks until the
session ends. This release ships `claude`, `opencode`, `agy`, and `generic`; an unknown `--harness` or `default_harness`
fails before anything starts.

The default flow uses **interactive** mode: the harness runs with the terminal attached. **Batch** mode runs one turn
and exits, which orchestrated runs need. Built-in batch streams are newline-delimited JSON. The adapter copies the
stream to the turn transcript, scans it for a session id, and decodes short activity notes for the live dashboard. Each
adapter maps the permission level to its harness's own flags, and passes effort the way its harness allows.

`generic` runs the argv template in `harness.generic.command`, with `{prompt}`, `{dir}`, `{model}`, `{effort}`,
`{session}`, `{permissions}`, and `{mode}`. It is the escape hatch for a harness good-vibes does not know, and its
output falls back to plain text.

Some harnesses cannot take every control in interactive mode. Interactive OpenCode has no model, agent, or effort flag,
so it runs on OpenCode's own default and warns. A read-only OpenCode role stops with an error; run it headless with
`implement.runner = "headless"`, or use Claude or Antigravity.

### Folder access

A session in a linked worktree can read the main tree, where the run record and change folder live, but cannot edit
there. The adapter derives the main tree from the worktree's `.git` file, so no request field carries the grant, and a
session in the main tree gets none. Each harness gets the grant in its own form; see the
[harness folder access ADR](../decisions/agents/harness-folder-access.md) for the mechanics.

## Harnesses and models

Discovery decides what the start screen offers. It checks `PATH` for each known harness and asks installed ones for
their models: `opencode models`, `agy models`, and a built-in list for Claude Code. `generic` has no list and falls back
to config. Results are cached for 24 hours; `good-vibes models --refresh` bypasses the cache.

The catalog puts `harness.<name>.tiers` first as pinned favorites, then discovered models, with duplicates and ignored
ids removed. `harness.<name>.ignore` hides model ids and `implement.ignore_harnesses` hides harnesses. Both only hide
choices, so a profile or flag that names one still resolves. The catalog is what the start plan and pair warnings read.

Prices come from models.dev, the catalog OpenCode uses, matched to the provider that serves the model and cached for 24
hours. A model with no published price shows `price unavailable`, never a guess. With `quality.api_key`, the picker also
shows Artificial Analysis scores. An ambiguous model name gets no score.

## What the binary owns

In the default session, the binary owns the status, the phase choice, and later closing the change. The session owns the
edits and ticks its own task boxes, because it alone knows when a task works. It writes the phase handoff at the end.

Orchestrated runs move checkbox ticking, verification, and commits into the binary. `--style orchestrated` replaces the
single session with a worker and reviewer loop in a worktree; see [orchestrated runs](orchestrated-runs.md).

## Limits

The default session is one session, one phase. It has no reviewers, no verify loop, no worktree, and no resume. A
stopped session leaves the change `implementing`; run `implement` again to start from the same phase. Orchestrated runs
provide the rest.
