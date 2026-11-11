---
slug: reuse-check-results
run: 20261111-220402-reuse-check-results
outcome: done
generated: 2026-11-11T23:12:27Z
---

# Run summary: reuse-check-results

## Outcome

- Status: done
- Branch: reuse-check-results
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 5 of 5
- Phases: 3
- Checkpoints: 6
- Duration: 1h3m
- Cost: $1.20
- Input tokens: 56681530
- Output tokens: 314094
- Cache read tokens: 55054038

## Phases

### Phase 1: Run every check in one run environment

Tasks:

- [x] Add `Env` and `Exec` to `gate.Options` and route every fix and check command through them. Build the env profile at run start (binary `PATH`, temp variables at `<worktree>/.good-vibes/tmp/`, then `[implement.verify] env`), give each lane its own, save it in run state, and pass it from `verifyCommands` for task, phase, integration, and final gates. Test that every command sees the profile and that an old state without one loads. Docs: the env profile and `[implement.verify] env` in `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md`.

Phase totals: 1 checkpoints, 12m22s, $0.27, 13786365 input / 55993 output / 13366904 cache tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

- Added `Env []string` and `Exec ExecFunc` to `gate.Options`. A `commandRunner` now holds the gate's context, dir, env,
  and exec, and every fix and check command goes through it. `runShell` takes a full environment; a nil env still
  inherits the binary's, so existing callers keep working. A nil `Exec` falls back to `sh -c`, which leaves the single
  execution seam `shared-check-slots` needs.
- Added `internal/orchestrate/env.go`: `buildEnvProfile` pins the binary's `PATH`, then `TMPDIR`, `TMP`, `TEMP`, and
  `GOTMPDIR` at `<worktree>/.good-vibes/tmp`, then `[implement.verify] env`; `mapEnv` renders pins sorted so a rebuild
  is stable; `applyEnv` replaces keys in place and drops malformed entries. `lane.ensureEnv` builds the profile once per
  lane, saves it, and creates the temp folder; a saved profile wins so a resume keeps the same values. `lane.commandEnv`
  layers the calling process's environment, the saved profile, and any per-gate pins.
- Saved the profile as `Run.EnvProfile` and `LaneState.EnvProfile` with `omitempty`. A state file from before the field
  loads with an empty profile and builds one on the next start.
- Built the run lane's profile in `setup` (through the new `prepareWorktree`) and each group lane's in `prepareLanes`.
  `verifyCommands` now takes per-gate `pins` and passes `l.commandEnv(pins)` as `gate.Options.Env`. Task, phase, and
  integration gates reach it through `runVerify` with no pins; the final gate passes `commands.Env`, so
  `[implement.final.verify] env` applies over the saved profile.
- Added `VerifyConfig.Env map[string]string`, cloned it in `VerifyConfig.Clone`, and validated variable names (non-empty,
  no `=`, no NUL). `defaults.toml` documents the table with a `GOFLAGS` example.
- Tests: `gate` proves every fix and check sees the caller env and that one `Exec` receives all three commands with the
  same dir and env. `orchestrate` runs a real run with a fix, a check, and a final gate and asserts all four temp
  variables, `PATH`, and the pinned value; it also checks the saved profile and that `git status` ignores the temp
  folder. `state` loads a hand-written `state.json` without `env_profile`. `config` parses `verify.env` and
  `final.verify.env`, including inside a profile.
- Docs: the run environment section in `docs/concepts/orchestrated-runs.md`, and `implement.verify.env` plus its
  inheritance rules in `docs/reference/config.md`.

### Phase 2: Reuse passes in the gate

Tasks:

- [x] Add the input digest, the key, and the run check store; have `gate.Run` look up and record passes, recompute the key after each check, never record failures, and skip the fix step on an unchanged tree. Pass the store from task, phase, and integration gates and none from the final gate. Test hits, misses on path, command, and env changes, the race guard, the no-paths rule, failures, the fix skip, and the final gate running fresh.
- [x] Show reuse everywhere a check appears: `reused` and `reused_from` on `CheckState` and the feed check, `✓ reused` in `CheckLine`, the reuse line in the verify log, `reused` in the reviewer summary, and the `↺` mark in the TUI and panel. Refresh goldens and validate the panel with `herdr-app check`. Docs: the check line and verify log in `docs/concepts/orchestrated-runs.md`, the `status --json` fields in `docs/reference/commands.md`, and the panel in `docs/guides/herdr.md`.

Phase totals: 2 checkpoints, 16m26s, $0.33, 14499534 input / 95053 output / 14064188 cache tokens

Checkpoints: task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

- Added `internal/gate/inputs.go`. `worktreeInputs` reads `git ls-files -s` for clean tracked files and overlays
  `git status --porcelain=v1 -z` entries with the content digest `worktreeSnapshot` already uses. `inputDigest` hashes
  the matching path/identity pairs, with no paths matching the whole tree. `resultKey` hashes the check name, command,
  pinned environment, and input digest; `fixResultKey` hashes the fix commands, pinned environment, and whole-tree
  digest. `canonicalEnv` sorts entries and lets the last value win, so the key is stable.
- Added `internal/gate/store.go`: `Record`, the `Store` interface, and `FileStore`, which writes one JSON file per key
  with `fsx.WriteFileAtomic`. A key must be a SHA-256 hex digest, and a missing or corrupt record is a miss.
- `gate.Options` now carries `KeyEnv` and `Store`. `runCheck` computes the key, returns a stored pass as
  `Status: Passed` with `Reused: *Record`, and otherwise runs the command. `recordPass` stores only a pass whose
  digest is unchanged after the run, so a check that races an edit or writes its own inputs is not recorded. Failures
  and canceled runs are never recorded. `runFixStep` looks up a fix key first, skips with
  `fix skipped: no files changed since the last fix`, and records the tree its own commands produced.
- `Result.Log` prints `reused from <source> at <time>, ran <duration>` plus the stored tail; `Result.Summary` prints
  `<check> reused`. Both keep the `passed` status.
- `orchestrate` wires reuse in: `Store.ChecksDir` names `<runs>/<id>/checks`, `lane.checkStore` returns a file store
  there, and `verifyCommands` now takes the gate pins and a store and passes `KeyEnv: l.keyEnv(pins)`. Task, phase, and
  integration gates reach it through `runVerify` with the store; the final gate passes `commands.Env` and `nil`, so it
  always runs fresh. `checkProgress` copies `Reused` and `ReusedFrom` into `CheckState`.
- `CheckState` and the feed's `Check` carry `reused` and `reused_from`. `CheckLine` prints `test ✓ reused`, and the watch
  golden follows.
- TUI: the pipeline verify chip marks a reused result as `[↺ verify …]`; panel: each reused check pill renders `↺`
  beside its glyph.
- Tests cover a hit, misses on a matched path, command text, and pinned env, the race guard, the no-paths rule,
  failures never being stored, the fix skip and its post-fix tree, an end-to-end task gate that reuses a prior task's
  pass, and the final gate running fresh with a record present. Row round-trip, check line, TUI chip, watch golden,
  feed golden, and the embedded panel check are covered too.
- Docs: the reuse paragraph, run environment, verify log, watch line, and `status --json` row in
  `docs/concepts/orchestrated-runs.md`; the `reused`/`reused_from` fields in `docs/reference/commands.md`; and the `↺`
  pill in `docs/guides/herdr.md`.

### Phase 3: Let agents run checks through the binary

Tasks:

- [x] Add `good-vibes verify [check...]` and `good-vibes verify --exec -- <command>`: find the run that owns the worktree, run named checks through `gate.Run` with the run's env and store (source `agent` plus the step label), run ad-hoc commands in the env without recording, and fall back to plain checks outside a run. Test run lookup from the run worktree, a lane worktree, a subdirectory, and no run, plus a recorded agent pass that the next gate reuses. Docs: the command in `docs/reference/commands.md`.
- [x] Rewrite `checksSection` and the gate-fix rule to point workers at `good-vibes verify` and `--exec`, and update the final worker prompt the same way. Test the rendered section for configured checks, quick forms, fix commands, and no checks. Docs: the worker checks paragraph in `docs/concepts/orchestrated-runs.md`.

Phase totals: 3 checkpoints, 35m11s, $0.59, 28395631 input / 163048 output / 27622946 cache tokens

Checkpoints: task-4, task-5, final Review fixes: 0 Integration checks: 0

#### Done

- Added `internal/cli/verify.go` and registered `good-vibes verify` in the flow group. It resolves the git worktree root
  and the project from the common git dir, asks `orchestrate.Store.FindWorktree` for the unfinished run that owns the
  worktree, and uses that run's saved env profile, key env, and check store. A lane worktree uses the lane's own profile
  and cursor; a state file without a profile builds one from the worktree. Named checks keep their order, an unknown
  name lists the configured names, and the output is `gate.Result.Log()`. Any failure exits non-zero.
- `verify --exec -- <command>` runs an ad-hoc command in the same profile and records nothing. One argument runs through
  `sh -c`, so a quoted pipeline works; several arguments keep their boundaries and run as a plain command.
- A recorded agent pass uses `gate.Options.Source` = `"agent"` plus the cursor, such as `agent p3 t3`. The next gate
  reuses it through the same key path as a gate pass. Outside a run both forms use the current environment and no store.
- `checksSection` now points workers at `good-vibes verify <name>` and, when a check has a quick form, at
  `good-vibes verify --exec -- <quick>`. The gate-fix rule says to re-run failing checks with `good-vibes verify <name>`.
  `finalChecksSection` gives the final worker `--exec` alone, because the final gate never reuses and its checks need not
  be in `implement.verify`.
- Fixed the run environment so its temp folder is safe inside the repo. `buildEnvProfile` now adds
  `<worktree>/.good-vibes/tmp` to `GIT_CEILING_DIRECTORIES` (keeping any inherited value), so git discovery from a
  temp dir stops before the worktree's repository. Without it, the repo's own suite failed under the profile: test temp
  dirs sat inside the worktree, so commands found the outer repo, `not a git repository` tests failed, and a test
  worktree left a branch checked out.
- Tests: `internal/cli/verify_test.go` covers lookup from the run worktree, a lane worktree, a subdirectory, and no run;
  the run environment and pins; an unknown check; a recorded agent pass reused by the next gate; `--exec` recording
  nothing, reporting failure, keeping argument boundaries, and running a single shell command. Prompt tests cover
  configured checks, quick forms, fix commands, no checks, and the final prompt. Env tests cover the per-worktree profile
  and the inherited git ceiling.
- Docs: `verify` in `docs/reference/commands.md`; the worker checks paragraph and the run environment (including the git
  ceiling) in `docs/concepts/orchestrated-runs.md`; the profile description in `docs/reference/config.md`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none
