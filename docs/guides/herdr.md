---
id: herdr
title: Run inside Herdr
type: guide
summary: See a run's progress in Herdr, in the desktop app or the multiplexer, and optionally run the worker and reviewers as agents.
tags: [herdr, orchestrated-runs, runner, display, notifications]
related: [orchestrated-runs, commands, config]
sources: ["internal/herdr/*.go", "internal/runner/*.go", "internal/orchestrate/run.go", "internal/tui/*.go"]
last_verified: 2026-11-02
---

# Run inside Herdr

Herdr hosts interactive agents and shows what each one is doing. Good-vibes uses it in two ways: every orchestrated run
reports its progress to the terminal it runs in, and the optional Herdr runner runs the worker and reviewers as their
own agents so you can watch or step in.

Herdr has two shapes: the desktop app, whose terminals run on herdr-core, and the older `herdr` terminal multiplexer.
Good-vibes picks the shape from its environment, so there is no setting to choose. `HC_TERMINAL_ID` means the desktop
app; otherwise `HERDR_ENV=1` with `HERDR_PANE_ID` means the multiplexer. When both are set, the app wins. Outside both,
a run is unchanged.

## Progress in the desktop app

This part needs no config. When `HC_TERMINAL_ID` is set, the run reports itself to the app through OSC 7501 records on
its own terminal:

- The app shows the terminal as `working` while the run is active, with `gv <slug>` as the record's title.
- The message line shows `p<phase> t<task> r<round>`, or `starting` before the first task.
- The terminal carries `gv.change` and `gv.run` labels, so a later panel can find runs. `hc get <t> --json` shows them.
- A stop reports `blocked` with the reason. The app raises its own note and sound for the transition; good-vibes adds
  none. The note names the terminal, so you can open it and read the run.
- A finished run reports `done`.

The app keeps a record while the program that sent it runs. Good-vibes exits right after a stop or a finish, so the
badge clears then; the note raised at the stop stays. The record belongs to the terminal, not the screen, so it works
beside a full-screen dashboard.

With `runner = "herdr"`, the worker and reviewers run in the app too, as sub-agents of the run's terminal. The runner
section below covers both shapes.

## Progress in the multiplexer sidebar

This part needs no config. When the environment selects the multiplexer (`HERDR_ENV=1`, no `HC_TERMINAL_ID`):

- The pane title becomes `gv <slug>` while the run is active.
- The sidebar state label shows `working=p<phase> t<task> r<round>`, or `working=starting` before the first task.
- The pane metadata carries `change`, `run`, `mode`, `phase`, `task`, and `round` tokens. Agent sidebars can use them as
  `$change`, `$run`, and so on.
- A stop clears the working label, marks the pane `blocked=<reason>`, and raises a toast titled
  `good-vibes: <slug> stopped` with the reason and the needs-attention sound.
- A finished run marks the pane `done=complete`. Completion does not raise a toast.

The sidebar is a second view of the same run. With `runner = "herdr"`, `implement.ui = auto` keeps the run terminal in
plain output so the agents and the run's output stay readable; force the dashboard with `--ui dashboard` if you want it
anyway.

For one screen with the details instead of the sidebar, run `good-vibes watch <slug>` in any terminal. It shows the
phase, last verify, latest review, and log tail, and works with or without Herdr. See
[orchestrated runs](../concepts/orchestrated-runs.md#stopping-and-observing).

## Run agents

Set the runner in project or user config:

```toml
[implement]
style = "orchestrated"
profile = "careful"
runner = "herdr"
herdr_split = "right"   # multiplexer only: "right" or "down"
```

Then start the run the same way from either Herdr:

```sh
good-vibes implement rate-limit-api --profile careful
```

In the desktop app, the binary starts the worker and each reviewer as a child of the run's terminal. They appear as
sub-agents in the run's tab, so you can peek at, pin, or open any of them from the agents list. No panes are split and
`herdr_split` does not apply. Closing the run's tab ends its agents; a later resume starts fresh ones.

In the multiplexer, the binary creates one pane per role in the run worktree. Agent panes split from the run pane and
never take focus, so your cursor stays where it was; `herdr_split` picks the direction.

In both shapes the run's terminal output still streams, and the run reports its phase, task, and round. The start screen
runs before the run and before a resume. It can set every phase's agents up front; the saved roster then runs the
boundaries without a prompt. Use `--pick-phases` for the interactive boundary picker, or `--no-pick` and
`--worker`/`--reviewer` to skip the screen.

Each agent is named for its role and run, for example `gv-w-3f2a1c` or `gv-r1-3f2a1c`. A resumed run finds the same
agents, so the conversation continues. A phase that swaps a role's harness or model gets a new hash and a new agent, so
the old conversation does not carry into the new one. If an agent is gone, the runner starts a fresh one; the prompt and
handoff carry the context the new session needs.

### Find the agents

In the desktop app, the run's agents are in its tab's agents list. `hc ls` also lists them with their status, and
`hc get gv-r1-3f2a1c --json` shows the terminal, its labels, and its status. Use the app to peek at or pin one.

In the multiplexer, ask Herdr for the agents in the session, then jump to one:

```sh
herdr agent list
herdr agent focus gv-r1-3f2a1c
```

A good-vibes agent name has three parts: `gv-`, then `w` for the worker or `rN` for reviewer N, then a short hash of the
run id and the agent's harness and model. `gv-w-3f2a1c` is the worker and `gv-r2-3f2a1c` is the second reviewer of the
same run. The stop reason names an agent the same way, so you can find or focus it by that name. Run `herdr agent` or
`hc --help` for the full list of commands; Herdr owns them.

### When an agent blocks

An interactive agent may ask for permission or wait for an answer. This includes a startup dialog, such as a
folder-trust prompt. The binary sees `blocked`, stops the run, and names the agent in the stop reason. The run reports
`blocked`, and Herdr raises its own note or toast so you know to look.

1. Open the agent and answer it. In the desktop app, pick it from the run's agents list. In the multiplexer, open its
   pane. A running turn finishes; a startup dialog just gets out of the way.
2. Run the `good-vibes implement <slug> --run <id>` command from the stop reason. `--resume` also works when the blocked
   run is the newest one.

The resume settles a turn that was already running instead of sending its prompt again. A prompt that never reached the
agent, because a startup dialog was open, is sent now. If the agent blocks on a second question, the run stops again the
same way. In the desktop app, a dialog that appears while an earlier turn is settling also stops the run.

To avoid permission prompts altogether, set `[implement] permissions = "yolo"`. The binary prints a warning; use it only
when you accept the risk.

### Layout and logs

In the multiplexer, panes split in the configured direction. A profile with a worker and three reviewers makes small
panes; rearrange them as you like, or use `herdr_split = "down"` to stack them instead. In the desktop app there are no
panes to arrange; open or pin an agent when you want to watch it.

Multiplexer panes stay open when the run ends so you can read the last turn. Desktop-app agents end with the run's
terminal. Each turn's recent output is copied to its transcript in `.good-vibes/runs/<id>/`. That is a tail, not a
byte-for-byte log; the terminal keeps the full view.

## Requirements

- The display reports inside either Herdr. In the desktop app it needs `hc` on `PATH` for labels; the status record
  works without it. In the multiplexer it needs `HERDR_ENV=1` and `HERDR_PANE_ID`, and `herdr` on `PATH`. Outside both
  it is inert.
- The runner needs the desktop app (`HC_TERMINAL_ID`) and `hc` on `PATH`, or a multiplexer pane (`HERDR_ENV=1` and
  `HERDR_PANE_ID`) and `herdr` on `PATH`.
- A failed display report prints one warning and never changes the run. A failed runner call stops the run, because the
  turn did not happen.
- The runner supports `agy`, `claude`, and `opencode`. The `generic` harness has no Herdr agent kind.

See [orchestrated runs](../concepts/orchestrated-runs.md) for the loop and its limits.
