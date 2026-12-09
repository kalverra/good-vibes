---
id: herdr
title: Run inside Herdr
type: guide
summary: Set up the good-vibes panel in the Herdr desktop app, follow a run from its card, and optionally run the worker and reviewers as Herdr agents.
tags: [herdr, orchestrated-runs, runner, panel, wall, worktree, display, telemetry, checks]
related: [orchestrated-runs, implement-sessions, commands, config]
covers:
  - internal/herdr
  - internal/runner
  - internal/runview
  - internal/feed
  - internal/tui
  - internal/watch
---

# Run inside Herdr

Herdr hosts interactive agents and shows what each one is doing. Good-vibes uses it three ways: it reports every
orchestrated run's progress, it can run the worker and reviewers as Herdr agents, and in the desktop app it adds a panel
beside the run.

Herdr has two shapes: the desktop app, and the older `herdr` terminal multiplexer. Good-vibes picks the shape from its
environment, so there is nothing to set. `HC_TERMINAL_ID` means the desktop app. `HERDR_ENV=1` with `HERDR_PANE_ID`
means the multiplexer. When both are set, the app wins. Outside both, a run is unchanged.

## Set up the desktop app

The panel and the Herdr runner are one setup. Inside the desktop app, `implement` offers it once before the start
screen:

```text
Set up good-vibes for the Herdr app? It adds a run panel and runs agents as Herdr sub-agents. [Y/n]
```

Yes installs the panel and turns on the Herdr runner. No is remembered. Without a terminal to ask in, `implement` prints
one line naming the command to run later. The answer lives in your user config as `herdr.app`:

| Value | Meaning |
| --- | --- |
| `ask` | Default. Offer the setup once inside the app. |
| `on` | Keep the mod installed and refresh an outdated copy without asking. |
| `off` | Never ask. Keep the status record, without the panel or the Herdr runner. |

`good-vibes herdr setup` does the same on demand, and `good-vibes herdr remove` takes it back. Setup writes the bundled
mod into the app's mods folder (`$HERDR_APP_HOME/mods/good-vibes`, or `~/.config/herdr-app/mods/good-vibes`), so the
panel always matches the binary. A mod you edited by hand is kept with a warning; `--force` replaces it. Setup also adds
a `good-vibes` entry to the app's `programs.json` for the run terminal's icon. A mod problem never fails a run.

Herdr owns the mod API and changes it between app versions. If the panel goes blank or stale after an app or binary
upgrade, run `good-vibes herdr setup` again. A mod error shows in `herdr-app status` and does not touch the run.

## Progress

Progress needs no config.

**Desktop app.** The run shows its terminal as `working` while active, titled `gv <slug>`, with the phase and task in
the message line. A stop reports `blocked` with the blocker's question. A finished run reports `done`. The terminal also
carries `gv.change`, `gv.run`, and `gv.project` labels, which `hc get <terminal> --json` shows. The app keeps a badge
only while the sending program runs, and good-vibes exits right after a stop, so the badge clears then. The app's own
note and sound for the stop stay, and the panel keeps showing the saved status.

**Multiplexer.** The pane title becomes `gv <slug>`, and the sidebar label shows `working=p<phase> t<task> r<round>`. A
stop marks the pane `blocked=<reason>` and raises a toast. A finished run marks it `done=complete`.

For one screen with more detail, run `good-vibes watch <slug>` in any terminal. It works with or without Herdr. See
[orchestrated runs](../concepts/orchestrated-runs.md#stopping-and-observing).

## The panel

Once set up, the good-vibes mod is a side panel like Files and Changes. Put a `good-vibes` block in the layout's
`panel-body` stack and give the tab bar a button for it:

```json
{ "id": "good-vibes", "type": "block", "content": { "mod": "good-vibes" } }
```

The panel is a view over `good-vibes status --json` and Herdr's own live data. It never reads a design or run file, so
it cannot disagree with the binary. It follows the space you are in and switches when you change spaces. The
[status feed reference](../reference/run-state.md#status-feed) owns the fields.

- **Change card.** One card per change: title, lifecycle, rating chips, run status, and a phase progress bar. A project
  with several active changes gets a switcher strip, with changes linked by `depends_on` grouped in dependency order.
  **Proposal**, **Design**, and **Handoff** open those files. A designed change that has not run gets a **Run** button,
  which opens a `gv <slug>` tab and starts `good-vibes implement <slug>`.
- **Telemetry.** Active time, tokens, spend, and branch sit under the bar. Click the token text for a breakdown by model
  and role. With the Herdr runner, tokens and spend come from each harness's own session store, and a harness that
  records tokens but no cost is priced from the models.dev catalog. A check pill shows each verify check's state and
  opens a failed check's log.
- **Phases.** Finished and untouched phases fold into summary rows. Active or blocked phases show as cards with agent
  pills and their live status. Click a pill to peek at the agent.
- **Alert banner.** A stopped or failed run, or an agent that reports `blocked`, shows a banner with the question.
  **Open** goes to the agent. **Resume** appears once the run has stopped. A spent final review budget adds
  **Accept findings**.
- **Worktree.** A **Worktree** button selects the run's tab, or opens a space at the worktree folder when there is no
  live wall.

The panel only reads status. **Open** and **Resume** are explicit actions, and a panel failure never changes the run.

Diagrams: the Document view draws a `mermaid` fence with `mmdc` (mermaid-cli) and Chrome. Rerun `good-vibes herdr setup`
after you install, upgrade, or move `mmdc`. Without it the view shows the error and the diagram source.

## Run agents

`implement.runner` defaults to `auto`. In the desktop app with the setup on, `auto` uses the Herdr runner. Everywhere
else, including the multiplexer, it starts a child process per turn. To force the Herdr runner:

```toml
[implement]
style = "orchestrated"
runner = "herdr"        # "auto" is the default; "herdr" forces agent turns
herdr_split = "right"   # multiplexer only: "right" or "down"
```

`runner = "herdr"` also works in the multiplexer, where `auto` stays headless because the agents would end with the
run's terminal. `good-vibes implement <slug> --print` shows the resolved settings without starting a run. Then start the
run as usual:

```sh
good-vibes implement rate-limit-api --profile careful
```

**The wall.** In the desktop app, agents show up in the tab you started the run from. A pane opens when an agent's turn
starts, beside the run pane, and your focus goes back where it was. A settled turn closes its pane while the agent keeps
running hidden, ready for the next turn. A blocked turn keeps its pane so you can answer it. Up to 6 panes are open at
once, and the rest run hidden. A stop leaves open panes in place. Close the run tab only by cancelling the run first,
since the dashboard is the run terminal.

**In the multiplexer.** The binary makes one pane per role in the run worktree. Panes split from the run pane, never
take focus, and follow `herdr_split`.

If the wall cannot open, the agents run as hidden sub-agents in the run's tab and the binary warns once. A display
failure never stops a run. Good-vibes owns run status (plan, gates, checks, history, spend). Herdr owns live agent
output.

Every turn starts fresh when it starts a new session, such as the next task. A fix round within one task continues the
same agent. A resume drops saved agent tokens, so each role starts clean with the design and handoff in its prompt. A
turn already running when the run stopped is settled in its live agent instead.

An agent ends its turn by writing a done file in the lane worktree, so background work it started does not end the turn
early. An agent that idles without writing it is nudged, and the turn fails after repeated nudges. The multiplexer does
not use done files.

### Find the agents

Each agent is named for its change, role, and phase: `rate-limit-api-worker-phase2`, `rate-limit-api-reviewer-1-phase2`
(the first of several reviewers), or `rate-limit-api-final-reviewer`. Herdr caps names at 32 characters, so a long slug
is shortened and tagged with a hash. The stop reason names the agent the same way.

In the desktop app, use the panel's agent pills, or `hc ls` and `hc get <name> --json`. In the multiplexer:

```sh
herdr agent list
herdr agent focus rate-limit-api-reviewer-1-phase2
```

### When an agent blocks

An interactive agent may ask for permission or wait for an answer, including a startup dialog such as a folder-trust
prompt. The run stays `running`, saves the blocker, and holds. The panel banner names the agent and one notification
arrives. A new agent that reports `blocked` gets up to 10 seconds to clear it first, because some programs report it
while they log in.

1. Open the agent and answer it. In the desktop app, press **Open** in the banner. In the multiplexer, open its pane.
2. Let the run continue. It settles the same turn and sends no new prompt.

If the dialog stays until `implement.wait.timeout` (default `30m`), the run stops and the banner offers **Resume**. A
resume settles a turn that was already running instead of sending its prompt again. `implement.wait.timeout = "0s"`
stops on the first block. To avoid permission prompts, set `[implement] permissions = "yolo"`; the binary warns, so
accept the risk.

### Dashboard and logs

With the Herdr runner in the desktop app, the hosted dashboard is status-only: plan, lanes, the `COMPONENTS` table, open
review issues, and cost. The agent panes carry the live output. `l` swaps in the full event log, and `q` stops the run.
Pass `--ui plain` or set `implement.ui = "plain"` for a short text log instead. Each turn's recent output is saved to
its transcript in `.good-vibes/runs/<id>/`. That is a tail, not a full log.

### Do not remove a live run's worktree

Do not use Herdr's own Remove worktree on a live run's space. It deletes the worktree the run is using, and the run
stops. End a run with good-vibes: answer the blocked agent and resume, or land the work with `good-vibes commit <slug>`.

## Requirements

- The display reports inside either Herdr. The desktop app needs `hc` on `PATH` for labels; the status record works
  without it. The multiplexer needs `HERDR_ENV=1`, `HERDR_PANE_ID`, and `herdr` on `PATH`. Outside both it is inert.
- The runner needs the same: the desktop app with `hc`, or a multiplexer pane with `herdr`.
- The panel needs the desktop app and a `good-vibes` on `PATH` that the app's shell can find.
- Diagrams need `mmdc` (`npm i -g @mermaid-js/mermaid-cli`) and Chrome or Chromium.
- A failed display report prints one warning and never changes the run. A failed runner call stops the run, because the
  turn did not happen.
- The runner supports `agy`, `claude`, and `opencode`; `generic` cannot run as an agent. An interactive OpenCode agent
  cannot take a model, agent, or effort flag, so it runs on OpenCode's default model with one warning, and a read-only
  OpenCode reviewer stops with an error. Use the headless runner for those roles, or use Claude or Antigravity.
- Usage for OpenCode and Antigravity is read from the newest session for the worktree. Another person running the same
  harness in that worktree would mix their spend into the run.

See [orchestrated runs](../concepts/orchestrated-runs.md) for the loop and its limits.
