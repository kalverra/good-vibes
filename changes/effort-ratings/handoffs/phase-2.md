# Phase 2: Pick run settings from ratings

## Done

- `config.ImplementConfig` gains `Effort map[string]string` for `[implement.effort]`. Validation rejects a key that is
  not `easy`, `medium`, or `hard`, an empty profile name, and a name that no profile defines. A profile still cannot
  set `effort`; the unknown-setting check covers it. `defaults.toml` documents the map.
- `implement.Brief` carries `Effort` (the change's effective rating) and `DesignEffort`, plus `PhaseEffort` for the
  phase's own rating with the design fallback. `Inspect` fills them from `change.EffectiveEffort` and the parsed TODO.
- `withRunProfile` runs on a new orchestrated run and on `--print`. It reads the change rating from the store and
  chooses the profile through `runProfile`: `--profile`, then the mapped rating, then `implement.profile`, then the
  plain settings. When the choice differs from the initially loaded profile it reloads config with that profile and
  pins `implement.profile` so a `--set implement.profile` cannot win the scalar back. Resumes skip this path.
- `--print` prints `profile <name> (from <source>)`, with sources `--profile`, `effort <level>`, and
  `implement.profile`. Roster lines end in `; from <profile>` when a profile prefilled them.
- `effortChoice`, `effortRoster`, and `mappedProfile` build the `by effort` style. Its run lineup and final gate come
  from the chosen profile; its roster prefills each phase from that phase's rating's profile. An unmapped rating keeps
  the run lineup. The style is offered and selected initially when the mapping covers a rating the change uses and
  `--profile` is unset. `defaultSelection` returns the same choice, so `--no-pick` and `--print` match the screen.
- `tui.StyleChoice` gains `Roster`. `initRoster` adopts it for a new run and `rebuildRoster` refills every phase from it
  when the style changes. `orchestrate.PhaseLineup` gains the display-only `Profile` field.
- The start screen header shows the change's effort badge and `Profile: <name> (from <source>)`. Phase rows show a
  badge (muted when inherited), `from <profile>` for a prefilled row, and `edited` after a person changes the row.
  Editing a row, changing its cadence, or applying the lineup to every phase clears the prefilled profile.
- `--worker`, `--reviewer`, and `--no-reviewers` disable the per-phase prefill so they still fill every phase, while the
  run profile keeps its run-wide settings.
- Tests cover the profile precedence table, config validation for the map, the per-phase roster (hard phase, inherited
  easy phase, unmapped phase), the `by effort` choice in the start screen, `--no-pick`, `--print` from a design and a
  proposal rating, `--profile` and `--worker` overrides, resume after the rating and mapping change, and the TUI header,
  badges, profile clearing, and style switch.
- `docs/reference/config.md` and `docs/concepts/orchestrated-runs.md` document the map, precedence, `by effort` roster,
  and resume behavior.

## Deviations

- `effortChoice` also returns a `used` bool. Callers need it to decide whether to offer and initially select the style,
  while still getting the roster when a phase rating maps but the change rating does not.
- The CLI passes `ProfileName` and `ProfileSource` to the start screen separately from `StyleChoice.Profile`. The
  `by effort` entry has no profile name of its own, but the header still has to name the run profile and where it came
  from.
- `--no-reviewers` is treated as a role override like `--worker` and `--reviewer`. Without that, a phase profile could
  add reviewers back after the flag removed them.
- `printRunPlan` now resolves the roster through `defaultSelection` and prints it with `writeSavedRoster`; the old
  `writeNewRoster` helper is gone. The saved-roster printer appends the profile badge.
- `applyToAll` clears the prefilled profile on every row. The design says an edit clears the profile, and copying a
  lineup to every phase is an edit.
- The design's approach now says the CLI reloads config with the chosen name after reading the rating, which is what
  `withRunProfile` does; the earlier wording implied the first config load had no profile overlay.

## Open issues

- The start screen header keeps the initial run profile and source even after a person switches to another named
  profile entry. The style label updates and the submitted run reloads the chosen entry, so the header can lag the
  selection. A later pass could derive the header profile from the selected style.
- `withRunProfile` reads the rating before `implement.Validate`. A missing or unreadable proposal or design is treated
  as unrated there, and the normal validation reports the real problem afterwards. That keeps `--print` errors focused
  but means the profile choice is silently plain when the change cannot be read.
- The design's end-to-end cadence check (an `easy` design with one `hard` phase under the default cadence) is not a new
  test in this phase. The roster tests assert the cadence that reaches each phase, and the existing orchestrate tests
  cover how cadences drive reviews and the final gate.
- The phase 1 open issues still stand: the `ChangeEffort` task text differs from `EffectiveEffort`, and the unrelated
  runview fixture plus `.gitignore` exception are carried through this change.

## Next-phase notes

- `Brief.Effort` is the change's effective rating and `Brief.PhaseEffort` gives a phase's effective rating. Both are
  raw levels; validate with `change.ParseEffort` before mapping, and use `Effort.Badge()` for display.
- `PhaseLineup.Profile` is display data. Save it with the roster, but never reload a profile from it. The run profile is
  the saved `Run.Profile` and its settings.
- Phase 3 can add `runview` fields, the feed fields, the `status` column, and panel badges without re-reading the
  change. `change.EffectiveEffort` and `Todo.PhaseEffort` already give the values, and `Badge` handles unrated.
- If a view needs the run's profile source, pass it explicitly. The stored roster knows the profile per phase, but not
  why the run profile was chosen.
- Keep `applyToAll` clearing profiles if the start screen changes; badges should not survive a bulk edit.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/reference/config.md`
- `internal/cli/implement.go`
- `internal/cli/implement_internal_test.go`
- `internal/cli/implement_test.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/implement/implement.go`
- `internal/orchestrate/roster.go`
- `internal/tui/form.go`
- `internal/tui/picker.go`
- `internal/tui/preview.go`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, task-5
- Verify: verify passed: docs 0s; skipped: lint (no matching files), test (no matching files)
- Rounds used: 1 of 2; verify failures: 0
