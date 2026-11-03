# Design: A good-vibes panel for the Herdr app

## Context

- `internal/herdr/target.go`: `Detect` is the single environment seam. `HC_TERMINAL_ID` means the desktop app
  (`TargetCore`), `HERDR_ENV=1` with a pane id means the multiplexer, else none. This change adds no new detection;
  every new behavior keys off `TargetCore`.
- `internal/herdr/core.go`: `CoreDisplay` writes OSC 7501 records on the run terminal. The message is
  `p<phase> t<task> r<round>`. `labelOnce` sets `gv.change` and `gv.run` on the run terminal once per process.
- `internal/runner/core.go`: `coreHost.start` runs each agent with `hc run --bg --name <gv-...> --cwd <worktree>` and
  the labels `gv.run` and `gv.harness`. Agents are children of the run terminal, so they live as long as that terminal's
  shell, not the good-vibes process. A resume in the same shell finds them again.
- `internal/runner/runner.go`: `agentNameWith(role, runID, signature)` builds `gv-w-3f2a1c` names. The name is not a
  stable join key for a panel, because the hash changes with harness and model.
- `internal/watch/watch.go`: `watch.Load` builds a `Snapshot` (position, names, verify, latest review, nits, log tail)
  from a run's state and files. It is the existing reader of run folders and the base for the feed.
- `internal/orchestrate/state.go`: `Run` persists status (`running`, `stopped`, `done`), stop reason, `Pending`, roles,
  roster, worktree, and branch in `.good-vibes/runs/<id>/state.json`. Approved tasks carry duration and spend in their
  checkpoints (`PlanTask`).
- `internal/cli/change_cmds.go`: `status` prints a table or one change as text. There is no machine-readable output.
- `internal/cli/implement.go`: `resolveUI` already picks plain output when `runner = "herdr"` and `ui = "auto"`. The
  start screen runs before the run in every UI mode.
- `internal/config`: config merges defaults, user, project, local, env, and flags. Nothing writes the user config today;
  `init` writes project files only.
- Run worktrees live at `<project>/.good-vibes/worktrees/<slug>` as linked git worktrees. Herdr's `spaces` mod nests a
  space under its repo by asking git for `--git-common-dir`, so these worktrees already nest correctly. No move to
  `~/.herdr/worktrees` is needed.
- Herdr mods are JavaScript under `~/.config/herdr-app/mods/<name>/` (or `$HERDR_APP_HOME/mods`). They hot-reload on
  save, read live data (`terminals()` with labels and parent, `agents()`, `spaces()`), run app commands with `run`, run
  programs with `exec`, and watch folders with `watchFolder`. `herdr-app check <dir>` validates a mod without a window.
  The app writes `herdr.d.ts` and `gpui-kit.d.ts`; they are the API truth and change between app versions.
- `parallel-phases` has closed (`adr-parallel-phases`). Lanes run in worktrees at `.good-vibes/worktrees/<slug>-p<n>` on
  branches `<run-branch>-p<n>`, live only while their group runs, and are removed when the group lands. A lane's roles
  carry the phase as a suffix (`worker-p3`, `reviewer-1-p3`); `rolePrefix` in `internal/runner/runner.go` keeps that
  suffix in agent names. The feed and labels below split it into a base role and a team.
- Herdr mods can import local files (`import ... from "./x.js"`), as the shipped `win98` and `ai-usage` mods do. The mod
  uses that to give each later phase its own file.

## Approach

Four pieces: a JSON feed, richer core reports, the mod, and the setup flow. The binary owns all knowledge of changes and
runs; the mod only draws the feed and live Herdr data, and acts through app commands and good-vibes commands.

### 1. The feed: `good-vibes status --json`

`status --json` prints one document for the project. `status <slug> --json` prints the same shape with one change.

```json
{
  "version": 1,
  "project": "/abs/project",
  "changes": [{
    "slug": "herdr-panel", "title": "...", "status": "implementing",
    "accepted": true, "tasks_done": 5, "tasks_total": 12,
    "phases": [{"number": 1, "name": "...", "tasks_done": 2, "tasks_total": 2}],
    "files": {"proposal": "/abs/...", "design": "/abs/...", "handoff": "/abs/... or null"},
    "run": null
  }]
}
```

`run`, when present, holds: `id`, `status`, `stop_reason`, `pending`, `phase`, `phase_name`, `task`, `task_text`,
`round`, `max_rounds`, `verify`, `review` (`reviewer`, `verdict`, `blockers`, `nits`, `file`), `started`, `updated`,
`elapsed_seconds`, `cost_usd` (null when no harness reported spend), `worktree`, `branch`, `terminal` (the run terminal
address the run last reported from, or null), `resume` (the exact command to resume it), and `roles`: one entry per role
with `role` (`worker`, `reviewer-1`, ...), `harness`, `model`, and `team`. `team` is the lane's phase marker (`p3`),
split off a lane role such as `worker-p3`, and empty without lanes. `role` is always the base role.

The feed is built in a new `internal/feed` package from `change.Store`, `orchestrate.Store`, and `watch.Load`, so the
run-folder parsing stays in one place. `version` bumps on any breaking change; the mod refuses a version it does not
know and says to run setup. Paths are absolute so the mod never joins paths. Errors in one change (a bad design) become
`"error": "..."` on that change, not a failed command.

The run terminal address needs to be saved: `CoreDisplay` already knows it, so the run records `HC_TERMINAL_ID` in
`state.json` as `terminal` when the target is `TargetCore`. A resume from another terminal overwrites it.

### 2. Richer core reports

- Every agent started by `coreHost.start` gets `gv.role=<base role>`, `gv.change=<slug>`, and `gv.team=p<n>` when it
  works a lane. The runner derives the base role and team from one unexported helper that splits a `-p<n>` role suffix.
  The feed takes `team` from the run state's lanes instead, since the lane rules below keep the two lanes free of shared
  new code. Both emit the same `p<n>` format, pinned by tests. The panel joins agents to roles through `terminals()`
  labels, never through names.
- The run terminal gets `gv.project=<abs project dir>` next to `gv.change` and `gv.run`, so a terminal says which
  project it belongs to. The panel follows the active space instead of using the label for discovery.
- The run terminal's status message becomes `p3 Name · t2 Task text · r1/2`, clipped to the record limit by the existing
  `clip`. The title stays `gv <slug>`. The older multiplexer's 80-character pane label keeps its short `p<n> t<n> r<n>`
  form.

### 3. The mod

The mod source lives in the repo under `internal/herdr/mod/` and is embedded with `go:embed`. `mod.json` is
`{"place": "none"}`: the mod is a side panel like Files, Changes, and GitHub, placed by a `good-vibes` block in a
layout's `panel-body` stack, not a block of its own. On its first panel start it claims its place in `workspace.panels`
once, so a tab bar that draws panel buttons can offer a toggle. The layout still decides where the block sits. The
folder name is `good-vibes`.

The mod is split into files so later phases can work on it in parallel without touching the same lines:

| File | Owns | Filled by |
| --- | --- | --- |
| `mod.json`, `main.js` | entry point; picks the view, wires the modules | install phase (stub), panel phase |
| `feed.js` | finds the active project, runs `status --json`, watches folders | panel phase |
| `panel.js` | changes list, run card, team rows | panel phase |
| `actions.js` | `runButtons(change, run)` returns buttons; Run, Resume, document buttons | actions phase |
| `document.js` | the Document view | actions phase |
| `spaces.js` | `syncSpaces(feed)`, `worktreeButton(run)` | spaces phase |

The install phase ships a stub: `mod.json` and a `main.js` that shows "good-vibes panel loading". It is enough to build
and test install, hashing, and `herdr-app check`. The panel phase replaces it and adds `actions.js`, `document.js`, and
`spaces.js` as stubs that return no buttons, render nothing, and do nothing, already called from `main.js` and
`panel.js`. After that, the actions and spaces phases each change only their own files.

One mod, two views, picked by `props()`:

- **Panel** (no `file` prop). Follows the active space: the project at the focused terminal's folder, else the active
  tab's first terminal, else the space folder. A run worktree space maps back to its project. It runs
  `good-vibes status --json` through `exec` for that one project and skips a folder that is not a good-vibes project. It
  refreshes on `watchFolder(<project>/.good-vibes)` and `watchFolder(<project>/changes)` with a 500 ms debounce, plus a
  15 s timer as a fallback. Changing spaces switches the project. Live agent state is not polled; it comes from
  `terminals()` and `agents()`, which re-render the mod on change.
  - Changes list: slug, title, status, progress bar from `tasks_done/tasks_total`. Proposed changes show "waiting for
    accept".
  - Run card for the selected change: phase and task names, round, verify, review verdict with counts, elapsed, spend,
    stop reason. A stopped or done run shows its saved status, so the card outlives the badge.
  - Team rows: one per role, joined to a live terminal by `gv.run` + `gv.role`, grouped by `gv.team`. Each row shows
    role, harness and model, and the live status color. Click: `terminal.peek`. Pin: `terminal.pin`. A role with no live
    terminal shows "not running".
  - Blocked: when `run.pending` names a role, or a joined agent reports `blocked`, that row is highlighted with Peek and
    Resume.
  - Calls `setAgentOrder` only for its own rows when it is focused, so it does not steal `agent.next` from the shipped
    agents list otherwise.
- **Document** (`{file}` prop). Renders the file with `TextView.markdown` and reloads it on `watchFolder` of its folder.
  Drops a leading YAML front matter block, which the viewer would otherwise draw as a rule and heading. Opened with
  `pane.split {direction: "right", mod: "good-vibes", props: {file}}`.

Actions:

- **Run** (designed change, no run):
  `tab.new {name: "gv <slug>", folder: project, argv: ["good-vibes", "implement", slug]}`. Herdr runs argv in the
  person's shell, which stays after the run exits, so agents stay alive for a resume.
- **Resume** (stopped or failed run): if `run.terminal` is live, idle, and its program is a shell,
  `hc send <terminal> "<run.resume>"` (it pastes the command and presses Enter), so the resume runs where the agents
  are. Otherwise `tab.new` with the resume argv, as for Run.
- **Design / Handoff / Review**: open the Document view on that file.
- **Worktree**: select the space whose folder is the run worktree, or open it (below).

Worktree spaces: when the feed shows a `running` run and no space has a terminal whose `cwd` is inside its worktree, the
mod runs `space.new {name: "gv <slug>", folder: worktree}` once per run id. It records opened run ids under the shared
key `good-vibes.worktree-spaces` before running the command, so two copies of the mod do not both open one, and a person
who closes the space does not get it back. Lane worktrees from parallel phases open only from the Worktree button, not
automatically, to avoid one space per lane. When a space the mod opened points at a folder that no longer exists
(good-vibes removed the worktree), the mod closes it with `space.close {id, confirmed: true}`. The mod never closes a
space it did not open. Lane worktrees are removed when their group lands, so a lane space the person opened closes then;
the spaces phase checks this case by hand.

### 4. Install and setup

New `internal/herdr/install.go`:

- `ModDir()`: `$HERDR_APP_HOME/mods/good-vibes`, else `~/.config/herdr-app/mods/good-vibes`.
- `Install(version, force bool)`: writes the embedded files, `main.js` last (Herdr reloads on save, and a partial set
  keeps the old build running). Then writes `.gv-install.json` with the good-vibes version and a hash of each file.
  Hidden files do not trigger reloads. An update deletes files the previous record lists that the binary no longer
  ships; `--force` also deletes unrecorded files, so a replaced mod ends up matching the new record.
- Before overwriting, compare the files on disk with the recorded hashes. A mismatch means the person edited the mod;
  refuse without `--force` and say so.
- `Check()`: runs `herdr-app check <dir>` when `herdr-app` is on `PATH`; a failure is returned with the tool's output. A
  missing `herdr-app` skips the check with a note.
- `State()`: `missing`, `current`, `outdated`, or `edited`. Files the app generates (`herdr.d.ts`, `gpui-kit.d.ts`,
  `jsconfig.json`) and `.DS_Store` are ignored, because `herdr-app check` writes them after install.

New `[herdr]` config section:

```toml
[herdr]
# ask offers the native Herdr app setup once; on keeps it installed and current; off never asks.
app = "ask"
```

New runner value `implement.runner = "auto"`, the new default: `herdr` when the target is `TargetCore` and
`herdr.app = "on"`, else `headless`. The multiplexer stays `headless` under `auto`; set `herdr` explicitly there, as
today. The CLI resolves `auto` to a concrete value before the run starts, so `orchestrate`, `resolveUI`, and the saved
run settings only ever see `headless` or `herdr`.

Setup writes one key to the user config: `herdr.app`. The writer is a small line editor in `internal/config`
(`SetUserKey`), not a decode and re-encode, so the person's comments and order survive. It handles a missing file, a
missing `[herdr]` table (appended), and an existing `app =` line in that table (replaced). Anything else, such as a
dotted `herdr.app` key at the top level or an inline table, makes it stop and print the line to add by hand.

Commands:

- `good-vibes herdr setup [--force]`: install or refresh the mod, check it, set `herdr.app = "on"`.
- `good-vibes herdr remove`: delete the mod folder (only when not `edited`, or with `--force`) and set
  `herdr.app = "off"`.

The ask: `implement` in `TargetCore`, with `herdr.app = "ask"` and an interactive terminal, asks before the start
screen: `Set up good-vibes for the Herdr app? It adds a run panel and runs agents as Herdr sub-agents. [Y/n]`. Yes runs
setup, then continues with the resolved runner. No sets `herdr.app = "off"`. Without a terminal it prints one line
naming `good-vibes herdr setup` and continues. With `herdr.app = "on"`, `implement` refreshes an `outdated` mod without
asking and warns about an `edited` one; it never fails a run over the mod.

### Lighter run terminal

With the runner resolved to `herdr`, `resolveUI` already picks plain under `ui = "auto"`. This change adds one line at
the start of a plain run in `TargetCore` with the mod installed: `Run details are in the good-vibes panel.`
`--ui dashboard` still forces the dashboard. The start screen is unchanged.

### Phase order and parallel groups

The TODO uses three parallel groups. Only the panel waits on all of the base work; the guided setup needs only the
install code, and the actions and spaces work need only the panel.

| Group | Phases | Needs |
| --- | --- | --- |
| `base` | feed; core labels; install and setup commands | nothing |
| `panel` | panel and team rows; guided setup and `auto` runner | `base` |
| `actions` | Run, Resume, and documents; worktree spaces | `panel` |

A last sequential phase writes the Herdr guide. `implement.teams = 3` runs every group at full width; `teams = 2` adds
one slot to `base`.

Rules that keep the groups merging cleanly:

- Lanes in one group own separate files. The mod split above covers the JS. In Go, the feed lane owns `internal/feed`,
  `internal/orchestrate` state, and the `status` command; the labels lane owns `internal/runner` and
  `internal/herdr/core.go`; the install lane owns `internal/herdr/install.go`, `internal/herdr/mod/`, `internal/config`,
  and a new `herdr` command file. Registering the `herdr` command is the one expected shared line.
- The feed and the labels both produce `team = p<n>` without sharing new code. The labels lane pulls the suffix split
  out of the existing `rolePrefix` in `internal/runner/runner.go`. The feed lane takes the phase number from the run
  state's lanes, which already know it, instead of parsing role strings. The fake-`hc` and golden tests pin the same
  `p<n>` format on both sides.
- Lanes update only reference docs for what they add: a `commands.md` section, a `config.md` row. Edits to separate
  sections merge cleanly. `docs/guides/herdr.md` and `docs/concepts/orchestrated-runs.md` change only in the final
  phase. No lane adds a doc or runs `good-vibes docs index`, so `docs/llms.txt` does not conflict.

### Rejected options

- **Herdr-path worktrees (`~/.herdr/worktrees/<repo>/<branch>`).** Herdr nests any linked worktree; moving ours buys
  nothing and splits runs from their project.
- **The binary opens worktree spaces through `herdr-app do`.** It adds a second app CLI dependency to the binary and
  cannot see whether a space already shows the folder. The mod sees `spaces()` directly.
- **Writing config with decode and encode.** It would drop the person's comments.
- **Parsing run files in the mod.** It copies Go logic into JavaScript, which `adr-herdr-app` rejected.

## Verification

- `go test ./...`, lint, `good-vibes check`, and `good-vibes docs lint`.
- Feed: golden tests over a fixture project with a proposed change, a designed change, a running run, a stopped run with
  `pending`, a done run, and a broken design. `version` is 1, paths are absolute, the broken change carries `error`, and
  `cost_usd` is null when no checkpoint has spend.
- Labels: fake-`hc` tests assert `gv.role`, `gv.change`, and `gv.team` on `hc run`, `gv.project` on the run terminal,
  and the named status message clipped at the protocol limit.
- Install: tests in a temp `HERDR_APP_HOME` cover `missing → current`, `outdated → current`, `edited` refused without
  `--force`, `main.js` written last, and `remove` refusing an edited mod. A test runs `herdr-app check` on the embedded
  mod when `herdr-app` is on `PATH` and skips otherwise.
- Config: `SetUserKey` table tests for no file, no table, table without key, table with key, comments kept, and the
  refused shapes.
- Setup flow: CLI tests with a `TargetCore` environment for yes, no, non-interactive, `on` with outdated mod, `off`, and
  `auto` runner resolving to `herdr` only with `TargetCore` and `on`.
- Live, by hand in the Herdr app (no headless app exists):
  1. Fresh home: run `good-vibes implement e2e-smoke` in the app, answer yes. The panel appears in the layout's side
     stack and toggles from the tab bar; the run uses sub-agents; the run terminal shows plain output and the panel
     line.
  2. Panel shows the change list and run card; team rows peek and pin; `herdr-app shot` for the record.
  3. A worktree space `gv e2e-smoke` appears nested under the repo with branch and diff counts; closing it does not
     bring it back.
  4. Force a block (permission prompt), see the row highlight, answer in the peek, click Resume; the run continues in
     the same terminal.
  5. Let the run finish: the card keeps `done` after the badge clears.
  6. Edit `main.js` by hand, rerun `implement`: a warning, no overwrite.

## Risks

- **The mod API moves.** Herdr is 0.1.x and rewrites its `.d.ts` files each start. A breaking change shows as a mod
  error in `herdr-app status` and an empty panel. Runs are not affected. `herdr-app check` in tests catches load errors
  on a machine with the app; setup prints the check output. The state check ignores generated files by exact name, so a
  new file name from a future app release looks like a hand edit until it joins that list.
- **`hc send` into the wrong program.** If the run terminal's shell is busy, sent text lands in another program. The mod
  sends only when the terminal's program is a shell and is not an agent; otherwise it opens a new tab.
- **Worktree space removal.** Herdr's own "Remove worktree" on a run's space deletes a live run worktree. good-vibes
  already stops when its worktree is missing; the docs warn to use `good-vibes` to end runs.
- **Feed cost.** `status --json` loads every change and run. Projects have a handful; the debounce and one exec per
  project keep it cheap. If it grows, add `--run` filtering.
- **Two writers of the user config.** A person editing the file during setup can lose a change. The writer re-reads
  before writing and writes atomically; the window is small.
- **A group that is not really independent.** Lanes find out only at landing, after spending their turns. The file
  ownership rules above, the stub modules, and keeping the guide out of the lanes cut the known shared files down to the
  `herdr` command registration line. An integration round handles anything left.
- **Parallel verify.** Three lanes run verify at once. `go test` and `herdr-app check` read the embedded mod and write
  only into temp folders; tests that install the mod use a temp `HERDR_APP_HOME`, never the real one.

## TODO

### Phase 1: Feed

Parallel: base

- [x] Add `good-vibes status --json` and `status <slug> --json` built in a new `internal/feed` package from the change
  store, run store, and `watch.Load`; take each role's `team` from the run state's lanes; record the run terminal
  address in `state.json`; golden tests over a fixture project, including a run with lanes; document the flag and
  schema in the `status` section of `docs/reference/commands.md`

### Phase 2: Richer core reports

Parallel: base

- [x] Split the `-p<n>` suffix out of `rolePrefix` into a helper, label core agents with `gv.role`, `gv.change`, and
  `gv.team`, label the run terminal with `gv.project`, and name the phase and task in the status message, with
  fake-`hc` tests for sequential and lane roles

### Phase 3: Install and setup commands

Parallel: base

- [x] Add the `[herdr] app` setting and `SetUserKey` in `internal/config` with table tests; document the setting in
  `docs/reference/config.md`
- [x] Embed a stub `good-vibes` mod under `internal/herdr/mod/`; add `internal/herdr/install.go` and
  `good-vibes herdr setup [--force]` / `herdr remove` in a new command file, with hash-guarded install, `main.js`
  written last, `herdr-app check`, and `herdr.app` set on setup and remove; tests in a temp `HERDR_APP_HOME`; add a
  `herdr` section to `docs/reference/commands.md`

### Phase 4: Panel and team rows

Parallel: panel

- [x] Replace the stub with `main.js`, `feed.js`, and `panel.js`: find projects, read `status --json`, refresh on folder
      changes, list changes, and show a run card with saved status after a run exits; add `actions.js`, `document.js`,
      and `spaces.js` as stubs already called from `main.js` and `panel.js`; checked with `herdr-app check`
- [x] Add team rows in `panel.js` that join live terminals by `gv.run` and `gv.role`, group by `gv.team`, peek and pin
  on click, and highlight the blocked role, checked with `herdr-app check` and by hand in the app

### Phase 5: Guided setup and the auto runner

Parallel: panel

- [x] Ask once from `implement` inside the app, remember yes or no, refresh an outdated mod when `herdr.app = "on"`, and
      warn about an edited one, with CLI tests for yes, no, non-interactive, outdated, and `off`
- [x] Add `implement.runner = "auto"` as the default, resolved in the CLI before the run, and print the panel pointer
  line in plain runs inside the app, with tests; update the `implement.runner` row in `docs/reference/config.md`

### Phase 6: Act from the panel

Parallel: actions

- [x] In `actions.js`, add Run and Resume buttons: Run opens a `gv <slug>` tab running `implement`; Resume sends the
  resume command to a live, idle run terminal or opens a new tab otherwise
- [x] In `document.js`, add the Document view, and in `actions.js` the Design, Handoff, and Review buttons that open it
      in a split pane beside the run

### Phase 7: Worktree spaces

Parallel: actions

- [x] In `spaces.js`, open a running run's worktree as a `gv <slug>` space once per run id, guarded by shared state; add
      the Worktree button for runs and lanes; close only mod-opened spaces whose folder is gone; check by hand that a
      lane space closes when its group lands

### Phase 8: Docs

- [x] Docs: update `docs/guides/herdr.md` and `docs/concepts/orchestrated-runs.md` for setup, the panel, team rows,
  worktree spaces (including the warning not to use Herdr's Remove worktree on a live run), and the `auto` runner

### Phase 9: Toggle-able panel

- [x] Set `mod.json` to `place: none`, add a panel icon, and claim the `workspace.panels` slot once from `main.js`.
      Update the install tests for the new file, the guide's panel section, and the close-out's live-check follow-up.
      Wire the dogfooding layout (`main-plus`) and tab bar (`tabs-plus`) to show the panel beside Files, Changes, and
      GitHub.

### Phase 10: Scope the panel to the active project

- [x] Discover the project from the active space: the focused terminal's folder, else the active tab's first terminal,
      else the space folder. Map a run worktree back to its project, refresh when the space changes, and show the
      project name in the header. Update the guide, design, proposal, and close-out.
