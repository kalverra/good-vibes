# Handoff: Phase 2 — Stop implement on unmet dependencies

## Done

- Added `internal/implement/depends.go` with:
  - `UnmetDependencies`, which reads `depends_on` from the main tree at the project dir.
  - `CheckDependencies`, which names every unmet dependency and tells the reader how to fix or override the list.
  - `DependencyState`, which renders `designed`, `done`, or `not found` for a dependency.
- `good-vibes implement` now calls `CheckDependencies` after the `--print` branch and before a resume picker, the start
  screen, a session, or an orchestrated run. Both session and orchestrated styles stop at the gate.
- `--print` no longer stops. It prints one `waits on: <slug> (<state>)` line per unmet dependency, for both the session
  prompt and the orchestrated plan, then prints the rest and exits zero.
- `orchestrate.Start` calls the same gate before the new-run and resume branches, so library callers and resumes stop
  before a run record, claim, or worktree is created.
- `good-vibes status` shows `(waiting)` after the status for any change with an unmet dependency, next to `(run)`.
  `good-vibes status <slug>` prints one `depends on: <slug> (<state>)` line per dependency, in list order. Both read the
  main tree.
- Tests cover the new-run gate for both styles, stopping before the start screen, starting after `done` closes the
  dependency, resuming after a dependency closes on main only, `--print` in both styles, direct `orchestrate.Start` with
  no worktree created, the `(waiting)` suffix, and the `depends on:` lines before and after closing.
- Documented the gate, the `waits on:` behavior, and the main-tree rule in `docs/concepts/change-lifecycle.md` and
  `docs/reference/commands.md`.
- Added `depends_on` guidance to `AGENTS.md` and `.agents/skills/propose/SKILL.md` so agents record order in front
  matter rather than prose.

## Deviations

- The design named only `CheckDependencies`. The implementation also exposes `UnmetDependencies`, so
  `CheckDependencies`, `--print`, and the CLI share one resolver instead of duplicating the store and decisions-folder
  lookup.
- `DependencyState` lives in `internal/implement` and the status command reuses it. The design did not say where the
  state text should be rendered; sharing it keeps the error, `waits on:`, and `depends on:` wording identical.
- `--print` for a resume also emits `waits on:` lines. The design described `--print` generally; covering the resume
  plan keeps the promise that printing never stops.
- The direct `orchestrate.Start` gate sits after the repository and `HEAD` checks, so those errors still come first. It
  is before the new-run and resume branches, which is the part the design required.

## Open issues

- The status JSON feed and Herdr panel still do not expose dependencies or waiting state. That is unchanged by design;
  `run-view` can add it later.
- `CheckDependencies` and `UnmetDependencies` must receive the main project dir. A run worktree can keep a dependency
  open after it closes on main, so passing a worktree would block resumes by mistake. Both call sites pass the main dir
  and the resume test covers the regression.
- An active change at `done` counts as met even before `good-vibes done` removes the folder. That matches the design;
  `status` reports it as `done`.
- `DependencyState` now crosses from the CLI into `internal/implement`. If another package needs the same rendering,
  move it next to `change.Dependency` rather than copying the switch.

## Next-phase notes

- This is the last phase. The close-out can cite the gate in `implement`, `orchestrate.Start`, and `status`, plus the
  docs in `change-lifecycle.md` and `commands.md`.
- Dependency resolution still lives in `internal/change/depends.go`; the gate should keep calling `Unmet` rather than
  re-implementing the met/closed/missing rules.
- The full verification list for this change is covered by tests in `internal/change`, `internal/cli`, and
  `internal/orchestrate`, plus `good-vibes docs lint`.

## Files touched

- `.agents/skills/propose/SKILL.md`
- `AGENTS.md`
- `docs/concepts/change-lifecycle.md`
- `docs/reference/commands.md`
- `internal/cli/change_cmds.go`
- `internal/cli/cli_test.go`
- `internal/cli/implement.go`
- `internal/cli/implement_test.go`
- `internal/implement/depends.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`

## Run log

- Mode:
- Checkpoints: task-3, task-4, task-5
- Verify: verify passed: no checks ran; skipped: lint (no matching files), test (no matching files), docs (no matching
  files)
- Rounds used: 1 of 2; verify failures: 0
