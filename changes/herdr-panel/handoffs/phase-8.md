# Phase 8 handoff: Docs

## Done

- Rewrote `docs/guides/herdr.md` around the shipped app experience:
  - A **Set up the desktop app** section with the one-time offer, the `herdr.app` values (`ask`, `on`, `off`), the
    `good-vibes herdr setup` / `remove` commands, the mod folder, the edited-mod rule, silent refresh when `on`, and the
    optional `herdr-app check`.
  - The desktop progress section now describes the richer status message (`p3 Name · t2 Task · r1/2`) and the
    `gv.change`, `gv.run`, and `gv.project` terminal labels.
  - A **The panel** section: how it finds projects, the changes list, run card, team rows, blocked flow with Peek and
    Resume, Run/Resume/document buttons, Worktree buttons, refresh behavior, and behavior when the feed version or mod
    load is wrong.
  - The **Run agents** section leads with `runner = "auto"` and how it resolves inside and outside the app, while
    keeping `runner = "herdr"` as the explicit choice. It also documents the `gv.role`, `gv.team`, and `gv.change`
    labels the panel joins on, and why the agent name is not the join key.
  - Blocked steps now name the panel's highlighted row and **Resume** button. The layout section covers the lighter
    plain run, the `Run details are in the good-vibes panel.` line, and `--ui dashboard` as the override.
  - A **Worktree spaces** section: automatic `gv <slug>` space for a running run, lane spaces only from `Worktree p<n>`,
    closing when good-vibes removes the worktree, and the warning not to use Herdr's own Remove worktree on a live run.
  - Requirements now list the panel's need for `good-vibes` on the app shell's `PATH` and explain that a mod or feed
    problem never touches the run.
- Updated `docs/concepts/orchestrated-runs.md`:
  - Runner list leads with `auto` and explains CLI resolution; setup, agent labels, and the panel pointer line follow.
  - The blocked flow names the panel's Resume button.
  - The worktree section explains the run space and the Remove-worktree warning.
  - The stopping/observing section describes the new status message, labels, and what the panel draws.
- Regenerated `docs/llms.txt` for the changed guide summary.
- Verified:
  - `rumdl check docs/guides/herdr.md docs/concepts/orchestrated-runs.md` reports no issues.
  - `good-vibes docs lint` reports `ok`.
  - `good-vibes check` reports 0 errors and only the pre-existing `docs/guides/markdown.md` stale-source warning.
  - `go test ./internal/herdr/ ./internal/cli/ ./internal/feed/` passes (cached).
- No change found to the design's Approach or Risks, so neither was edited.

## Deviations

- Ran `good-vibes docs index`, which rewrote `docs/llms.txt`. The design kept the index out of the parallel lanes so
  they would not conflict; this final phase has to update it because the guide's summary changed.
- The guide says `implement <slug> --print` shows the resolved UI and settings, not the runner. `printRunPlan` resolves
  the runner but prints only the UI, roles, rounds, and plan, so naming the runner there would have been wrong.
- The guide describes the setup prompt as turning on the Herdr runner. Technically setup sets `herdr.app = "on"` and
  `auto` then resolves to `herdr`; an explicit `runner = "headless"` still wins. The wording matches the CLI prompt.

## Open issues

- The design's live checks are still for a person at a drawing app window: fresh-home setup and panel docking, team rows
  peeking and pinning, the nested worktree space with branch and diff counts, a forced block and Resume, the kept `done`
  card, and the edited-mod warning. The docs describe the intended behavior; phase 7 could only drive spaces from a
  fixture and did not see a real linked worktree or the Worktree button click.
- `good-vibes check` still warns that `docs/guides/markdown.md` has newer sources than its `last_verified`. That
  predates this phase and is untouched here.
- The guide and the concept both name Herdr's **Remove worktree** command. If a future app version renames it, both
  spots need the same edit.
- The panel's `good-vibes` on `PATH` requirement is inferred from `feed.js` calling `exec("good-vibes", ...)`. A GUI app
  launched outside a login shell may need its own `PATH` fix; the guide names the requirement but cannot fix it.

## Files touched

- `docs/guides/herdr.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/llms.txt` (regenerated)
- `changes/herdr-panel/handoffs/phase-8.md` (new)

## Next-phase notes

- This is the last phase. The change is ready for closeout.
- Before `good-vibes done`, a person should run the design's six live checks in the app and correct the guide if any
  behavior differs. The docs are the only place that claims those flows work end to end.
- Keep the guide's worktree-space rules in step with `internal/herdr/mod/spaces.js`: the automatic space is for
  `running` runs only, lane spaces are button-only, and the mod closes only spaces it opened.
- If lane worktree naming or the `good-vibes.worktree-spaces` record changes, the worktree sections in both docs need
  the same update.
- No Go code changed, so the embedded mod file set and the install tests are unchanged.

## Run log

- Mode:
- Checkpoints: task-12
- Verify: passed
- Rounds used: 1 of 2
