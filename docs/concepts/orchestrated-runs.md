---
id: orchestrated-runs
title: Orchestrated runs
type: concept
summary: A run drives a change's tasks through worker, verify, review, and a final gate in its own worktree, while the binary owns state, checkpoints, and resume.
tags: [implement, profiles, reviewers, checkpoints, worktree, dashboard, parallel, final-gate, herdr, telemetry]
related: [implement-sessions, change-lifecycle, living-docs, run-state, config, commands, herdr]
covers:
  - internal/gate
  - internal/gitx
  - internal/publish
  - internal/ship
---

# Orchestrated runs

`good-vibes implement <slug> --style orchestrated` runs a change without a person watching every step. One worker does
the tasks. Reviewers check the work by cadence. The binary runs verify, ticks boxes, saves checkpoints, and keeps enough
state to resume. Phases in a parallel group run in lane worktrees and land in design order. The
[configuration reference](../reference/config.md#orchestrated-runs) owns the settings, and the
[run state reference](../reference/run-state.md) owns the saved record.

## Overview

```mermaid
flowchart LR
  W[Worker implements a task] --> V[Verify gate]
  V -->|fails| W
  V -->|passes| R[Review by cadence]
  R -->|changes| W
  R -->|approves| K[Tick the box and checkpoint]
  K -->|next task| W
  K --> F[Final gate]
  F -->|issues| W
  F --> C[Close-out and summary]
```

## Picking agents

On a terminal, `implement` opens a start screen with the run style, each phase's review cadence, and the lineup. A
**pair** names a worker and its reviewers for the whole run. A profile is a named set of run settings. A role is a
harness, a harness tier, or an exact model, with an optional `#<effort>` suffix such as `claude:top#high`. Flags set the
same choices without the screen. The [configuration reference](../reference/config.md#orchestrated-runs) owns the
screen, pair ranking, and keys. A run saves its roster and final lineup as the resume plan, so a resume uses them even
after config changes.

## Readiness checks

Before a start or resume claims the run, the binary runs every enabled pre-check and the built-in checks the ship recipe
needs, such as a signing key or a base branch. A failure stops before any worker turn and changes no saved run. A new
run is also refused when neither gate has a check, unless `implement.require_checks = false`.

A check opted into `each_turn` runs again before every worker turn. If it fails, the lane holds in place and re-checks
on a poll until it passes or the wait deadline passes (see [Stopping and observing](#stopping-and-observing)). The
[configuration reference](../reference/config.md#pre-checks) owns the fields and the built-in checks with their
remedies.

## The loop

A run works one task at a time:

1. Re-read `design.md` and match the current task by text. A changed task stops the run.
2. Run the per-turn pre-checks, then start the worker turn. Its prompt carries the design, the TODO, the current task,
   the working set, earlier notes, and the checks.
3. Check the task note. A missing or empty note gets one note-fix turn outside the budgets.
4. Untick boxes the worker ticked and move back any branch it committed to.
5. Run the verify gate: fixing checks first, then every reading check a changed file selects. The gate reports every
   failure.
6. Review by the phase's cadence, or approve the task when the cadence reviews later.
7. Tick the box and write a checkpoint.

A `Docs: none (reason)` task needs no edits, so the binary approves it with a tick and a checkpoint.

Tasks, phase reviews, integration rounds, and the final gate share one round loop. A verify failure spends an attempt
and a failure against the gate's limit. A review issue spends a round.
[The verify gate](../reference/config.md#verify-gate) owns check fields, reuse, and budgets. It also owns the run
environment.

### The run environment

Every check runs with one environment per lane: the binary's `PATH`, temp variables pointed at a folder beside the
worktree, a git ceiling at that folder, and any `[implement.verify] env` pins. A resumed run keeps the profile it saved.

### Review cadence

`change` (the default) reviews the whole change once, after the last phase. `phase` reviews the integrated phase diff
after its tasks are approved. `task` reviews after every task. Phase and task reviews skip the reviewer when the diff
holds only tests and docs, and the final review still covers the phase.

A new run's suggested cadence comes from its ratings: the risk sets a base, and high complexity raises it. A person's
edit, a risk entry, or an explicit `implement.review_cadence` outranks the suggestion. A resume keeps the saved cadence.

### Follow-ups

A rejected review saves the tree it judged, its findings, and its verdict files on the lane. The next round, even in a
fresh reviewer session after `--resume`, gets those plus a packet from the saved tree to the current one. It confirms
each finding against the fix and raises new issues in untouched code only for `Correctness`.

Findings block until `implement.blocking_after` rounds have passed (default `2`). After that, only categories in
`implement.late_blocking` (default `Correctness` and `Docs`) keep the review open. The rest become follow-ups on the
lane, and a round with nothing blocking approves. A finding with no readable `[Category]` always blocks. The saved round
count survives a resume, so a late finding stays late. The final gate applies the same rule with its own `final.*` keys.
The close-out and run summary list every follow-up. Integration reviews keep no history, so each round starts fresh.

### Worker sessions and prompt context

A worker conversation lives for one task, and its fix rounds continue it. The next task starts fresh, so tool output
does not pile up. The first turn carries the design without its TODO, earlier handoffs, earlier notes, and the working
set. Later turns point at `design.md` instead.

Prompts put stable text first and per-task text last, so tasks in one change share a byte prefix and the harness can
cache it. A worker that did a configured check's job by hand is told the cost and the `good-vibes verify` form to use.

## Reviewer prompts

Reviewers get the design, a diff packet, and a one-line verify summary. Every reviewer applies the built-in
**review standards**, so a fresh install needs no config. `implement.review_context` replaces or extends them, and
lenses follow. The repo's `REVIEW.md` files refine them: the root file joins the stable block, and a nested file applies
to its folder. Both are read from the run base, so a worker cannot change the rules it is reviewed against.
`good-vibes standards` shows the stack.

A final reviewer and the docs pass keep run-constant rules in **system text**, byte-identical each round so the
harness's cached prefix survives. Prompts carry no reviewer number, so parallel reviewers share a prefix. A reviewer's
conversation continues only while its adapter holds the saved session; a lost token sends the full prompt again.
[Reviewer standards and prompts](../reference/config.md#reviewer-standards-and-prompts) owns the template fields,
`rules.md`, and overrides.

## Review verdicts

Every reviewer writes the same compact file: YAML front matter with `verdict: approve` or `verdict: changes`, then
`## Intent`, `## Good`, and, when something must change, `## Bad`. Every bullet under `## Bad` is mandatory, with no
optional tier. A `changes` verdict with no issues gets a placeholder issue, so the work still goes back. A final review
that holds an impact list also writes `## Docs checked`. The
[configuration reference](../reference/config.md#reviewer-standards-and-prompts) owns the format.

## Parallel groups

`Parallel: <name>` on adjacent phases marks a group. `implement.teams` says how many run at once; the default `1` runs
them in order. Above one, each phase gets a lane with its own worktree and branch, cut from a snapshot taken when the
group starts, so lanes never see each other's edits. The
[change files reference](../reference/change-files.md#parallel-groups) owns the grammar.

A hosted turn blocked in its pane holds inside its lane, so siblings keep running while one lane waits on a person. A
sibling that stops the run ends the hold as a halt.

### Landing

After every lane finishes, the run lands them in design order in the run worktree. Each landing three-way merges the
lane, re-ticks the phase, writes one phase checkpoint, and removes the lane. A conflict only in generated files is
regenerated without a worker turn.

### Integration rounds

A merge conflict or a failed combined verify starts an integration round owned by the group's last phase. Its worker
fixes the combination, verify runs, and reviewers check the diff since the last landed checkpoint. An approved round
writes an `integrate-<group>` checkpoint. A resume continues the round without restarting the group.

## Worktree and main tree

A run creates or reuses a worktree at `.good-vibes/worktrees/<slug>` on `<change.branch_prefix><slug>` and copies the
change folder into it. While the run is unfinished the worktree is the truth: `status` reads it, and `design`, `done`,
and plain `implement` refuse main-tree edits. After the run, `good-vibes commit <slug> --merge` or `--checkout` lands
the branch. The [command reference](../reference/commands.md#good-vibes-commit) owns the commands and flags.

## Handoffs and commits

At a phase end the binary assembles `handoffs/phase-<n>.md` from the task notes and a run log. No worker turn runs. It
then re-snapshots the phase's last checkpoint, so the handoff travels with the branch.

A checkpoint records why it was written, its phase and task, a hidden ref, its usage, and its time. Worker notes may
carry a `## Commit` section with an imperative subject and a why paragraph.
[The configuration reference](../reference/config.md#commits) owns the commit modes and replay rules.

### Shipping when a run ends

`implement.final.ship` is the ordered recipe an approved run follows: `ask`, `sign`, `merge`, `checkout`, `push`, or
`pr`. A step that needs a person opens the landing screen. Without a terminal the run keeps the branch and prints the
commands that finish the recipe. The [configuration reference](../reference/config.md#final-gate) owns the keys.

## Final gate

After the last phase's handoff, the gate runs a base sync: it syncs the run with its base, runs `final.verify` on the
whole change, and asks the final reviewers to judge it against the proposal. Each reviewer keeps its own agent across
rounds. A blocking issue or a failed verify goes to the final worker, and the gate runs again. The first round reads the
whole change; later rounds review the fix packet and confirm each finding, as in [Follow-ups](#follow-ups).

The final gate caches in process. A check that sets `fresh` runs its `fresh` command first, which ignores tool caches,
and later attempts reuse that pass while its inputs stay put. A failed attempt or a resume runs `fresh` again. The
verify log marks each check `fresh` or `cached`. The [configuration reference](../reference/config.md#final-gate) owns
the keys.

After the code reviewers, one **docs pass** judges every doc on the impact list or touched by the diff, on its own
agent. A stale doc becomes a `[Docs]` issue. A listed doc with no verdict is re-asked once, then reported as not judged.
The [living docs](living-docs.md#doc-impact) concept owns the rules.

When the round budget runs out with open findings, the stop reason lists them and names
`good-vibes implement <slug> --accept-findings`. It moves them to the follow-ups and approves without another review.

## Close-out

After the gate approves, a fresh worker writes `changes/<slug>/closeout.md` from the proposal, design, handoffs, and the
final reviewers' notes. The turn may write only that file. A bad close-out never fails the run: the step is marked
`failed` with the reason and the run still finishes. With `auto_close`, a written close-out folds into the change's ADR,
refreshes the docs indexes, deletes the change folder, and writes a `close` checkpoint. The
[configuration reference](../reference/config.md#close-out) owns the settings.

## Stopping and observing

A run stops on a round limit, the gate's fail limit, three identical verify failures, two unchanged fix turns, a harness
error, a turn timeout, or the run's time limit. A harness error that matches `implement.retry.patterns` retries after a
backoff instead, and spends no verify, round, or no-change budget.

Some conditions hold instead of stopping: a failed `each_turn` pre-check, a retry pause, and a hosted turn blocked in a
Herdr pane. The run stays `running` with the blocker saved, and the lane continues when the condition clears. It stops
if `implement.wait.timeout` passes or another lane halts; `"0s"` stops at once.

`--resume` continues the newest run and `--run <id>` a named one. Every turn leaves a transcript in
`.good-vibes/runs/<id>/`, and every gate writes its own verify log. Only one process drives a change at a time; a claim
beside the run records the holder.

`good-vibes watch <slug>` draws a read-only dashboard from the same run view, and `status --json` prints the feed the
Herdr panel reads. [Run inside Herdr](../guides/herdr.md) owns the panel and the agents, and the
[run state reference](../reference/run-state.md#status-feed) owns the feed fields.

## Limits

- The run claim is advisory: it stops other good-vibes processes on the same project copy, not other tools.
- The Herdr runner keeps each turn's pane output as a tail, not a byte-for-byte log.
- `watch` shows the last saved check rows, so a line can lag the running gate by one save.
