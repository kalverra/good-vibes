---
id: herdr
title: Run inside Herdr
type: guide
summary: See a run's progress in the Herdr sidebar, and optionally run the worker and reviewers as agents in panes.
tags: [herdr, orchestrated-runs, runner, display, notifications]
related: [orchestrated-runs, commands, config]
sources: ["internal/herdr/*.go", "internal/runner/*.go", "internal/orchestrate/run.go"]
last_verified: 2026-10-28
---
# Run inside Herdr

Herdr hosts interactive agents and shows what each one is doing. Good-vibes uses it in two ways: every
orchestrated run reports its progress to the pane it runs in, and the optional Herdr runner puts the worker and
reviewers in their own panes so you can watch or step in. Outside Herdr, a run is unchanged.

## Progress in the sidebar

This part needs no config. When `HERDR_ENV=1`:

- The pane title becomes `gv <slug>` while the run is active.
- The sidebar state label shows `working=p<phase> t<task> r<round>`, or `working=starting` before the first
  task.
- The pane metadata carries `change`, `run`, `mode`, `phase`, `task`, and `round` tokens. Agent sidebars can
  use them as `$change`, `$run`, and so on.
- A stop clears the working label, marks the pane `blocked=<reason>`, and raises a toast titled
  `good-vibes: <slug> stopped` with the reason and the needs-attention sound.
- A finished run marks the pane `done=complete`. Completion does not raise a toast.

The terminal output is unchanged. The sidebar is a second view of the same run.

For one screen with the details instead of the sidebar, run `good-vibes watch <slug>` in any terminal. It shows
the phase, last verify, latest review, and log tail, and works with or without Herdr. See
[orchestrated runs](../concepts/orchestrated-runs.md#stopping-and-observing).

## Run agents in panes

Set the runner in project or user config:

```toml
[implement]
mode = "balanced"
runner = "herdr"
herdr_split = "right"   # or "down"
```

Then start the run from a Herdr pane:

```sh
good-vibes implement rate-limit-api --mode balanced
```

The binary creates one pane per role in the run worktree: the worker and each reviewer. Agent panes split from
the run pane and never take focus, so your cursor stays where it was. The run's terminal output still streams in
the run pane, and the sidebar still shows its phase, task, and round.

Each agent is named for its role and run, for example `gv-w-3f2a1c` or `gv-r1-3f2a1c`. A resumed run finds the
same panes, so the conversation continues. If a pane is gone, the runner starts a fresh agent; the prompt and
handoff carry the context the new session needs.

### Find the agents

Ask Herdr for the agents in the session, then jump to one:

```sh
herdr agent list
herdr agent focus gv-r1-3f2a1c
```

A good-vibes agent name has three parts: `gv-`, then `w` for the worker or `rN` for reviewer N, then a short
hash of the run id. `gv-w-3f2a1c` is the worker and `gv-r2-3f2a1c` is the second reviewer of the same run. The
stop reason names an agent the same way, so you can paste it into `herdr agent focus`. Run `herdr agent` for the
full list of commands; Herdr owns them.

### When an agent blocks

An interactive agent may ask for permission or wait for an answer. This includes a startup dialog, such as a
folder-trust prompt. The binary sees `blocked`, stops the run, and names the agent in the stop reason. The run
pane turns `blocked` and a toast tells you to look.

1. Open the agent's pane and answer it. A running turn finishes; a startup dialog just gets out of the way.
2. Run the `good-vibes implement <slug> --run <id>` command from the stop reason. `--resume` also works when
   the blocked run is the newest one.

The resume settles a turn that was already running instead of sending its prompt again. A prompt that never
reached the agent, because a startup dialog was open, is sent now. If the agent blocks on a second question, the
run stops again the same way.

To avoid permission prompts altogether, set `[implement] permissions = "yolo"`. The binary prints a warning;
use it only when you accept the risk.

### Layout and logs

Panes split in the configured direction. Four roles in `extreme` mode make small panes; rearrange them as you
like, or use `herdr_split = "down"` to stack them instead.

Agent panes stay open when the run ends so you can read the last turn. Each turn's recent pane output is copied
to its transcript in `.good-vibes/runs/<id>/`. That is a tail, not a byte-for-byte log; the pane keeps the full
view.

## Requirements

- Run inside a Herdr pane, so `HERDR_ENV=1` and `HERDR_PANE_ID` are set. The display is inert outside. The
  runner refuses to start and says why.
- Keep `herdr` on `PATH`. A failed display report prints one warning and never changes the run. A failed runner
  call stops the run, because the turn did not happen.
- The runner supports `agy`, `claude`, and `opencode`. The `generic` harness has no Herdr agent kind.

See [orchestrated runs](../concepts/orchestrated-runs.md) for the loop and its limits.
