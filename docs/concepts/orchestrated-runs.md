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
budget:
  max_lines: 285
  reason: The final gate section records the fresh-once cache, its resume and failure rules, and the run-scoped cache a reference table cannot explain as a concept. The follow-up review section covers task and phase rounds across resumes.
---

# Orchestrated runs

`good-vibes implement <slug> --style orchestrated` runs a change without a person watching every step. One worker does
the tasks; reviewers check the work by the configured cadence; the binary runs verify, ticks boxes, saves checkpoints,
and keeps enough state to resume. Phases that share a parallel group run in lane worktrees and land in design order. The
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

On a terminal, `implement` opens a start screen. It shows the run style, each phase's review cadence, and the lineup the
run will use. A **pair** names a worker and its reviewers for the whole run, a profile is a named set of run settings,
and a role is a harness, a harness tier, or an exact model, with an optional `#<effort>` suffix such as
`claude:top#high`. A role without one uses the harness default. `--worker`, `--reviewer`, `--no-reviewers`, `--profile`,
`--max-rounds`, and `--no-pick` set the same choices from the command line. The screen, pair ranking, cadence rules, and
every key live in [the configuration reference](../reference/config.md#orchestrated-runs). A run saves its roster and
final lineup, so a resume uses them even after config changes.

## Readiness checks

Before a start or resume claims the run, the binary runs every enabled pre-check and the built-in checks the ship recipe
needs. A failure stops before any worker turn and changes no saved run. A check opted into `each_turn` also runs from
the worktree before every worker turn. If it fails, the worker turn holds in place: the cursor saves a `worker` blocker
with the check's message and remedy and a `pre-check` hold, then the lane re-runs the checks every `implement.wait.poll`
(default `30s`) until they pass, the wait deadline passes, or the run halts. The worker turn has not started, so a hold
never replays a prompt. `implement.wait.timeout = "0s"` stops at once, as before. The
[configuration reference](../reference/config.md#pre-checks) lists the fields and merges.

A new orchestrated run is refused when neither gate has a check, unless `implement.require_checks = false`. A resume
skips that gate and keeps the checks the run saved.

| Built-in check | Runs when | Remedy |
|---|---|---|
| `project checks` | A new run, when neither `implement.verify` nor `implement.final.verify` has a check. | Add a check to either gate in `good-vibes.local.toml` with the `gv-configure` skill; in a repo with a `good-vibes.toml`, add it there instead. Or set `implement.require_checks = false`. |
| `signing key` | The ship recipe signs, or `implement.commit = "sign"`. | Set `user.signingkey` and `gpg.format`, or load the key into the agent. |
| `publish provider` | The ship recipe opens a pull request. | Run `gh auth login`, add a remote, or set `publish.base`. |
| `base branch` | The ship recipe merges or pushes. | Check out the base branch. |
| `base upstream` | The ship recipe pushes. | Set an upstream for the base branch. |

## The loop

A run works one task at a time:

1. Re-read `design.md` and match the current task by text. A changed task stops the run.
2. Run the per-turn pre-checks, then start the worker turn. Its prompt carries the design, the TODO, the current task,
   the working set, earlier notes, and the checks.
3. Check the task note. A missing or empty note gets one note-fix turn outside the round and fail budgets.
4. Untick boxes the worker ticked and move back any branch it committed to.
5. Run the `implement.verify` gate: fixing checks first in config order, then every reading check a changed file
   selects. The gate reports every failure.
6. Review by the phase's cadence, or approve the task when the cadence reviews later.
7. Tick the box and write a checkpoint.

A `Docs: none (reason)` task needs no edits, so the binary approves it with a tick and a checkpoint. Tasks, phase
reviews, integration rounds, and the final gate share one round loop: a verify failure spends an attempt and a failure
against the gate's limit, and a review issue spends a round. [The verify gate](../reference/config.md#verify-gate) owns
the check fields, reuse, and budget rules.

### Review cadence

`change` (the default) reviews the whole change once, after the last phase. `phase` reviews the integrated phase diff
after every task is approved and before the handoff. `task` reviews after every task. A phase set to `phase` or `task`
is reviewed again by the final review. Phase and task cadences skip the reviewer turn when the reviewed diff holds only
tests and docs. Reviewer conversations last one task or one phase, per `reviewer_session`.

A new run starts with a **suggested cadence** per phase, derived from the phase's ratings. A phase starts from its
risk's `implement.suggest.cadence` entry, high complexity raises it one step, and `implement.suggest.defer_limit` moves
the highest-rated phases off `change` until only that many defer to the final gate. The start screen shows the
suggestion as `suggested · <reason>`, and `--print` and `status` print the same suffix. Three rules outrank it: a
person's edit (`edit`), an `implement.risk.<level>.review_cadence` entry (`risk`), and an explicit
`implement.review_cadence` in any config layer (`config`). A resume keeps the saved cadence and its source.

### Follow-up review rounds

A task or phase review that rejects saves the tree it judged, its findings, and its verdict files on the lane's cursor.
The next round, including a fresh reviewer session after `--resume`, gets those findings and verdict files plus a
`<stem>-fix` packet from the saved tree to the current tree. It confirms each finding against the fix and reviews the
fix in full, raising a new issue in untouched code only for a `Correctness` bug. The saved `rounds` counts every review
the task or phase has spent, while the retry budget resets on a resume, so a fresh session continues the follow-up
instead of starting over. Approval clears the saved review, so the next task or phase starts at round 1. A custom
reviewer template that omits `.FollowUp` loses the follow-up block but still reviews the current tree.

Findings block through `implement.blocking_after` (default `2`). In a later round only a category in
`implement.late_blocking` (default `Correctness` and `Docs`) keeps a task or phase review open; every other finding
becomes a follow-up on the lane and a round with none blocking approves. A finding without a readable `[Category]`
always blocks. The cumulative `rounds` decides the cutoff, so a finding raised after a resume still counts as late. The
close-out and run summary list task, phase, and final-gate follow-ups together, so a deferred finding appears even when
the final gate raised none. Integration reviews reuse the task reviewer prompt but keep no history: every round starts
fresh, and an approved integration leaves no saved review behind.

### The run environment

Every check runs with one environment per lane: the binary's `PATH`, temp variables pointed at a folder beside the
worktree, a git ceiling at that folder, and any `[implement.verify] env` pins. The
[configuration reference](../reference/config.md#verify-gate) owns the profile and sandbox rules. A resumed run keeps
the profile it saved.

### Worker sessions and prompt context

A worker conversation lives for one task, and its fix rounds continue it. The next task starts fresh, so earlier tool
output does not pile up. The first turn of a session carries the design without its TODO, the proposal only when there
is no design, the forward-looking sections of earlier handoffs, the earlier notes in the phase, and the working set.
Later turns omit the documents and point at `design.md`; the live conversation holds them. Final reviewers always get
the proposal.

The prompt order is stable-first: worker rules, note guidance, and project checks come before the change slug, then the
per-task TODO, working set, the `## Checks you ran by hand` section, feedback, and current task. Tasks in one change
share a byte prefix.

A worker that does a configured check's job by hand gets a `## Checks you ran by hand` section after the working set and
before the feedback, with the cost and the `good-vibes verify` form to use. The lane saves it as `hand_runs` and clears
it when the prompt is written.

## Reviewer prompts

Reviewers get the design, the diff packet, and a one-line verify summary. Every reviewer applies the built-in
**review standards**, so a fresh install needs no config. `implement.review_context` replaces them or adds files beside
`@default`, and review-stage lenses follow in the same block. The repo's own `REVIEW.md` files refine them: the root
file joins the stable block before the lenses, and a nested file applies to its folder and below, carried as `.Rules` on
each turn. Files come from the run base, never the worktree, so a worker cannot change the rules it is reviewed against.
`good-vibes standards` shows that stack. A task, phase, or handoff reviewer reads the standards in its first prompt
only. A final reviewer and the docs pass split their prompts: role rules, the verdict format, the ranking, and the
review standards form run-constant **system text**, while each round's turn carries the proposal, design, docs map,
packet paths, verify line, findings, and any follow-up diff and prior verdicts. The system text stays byte-identical so
it keeps the harness's cached prefix; Claude reads it from system-prompt flags, and other harnesses get it on a fresh
conversation's first prompt. Each prompt is ordered stable-first with the verdict path last, and its copy is saved
beside the verdict. Prompts carry no reviewer number or name, so parallel reviewers share a byte prefix; the binary
fills the verdict's `reviewer:` field. The packet holds `index.md`, `source.diff`, `generated.diff`, and one patch per
source file. A reviewer's conversation continues only while its adapter holds the saved session; a lost or replaced
token clears it and sends the full prompt, and an agent whose system text changed restarts.
[Reviewer standards and prompts](../reference/config.md#reviewer-standards-and-prompts) owns the template fields,
`rules.md`, and overrides.

## Review verdicts

Every reviewer writes the same compact file: YAML front matter with `verdict: approve` or `verdict: changes`, then
`## Intent`, `## Good`, and, when something must change, `## Bad`. A `reviewer:` key is optional; when a verdict omits
it, the binary uses the reviewer it assigned. Every bullet under `## Bad` is a mandatory issue with no optional tier. A
`verdict: changes` file with no issues gets a placeholder issue, so the work still goes back. A final review that holds
an impact list also writes `## Docs checked`, one line per doc. The
[configuration reference](../reference/config.md#reviewer-standards-and-prompts) owns the verdict format and the docs
pass.

## Parallel groups

`Parallel: <name>` on adjacent phases marks a group. `implement.teams` says how many run at once; the default `1` runs
them in order. Above one, each phase gets a lane with its own worktree and branch, cut from a snapshot taken when the
group starts, so lanes never see each other's edits. Up to that many run at once, and when one finishes the next starts.
The [change files reference](../reference/change-files.md#parallel-groups) owns the grammar.

A hosted turn blocked in its pane holds inside its lane, so the group keeps its siblings running while one lane waits on
a person. A blocked reviewer holds the same way after the rest of its batch finishes. A sibling that stops the run ends
the hold as a halt, and the held lane saves the blocker and pending markers a stop would.

### Landing

After every lane finishes, the run lands them in design order in the run worktree. Each landing resets the worktree to
the last landed tree, unticks the lane's boxes, three-way merges the lane, re-ticks the phase, writes one phase
checkpoint, and removes the lane. A conflict only in generated files is regenerated without a worker turn.

### Integration rounds

A merge conflict or a failed combined verify starts an integration round owned by the group's last phase. Its worker
fixes the combination, verify runs, and reviewers check the diff since the last landed checkpoint. An approved round
writes an `integrate-<group>` checkpoint. The round budgets apply as they do to a task, and a resume continues the
integration without restarting the group.

## Worktree and main tree

A run creates or reuses a worktree at `.good-vibes/worktrees/<slug>` on `<change.branch_prefix><slug>`, and copies the
change folder into it. While the run is unfinished the worktree is the truth: `status` reads it, and `design`, `done`,
and plain `implement` refuse main-tree edits. After the run, `good-vibes commit <slug> --merge` or `--checkout` lands
the branch, and `--per task`, `--per phase`, and `--per squash` choose the grouping. A real-commit run already holds its
branch and needs no landing step. The [command reference](../reference/commands.md#good-vibes-commit) owns the commands
and their flags.

## Handoffs and commits

At a phase end the binary assembles `handoffs/phase-<n>.md` from the task notes and a run log; no worker turn runs. It
then re-snapshots the phase's last checkpoint, so the handoff travels with the branch.

A checkpoint records why it was written, its phase and task, a hidden ref, its usage, and its time. A task, phase fix,
handoff, final, close, and summary commit at once; a landing, integration, and sync leave their commits to the end of
their step. Worker notes may carry a `## Commit` section with an imperative subject and a why paragraph, and an optional
Conventional Commits header. [The configuration reference](../reference/config.md#commits) owns the commit modes and
replay rules, and the [command reference](../reference/commands.md#good-vibes-commit) owns the trailing trailers.

### Shipping when a run ends

`implement.final.ship` is the ordered recipe an approved run follows: `ask`, `sign`, `merge`, `checkout`, `push`, or
`pr`. A step that needs a person opens the landing screen at that step. Without a terminal the run keeps the branch and
prints the commands that finish the recipe. The [configuration reference](../reference/config.md#final-gate) owns the
recipe keys.

## Final gate

After the last phase's handoff, the gate syncs the run with its base, runs `final.verify` on the whole change, and asks
the final reviewers to judge it against the proposal. Each reviewer keeps its own agent across rounds, so a later round
resumes the conversation instead of rebuilding it. Before each review round it resets `Final review:` boxes in
`design.md` and ticks each approval. A blocking issue or a failed verify goes to the final worker, and the gate runs
again.

The final gate keeps an in-process cache. A check that sets `fresh` opts into the fresh-once rule: its first attempt in
a process runs the `fresh` command, which ignores every tool cache, and later attempts reuse that pass while its covered
inputs stay put. `fresh_paths` names inputs the tool's cache cannot see; a change to one runs `fresh` again, and so does
a failed attempt and the first attempt after a resume, because a resume starts a new process. A check without `fresh`
runs every attempt, and a fixing check's pass is never reused from an earlier task. A final `env` value may use
`{run_cache}`, which expands to a folder under the run's state directory; a tool cache kept there lasts the run. The
verify log marks each live check `fresh` or `cached`, so a person can see what a pass rests on. The
[configuration reference](../reference/config.md#final-gate) owns the keys and the Go example.

The first review round reads the whole change. After it, the gate saves the tree it judged and the findings it raised. A
later round gets those findings and verdict files plus a `final-r<k>-fix` packet from the saved tree to the current
tree. It confirms each finding is fixed, reviews the fix in full, and raises a new issue in code the fix does not touch
only when that issue is a Correctness bug; the full-change packet stays beside it for reference. The final reviewers ask
the harness for their role's `#<effort>`, or `implement.final.effort` (default `high`) when the role names none. Claude
passes it as --effort, an OpenCode batch turn adds it to --model as a variant, and the generic template expands
`{effort}`; Antigravity uses its effort-encoded model slug. When the change has a `high` pair rating and
`implement.final.worker` is unset, the gate's worker is suggested from the first phase's first reviewer, and the start
screen marks it `suggested · high-rated change`; a risk `final.worker` overlay or a person's edit wins.

After the code reviewers, one **docs pass** judges every doc on the impact list or touched by the diff. It runs on its
own agent, with reviewer 1's harness and model, so alternating with the code reviewer never stops either conversation. A
stale doc becomes a `[Docs]` issue; a listed doc with no verdict is re-asked once and then reported as not judged. In a
follow-up round the docs pass reads the same fix packet and re-judges only the docs the fix touched, or whose covered
code it touched; every other doc keeps its previous verdict. The
[configuration reference](../reference/config.md#final-gate) owns the gate settings, the docs pass key, effort, and the
budgets. The [living docs](living-docs.md) concept owns the docs rules.

Findings block through `implement.final.blocking_after` (default `2`). In a later round only a category in
`implement.final.late_blocking` (default `Correctness` and `Docs`) keeps the gate open; every other finding becomes a
follow-up and a round with none blocking approves. A finding without a readable `[Category]` always blocks. When the
round budget runs out with open findings, the stop reason lists them and names
`good-vibes implement <slug> --accept-findings`, which moves them to the follow-ups and approves without another review.
The close-out lists the follow-ups under `## Follow-ups`, and the run summary labels them `Follow-ups`.

## Close-out

After the gate approves, a fresh worker writes `changes/<slug>/closeout.md` from the proposal, design, handoffs, and the
final reviewers' notes. The turn may write only that file. A bad close-out never fails the run: the step is marked
`failed` with the reason and the run still finishes. With `auto_close`, a written close-out folds into the change's ADR,
refreshes the docs indexes, deletes the change folder, and writes a `close` checkpoint. The
[configuration reference](../reference/config.md#close-out) owns the settings.

## Stopping and observing

A run stops on a round limit, the gate's fail limit, three identical verify failures, two unchanged fix turns, a harness
error, a turn timeout, or the run's time limit. A harness error that matches `implement.retry.patterns` retries instead:
the lane pauses `implement.retry.backoff`, doubling it each try, and runs the turn again up to
`implement.retry.max_tries` attempts. A call timeout, a prompt still in flight, and a failure that matches no pattern
stop at once, and retries spend no verify, round, or no-change budget. The pause between tries is a `retry` hold, so the
run stays `running` without waiting on a person. A failed `each_turn` pre-check and a hosted turn blocked in a Herdr
pane hold instead: the run stays `running` with the blocker and a hold saved, and the lane continues when the condition
clears, the wait deadline passes, or the run halts. A pre-check hold re-runs its checks every `implement.wait.poll`; a
hosted turn continues when a person answers. `implement.wait.timeout` sets the hold deadline; `"0s"` stops at once, as
before. `--resume` continues the newest run and `--run <id>` a named one. Every worker and reviewer turn leaves a
transcript in `.good-vibes/runs/<id>/`, and every gate writes its own verify log. Only one process drives a change at a
time; a claim beside the run records names the holder.

`good-vibes watch <slug>` draws a read-only dashboard from the same run view, and `status --json` prints the feed the
Herdr panel reads. [Run inside Herdr](../guides/herdr.md) owns the panel, the wall, and the agents, and the
[run state reference](../reference/run-state.md#status-feed) owns the feed fields.

## Limits

- The run claim is advisory: it stops other good-vibes processes on the same project copy, not other tools.
- A reviewer prompt lists at most 250 changed files; a larger change shows the rest only in `index.md`.
- The Herdr runner keeps each turn's pane output as a tail, not a byte-for-byte log.
- `watch` shows the last saved check rows, so a line can lag the running gate by one save.
