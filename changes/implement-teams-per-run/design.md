# Design: Choose the team count per implement run

## Context

- `internal/config`: `implement.teams` (default `1`, must be at least `1`) and `implement.profiles.<name>.teams`. The
  config layers are defaults, user, project, local, env, and flags. `implementFlags.configFlags` in
  `internal/cli/implement.go` maps run-setting flags such as `--max-rounds` into the flag layer.
- `internal/orchestrate/group.go`: `runner.teams()` reads `opts.Config.Implement.Teams` and is the only reader. It gates
  whether a group runs as lanes and how many lanes run at once.
- `internal/orchestrate/state.go`: `RunSettings` holds the config values a resume must keep (reviewer session, review
  cadence, review context, prompts). `settingsFromConfig` fills it when `claimRun` creates a run; `applyRunSettings`
  copies it over the config at the top of a resume in `Start`. Teams is not in it, so a resume reads the current config.
- `internal/cli/implement.go`: `chooseStart` and `chooseResume` build a `tui.Selection` (style, profile, roles, roster)
  from flags, config, and saved state, then open the start screen unless `--no-pick` or no terminal. `runOrchestrated`
  turns the selection into `orchestrate.Options`. Run-setting flags other than `--ui` and `--pick-phases` are refused on
  resume.
- `internal/tui/form.go`: `roleForm` is the start screen, the resume preview, and the per-phase picker. Its header line
  shows `change · style · max N rounds`. Each `StyleChoice` carries the roles for one style or profile, and
  `changeStyle` swaps them in. Keys in use: arrows and `hjkl`, `tab`, `enter`, `a`, `A`, `d`, `s`, `q`, `esc`.
- `internal/change/todo.go`: `Todo.Groups` lists parallel groups; `Phase.Group` names a phase's group.
  `implement.Brief.Phases` holds the phases a run will cover.

## Approach

The team count becomes a run setting with one path: it is picked before the run starts, passed to `orchestrate` as an
option, and saved in `RunSettings`. Config, env, and profiles stay the source of the default.

### Saved with the run

`RunSettings` gains `Teams int` (`json:"teams,omitempty"`). `settingsFromConfig` fills it, and `applyRunSettings` copies
it back when it is above zero, so a run saved before this change keeps reading config.

`orchestrate.Options` gains `Teams int`. Zero means "no choice made here": a new run uses config, a resume uses the
saved value. Above zero, it wins over both. `runner.teams()` stays the only reader and does not change.

- New run: `Start` sets `opts.Config.Implement.Teams = opts.Teams` before `claimRun`, so `settingsFromConfig` saves it
  with the first save.
- Resume: `Start` applies it after `applyRunSettings` and sets `run.Settings.Teams`, so the next resume keeps it.

```go
if opts.Resume {
    applyRunSettings(&opts.Config, run.Settings)
    if opts.Teams > 0 {
        opts.Config.Implement.Teams = opts.Teams
        run.Settings.Teams = opts.Teams
    }
}
```

### The flag

`--teams N` on `implement`. It must be at least `1`.

- New run: it maps to `implement.teams` in the flag layer through `configFlags`, so it beats files, env, and every
  profile the start screen shows. It implies an orchestrated run, like `--max-rounds`.
- Resume: it is allowed, unlike the agent flags, because the proposal lets a resume change the count. It seeds the
  resume preview and, with `--no-pick` or no terminal, goes straight to `Options.Teams`.

`runOrchestrated` always passes the selection's team count as `Options.Teams`, so the start screen, the resume preview,
and the flag share one path into the run.

### The start screen and resume preview

`tui.Selection` and `tui.StyleChoice` gain `Teams int`. `startChoices` fills each choice from its config or profile
config; `chooseResume` fills the selection from an explicit `--teams`, else `run.Settings.Teams`, else config.
`PickOptions` gains `Teams int` for the initial value.

`roleForm` shows the count only when the run is orchestrated and the brief's phases include a parallel group. Without a
group the number does nothing, so it stays hidden and the selection keeps the default.

- Header: `herdr-panel · orchestrated · max 3 rounds · 3 teams`.
- Keys: `+` (and `=`) raise the count, `-` lowers it. The range is 1 to the size of the widest group still ahead; more
  teams than lanes does nothing.
- The roster's phase rows mark grouped phases with the group name, such as `p4 Panel  ∥ panel`, so the person sees which
  phases the count affects.
- `changeStyle` loads the new choice's team count, the same way it loads roles. A count the person changed by hand is
  replaced; this matches how roles behave today.
- The help line lists `+/- teams` only when the control shows.

The per-phase picker and the dashboard picker do not show the count. It is set at start and at resume only.

### Printed plan

`implement --print` adds `teams: N (groups: base, panel)` when the change has a group. A resume plan prints the saved
count.

### Rejected options

- **Map the flag only through config on resume too.** `applyRunSettings` would overwrite it with the saved value. An
  explicit option that wins after the saved settings is clearer than reordering layers.
- **Show the count for every orchestrated run.** It has no effect without a group and only adds noise.
- **Cap the flag at the widest group.** The flag is checked before the design is read in some paths, and a high count is
  harmless; only the start screen clamps.
- **Run the two phases in parallel.** Both touch `internal/cli/implement.go` and the start screen depends on
  `Selection.Teams` and `Options.Teams`. The change is small; one after the other is cheaper than an integration round.

## Verification

- `go test ./...`, lint, `good-vibes check`, and `good-vibes docs lint`.
- Orchestrate tests:
  - A new run with `Options.Teams = 3` saves `settings.teams = 3` and runs a group with three lanes at once.
  - A resume with `Options.Teams = 0` uses the saved count even when config says `1`.
  - A resume with `Options.Teams = 2` overrides the saved `3` and saves `2`.
  - A run saved without `teams` resumes with the config value.
- CLI tests:
  - `--teams 3` reaches `Options.Teams` and the flag layer; `--teams 0` errors.
  - `--teams` with `--resume` is accepted; `--worker` with `--resume` is still refused.
  - `--teams` with `--style session` is refused like `--max-rounds`.
  - `--print` shows the count and groups for a change with a group, and nothing for one without.
- TUI tests:
  - The control is hidden without a group and for a single session.
  - `+` and `-` stay within 1 and the widest group size; the header and help line update.
  - Grouped phases show their group name in the roster.
  - `changeStyle` loads the new profile's count.
  - The resume preview starts from the saved count and returns a changed one in `Selection.Teams`.
- By hand: start `herdr-panel` with `--teams 3`, stop it inside group `base`, resume from a new shell without the flag,
  and see `up to 3 teams` in the group log line.

## Risks

- **Saved count hides a config change.** A person who edits `implement.teams` and resumes gets the saved count. The
  resume preview shows it, and `--teams` changes it; the docs say so.
- **Resume with fewer teams mid-group.** Lanes not done restart from their saved positions, and the work queue starts
  only as many as the new count allows. The others wait for a free slot. No state assumes the old count.
- **Higher harness load.** More teams means more agents at once and earlier rate limits. The count stays opt-in; the
  default is still `1`.

## TODO

### Phase 1: Save and pass the team count

- [x] Add `Teams` to `RunSettings` and `orchestrate.Options`, apply it after saved settings on resume and before
      `claimRun` on a new run, and save it with the run, with orchestrate tests for new, resumed, overridden, and old
      runs
- [x] Add `--teams N` to `implement`, allowed on resume, refused with a session style, passed to `Options.Teams`, and
  shown in `--print`; CLI tests; update `docs/reference/commands.md`, the `implement.teams` text in
  `docs/reference/config.md`, and the parallel groups section of `docs/concepts/orchestrated-runs.md`

### Phase 2: Pick the team count on the start screen

- [x] Add `Teams` to `Selection`, `StyleChoice`, and `PickOptions`; show the count in the start screen and resume
      preview header when the brief has a parallel group, change it with `+` and `-` within the widest group, mark
      grouped phases in the roster, and load each style's count; pass the result to `Options.Teams`; TUI and CLI tests;
      update the start screen text in `docs/concepts/orchestrated-runs.md`
