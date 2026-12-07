---
id: herdr
title: Run inside Herdr
type: guide
summary: Set up the good-vibes panel in the Herdr desktop app, follow one unified change-and-run card with run, phase, agent, and check telemetry, watch the run and its agents in the run wall, and optionally run the worker and reviewers as agents.
tags: [herdr, orchestrated-runs, runner, panel, wall, worktree, display, telemetry, checks]
related: [orchestrated-runs, implement-sessions, commands, config]
covers:
  - internal/herdr
  - internal/runner
  - internal/runview
  - internal/feed
  - internal/tui
  - internal/watch
budget:
  max_lines: 510
  reason: One workflow spans setup, the panel, panes, telemetry, resume, and the runner's prompt and environment rules; splitting it breaks the single path.
---

# Run inside Herdr

Herdr hosts interactive agents and shows what each one is doing. Good-vibes uses it to report every orchestrated run's
progress, to run the worker and reviewers as their own agents, and, in the desktop app, to show a panel beside the run.

Herdr has two shapes: the desktop app, whose terminals run on herdr-core, and the older `herdr` terminal multiplexer.
Good-vibes picks the shape from its environment, so there is no setting to choose. `HC_TERMINAL_ID` means the desktop
app; otherwise `HERDR_ENV=1` with `HERDR_PANE_ID` means the multiplexer. When both are set, the app wins. Outside both,
a run is unchanged.

## Set up the desktop app

The panel and the Herdr runner are one setup. Inside the desktop app, `implement` offers it once before the start
screen:

```text
Set up good-vibes for the Herdr app? It adds a run panel and runs agents as Herdr sub-agents. [Y/n]
```

Yes installs the panel and turns on the Herdr runner. No is remembered, so the question does not come back. Without a
terminal to ask in, `implement` prints one line naming the command to run later. The answer lives in your user config as
`herdr.app`:

| Value | Meaning |
| --- | --- |
| `ask` | Default. Offer the setup once inside the app. |
| `on` | Keep the mod installed and refresh an outdated copy without asking. |
| `off` | Never ask. Keep the status record and notes, without the panel or the Herdr runner. |

`good-vibes herdr setup` does the same setup on demand, and `good-vibes herdr remove` takes it back. Setup writes the
bundled mod to the app's mods folder, `$HERDR_APP_HOME/mods/good-vibes` or `~/.config/herdr-app/mods/good-vibes` when
that variable is unset, so the panel always matches the binary that feeds it. A mod you edited by hand is kept with a
warning; `--force` replaces it. When `herdr-app` is on `PATH`, setup validates the result with `herdr-app check`.

Setup also adds a `good-vibes` entry to `programs.json` in the app home, keeping every other entry. The entry points at
the mod's shaka icon with `tint`, so the run terminal carries the good-vibes glyph. A `programs.json` that is not valid
JSON is left alone with a warning, and the rest of the setup still runs. `good-vibes herdr remove` deletes only that
entry.

With `herdr.app = "on"`, `implement` refreshes a missing or outdated mod without asking. An edited mod is left alone
with a warning. A mod problem never fails a run.

## Progress in the desktop app

This part needs no config. When `HC_TERMINAL_ID` is set, the run reports itself to the app through OSC 7501 records on
its own terminal:

- The app shows the terminal as `working` while the run is active, with `gv <slug>` as the record's title.
- The message line names the phase and task: `p3 Phase name · t2 Task text · r1/2`, or `starting` before the first task.
  A long message is clipped to the record limit.
- The terminal carries `gv.change`, `gv.run`, and `gv.project` labels, so other tools and the agents list can tell a
  terminal's change, run, and project. `hc get <terminal> --json` shows them.
- A stop reports `blocked` with the concise blocker reason: the saved question (`worker needs you: Which environment?`)
  or, with no question, `worker is blocked in Herdr agent <name>`. Resume instructions stay out of the reason. The app
  raises its own note and sound for the transition; good-vibes adds none. The note names the run terminal, and the app's
  own blocked-agent toast opens the agent that reported `blocked`.
- A finished run reports `done`.

The app keeps a record while the program that sent it runs. Good-vibes exits right after a stop or a finish, so the
badge clears then; the note raised at the stop stays. The panel covers that gap: it keeps showing the run's saved status
after the record is gone.

With the Herdr runner, the worker and reviewers run in the app too, in the run's own tab, and the dashboard beside them
reports status only. The runner section below covers both shapes.

## The panel

Once set up, the good-vibes mod is a side panel like Files, Changes, and GitHub, not a block of its own. Put a
`good-vibes` block in the layout's `panel-body` stack and give the tab bar a button for it, the same way the other
panels are wired:

```json
{ "id": "good-vibes", "type": "block", "content": { "mod": "good-vibes" } }
```

Setup installs the mod. The panel claims its place in the panel list (`workspace.panels`) once it first shows; the
layout still decides where the block sits, and the panel choice is remembered per space. The panel is a view over
`good-vibes status --json` and Herdr's own live data. It never reads a design or a run file itself, so it cannot
disagree with the binary.

The panel follows the space you are in. It reads the project at the focused terminal's folder, or the active tab's first
terminal, and switches when you change spaces. A run worktree space maps back to the project that owns it; a current run
in the project's own tab needs no mapping. The title names the project; if the space has no git project, the panel says
so instead of showing other projects.

**Unified change card.** The panel shows one card for the selected change, so a project with one change has no separate
picker row above it. A project with more than one active change gets a compact switcher strip above the card, one slug
and run status per change, or `waiting` for a change that waits on unfinished changes; click a slug to switch. A rated
change shows its `C:<level>` and `R:<level>` chips on its switcher chip. Changes linked by `depends_on` share one
bordered group, stacked top to bottom in dependency order with a `↓` between rows, so a chain such as `usage-rollup`,
`run-view`, `tui-run-view` reads as one column. Unlinked changes follow as plain chips. The card header carries the
title, slug, lifecycle pill, rating chips, run status, and the change's actions: **Proposal**, **Design**, and
**Handoff** open those files, and a designed change that has never run gets the primary **Run** button, unless it is
waiting. A waiting change shows a `waits on` row with one pill per unfinished dependency and its state, read from the
feed's `depends_on`; click a pill to switch to that change. A stopped or failed run gets **Resume**. A segmented bar
under the header splits the design into phases sized by task count, with `done/total` tasks beside it.

**Telemetry strip.** Under the progress bar the card shows the run's active time, token split, spend, branch, and the
run's **Worktree** button. Active time and spend come from the run's `usage` rollup, covering checkpointed work,
unlanded lanes, and any open in-flight turn. Wall-clock time appears in parentheses when the run sat paused long enough
that the two differ. Spend is the single live number from `run.usage`, so it includes a task that has not checkpointed
yet. The token split reads `40k new · 940k cached · 12k out`: fresh input, cache reads, and output. Click the token text
to open a detail block under the strip, and click it again to close. The block shows all four kinds with the cache hit
rate, `new 40k · cached 940k (96%) · cache write 5k · out 12k`, one row per model in spend order with its token load and
spend, one row per role with its active time, spend, and share of the priced spend, and `$x.xx / task` when the feed
knows both spend and finished tasks. A model or role whose spend is unknown reads `$—` rather than `$0`, and an unpriced
role's share reads `—`. A phase card keeps its short `time · tokens · $` header; click the header to open the same
breakdown for that phase. A sequential run keeps its round pill, its `verify n/m` failure count, one pill per verify
check, and its review pill in this strip. A check pill carries a glyph, the check's name, and its time, so a running
verify reads `lint ✓ 2s · test ● 12s · build ○` and the time moves as the check runs. A reused pass adds `↺` beside the
glyph, so `✓ ↺ test 2s` means the gate took a stored pass and did not run the command. A failed check's pill opens its
log in the Document view as plain text. A parallel run moves those pills to each phase card, because one run-wide
verdict would misrepresent several lanes. While the current phase uses change cadence, the strip drops the review pill,
because no phase review runs until the gate.

With the Herdr runner, tokens and spend come from each harness's own session store rather than a screen capture. After
every prompted turn the runner reads that store and reports only the delta since the prior turn. A cost the harness
recorded is used as given; a harness that records tokens but no cost, such as Claude Code or Antigravity, is priced from
the models.dev catalog. An empty model key, as Antigravity's transcript returns today, is priced at the model the agent
launched with. A fresh agent starts a new baseline, and so does a store whose newest session changes, as after a
`/clear` in an OpenCode pane. Claude's session is pinned, so a `/clear` there leaves the run's log behind and later
turns report their active time only. A store that cannot be read prints one warning and leaves the turn with its active
time but no tokens or spend. A pending turn that a resume settles in its live agent records no usage, because the
session pin lives only in the run's original process.

**Conflict forecast.** After each checkpoint the binary compares the checkpoint with the base branch's local tip. When
they would conflict, the telemetry strip shows one warning-tone line: `⚠ conflicts with main in 2 files: a.go, b.go`. A
clean forecast draws nothing. The line comes from the feed's saved `forecast`, so the panel never runs git; the base
sync still does the real merge before the final gate.

**Alert banner.** A stopped or failed run, or a live agent that reports `blocked`, puts an alert banner between the
progress bar and the telemetry strip. It reads the feed's saved blocker first: `<Role> needs you`, the phase and task
when the blocker saved them, the agent's name, and the full question and remedy as wrapped text. **Open <role>** shows
the agent's own pane when it has one, and peeks at a sub-agent without one. A live hold replaces the heading with its
deadline (`Worker needs you · waiting 2m, gives up at 16:40`), keeps **Open**, hides **Resume**, and raises one
notification per hold; a pre-check hold reads `pre-check <name> failed · rechecking, gives up at 16:40`. A hold past its
deadline offers **Resume**; a headless request keeps its question, and an older run keeps its live-agent fallback. A
spent final review budget adds **Accept findings** beside **Resume**, sent the feed's command the same way.

**Phase stream.** Below the header, the feed's phases form one ascending list. The feed already includes a phase that
only a lane names, so the panel draws it without merging lanes itself:

- A contiguous run of completed phases folds into one summary row, for example
  `✓ Phases 1–13 · 53/53 tasks · 31m · 980k tok · $0.68`. A completed parallel lane that has not landed yet adds
  `· 2 unlanded`. A `· N reviewed` count names only phases whose review ran, including sequential phases under `phase`
  or `task` cadence, so change-cadence phases do not pretend to have one. Click the row to expand its phases.
- A contiguous run of untouched phases folds into one queued row, for example `○ Phases 18–35 · 0/42 tasks`. Click it to
  expand.
- Every active or blocked phase stays inline at its numbered position as its own card, including a lane that finished
  its tasks and is only waiting to land in design order.

The binary decides each phase's state and the folded segments, and the panel draws them. The panel does not work out
phase state or group totals; `status --json`, `watch`, and the panel therefore agree by construction.

Compact `C:<level>` and `R:<level>` chips label a rated part: on a folded done or queued row when every phase in that
segment shares one complexity or risk, on each phase card, and on each expanded phase row. `high` uses the warning tone
and the other levels are muted. Hover a phase or segment chip to read the reason that followed the level.

A phase card header shows a status dot, `Phase N: Title` with a duplicated `Phase N:` prefix stripped, its rating chips,
`done/total` tasks, the round, the phase's duration, tokens, and spend, a **Worktree** button while a lane worktree
exists, and any lane review pill. A row under the header carries one check pill per lane verify check; a failed pill
opens that check's log in the Document view as plain text. A phase under change cadence shows a muted `final review`
chip instead of a review pill, or `no review` when no reviewer will run for the change, so an approved phase is not
mistaken for a reviewed one. A parallel lane also shows its current task text. Click a review pill to open that lane's
newest verdict. The shared worker and reviewer lineup appears once above the stream with provider prefixes stripped from
model names; an agent pill repeats a model only when that lane overrides the first lane's lineup.

After the last phase, a **Final gate** card joins the stream when the run saved a final lineup. It shows the gate stage
as a status dot, a row of check pills for the gate's own verify, the reviewer pills, `from run` when those reviewers
came from the run's lineup, and a review pill that opens the newest final verdict. A failed gate check pill opens its
log as plain text.

**Agent pills.** Each active phase lists its agents as compact pills: a status dot, role (`Worker`, `Reviewer 1`), a
model override when one applies, the live status word, and that agent's active time, tokens, and spend. Click the pill
to peek at the agent. A `★` at the right pins the agent and gives the pill an accent border; `☆` means it is unpinned.
Click the glyph itself to toggle the pin, not the pill body. A blocked pill reads `needs you`.

**Sequential runs.** The same stream applies. The run's current phase opens as a card with its agent pills, and the
completed and untouched phases around it fold into summary rows. A role with no live terminal reads `not running`, which
is normal before a resume and after a run ends.

**Blocked flow.** The alert banner, the matching phase card, and the matching agent pill are highlighted. Press **Open**
to reach the exact agent: its native pane when it has one, or a peek when it is still a sub-agent without a pane. Answer
it, and the run keeps waiting in place; it continues by itself once the agent clears, with no new prompt and no
**Resume** to press. If the dialog stays until the hold deadline, the run stops and the banner offers **Resume**, which
settles the same turn. An explicit request from a turn that already ended keeps the saved question, so answer from the
transcript and resume. The panel sends the resume command to the run terminal when it is idle at a shell, else opens a
new tab.

**Actions.** A designed change that has never run gets a **Run** button in its header, which opens a `gv <slug>` tab and
starts `good-vibes implement <slug>` there. The button lands on the start screen. When the change resolves a pair, that
screen opens with its header focused, so `enter` starts the run with the pair; otherwise choose a mode and press `s`. A
stopped or failed run gets **Open** and **Resume** in its alert banner. **Proposal**, **Design**, and **Handoff** sit on
the change header. A review pill on a phase card, the Final gate card, or the sequential telemetry strip opens that
verdict, and a failed check pill on any of them opens its log in the Document view as plain text.

**Worktree.** The run's worktree gets its own button in the telemetry strip. When the run has a live wall it takes you
to the run's tab: a shared-tab wall selects the run's own space and tab, and an older separate-space wall selects the
space the panel claimed. With no live wall the button opens a space at the worktree folder. Each active parallel phase
gets a quiet **Worktree** button for its lane, and the button disappears once the lane has landed and its worktree is
removed. The next section covers what those open.

The panel refreshes when a project's `changes/` or `.good-vibes/` folder changes, with a 15-second fallback. If the feed
comes from a good-vibes that the panel does not know, the panel says so and names `good-vibes herdr setup`.

**Diagrams in documents.** The Document view draws a ` ```mermaid ` fence as a diagram. `mmdc` (mermaid-cli) renders it
to PNG in the system Chrome, in unified headless mode, and the view scales it to the pane; click it to open it full
size. Setup finds `mmdc` on its shell's `PATH` and records the renderer's absolute path and that `PATH`, so a launcher
that runs `node` through `PATH` works under the app's minimal one. Rerun setup after installing, upgrading, or moving
`mmdc`, or after a package manager changes its `PATH`; a `PATH` that differs from the one setup last saw leaves the
installed mod outdated until setup reruns. A PNG is cached by source and light or dark theme in `data/mermaid/` under
the app home, so an edit re-renders only the changed diagram, and files untouched for 30 days are pruned. A first render
takes a few seconds, one diagram at a time. A diagram that fails shows the error and its source. A mermaid example
inside another fence stays text, and a check's plain log is never split. Diagrams render only here.

Herdr owns the mod API and changes it between app versions. A mod error shows in `herdr-app status` and leaves the panel
empty; the run is not affected. Running `good-vibes herdr setup` after an app or binary upgrade fixes a stale panel.

Never run `herdr-app check` on `internal/herdr/mod`. It writes herdr.d.ts, gpui-kit.d.ts, and jsconfig.json into the
folder it checks, so on the source folder those files land in the tree and `//go:embed` picks them up. Use the `mod`
verify check instead; it installs the mod into a temp home and checks that copy, and it runs only when a mod file or the
installer changes.

## Progress in the multiplexer sidebar

This part needs no config. When the environment selects the multiplexer (`HERDR_ENV=1`, no `HC_TERMINAL_ID`):

- The pane title becomes `gv <slug>` while the run is active.
- The sidebar state label shows `working=p<phase> t<task> r<round>`, or `working=starting` before the first task.
- The pane metadata carries `change`, `run`, `mode`, `phase`, `task`, and `round` tokens. Agent sidebars can use them as
  `$change`, `$run`, and so on.
- A stop clears the working label, marks the pane `blocked=<reason>`, and raises a toast titled
  `good-vibes: <slug> stopped` with the same concise blocker question or generic block reason and the needs-attention
  sound. Status and the stopped report name the blocked agent and print `herdr agent focus <name>` for this shape.
- A finished run marks the pane `done=complete`. Completion does not raise a toast.

The sidebar is a second view of the same run. `implement.ui = auto` uses the interactive terminal dashboard on a
terminal; set `--ui plain` or `implement.ui = "plain"` if you want plain text log output.

For one screen with the details instead of the sidebar, run `good-vibes watch <slug>` in any terminal. It shows the
phase, the check line (`lint ✓ 2s · test ● 12s · build ○`), a failed check's log path and tail, the latest review, and
the log tail, and works with or without Herdr. See
[orchestrated runs](../concepts/orchestrated-runs.md#stopping-and-observing).

## Run agents

`implement.runner` defaults to `auto`. Inside the desktop app with the setup on (`herdr.app = "on"`), `auto` uses the
Herdr runner. Everywhere else, including the multiplexer, it spawns a child process per turn. To force it, set the
runner:

```toml
[implement]
style = "orchestrated"
profile = "careful"
runner = "herdr"        # "auto" is the default; "herdr" forces agent turns
herdr_split = "right"   # multiplexer only: "right" or "down"
```

`runner = "herdr"` also works in the multiplexer, where `auto` stays headless because there is no panel and agents would
end with the run's terminal. `good-vibes implement <slug> --print` shows the resolved UI and settings without starting a
run.

Then start the run the same way from either Herdr:

```sh
good-vibes implement rate-limit-api --profile careful
```

In the desktop app, the binary first opens the run's **wall**: it records the run terminal's space, tab, and pane and
opens no agent panes. A pane opens when an agent's turn starts, splits to the right of the run pane, and shows that
agent with `herdr-app` while your focus goes back where it was. When the turn settles cleanly, the pane closes and the
agent keeps running as a hidden sub-agent, so its conversation is ready for the next turn. A blocked turn keeps its pane
open so you can answer it beside the dashboard; that pane closes once the answer settles cleanly. A clean run finish
closes any pane still open. Concurrent active agents stack below the first pane, up to 6 open at once; further agents
keep running hidden. All lanes of a parallel run share one wall; the agent names carry `-phase<n>`, and each lane's
turns open their own panes. `herdr_split` does not apply.

The wall lives in the space and tab you started the run from, not a space of its own. Ephemeral panes carry `gv.run`,
`gv.change`, and `gv.role=slot` labels; your run terminal carries the run label too, so it is never taken for a pane.
The first agent splits the run pane by its explicit ID rather than whatever pane you are viewing, so switching tabs
while a run works does not send agents into the wrong tab.

When a lane finishes or a new lineup drops a role, the runner stops those agents and releases their panes. On a stop (a
blocked agent, a failed check, or a cancel), open panes stay so the last frames stay visible. A resume shows an agent in
its open pane when the role still has one, or opens a fresh pane beside the run terminal. The wall and its open panes
are saved in the run record (`.good-vibes/runs/<id>/state.json`) with `run_tab`, and a resume clears stale placeholders
a crashed run left behind. Closing the whole tab ends the run terminal as well, so cancel from the dashboard rather than
closing its tab.

Resume keeps your view too. Each pane takes a focus snapshot before it shows the agent and puts back the space, tab, and
pane you had selected. A resumed run anchors its wall on the terminal you resume from, so the panes open beside that
terminal. The panel's **Worktree** button is the way back to the run's saved space and tab from elsewhere.

If the wall cannot open, `herdr-app` is missing, or the run terminal has no pane the app can find, the binary warns once
and leaves the agents as sub-agents in the run's tab. A split or show that fails warns and leaves the next activation
free to retry. The dashboard stays status-only, so a failed pane costs the native pane, not a blank inspector. A display
failure never stops a run. good-vibes owns run status: plan, roster, gates, checks, history, and spend, while Herdr owns
live agent output; each role's native terminal sits beside the run terminal in the run's own tab.

### Focus while agent panes open

Herdr's `terminal.show` moves the window to the agent's space, tab, and pane. The runner takes a small snapshot first
and restores only the fields that changed, in space → tab → pane order. If you were already watching the pane, no
restore commands run. A pane that cannot read the snapshot is not opened and warns rather than moving your view; a pane
that is visible but cannot restore focus warns and stays open, so the open-pane table and the run result stay intact.
Showing the same agent in the same pane is memoized, so a continued turn makes no app calls; a warm-spare adoption
reuses the role's pane when it is still open. This applies to the shared-tab grid and to an older separate-space wall.

Placement is best effort, not a Herdr transaction: a very fast manual switch during the swap may still be overridden.
Dashboard keys never call these app commands. Clicking, focusing, peeking, and zooming native agents remain Herdr's.

In the multiplexer, the binary creates one pane per role in the run worktree. Agent panes split from the run pane and
never take focus, so your cursor stays where it was; `herdr_split` picks the direction.

In both shapes the run's terminal output still streams, and the run reports its phase, task, and round. The start screen
runs before the run and before a resume. It can set every phase's agents up front; the saved roster then runs the
boundaries without a prompt. Use `--pick-phases` for the interactive boundary picker, or `--no-pick` and
`--worker`/`--reviewer` to skip the screen. The picker covers the final gate too; see
[Final gate](../concepts/orchestrated-runs.md#final-gate) for its title, resume, and dismissal behavior. A changed
lineup starts fresh final agents; an unchanged one keeps the conversation it had.

Each agent is named for its change, role, and phase, for example `rate-limit-api-worker-phase1`,
`rate-limit-api-reviewer-phase2`, or `rate-limit-api-reviewer-1-phase2` when the phase has more than one reviewer. The
final gate drops the phase suffix: `rate-limit-api-final-worker` and `rate-limit-api-final-reviewer`. A run with no
change slug falls back to `gv-worker-phase1`. A phase that swaps a role's harness, model, or effort keeps the same agent
name; the runner stops the old agent and starts the new one under that name, so the old conversation does not carry
over. The same holds for a final lineup changed in the start screen or the boundary picker: changed roles restart under
the `final-worker` and `final-reviewer` names, and unchanged roles keep their conversations.

Herdr caps agent names at 32 characters. When the full name would exceed the cap, the runner shortens the change slug
and adds a four-character hash of it, keeping the role and phase suffix whole: `tui-implement-view-reviewer-phase1`
becomes `tui-impleme-4697-reviewer-phase1`. Two long slugs that share a prefix still get distinct names.

The runner gives each live agent a session token and hands it back with every turn. A turn that passes the token back,
such as a fix round within one task, reuses the agent and its conversation. A turn that starts a new session, such as
the next task, the handoff, or a new task's reviewers, stops the agent and starts a fresh one under the same name. In
the desktop app that is `hc kill`, a wait for the terminal to finish, then `hc rm`; in the multiplexer it closes the
pane. Expect a few seconds of agent startup per task. A startup dialog in the new agent blocks the turn like any other
dialog.

The runner also keeps Herdr's notes out of the prompt. Its `hc send` and `hc wait` calls drop `HC_TERMINAL_ID`, so
`herdr-core` sees a parent-process caller and adds no `<hc from="...">` tag. `hc run` uses --no-notify, and child agents
still inherit `HC_TERMINAL_ID` so they stay attached to the run terminal.

Before the next fresh turn, the runner warms a spare under the role's alternate name: the same name with `-b` at the
end, shortened together so both fit the cap, as in `rate-limit-api-worker-phase2-b`. The spare runs as a hidden
sub-agent without opening a pane. It carries `gv.warm=1`, and the panel joins a role only to the live agent without that
label, so the spare never appears in an agent pill or the alert banner. The turn that adopts it clears the label, shows
the spare in the role's open pane, and stops the old agent; a mismatch stops the spare and starts fresh as before.
`hc ls` shows the spare with its label until either happens.

Herdr reports a new agent idle before its program can take input, so the desktop-app runner does not trust that status.
It reads the agent's screen until it holds still for 3 seconds (30 seconds at most), then sends the first prompt. After
each send it waits at most 30 seconds before checking that the turn began. If the agent is idle and Herdr's turn counter
has not moved, the prompt was lost: the runner sends it once more, and a second loss fails the turn with an error
instead of waiting out the call timeout.

The token is not a harness session ID and lives only in the run's process. A resumed run drops the saved tokens, so each
role's next turn starts a fresh agent with the design and handoff in its prompt. A turn that was already running when
the run stopped is the exception: the resume settles it in its live agent.

Each app agent also carries labels, which are what the panel joins on: `gv.run`, `gv.change`, `gv.role` with the base
role (`worker`, `reviewer-1`), and `gv.team=p<n>` when it works a lane. The name also carries the change, role, and
phase so a person can find an agent without cross-referencing labels. In the multiplexer, a lane's role keeps the phase
suffix (`worker-p3`) so two lanes never share a pane.

### When a turn is done

An agent can end its turn while work it started is still running, such as a test run in the background or a timer that
wakes it later. In the desktop app, the runner does not count the turn as finished from the harness's idle status alone.
Every hosted turn's prompt names a done file inside the lane worktree, such as
`.good-vibes/runs/<id>/turns/worker-p1-t1-a1.done`. When everything the turn asked for is finished, the agent writes
that file last. The runner clears an old copy before each prompt, so a stale file cannot end a new turn.

After the file appears, the runner checks once more, one poll later. If the agent is still idle and Herdr's turn counter
has not moved, the turn is finished and checks can run. If the agent woke again, the runner waits for that turn and
checks again, so a done file followed by more work does not let verify race it. A turn that needs a person writes the
block request instead; that file also ends the turn, and the lane holds as a question until the person answers in the
pane, or stops once `implement.wait.timeout` passes.

An agent that sits idle without either file for 3 minutes is nudged with a turn that names the done file and asks it to
check anything it started. Each nudge warns once, naming the agent and its count. After five nudges the turn fails with
an error naming the role, agent, and file, and checks do not run; a resume starts the count over.

The file's contents are not parsed. A turn with long background work should end and let the runner wake or ask it rather
than write the file early. The multiplexer does not read turn files.

### Find the agents

In the desktop app, an agent appears in the run tab's pane beside the dashboard while its turn runs, and that pane
closes when the turn settles. An older separate-space wall shows the same agents in its recorded worktree space and tab
instead; the panel's **Worktree** button selects that space. Both locations use the same ephemeral panes and
`gv.role=slot` labels, and each pane restores whatever view you had before it showed an agent.

The agents are also listed as sub-agents of the run terminal, and the panel names each one by role in its agent pills or
rows. `hc ls` lists them with their status, and `hc get rate-limit-api-reviewer-1-phase2 --json` shows the terminal, its
labels, and its status. Use the panel's agent pills or an open pane to peek at, pin, or zoom one. In an older
separate-space wall, the panel's Worktree button is the reliable in-app way to reach those panes.

In the multiplexer, ask Herdr for the agents in the session, then jump to one:

```sh
herdr agent list
herdr agent focus rate-limit-api-reviewer-1-phase2
```

A good-vibes agent name has three parts: the change slug, the role, and the phase. `rate-limit-api-worker-phase2` is the
worker in phase 2, `rate-limit-api-reviewer-1-phase2` is the first of several reviewers, and
`rate-limit-api-final-reviewer` is a final gate reviewer. A phase with one reviewer drops the number:
`rate-limit-api-reviewer-phase2`. Names stay within Herdr's 32-character cap; an over-long slug is shortened and tagged
with a hash of the full slug (`tui-impleme-4697-reviewer-phase1`). The stop reason names an agent the same way, so you
can find or focus it by that name. Run `herdr agent` or `hc --help` for the full list of commands; Herdr owns them.

### When an agent blocks

An interactive agent may ask for permission or wait for an answer, including a startup dialog such as a folder-trust
prompt. The binary sees `blocked`, saves a `blocked` hold, and leaves the run `running`. The panel banner names the
agent, **Open**, and the deadline, and one notification arrives. A new agent that reports `blocked` gets up to 10
seconds to clear it first, because some programs, such as Antigravity, report `blocked` while they log in.

1. Open the agent and answer it. In the desktop app, press **Open** in the alert banner, or use the highlighted agent
   pill or row. In the multiplexer, open its pane. A running turn finishes; a startup dialog just gets out of the way.
2. Let the run continue. It settles the same turn and sends no new prompt. A startup dialog that kept the prompt from
   arriving sends it now. A second question stays in the same hold under the first deadline.

If the dialog stays until `implement.wait.timeout` (default `30m`), the run stops the way it did before holds and the
banner offers **Resume**. `implement.wait.timeout = "0s"` stops on the first block at once. A resume settles a turn that
was already running instead of sending its prompt again. A dialog that appears while an earlier turn settles holds like
any other: the person answers it, and the prompt is sent once after they do. To avoid permission prompts, set
`[implement] permissions = "yolo"`; the binary warns, so accept the risk.

### Layout and logs

In the desktop app, `implement` draws the live terminal dashboard by default (`implement.ui = "auto"`). With the Herdr
runner beside it, the dashboard is status-only, because the agent panes carry the live agent output: full-width plan,
active lanes, the `COMPONENTS` table (agent rows, then a verify row with failure tails while a check runs or fails), any
open `REVIEW ISSUES`, and the Cost & Stats band. Tool labels stay muted so failures and passes stand out. It draws no
Live Inspector, Focus Mode minimap, pin star, or numeric hotkey. `l` swaps the status view for the full Event Log and
back, `esc` closes the log again, `q` or Ctrl-C stops the run, and the other dashboard keys do nothing because Herdr
owns native agent navigation. On a narrow terminal the same status stacks as the compact plan, lanes, the `COMPONENTS`
table, top review issues, and a one-line cost summary; the Event Log is behind `l` there too. A headless run inside the
app, and a Herdr run in the multiplexer, keep the full dashboard with its Live Inspector. The start screen still runs
first so you can pick agents. Pass `--ui plain` or set `implement.ui = "plain"` when you want a short log of phase,
task, verify, and review lines instead.

In the multiplexer, panes split in the configured direction. A profile with a worker and three reviewers makes small
panes; rearrange them as you like, or use `herdr_split = "down"` to stack them instead.

In the desktop app, the wall opens one pane per active agent beside the run pane: the first splits to the right of the
dashboard and later concurrent agents stack below, with at most 6 open at once. Panes open and close with turns, so the
layout follows the work rather than holding fixed slots. Zoom any pane you care about, or use the panel's agent pills.

Multiplexer panes stay open when the run ends so you can read the last turn. Desktop-app panes close when a turn settles
cleanly and when the run finishes; a stop keeps the panes that are open so you can see where it stopped, and a blocked
agent keeps its pane open for your answer. Closing the run tab closes the dashboard too, because the dashboard is the
run terminal. Each turn's recent output is copied to its transcript in `.good-vibes/runs/<id>/`. That is a tail, not a
byte-for-byte log; the terminal keeps the full view.

### Worktree spaces

A current run keeps its agents in its own tab, so the panel owns no space for it and never renames or closes the project
space you started from. It only tracks spaces it opened. The **Worktree** button in the telemetry strip selects the
run's space and tab without recording anything, which lands you in the run's tab; a run with no live wall opens a space
at the worktree folder. Lane worktrees from a parallel group still open on their own phase cards, and the panel closes a
lane space once its worktree is gone.

An older run may have opened a separate **worktree space** at its own worktree, nested under the repo in the spaces
sidebar. That wall keeps working as it did: the panel records it as the run's worktree space, renames it `gv <slug>`
once when Herdr has not already named it, and closes it after `good-vibes commit <slug>` removes the worktree, leaving a
record so it does not open again. Its space shows the run's branch, ahead and behind counts, and uncommitted changes,
with Files and Changes panels showing the run's diff live. A resume of such a wall stays in that space rather than
moving it.

**Do not use Herdr's own Remove worktree on a live run's space.** That command deletes the worktree the run is using,
and the run then stops because its worktree is gone. End a run with good-vibes: answer the blocked agent and resume, or
land the work with `good-vibes commit <slug>`. Treat a run's worktree space as a view of the worktree, not as a way to
manage it.

## Requirements

- The display reports inside either Herdr. In the desktop app it needs `hc` on `PATH` for labels; the status record
  works without it. In the multiplexer it needs `HERDR_ENV=1` and `HERDR_PANE_ID`, and `herdr` on `PATH`. Outside both
  it is inert.
- The runner needs the desktop app (`HC_TERMINAL_ID`) and `hc` on `PATH`, or a multiplexer pane (`HERDR_ENV=1` and
  `HERDR_PANE_ID`) and `herdr` on `PATH`.
- The panel needs the desktop app and a `good-vibes` on `PATH` that the app's shell can find, because it reads each
  project through `good-vibes status --json`. Setup writes the mod; `herdr-app` on `PATH` only adds the
  `herdr-app check` step.
- Diagrams need `mmdc` (`npm i -g @mermaid-js/mermaid-cli`) and Chrome or Chromium. Setup pins the renderer's absolute
  path and the `PATH` it ran with, so rerun `good-vibes herdr setup` after installing, upgrading, or moving `mmdc`;
  without that, the Document view shows the error and the diagram's source and everything else works.
- A failed display report prints one warning and never changes the run. A failed runner call stops the run, because the
  turn did not happen. A mod error or a broken feed leaves the panel empty and does not touch the run.
- The runner supports `agy`, `claude`, and `opencode`. The `generic` harness has no Herdr agent kind. OpenCode v2's
  full-screen command has no model, agent, or effort flag, so an interactive OpenCode agent runs on OpenCode's
  configured default model and prints one warning; a read-only OpenCode reviewer stops with an error. A role's
  `#<effort>` is ignored for an interactive OpenCode agent and the same warning names it; Claude still honors
  `--effort`. Use the headless runner for those roles, or use Claude or Antigravity when the effort matters.
- The Herdr runner reads usage from the harness's own store. Claude Code is pinned to the session the runner started.
  OpenCode and Antigravity have no usable pin, so the runner reads the newest session for the worktree; another person
  running the same harness in that worktree at the same time would mix their spend into the run. An Antigravity `/model`
  switch is priced at the model the agent launched with, because its transcript records no model. A pending turn settled
  by a resume has no usage, and a store the runner cannot read costs one warning and the turn's tokens.

See [orchestrated runs](../concepts/orchestrated-runs.md) for the loop and its limits.
