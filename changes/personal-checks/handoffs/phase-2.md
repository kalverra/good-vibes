# Phase 2: Phase 2: Lead people to the private path

## Done

### Task 3: Add the `adopted` argument to `GateChecksProblem` with the local-file remedy, add `Loaded.ChecksFrom`, print the `checks from` line in `--print`, and show it on the start screen. Update the `--print` text in `internal/cli/reference.go`, the `project checks` row in `docs/concepts/orchestrated-runs.md`, and the refusal paragraph in `docs/guides/getting-started.md` to lead with `good-vibes.local.toml` for an un-adopted repo.

- `GateChecksProblem` now takes `adopted`. An un-adopted repo gets a remedy that leads with `good-vibes.local.toml`; an adopted repo keeps the old `gv-configure` remedy. `StartChoice` carries the flag, and the built-in `project checks` check derives it from `Options.ProjectDir`.
- Added `config.HasProjectFile` and `Loaded.ChecksFrom`, which reports the distinct origins of the non-empty verify and final lists.
- `implement --print` writes `checks from <layer>: <files>` after the final plan, or `checks none`, using the default choice's effective final config so a risk overlay reports its source file. The start screen shows the same line beside the gate warning.
- Updated the `--print` reference text, the `project checks` row in the orchestrated-runs concept, and the refusal paragraph in the getting-started guide.
- Tests cover both remedies, the source line for local-only, project-only, and both files, and the screen header line. A new CLI test runs `--print` in a repo with no `good-vibes.toml`, checks the local-file remedy, then adds a local check and checks the source line.

### Task 4: Change step 1 of `internal/templates/files/skills/configure/SKILL.md` to pick `good-vibes.toml` when it exists and `good-vibes.local.toml` when it does not, and to name the written file in the report. Refresh the repo's managed `gv-configure` copy so `good-vibes check` reports no drift.

- Step 1 of the configure skill now edits `good-vibes.toml` when it exists and otherwise writes
  `good-vibes.local.toml` without creating the project file.
- The skill's flowchart and final report name the file that was chosen and written.
- Refreshed `.agents/skills/gv-configure/SKILL.md` with `good-vibes update`, so `good-vibes check` reports no managed
  drift.
- Regenerated `docs/reference/commands.md` so its generated region matches the `--print` text from Task 3.

## Deviations

### Task 3

- A resumed `--print` does not emit the `checks from` line. A resume runs the checks saved at start, while the loaded config describes the current tree, so the line could contradict `final verify`. The design's source line is emitted for a new run.
- `Loaded.ChecksFrom` falls back to scanning `implement.risk.*.final.verify.checks` origins when the effective final list has checks but no `implement.final.verify.checks` origin, because the default start choice can apply a risk overlay after load.
- The getting-started guide was over its code-span budget after naming the local file, so the `created`/`updated`/`unchanged` status words there are now plain text.

### Task 4

- Regenerating `docs/reference/commands.md` was outside the task text. Task 3 changed the `--print` description in
  `internal/cli/reference.go` but left the generated doc stale, and `good-vibes check` failed on it before this task's
  changes.

## Open issues

### Task 3

- The start screen shows one source line for the default choice. Selecting a different profile choice leaves that line from the initial config. `--print` with `--profile` names the profile correctly.
- The design's sentence about a choice's final-gate origin being its profile holds for a loaded `--profile`, but a rating overlay reports the file the overlay came from.

### Task 4

- The skill is still only guidance: nothing in code prevents an agent from creating `good-vibes.toml` in an un-adopted
  repo. The manual run in `panoptikon` is the check for that.

## Next-phase notes

### Task 3

- Task 4 still has to make the configure skill choose `good-vibes.local.toml` when `good-vibes.toml` is absent, and refresh the managed skill copy.
- `config.HasProjectFile` is available for the skill's later checks and any CLI path that needs the adoption fact.

### Task 4

- The last TODO task is done; this phase is ready to close.
- The managed copy's stamp now reads `dev` because `update` ran from a checkout build, which `check` treats as current.

## Files touched

- `.agents/skills/gv-configure/SKILL.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/guides/getting-started.md`
- `docs/reference/commands.md`
- `internal/cli/implement.go`
- `internal/cli/reference.go`
- `internal/cli/start_plan_characterization_test.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/orchestrate/gatecheck.go`
- `internal/orchestrate/gatecheck_test.go`
- `internal/orchestrate/prepare_test.go`
- `internal/orchestrate/startplan.go`
- `internal/templates/files/skills/configure/SKILL.md`
- `internal/tui/form.go`
- `internal/tui/picker.go`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: gv-fix 300ms, markdown 100ms, docs 200ms; skipped: lint (no matching files), test (no matching files), test-runs (no matching files), mod (no matching files), tidy (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
