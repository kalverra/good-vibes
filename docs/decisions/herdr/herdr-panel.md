---
id: adr-herdr-panel
title: A good-vibes panel for the Herdr app
type: decision
summary: Ship a good-vibes mod for the Herdr app, carried inside the binary, and give the binary a stable machine-readable view of changes and runs for that mod to draw.
area: herdr
closed: "2026-11-03"
---

# A good-vibes panel for the Herdr app

## Context

Good-vibes already works in the Herdr desktop app. A run reports one status record on its own terminal (`working`,
`blocked`, `done`) with a one-line message such as `p3 t2 r1`. With `runner = "herdr"`, the worker and reviewers run as
sub-agents of that terminal. That is where the integration stops. The app shows a run as one opaque agent, and every
real question or action still goes through a terminal and a typed command:

1. **The run is a black box in the sidebar.** `p3 t2 r1` does not say which change, how many tasks are left, whether
   verify passed, or what the last review found. The answers live in `.good-vibes/runs/<id>/`, the TUI dashboard, or
   `good-vibes watch`, and each needs its own terminal.
2. **The status vanishes when the run exits.** The badge belongs to the good-vibes process. After a stop or a finish it
   clears, and only the app's one-time note remains. The ADR for the app integration named this gap.
3. **A blocked run takes five steps to recover.** Read the note, find the run's tab, find the named agent in the agents
   list, answer it, then go back to the run terminal and type `good-vibes implement <slug> --run <id>`. The app could do
   most of this with a click.
4. **Agents have no role in the app.** `gv-w-3f2a1c` and `gv-r2-3f2a1c` show as plain sub-agents. The app does not know
   which one is the worker, which reviewer approved, or which one the run is waiting on.
5. **Nothing finds a change's files.** The design, the latest handoff, the review files, and the run worktree's diff are
   all a few `cd` and `cat` commands away, while the app ships a markdown viewer, a Files panel, and a Changes panel
   that could show them in place.
6. **Parallel phases make it worse.** The `parallel-phases` change, in progress now, runs several teams at once. One
   status line per run cannot show three teams, and a flat agents list of six or nine `gv-` sub-agents is hard to read.

The earlier ADR, `adr-herdr-app`, deferred "a small Herdr panel that lists active changes and their phase, with buttons
that run good-vibes commands" until the status and runner parts were in use. They are: this project now runs its own
changes through the app with the core runner, and the panel is the part that keeps feeling missing.

## Goals and non-goals

**Goals:**

- A person working in the Herdr app can see every active change and run, its plan progress, and each agent's role and
  state without opening a terminal or a file.
- A stopped run can be understood and resumed from the app in one or two clicks.
- A run's state stays visible after the good-vibes process exits, until the person moves on.
- Good-vibes notices when it runs inside the app and offers to set up the native experience: the panel, the Herdr
  runner, and a lighter run view. One "yes" is enough; nobody copies mod files or edits config by hand.
- Once the panel is set up, `implement` stops drawing a full TUI dashboard that repeats what the panel shows.
- The binary stays the only place that understands changes and runs. The panel draws what the binary reports and runs
  good-vibes commands; it never parses `design.md` or run files itself.

**Features the panel should offer:**

- **Changes list.** Every active change in the project the person is working in, with its status (`proposed`,
  `designed`, `implementing`), task count, and a progress bar from the TODO. A proposed change shows that it waits for a
  person to accept it.
- **Run card.** For the selected run: phase and task names (not just numbers), round out of max rounds, last verify
  result, latest review verdict with blocker and nit counts, elapsed time and spend, and the stop reason when stopped.
- **Team rows.** One row per agent with its role (worker, reviewer 1, ...), harness and model, and its live app status.
  Clicking a row peeks at that agent; a pin button pins it. With parallel phases, rows group by team.
- **Blocked flow.** When a run stops on a blocked agent, the panel highlights that agent with a **Peek** button and a
  **Resume** button that runs the resume command for that run.
- **Kept status.** After a run exits, its card keeps showing `blocked`, `failed`, or `done` from the run's saved state,
  so the answer is still there after the badge clears.
- **Open in place.** Buttons that open the design, the latest handoff, or the latest review in a markdown pane beside
  the run, and open the run worktree in the app's Files or Changes panel.
- **Worktree spaces.** A run's worktree opens as its own Herdr space, nested under the repo in the spaces sidebar. Herdr
  then shows the run branch, ahead and behind counts, and uncommitted changes, and the space's Files and Changes panels
  show the run's diff live. The space closes again once good-vibes removes the worktree.
- **Start from the app.** A **Run** button on a designed change opens a new tab named for the change and starts
  `good-vibes implement` there, so the start screen and the run get their own tab.
- **Guided setup.** The first time good-vibes runs inside the app without the native setup, it asks once whether to set
  it up. Yes installs the panel and turns on the Herdr runner and the lighter run view. No is remembered so it does not
  ask again; a command runs the same setup later. Without a terminal to ask in, it prints one line naming that command.
- **Lighter run terminal.** With the panel set up, `implement` in the app skips the full-screen dashboard. The run's
  terminal shows a short plain log of phase, task, verify, and review lines, and points to the panel for the rest. The
  start screen still runs before the first phase, because choosing agents is a decision a person makes before the run
  starts.
- **Richer core reports.** Even without the panel, the run's status message names the phase and task, and the run's
  agents carry role labels so any panel, including the shipped agents list, can tell them apart.

**Non-goals:**

- Removing the TUI dashboard, `good-vibes watch`, or the start screen. Outside the app, and in the app without the
  panel, they work as today. A person can still force the dashboard in the app with `--ui dashboard`.
- Installing or changing config without asking. Setup writes to the app's mod folder and the user's config, so it needs
  the person's yes.
- Accepting proposals or closing changes from the panel. Those are a person's decisions made with `good-vibes accept`
  and `good-vibes done`; the panel may show the command but does not run it.
- Shipping layouts, themes, or key bindings. The panel is one block in a layout's side stack; where it lives and which
  tab-bar button shows it are the person's choice.
- Support in the older `herdr` multiplexer. It has no mod system. Its sidebar reports stay as they are.
- Remote Herdr machines. Runs still need a local worktree.

**Success looks like:** a person starts, watches, and recovers a run in the app without typing a good-vibes command, and
can tell from the sidebar alone which change is running, what it is waiting on, and how far it has to go.

## Decision

Ship a good-vibes mod for the Herdr app, carried inside the binary, and give the binary a stable machine-readable view
of changes and runs for that mod to draw. The binary owns all the knowledge; the mod is a thin view that reads JSON from
`good-vibes` commands, watches the run folder for changes, and acts by running app commands (`terminal.peek`,
`pane.split`, `tab.new`, `space.new`) and good-vibes commands. This reverses one call in `adr-herdr-app`, which rejected
a space per run worktree as clutter: a worktree space is where the app's branch, diff, and file views already live, so
it is the cheapest way to show a run's code without building those views again.

Good-vibes already detects the app from its environment. When it runs there and the native setup is missing, it asks
once to set it up: install the mod and check it with `herdr-app check`, turn on the Herdr runner, and pick the lighter
run view. The answer is remembered, and a setup command does the same thing on demand. Once set up, a newer binary
refreshes its own mod without asking, since the mod is part of good-vibes and must match the feed it reads. With the
panel in place, `implement` in the app trades the full-screen dashboard for a short plain log, because the panel shows
the run better and two live views of the same run compete for space.

Alongside the panel, the binary reports more to herdr-core: role labels on each agent it starts, phase and task names in
the run's status message, and a team label for parallel phases. These help the shipped agents list on their own, and
they let the panel match app agents to run roles without guessing from names.

This beats the alternatives. Rebuilding the dashboard inside the mod would copy run logic into JavaScript and double the
upkeep, which is why `adr-herdr-app` rejected it; a JSON feed keeps one source of truth, and the same feed also serves
scripts and other tools. Asking people to copy a mod from the docs means it drifts from the binary that feeds it;
shipping it inside the binary keeps the two in step. Installing silently would be simpler, but it writes outside the
project into the person's app and config; one question up front keeps them in control. Keeping the run alive on a
blocked agent and waiting for the person, instead of exiting, would remove the resume step too, but it changes the run
loop's stop rules for one host; the panel's Resume button gives most of that win without it, and the wait can be its own
proposal later if the button still feels slow.

## Consequences

A run is legible in the app. A person can see every change in the project they are working in, a run's plan progress,
the run card, and one row per agent with its role and live state, then peek at a blocked agent and resume the run
without typing a good-vibes command. The panel follows the active space, so a run in another project stays out of the
way. The run's worktree opens as its own space, so the app's branch, diff, and file views show the work in place. Setup
is one question the first time good-vibes runs in the app, and the answer is remembered.

Easier: watching and recovering a run no longer needs a terminal. The status message and the agent labels also make the
shipped agents list more useful on its own, and `status --json` gives scripts and other tools the same view the panel
uses. In-app runs skip the full dashboard, so the panel and the dashboard no longer compete for the same space.

Harder: the binary's feed and the embedded mod must move together. A feed version bump, a new mod file, or a changed
lane folder name can break the panel while runs keep working. The panel also depends on the app's mod API, which is
still 0.1.x and rewrites its `.d.ts` files. The user config gained its first writer, so setup has to preserve comments
and tolerate hand-edited shapes.

Revisit: the automatic worktree space and the lane Worktree buttons after real runs have used them for a while. Both add
app-side state the feed cannot fully see, and both would get simpler with per-lane data.

## Alternatives considered

- **Rebuild the dashboard inside the mod.** Rejected: it copies run logic into JavaScript and doubles the upkeep. A JSON
  feed keeps one source of truth and also serves scripts.
- **Ship the mod in the docs for people to copy.** Rejected: it drifts from the binary that feeds it. Embedding it keeps
  the two versions together.
- **Install silently.** Rejected: setup writes to the person's app folder and user config, so it asks once and remembers
  the answer.
- **Keep a blocked run alive and wait for the person.** Rejected for now: it changes the stop rules for one host. The
  Resume button gives most of the win, and waiting can be its own proposal if Resume still feels slow.
- **Move run worktrees under `~/.herdr/worktrees`.** Rejected: Herdr already nests any linked worktree, and moving them
  splits runs from their project.
- **Let the binary open worktree spaces through `herdr-app do`.** Rejected: it adds a second app CLI dependency, and the
  binary cannot tell whether a space already shows the folder. The mod sees `spaces()` directly.
- **Write the user config by decoding and re-encoding it.** Rejected: it drops the person's comments and key order.
- **Parse run files in the mod.** Rejected: that copies Go logic into JavaScript, and the feed keeps the run-folder
  parsing in one place.

## Implementation notes

- The design's shared `-p<n>` split helper did not happen. The runner splits role suffixes in unexported code, and the
  feed takes `team` from the saved lanes. Both emit `p<n>` by convention, pinned by tests, so a change on one side must
  update the other.
- `Install` takes the binary version because the install record stores it, and `State()` returns a `ModState` because Go
  cannot also have a `State` type.
- `hc send` already pastes the text and presses Enter, so the resume command carries no trailing newline.
- The mod derives a lane worktree as `<run.worktree>-p<n>`. The feed carries neither lane worktrees nor per-lane landed
  state, so a landed lane can leave a Worktree button that points at a removed folder.
- A run started before this change has no `gv.role` labels on its agents, so the panel shows those rows as not running.
- `elapsed_seconds` comes from the saved run state, so a running run's time is as fresh as its last save.
- Generated files in the mod folder (`herdr.d.ts`, `gpui-kit.d.ts`, `jsconfig.json`) are ignored by exact name. A new
  file from a future app release looks like a hand edit until it joins that list.
- With `herdr.app = "ask"` and a mod that is already current, the offer is skipped but the key stays `ask`, so the auto
  runner stays `headless` until someone runs `good-vibes herdr setup`.
- `place: none` means the mod adds no block of its own. A fresh install has no block in the layout, so the panel stays
  invisible until one is added; the mod claims its `workspace.panels` slot the first time the panel shows. Setup does
  not edit layouts.
- The panel follows the active space. It reads the focused terminal's folder, then the active tab's first terminal, then
  the space folder, and maps a run worktree back to its project. Switching spaces switches the project; a run in another
  project no longer appears.
- The design's live app checks were only partly done. `herdr-app check` covers loading and rendering, and spaces were
  driven from a fixture, but no run used the panel end to end with the matching binary.

## Follow-ups

- Run the design's live checks in the app with the matching binary: fresh-home setup and panel toggle, team rows, a
  nested worktree space, a forced block and Resume, the kept done card, and the edited-mod warning.
- Make `herdr setup` add the panel block to the active layout, cloning a shipped layout first, so a fresh install shows
  the panel without a manual layout edit.
- Let the panel show another project on demand, so a background run elsewhere is one click away without switching
  spaces.
- Carry lane worktrees and per-lane landed state in the feed, so Worktree buttons stop pointing at removed folders.
- Make `elapsed_seconds` live, or let the panel tick from `started`.
- Remember "no" to the setup offer without a terminal, so a non-interactive run stops printing the setup line.
- Prune `good-vibes.worktree-spaces` records for runs the feed no longer lists.
- Use the panel's own pane prop for `setAgentOrder` focus, so a focused document pane cannot move the agent order.
- Handle an app that reports a stopped run terminal as a non-shell program, so Resume can still reuse that terminal.
