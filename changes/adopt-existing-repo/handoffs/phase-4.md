# Phase 4: Phase 4: Find the project root and quiet propose --area

## Done

### Task 6: Make `projectDir` walk up to the nearest `good-vibes.toml` within the git top-level, then fall back to the top-level, then the working directory, keeping `init` on the working directory, with tests that run `check <slug>` from `changes/` and `changes/<slug>/`. Update the `--dir` default text in `docs/reference/commands.md`.

- `projectDir` now walks up from the working directory to the nearest `good-vibes.toml` and stops at the git top-level. With no config it returns the git top-level, and outside git it returns the working directory.
- `init` resolves its folder through a new `initDir` that never walks up, so running `init` in a subfolder creates the project there.
- Added tests that run `check <slug>` from `changes/` and `changes/<slug>/`, a fallback test with no config, and an init-in-a-subfolder test.
- Updated the `--dir` flag text and regenerated the commands reference paragraph that documents the default.

### Task 7: Print the declared area list after `propose` only when `--area` is empty or undeclared, with tests for each case.

- `writeDeclaredAreas` now takes the requested `--area` value and returns early when it names a declared area. An empty or undeclared area still prints the declared list and summaries.
- Added `TestProposeAreaListOnlyWhenUndeclared`, covering a declared area (no list), an undeclared area (list), and leaving the existing no-area and no-declared-areas tests in place.
- Updated the `propose` long help and the commands reference paragraph, then regenerated `docs/reference/commands.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 6

- The linked-worktree case falls out of the same rule: `projectDir` uses the git top-level of the current worktree, so a run worktree subfolder resolves to that worktree.
- `update` reads the same discovered root, so running it from a doc folder now maintains the project instead of creating files beside the docs.

### Task 7

- The `propose` help text now states the exact print condition; any further change to the area list should update that sentence and rerun `good-vibes docs generate commands`.

## Files touched

- `docs/reference/commands.md`
- `internal/cli/change_cmds.go`
- `internal/cli/cli.go`
- `internal/cli/cli_test.go`
- `internal/cli/init.go`
- `internal/cli/reference.go`

## Run log

- Mode: 
- Checkpoints: task-6, task-7
- Verify: verify passed: gv-fix 400ms, lint 4.1s, markdown 0s, test 1m8.7s, test-runs 1m22.7s, tidy 0s, docs 300ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
