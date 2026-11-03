# Close-out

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
