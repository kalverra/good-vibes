# Phase 5 handoff: Guided setup and the auto runner

## Done

- Added the one-time Herdr offer to `implement`:
  - Runs inside `TargetCore` before the start screen, after `--print` is ruled out, for both new and resumed runs.
  - With `herdr.app = "ask"` and a terminal, asks
    `Set up good-vibes for the Herdr app? It adds a run panel and runs agents as Herdr sub-agents. [Y/n]`.
  - Yes installs the embedded mod, checks it, writes `herdr.app = "on"`, and updates the in-memory config so the same
    run's auto runner resolves to `herdr`.
  - No writes `herdr.app = "off"` so the offer does not repeat.
  - Without a terminal, prints one line naming `good-vibes herdr setup` and continues.
- Added the `on` upkeep path:
  - `missing` or `outdated` mod: install/refresh silently.
  - `edited` mod: warn and leave it alone, naming `good-vibes herdr setup --force`.
  - Mod errors never fail a run; they print a `herdr:` warning and the run continues.
- Refactored `herdr setup` onto a shared `applyHerdrSetup(force, tolerateCheckFailure)`. The command keeps its strict
  check; the implement offer warns on a failed check so a remembered yes survives a broken app.
- Added `implement.runner = "auto"`:
  - New `config.RunnerAuto` constant, accepted by validation, and the default in `defaults.toml`.
  - `resolveRunner` picks `herdr` only for `TargetCore` plus `herdr.app = "on"`; every other host, including the
    multiplexer, gets `headless`. Explicit `headless`/`herdr` values pass through.
  - `withResolvedRunner` is applied at the start of `runOrchestrated` and in `printRunPlan`, before `resolveUI`,
    `orchestrate.Start`, and saved settings.
- Added the panel pointer: `Run details are in the good-vibes panel.` for plain runs inside the app when a mod is
  installed (including outdated or edited). The dashboard, a missing mod, and non-app runs stay quiet.
- Tests:
  - CLI tests for yes, no, non-interactive, `on` with an outdated mod, `on` with an edited mod, `off`, and outside the
    app.
  - Internal tests for yes/no updating the auto runner and for the pointer condition across UI modes and mod states.
  - Table tests for `resolveRunner`: app + on → herdr; ask/off/outside/multiplexer → headless; explicit values kept.
  - CLI tests that a plain in-app run prints the pointer and an outside-app run does not.
- Updated the `implement.runner` row in `docs/reference/config.md`.

## Deviations

- The offer's yes path tolerates a failed `herdr-app check`. The design says setup prints the check output and a run
  never fails over the mod; failing the offer would lose the remembered yes. The standalone `herdr setup` command still
  returns the check error.
- `herdr.app = "on"` also installs a missing mod, not only an outdated one. The config docs say `on` keeps setup
  "installed and current", so a deleted folder self-heals without asking.
- After a yes, `implement` updates `loaded.Config.Herdr.App` in memory. Without that, the same run would still see `ask`
  and `auto` would resolve to `headless` even though the mod was just installed.
- `resolveRunner` treats an empty runner value as `auto`. Real configs always carry the default; this only keeps
  hand-built configs and tests sensible.
- The pointer line depends on UI and mod state, not on the resolved runner. A plain run with the runner explicitly
  `headless` still points at the panel because the panel reads the same run files.
- `App.Ask` is the test seam for the yes/no prompt. Production still reads the terminal; tests inject an answer, the
  same way `App.Preview` stands in for the start screen.

## Open issues

- With `herdr.app = "ask"` and a mod that is already `current`, the offer is skipped but the key stays `ask`, so `auto`
  stays `headless`. A person who copied a mod by hand must run `good-vibes herdr setup` to get the auto runner.
- The non-interactive offer prints the setup line on every run until the person answers, sets `on`, or runs setup. There
  is no way to remember "no" without a terminal.
- A failed check during the offer's yes still records `on` and continues. The panel may be broken until
  `herdr-app check` or `good-vibes herdr setup` is rerun; the warning is the only signal.
- The pointer line prints before `orchestrate.Start`, so a run that fails to start (for example outside a git repo)
  still shows it.
- This worktree still embeds the stub mod from phase 3. Phase 4 runs in parallel and replaces `internal/herdr/mod/`;
  setup currently installs that stub. Landing order must not overwrite phase 4's mod files.
- `docs/reference/commands.md` and the Herdr guide still describe `implement.runner` as only `headless` or `herdr` and
  do not mention the ask, the auto default, or the pointer line. The final docs phase owns those.

## Files touched

- `internal/cli/cli.go` — `App.Ask` seam
- `internal/cli/cli_test.go` — harness `ask` and `env` fields
- `internal/cli/herdr.go` — setup offer, upkeep, shared setup helper
- `internal/cli/herdr_test.go` — CLI tests for the offer and pointer line
- `internal/cli/herdr_internal_test.go` (new) — offer updates the auto runner
- `internal/cli/implement.go` — runner resolution and panel pointer
- `internal/cli/implement_internal_test.go` — resolve runner and pointer tables
- `internal/config/config.go` — `RunnerAuto` and validation
- `internal/config/config_test.go` — default runner expectation
- `internal/config/defaults.toml` — `runner = "auto"`
- `docs/reference/config.md` — `implement.runner` row
- `changes/herdr-panel/handoffs/phase-5.md` (new)

## Next-phase notes

- Any new entry point that calls `orchestrate.Start` must run `withResolvedRunner` first; `orchestrate` only understands
  `headless` and `herdr`, never `auto`.
- The setup offer mutates the loaded config as well as the user file. A profile reload after the offer re-reads the user
  config, so the choice survives; keep that ordering if the start-screen flow changes.
- `showPanelPointer` is the pure condition for the pointer line. Keep the sentence exact: it is the user-visible link to
  the panel.
- Phase 6 (actions) and phase 7 (spaces) work in `internal/herdr/mod/`; they should not need the CLI resolution code.
- Phase 8 docs should cover: `auto` as the default, the ask/yes/no/non-interactive paths, silent refresh and edited-mod
  warning, and the pointer line. Remove any instructions that tell people to set `runner = "herdr"` by hand inside the
  app.
- Keep tests off the real home: use `t.Setenv("HERDR_APP_HOME", t.TempDir())` and an empty `PATH` so the offer skips
  `herdr-app check`.

## Run log

- Mode:
- Checkpoints: task-7, task-8
- Verify: passed
- Rounds used: 1 of 2
