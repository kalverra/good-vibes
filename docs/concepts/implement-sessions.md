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
budget:
  max_lines: 255
  reason: The effort controls add picker, adapter, and role-label detail on top of the picker, catalog, and dashboard notes a person needs to read a lineup.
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

On a terminal, `implement` opens the Launchpad first: one column of up to 140 columns. Its header bar names the change
(`Implement  <slug>` or `Resume  <slug>`) and puts the phase count, task progress, the change's `c:<badge> r:<badge>`
ratings, and the round limit on the right. A resume adds a concise position and stop reason below the controls; a pair
adds its name, source, and reason, while its worker and reviewers appear on the control rows. When the gates have no
checks, a `⛔` line shows the remedy, and a `checks from` line names where the gate checks came from. See the
[`checks from` line](../reference/commands.md#good-vibes-implement) for what the source names.

Below the header, the Launchpad shows the run-wide controls once. `Preset` cycles the start styles, profiles, and
resolved pairs with `←/→` and notes where a profile came from. `Worker` and `Reviewers` name the run-wide lineup and
open the Model Picker with `w` and `r`; when the saved phases differ, the row adds an override count. `Cadence` cycles
`final gate only`, `every phase`, and `every task` with `c`, and names `custom` when the saved phases disagree. `Teams`
appears only when a phase in a parallel group is still ahead and changes with `t` or `+/-`. On a resume, a `Resume at`
line names the phase, task, and round (or the final gate's stage), and a `Progress` line adds spent, active time, and
task counts; the schedule shows each started phase's task count, duration, and spend in place of its ratings, while a
queued phase keeps its ratings. A fresh run shows no raw task excerpt. A change-cadence run defers review to the final
gate, so its reviewer row names the gate instead of reviewers that never run.

The Phase Customizer (`p`) replaces the Launchpad with a single aligned table: #, PHASE, RISK, BUILD, and REVIEW. A cell
that matches the run baseline reads `default`; a per-phase override is accented and marked `*`. A two-line note below
the table shows the selected row's task count, ratings, risk reason, and next task, or the final gate's reviewer source.
`↑/↓` select a row, `w` and `r` edit that row's worker and reviewer, `c` cycles its cadence, `x` resets it to the
baseline, `s` starts, and `esc` returns to the Launchpad. The `Final gate` row appears after a divider when the change
enables one.

The Model Picker edits one slot at a time. Its header names the target (a phase, the final gate, or the whole run), and
its lists align models in MODEL, PROVIDER, COST (in/out), IQ, and SPEED columns. `e` cycles the role's effort when the
harness forwards a separate level, and Antigravity clears it because its model slug encodes effort. A custom model field
accepts an exact id. Pricing, provider, IQ, and speed live only here. `tab` switches columns, `enter` chooses, `c` opens
the custom field, and `esc` goes back without writing.

`a` and `d` add and remove reviewers on the Launchpad. `enter` or `s` confirms and starts, and `esc` cancels; canceling
changes nothing. A boundary picker (`--pick-phases` before a phase or the final gate) uses the same `Worker` and
`Reviewers` rows without the preset or phase table. On a phase, `c` cycles its cadence; the final gate has none. `enter`
confirms the lineup and `esc` keeps the current one.

A run-wide edit replaces the worker and reviewers on every phase, keeps each phase's cadence, and replans an inherited
final gate. Selecting a phase or the final gate narrows the edit to that row. An edited or resumed roster whose phases
differ shows `mixed across phases`; run scope leaves it alone until a person confirms an edit. A one-phase run shows the
same worker and reviewer controls without a phase table. [Orchestrated runs](orchestrated-runs.md#picking-agents) covers
the full flow.

The Phase Customizer and Model Picker are always one column and keep the prose reading cap on wide terminals. The
Launchpad and boundary picker widen to 140 columns; narrow terminals use their full width, and below 80 columns the
Launchpad drops ratings and the pair reason before shortening model names. The Model Picker still shows Artificial
Analysis attribution where models and scores are chosen, so the Launchpad does not repeat it.

`--no-pick` skips the screen and uses the flags and config. `--print` writes the prompt or run plan and exits. A start
without a terminal also skips the screen, so scripts behave as before.

Before it writes the plan or opens the screen, `implement` compares the repo's managed copies with the binary. A stale
repo prints one `note: managed-older: ...` line per state on stderr and names the update that refreshes it, with
`--harness claude` for a copied harness skill. The note never blocks, so a repo can start before its copies are current.

The screen opens immediately. good-vibes probes `PATH` for known harnesses and asks each installed one for its models in
the background. When the results land, the harness and model lists fill in; an open agent editor rebuilds without
closing. A failed discovery keeps the configured tiers and shows a quiet "discovery unavailable" hint. A harness that is
configured but not installed is marked `(not installed)` instead of disappearing. See
[harnesses and models](#harnesses-and-models).

A resume opens the same screen with the run's plan, position, and stop reason. The binary computes the plan once, so the
screen and the run use the same worker, reviewers, team count, and final lineup. A saved worker with no harness falls
back to config, a roster entry for the current phase wins, and an older run with no saved final worker inherits the last
task phase's worker. A resumed run with a mixed roster opens in run scope with `mixed across phases`; the screen does
not unify it until an edit is confirmed, and the phase about to run keeps its own saved lineup. Changing an agent starts
fresh conversations for that role; keeping the lineup resumes the pending turn. `--no-pick`, `--print`, and resumes
without a terminal skip the screen and run the same plan.

## Picking the phase

The session always runs the first phase with an unfinished task. Tasks within a phase run in order. The binary refuses
to start when the change has no confirmed design, when the TODO breaks the grammar, when a proposal or design core
section is unfilled or the TODO still holds its starter phase, or when every task is done.

A real run marks the proposal `implementing` once pre-checks pass. `--print` writes the prompt and changes nothing, so
it is safe to read the context before committing to a session.

## Pre-checks

After the change and phase checks pass, the session runs every enabled `[implement.pre_checks.<name>]` command in name
order from the project root. Each check is a read-only readiness command with its own timeout and a remedy. A failure
stops the session before it resolves the harness or marks the proposal `implementing`; the remaining checks still run so
one error lists every unready condition with its output and remedy. `--print` never runs a check.

Checks merge by name across the user and project config, so a project can override or disable a user-wide check. A check
with `each_turn = true` has no effect in a session: a session has no round loop, so it runs only at start. The
[configuration reference](../reference/config.md#pre-checks) covers the fields and validation.

## What the prompt carries

- The phase name and its tasks, with their checkbox state.
- The rules: tick tasks only after tests pass, stop at the phase end, write the handoff, and run `good-vibes check`.
- The whole proposal, verbatim.
- The whole design, verbatim.
- The latest `phase-<n>.md` handoff, or a note that this is the first session.

The proposal and design are included so the agent gets the problem context, goals, technical approach, verification
criteria, and risks without a second file lookup.

## Docs

The design already carries what the session needs from the living docs, so the prompt adds no doc reading. The session
edits only the docs a task names. A concept rewrite can be a task, but a mechanical reference belongs to a generator and
a local why belongs in a code comment. The rest of the doc tree waits for the run's docs pass, or for the close step's
one `good-vibes docs impact` pass in a session.

## Harness adapters

`internal/harness` hides how a harness takes a prompt. An adapter receives the project directory, prompt, mode, model,
session id, permission level, run-constant system text, reasoning effort, and terminal streams, then blocks until the
session ends. Claude passes system text as --append-system-prompt with --exclude-dynamic-system-prompt-sections and
effort as --effort. OpenCode batch appends effort to --model as a variant and warns in interactive mode, the generic
template expands `{effort}`, and Antigravity encodes effort in its model slug. OpenCode, Antigravity, and generic
prepend it to a fresh session's first prompt. [Orchestrated runs](orchestrated-runs.md) owns the system-text rules.

The default `implement` flow uses interactive mode: Claude Code runs `claude <prompt>` and the terminal stays attached.
Batch mode runs one turn and exits, which is what orchestrated runs need. `claude -p` is print mode; the default flow
does not use it.

This release ships four adapters:

| Name | Interactive | Batch |
|---|---|---|
| `claude` | `claude <prompt>` | `claude -p --output-format stream-json --verbose <prompt>` |
| `opencode` | `opencode --prompt <prompt>` | `opencode run --format json <prompt>` |
| `agy` | `agy --prompt-interactive=<prompt>` | `agy --output-format stream-json -p=<prompt>` |
| `generic` | the configured argv template | the same template |

`--harness` and `default_harness` choose the adapter; an unknown name fails before anything starts. Tiers resolve
through the config, and permissions map to each harness's own flags: Claude and Antigravity have a read-only mode, and
OpenCode needs a configured read-only agent. The built-in batch streams are newline-delimited JSON. The full stream is
copied to the caller's streams and the turn transcript, scanned for a session id, and decoded into short activity notes
for the live dashboard. A harness with no JSON contract, such as `generic`, still works: its lines fall back to plain
text.

OpenCode v2's full-screen command has no model or agent flag, so an interactive OpenCode session cannot take the role's
model or a read-only agent. The adapter skips the model and warns that the session will use OpenCode's own configured
default. A read-only role stops with a clear error, because an interactive session has no way to select an agent without
write tools; run that role headless with `implement.runner = "headless"`, which uses `opencode run`, or give it Claude
or Antigravity. Batch mode passes both flags as before.

The generic adapter runs `harness.generic.command`, an argv template with `{prompt}`, `{dir}`, `{model}`, `{effort}`,
`{session}`, `{permissions}`, and `{mode}`. It is the escape hatch for a harness good-vibes does not know.

### Folder access

A session whose directory is a linked worktree can read the main tree, where the run record and change folder live, and
still cannot edit there. The adapter derives the main tree from the request's directory by reading the worktree's `.git`
file, so both launch paths get the grant and no request field carries it. The main path and its symlink-resolved form
are both named, because macOS hides `/tmp` and `/var` behind `/private`. A session in the main tree gets no grant and
builds the same argv as before.

| Name | Form |
|---|---|
| `claude` | `claude --settings` with `permissions.allow: ["Read(//<main>/**)"]` |
| `opencode` | `opencode --standalone` with the rules in `OPENCODE_CONFIG_CONTENT` |
| `agy` | `agy --settings` with `permissions.allow: ["read_file(<main>)"]` beside `trustedWorkspaces` |
| `generic` | the same configured template; no grant |

Claude's `Read` rule covers Read, Grep, and Glob. The adapter does not use the add-dir flag, which would also allow
edits under the edit permission level.

OpenCode has no folder flag, so the grant travels in `OPENCODE_CONFIG_CONTENT`: an `external_directory` allow for each
main path, an `edit` deny for the main tree, then an `edit` allow for the worktree. Order matters because OpenCode takes
the last matching rule, and the worktree sits inside the main tree. The session also adds `opencode --standalone`,
because config is resolved on the server and the shared background service never sees the client's environment. That
costs a private server start per session; the turn's usage still lands where `opencode_ledger` looks.

## Harnesses and models

Discovery decides what the picker offers. It checks `PATH` for each known harness binary and asks the installed ones for
their models: `opencode models` for OpenCode, `agy models` for Antigravity, and a built-in list for Claude Code. The
generic harness has no list and falls back to the config. Results are cached for 24 hours at
`<user-cache-dir>/good-vibes/models.json`, so later screens open instantly. `good-vibes models --refresh` bypasses the
cache.

The catalog puts `harness.<name>.tiers` first as pinned favorites, then discovered models, with duplicates and ignored
ids removed. `harness.<name>.ignore` hides model ids and `implement.ignore_harnesses` hides harnesses. Both only hide
choices, so a profile or flag that names one still resolves. Tiers map to the worker and reviewer roles the same way. A
configured tier stays a pinned favorite, but its alias is not printed: the menu shows the concrete model the tier names.
The catalog is the machine the start plan and pair warnings read, reporting which harnesses were probed, each role's
exact model, and the ranked candidates.

OpenCode ids carry their provider first, such as `fireworks-ai/accounts/fireworks/models/glm-5p3`. The Model Picker puts
the provider in its `PROVIDER` column (a colored source tag in the narrow fallback), a human model name from the
provider's pricing entry (falling back to the quality source) in `MODEL`, and a `[router]` tag for router endpoints; the
exact id stays visible under the list. The Launchpad, Phase Customizer, and dashboard COMPONENTS rows use the same
concrete model name without the provider tag; a role's effort follows as `· <effort>`, and an unknown name falls back to
a readable id. No row prints a tier alias or a generic `model` badge. A harness default reads `Harness · default`, or
names its effort when set, and a saved tier that no longer resolves reads `Harness · model unavailable`. Harnesses and
model families keep their brand colors in the model names, such as Anthropic's terracotta for Claude and Google blue for
Gemini and Antigravity, and providers without a brand color get a stable palette color. Long lists scroll with the arrow
keys, page keys move a page, and an N more note marks hidden rows.

Prices come from models.dev, the catalog OpenCode uses. The picker matches the provider that serves the model and shows
the input and output price per million tokens, including that provider's `priority`, `fast`, or `flex` tier when the id
names one. The selected model shows cache and tier details. Prices are cached for 24 hours at
`<user-cache-dir>/good-vibes/pricing.json`; a model with no published price shows `price unavailable` instead of a
guessed number.

With `quality.api_key`, the picker also shows Artificial Analysis data: the Intelligence Index (`IQ`), median output
speed, time to first token, and the six capability indexes including Engineering. Cost, speed, and `IQ` sit in fixed
columns after the model name, so rows line up even when one model has no score. The selected model shows the full line
and credits Artificial Analysis with a link. Matching is conservative: provider paths and `p` version separators are
normalized, but an ambiguous name gets no score instead of a guess. The score data is cached for 24 hours at
`<user-cache-dir>/good-vibes/quality.json`. Artificial Analysis prices are model-level list prices and only appear as
context when models.dev has no provider price. The Intelligence and Engineering indexes are not programming scores; the
coding-specific benchmark is not in the free API.

## Orchestrated runs

`good-vibes implement <slug> --style orchestrated` replaces the single session with a worker and reviewer loop in a
worktree. `--profile <name>` starts with a saved set of run settings instead of the plain defaults. The binary then owns
verification, checkbox ticking, checkpoints, and resume. On a terminal, the Launchpad chooses a single session, the
current config, a profile, or a resolved pair, which applies the pair's worker and reviewers to every phase and keeps
each phase's review cadence from its risk rating; choosing a run lists every phase in the Phase Customizer and starts
with the run-wide worker and reviewers, which apply to every phase until you override one. The roster is saved with the
run, so phase boundaries follow it without a prompt. `--pick-phases` asks at each boundary instead. See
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
