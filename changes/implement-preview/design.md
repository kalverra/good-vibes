# Design: Preview the plan and agents before implement starts

## Context

`implement` has two start paths. With no mode, it calls `implement.Prepare`, then runs one interactive harness session
straight away. With `--mode` or `implement.mode`, it calls `runOrchestrated`, which may open `tui.Pick` and then the
live dashboard. `tui.Pick` edits a worker and reviewers only; it never shows the phase or its tasks.

The plan is already resolved before either path starts: `implement.Validate` returns the change, design, and parsed
TODO, and `Prepare` picks the next phase and builds the prompt. Only `--print` puts any of that on screen. The CLI and
E2E tests run against buffers, so `isTerminal*` is false and no picker opens. `--no-pick` already means "skip the
pickers"; `--print` means "show me, change nothing".

Two constraints shape the change. The picker is reused inside the dashboard at every phase boundary, so the phase picker
must keep working with no plan and no run-style choice. And an orchestrated run's mode and lineup are resolved before
`orchestrate.Start`, so a start screen has to return both before the run is created.

## Approach

**Add a read-only brief.** `implement.Inspect` calls the same `Validate` as `Prepare` and returns a `Brief`: the change,
the next phase with its tasks, the latest handoff, and done/total counts. It writes nothing. `Prepare` keeps its
contract and builds the prompt after the start screen chooses a harness.

**Turn the picker into an optional start screen.** Extend `tui.PickOptions` with a `Brief` and a list of
`StyleChoice{Name, Label, Roles}`. Both are optional. When present, the form renders a plan block above the agent rows:
the phase label, every task with its checkbox and a marker on the next unfinished one, the done/total count, and the
first lines of the latest handoff. It also renders a run-style row. Left/right changes the style and reloads that
style's default lineup. `Selection{Style, Roles}` is the result; the per-phase picker converts it back to `Roles` and
passes no brief or styles, so its screen is unchanged.

`StyleSingle` is a style with one worker and no reviewers. Orchestrated styles are the presets plus `implement.modes`; a
small `orchestrate` helper lists them and resolves each to its default roles. For a single session the form labels the
worker row "Harness" and hides the reviewer rows and add row. The role editor already handles harness, tier, and
exact-model selection, so the preview reuses it.

**Wire it into the start path.** Add `App.Preview`, a seam tests can replace. A new start does this in order: validate
flags, refuse while a run is unfinished, build the brief, build the style choices, then show the preview when the
streams are terminals and neither `--print` nor `--no-pick` is set. Otherwise the default selection is used, so
non-terminal runs and scripts behave as they do today.

The default selection comes from the flags and config: `--mode` or `implement.mode` picks the orchestrated style,
otherwise single. `--harness` sets the single harness and the worker harness for every mode. `--worker`, `--reviewer`,
and `--no-reviewers` prefill the initial orchestrated lineup; when any of those or `--ui` is present, single is not
offered. Flags without a mode still fail before the preview, as they do now.

After the screen, a single selection calls `Prepare` with the chosen harness and passes the chosen model in the harness
request. An orchestrated selection passes the chosen mode and lineup to `orchestrate.Start`, so the old starting picker
is skipped and the dashboard and per-phase picker behave as before. Canceling exits without marking the change or
creating a run. `--print`, `--no-pick`, and non-terminal starts keep their current paths.

**Resume gets the same screen.** A resume loads the run first, then shows the plan from the run's worktree, the stop
reason, and the run's position (phase, task, round). The run's mode is fixed and its saved lineup is prefilled, so the
style row has no arrows. The lineup is editable. A changed lineup is passed to `orchestrate.Start` and clears that
role's saved session, so the phase starts fresh conversations; an unchanged lineup keeps the pending turn. A resume with
`--no-pick`, `--print`, or no terminal skips the screen and keeps the saved lineup.

A long phase shows a window around the next task, and long handoff bodies are cut after a few lines; both leave a note.
`--print` remains the full plan for scripts and for reading a long change.

## Verification

Run TUI model tests and CLI flag verification:

```sh
go test ./internal/tui/... ./internal/cli/...
```

## Risks

- Every interactive start now pauses on a screen. `--no-pick`, `--print`, and non-terminal runs keep automation and the
  existing tests on the old path; the E2E test runs without a TTY.
- A single-session start can now choose a model. Resolving a tier through `Role.ModelFor` and passing the result to the
  request keeps tiers from leaking into the harness as model ids.
- The brief and the actual start each validate the change. A change edited between them fails in `Prepare` or `Start`
  with the existing error rather than starting stale work.
- Hiding single when an orchestrated-only flag is set avoids a screen that offers a choice the flags cannot honor.
- A very long phase shows only a window around the next task, and its handoff is cut. The full plan stays reachable with
  `--print`.
- A resume with an edited lineup drops that role's pending turn and starts a fresh conversation. The screen shows the
  stop reason first, so a person confirms before that happens. An unchanged lineup keeps the pending turn.

## TODO

### Phase 1: Inspect the next phase

- [x] Add `implement.Brief` and `implement.Inspect` using the existing validation, with the next phase, tasks, latest
      handoff, and counts
- [x] Cover the brief in `internal/implement/implement_test.go`: next phase, handoff, counts, all-done error, and
      invalid design
- [x] Docs: none (internal read-only helper; behavior is documented with the screen)

### Phase 2: Render the preview in the picker

- [x] Add `StyleChoice`, `StyleSingle`, and `Selection` to `internal/tui`, with a helper that lists style choices
- [x] Extend the picker options and form to show the plan and a run-style row, reload a style's lineup on change, and
      hide reviewers for a single session
- [x] Keep the per-phase picker path unchanged by passing no brief or styles
- [x] Cover the new screen in `internal/tui/tui_test.go`: plan and tasks render, left/right changes style, single hides
      reviewers, start returns a selection, and cancel returns `ErrCanceled`
- [x] Docs: none (the screen is documented after it is wired up)

### Phase 3: Start through the preview

- [x] Add `orchestrate` mode listing for presets and custom modes
- [x] Add the `App.Preview` seam and build the brief and style choices from flags and config in `internal/cli`
- [x] Show the preview for new terminal starts, branch to the single or orchestrated path from the selection, and skip
      the old starting picker
- [x] Pass the selected harness model to the single-session request
- [x] Keep `--print`, `--no-pick`, non-terminal starts, and resume on their current paths
- [x] Extend `internal/cli/implement_test.go` with a fake preview: single harness and model, orchestrated mode and
      lineup, cancel, no-pick skip, and no- mode flags still fail
- [x] Docs: update `docs/concepts/implement-sessions.md`, `docs/concepts/orchestrated-runs.md`, and
      `docs/reference/commands.md`

### Phase 4: Preview a resume

- [x] Add `ResumeInfo` to the TUI and render the run id, position, and stop reason; hide the style arrows for a single
      style and label the action "resume"
- [x] Add `Brief.Focus` so the plan matches the run's saved phase and task
- [x] Add `chooseResume` in `internal/cli`: load the run, use its mode and saved roles, inspect the worktree (falling
      back to the main tree when it is gone), and open the screen unless `--no-pick`, `--print`, or no terminal applies
- [x] Apply the selected lineup on resume in `internal/orchestrate`: honor `opts.Roles`, clear role sessions only when
      the lineup changed, and keep the pending turn when it did not
- [x] Cover the resume screen, `Brief.Focus`, the CLI resume path, and the orchestrate lineup change
- [x] Docs: update `docs/concepts/implement-sessions.md`, `docs/concepts/orchestrated-runs.md`,
      `docs/reference/commands.md`, `docs/reference/config.md`, and `docs/guides/herdr.md`
