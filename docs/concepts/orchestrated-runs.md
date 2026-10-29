---
id: orchestrated-runs
title: Orchestrated runs
type: concept
summary: A mode runs a worker and reviewers task by task in a worktree, while the binary owns verification, checkpoints, and resume.
tags: [implement, modes, reviewers, checkpoints, worktree]
related: [implement-sessions, change-lifecycle]
sources: ["internal/orchestrate/*.go", "internal/cli/implement.go", "internal/runner/*.go", "internal/watch/*.go"]
last_verified: 2026-10-28
---
# Orchestrated runs

`good-vibes implement <slug> --mode <name>` runs a change without a person watching every step. One worker does
the tasks; one or more reviewers check each task; the binary runs verify, ticks boxes, saves checkpoints, and
keeps enough state to resume. The default interactive session is still available when no mode is set.

## Modes and tiers

| Mode | Worker | Reviewers | Max rounds |
|---|---|---|---|
| `simple` | mid | none (verify only) | 3 |
| `balanced` | mid | 1 × top | 3 |
| `intense` | top | 2, different harnesses or tiers | 4 |
| `extreme` | top | 3, different harnesses or tiers | 6 |

Tiers are abstract names. Map them to real models per harness in user config:

```toml
[harness.claude.tiers]
fast = "haiku"
mid = "sonnet"
top = "opus"
```

An unmapped tier warns and leaves the model to the harness. Reviewers inherit the worker's harness unless a
role names another, for example `reviewers = ["claude:top", "opencode:mid"]`.

Custom modes extend one preset. Fields replace the preset's and an explicit list replaces the whole list:

```toml
[implement.modes.review-heavy]
extends = "balanced"
worker = "claude:top"
reviewers = ["claude:top", "claude:mid"]
max_rounds = 5
```

Set `implement.mode` to run a mode by default; `--mode` overrides it.

## The loop

A run works one task at a time:

1. It re-reads `design.md` and matches the current task by text. If the text changed, the run stops.
2. The worker implements the task. It may read and edit the worktree.
3. The binary un-ticks boxes the worker ticked and moves back a branch the worker committed to.
4. It runs the `implement.verify` commands. A failure goes back to the worker as feedback and counts as a
   round.
5. Reviewers read the diff since the last checkpoint and write a verdict file in the worktree. The binary
   copies it to `.good-vibes/runs/<id>/` in the project. Only `blocker` findings send the task back; `nit`
   findings are saved for the handoff.
6. On approval the binary ticks the box and writes a checkpoint.

A task that reaches `max_rounds` stops the run with a reason. The state lives in
`.good-vibes/runs/<id>/state.json`, so a resume continues from the same task, with the feedback from the last
attempt. `--resume` takes the newest run for the change; `--run <id>` picks one when several exist. `status`
and the stop reason print the run id and the command that continues it.

## What the binary owns

Only the binary ticks checkboxes, writes commits, runs verify, and manages the worktree. An agent that does
any of these has its change reset and the run prints a warning. This is why the design re-read happens before
each task: the binary, not the worker, decides what is next.

Reviewers are told not to change the project. The binary enforces it: after every review it compares the
worktree tree with the tree before review, resets any difference, and stops. Their only write is the verdict
file, which they put inside the worktree's run folder so a harness sandbox allows it; the binary copies it to
the project's `.good-vibes/runs/<id>/`.

## Runners

`implement.runner` chooses where a harness turn runs:

- `headless` (default) spawns a child process and streams its output to the terminal.
- `herdr` runs the worker and each reviewer as an interactive agent in its own Herdr pane, in the run worktree.
  The loop, verify, verdicts, handoffs, and checkpoints are unchanged.

The Herdr runner needs good-vibes to run inside a Herdr pane (`HERDR_ENV=1`). Agent panes split from the run pane
and never take focus. `implement.herdr_split` picks `right` or `down`.

When an interactive agent waits for a permission or a question, the run stops and names the agent. Answer it in
its pane, then `--resume`. A turn that was already running is settled instead of repeating its prompt. A startup
dialog, which blocks before the prompt is sent, is answered the same way; the resume sends the prompt then.
Panes stay open after the run so you can read the last turn.

The `generic` harness has no Herdr agent kind. Use `agy`, `claude`, or `opencode` with `runner = "herdr"`.

## Worktree and main tree

A run creates or reuses a worktree at `.good-vibes/worktrees/<slug>` on `<change.branch_prefix><slug>`. The
change folder is copied from the main tree, so an uncommitted proposal and design travel with the run. Runs for
one change share that path and branch, so the run id, not a separate checkout, is what tells them apart.
Resuming an older run continues from its saved position against the worktree as it is now.

While the run is unfinished, the worktree is the truth:

- `good-vibes status <slug>` reads the worktree and shows the run position and stop reason.
- `design`, `done`, and plain `implement` refuse edits to the main copy.

Start a run from a clean tree apart from the change folder. Only that folder is copied; other uncommitted
files stay in the main tree.

## Handoffs and commits

At a phase end the worker writes `handoffs/phase-<n>.md`, and reviewers check it. The binary appends a run log
with the mode, checkpoints, verify result, rounds, and nits. The worker may correct the design where reality
diverged. The binary then re-snapshots the phase's last checkpoint, so the handoff, run log, and design
corrections reach the branch when the run is replayed.

Checkpoints are hidden refs, so a walk-away run never needs a signing key. After the run:

```sh
good-vibes commit <slug> --per task|phase|squash   # write the branch
good-vibes sign <slug>                             # redo it signed
```

Then merge the branch. `implement.commit = "unsigned"` or `"sign"` writes real commits during the run instead;
`commit = "none"` writes neither refs nor commits.

## Stopping and observing

A run stops on `max_rounds`, a harness error, a per-call timeout (`implement.call_timeout`), or a whole-run
limit (`implement.max_run_duration`). `--resume` continues the newest run, and `--run <id>` continues a named
one. Progress streams to the terminal, and every worker and reviewer turn leaves a transcript under
`.good-vibes/runs/<id>/`.

Only one process drives a change at a time. A run holds a claim beside the run records, and a second start or
resume fails with the pid, host, and start time of the process that holds it. The claim ends when that process
exits, including Ctrl-C, so a crash never leaves it stale.

`good-vibes watch <slug>` draws a live, read-only dashboard from that state and those files: phase, task, round,
last verify, checkpoints, latest review, nits, stop reason, and the tail of the newest transcript. With no slug
it follows the only unfinished run. Ctrl-C quits; `--once` prints one frame for a script or a quick look. The
dashboard exits when the run is done and never starts, stops, or resumes anything.

Inside Herdr (`HERDR_ENV=1`) the run also displays its position through `herdr pane report-metadata`: the
pane title shows `gv <slug>`, and the sidebar shows the phase, task, and round. A stop marks the pane blocked
with the reason and sends a `herdr notification show` toast. A failed report only prints a warning and never
changes the run. See [run inside Herdr](../guides/herdr.md).

`good-vibes implement <slug> --mode balanced --print` resolves the mode and prints the roles, rounds, and next
task without creating a run.

## Limits

- The claim that stops a second run is advisory: it stops other good-vibes processes on the same project copy,
  not other tools or another checkout.
- Pushing and opening a pull request are not automated.
- A long diff is passed to reviewers whole; split a change that outgrows a review.
- The Herdr runner keeps each turn's pane output as a tail in the transcript, not as a byte-for-byte log.
- `watch` shows the last recorded verify, which can lag the in-memory result by one state save. It cannot control
  a run.
