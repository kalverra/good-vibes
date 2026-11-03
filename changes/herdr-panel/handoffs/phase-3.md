# Phase 3 handoff: Install and setup commands

## Done

- Added the `[herdr] app` setting to `internal/config`: field, `ask`/`on`/`off` constants, validation, `ask` default in
  `defaults.toml`, environment and layer support, and table tests.
- Added `config.SetUserKey(path, key, value)`, a line editor that preserves comments, blank lines, and key order. It
  handles a missing file, missing table, missing key, and an existing assignment, writes atomically, and refuses dotted
  keys, inline tables, subtables, arrays of tables, and multi-line values with the exact lines to add by hand.
- Embedded the stub mod under `internal/herdr/mod/`: `mod.json` docks the panel on the right at 340 px, and `main.js`
  renders "good-vibes panel loading". The stub passes `herdr-app check`.
- Added `internal/herdr/install.go`:
  - `ModDir()` uses `$HERDR_APP_HOME/mods/good-vibes`, else `~/.config/herdr-app/mods/good-vibes`.
  - `Install(version, force)` writes the embedded files with `main.js` last, then `.gv-install.json` with the version
    and a SHA-256 per file.
  - `State()` reports `missing`, `current`, `outdated`, or `edited`. Generated files (`herdr.d.ts`, `gpui-kit.d.ts`,
    `jsconfig.json`, `.DS_Store`) are ignored.
  - Updates delete files that the previous record lists but the binary no longer ships. Forced installs also delete
    unrecorded files, so replacing a hand-edited or foreign folder ends at `current`.
  - `Remove(force)` keeps an edited mod unless forced.
  - `Check()` runs `herdr-app check` with a timeout, returns a printable line, and skips with a note when `herdr-app` is
    not on `PATH`.
- Added `good-vibes herdr setup [--force]` and `good-vibes herdr remove [--force]` in `internal/cli/herdr.go`. Setup
  installs, checks, then sets `herdr.app = "on"`; remove deletes the mod and sets `herdr.app = "off"`. Both write the
  user config through `SetUserKey`. Registered `herdr` under the Setup help group.
- Tests: `SetUserKey` table tests; install tests in a temp `HERDR_APP_HOME` covering missing → current, outdated →
  current, edited refused and forced, foreign folders, obsolete-file cleanup, generated files, remove rules, and a real
  `herdr-app check` that skips when the tool is absent; CLI tests for setup, force, remove, missing remove, and
  edited-mod refusal.
- Docs: `herdr.app` row and `## Herdr app` section in `docs/reference/config.md`; `herdr setup` / `herdr remove` rows
  and a paragraph in `docs/reference/commands.md`.
- Phase review fixes: added `herdr.d.ts` to the generated-file ignore list, and removed obsolete files on update.

## Deviations

- `Install(version, force bool)` instead of `Install(force bool)`. The good-vibes version lives in `cli.App`; the
  install record must store the real binary version, so the CLI passes it. Phase 5 callers must pass `c.app.Version`.
- `State()` returns a `ModState` type because Go cannot have both a `State` type and a `State()` function. The behavior
  and constant names (`StateMissing`, `StateCurrent`, `StateOutdated`, `StateEdited`) match the design.
- `Check() (string, error)` returns a printable line (the checked folder or the skip note) as well as an error. The CLI
  prints that line directly.
- `State()` ignores files the app generates (`herdr.d.ts`, `gpui-kit.d.ts`, `jsconfig.json`, `.DS_Store`). Without this,
  the `herdr-app check` that runs right after install would make every fresh install look edited.
- Every update removes obsolete recorded files, not only forced ones. That keeps a refreshed mod `current` after a
  binary drops a file.
- `herdr remove` takes `--force`, as the design's edited-mod rule implies.

## Open issues

- `herdr.app` is written but not read yet. The `auto` runner and the ask flow are phase 5 work.
- `Install` does not run `Check`. The CLI command does. Phase 5 should call `Check` after a refresh if it wants to
  validate, or at least surface a failed check without failing the run.
- The generated-file ignore list is by exact name. A new `.d.ts` or metadata file from a future Herdr release would look
  like a hand edit and require `--force` until it joins the list.
- Mod files are written mode `0600` and the folder `0750`. This works because the app runs as the same user.
- The stub was validated with `herdr-app check` but not opened in a live app window; live panel work starts in phase 4.
- `docs/reference/config.md` documents `herdr.app`; `docs/guides/herdr.md` still describes the old runner-only setup and
  belongs to the final docs phase.

## Files touched

- `internal/config/config.go`
- `internal/config/defaults.toml`
- `internal/config/userfile.go` (new)
- `internal/config/config_test.go`
- `internal/herdr/install.go` (new)
- `internal/herdr/install_test.go` (new)
- `internal/herdr/install_internal_test.go` (new)
- `internal/herdr/mod/mod.json` (new)
- `internal/herdr/mod/main.js` (new)
- `internal/cli/herdr.go` (new)
- `internal/cli/herdr_test.go` (new)
- `internal/cli/cli.go`
- `docs/reference/config.md`
- `docs/reference/commands.md`

## Next-phase notes

- Phase 4 replaces `internal/herdr/mod/` with the real panel files. Keep `mod.json` as
  `{ "place": "right", "size": 340 }` and keep `main.js` as the entry point.
- Phase 5 uses `herdr.State()` to decide: `missing` → ask (or install silently when `on`), `outdated` → refresh without
  asking when `on`, `edited` → warn and never fail the run. Use `herdr.Install(c.app.Version, force)` and
  `config.SetUserKey` for the key.
- `implement.runner = "auto"` does not exist yet; phase 5 adds the constant, default, and CLI resolution.
- Run `go test ./internal/herdr/` after changing the mod. On a machine with `herdr-app`, the check test runs the real
  `herdr-app check`; elsewhere it skips.
- Do not run setup against the real home in tests. Use `t.Setenv("HERDR_APP_HOME", t.TempDir())` and a temp user config.

## Run log

- Mode:
- Checkpoints: task-3, task-4, phase-3-review-2
- Verify: passed
- Rounds used: 2 of 2
