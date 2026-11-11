# Phase 3 handoff

## Done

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

## Deviations

- The design's agent-command section did not name a source field on `gate.Options`. The implementation adds `Source`,
  because a record has to say whether the gate or an agent earned the pass, and `Record.Source` already existed.
- `--exec` needed a rule for shell syntax and argument boundaries. The design showed a plain command. One argument runs
  through `sh -c`; several run directly, so `printf '%s\n' 'two words'` keeps its second argument.
- The design's run environment put the temp folder inside the worktree without a git ceiling. That is wrong for this
  repo: the end-to-end `good-vibes verify test` failed on the repo's own tests, which assume `t.TempDir()` is outside a
  repository. The profile now extends `GIT_CEILING_DIRECTORIES` with the temp folder. The approach, risks, and
  verification sections of the design and the two docs describe the ceiling.
- The design says to update the final worker prompt "the same way". The final gate never reuses a pass, so its section
  points only at `verify --exec` and says so, rather than advertising a recorded pass it cannot use.

## Open issues

- The fix key is still recorded after the fix commands even when one exits non-zero. A transient fix failure that changed
  nothing makes the next gate on the same tree skip the fix. Deleting the run's `checks/` folder forces a fresh fix.
- The input digest runs `git ls-files -s` and `git status` once per check, per gate. Cheap at this repo's size; computing
  it once per gate remains the fallback if gate timing regresses.
- `keyEnv` includes `PATH`, the four temp variables, and the git ceiling. A resume on a different host misses every
  record, which is correct but means cross-machine resume gets no reuse.
- A check that reads an input outside its `paths` can still hit a stale pass. The final gate runs fresh and the log names
  every reuse, but a project with loose `paths` will only notice there.
- The agent label uses the saved cursor. During the phase handoff step the cursor is already one past the last task, so
  a `verify` run during handoff records `agent p3 t3` even though phase 3 has two tasks. The label is provenance only;
  the key and the reuse decision do not depend on it.
- `verify --exec` does not interpret shell operators when a command arrives as several arguments. A worker that wants a
  pipeline or a redirect quotes the whole command as one argument.
- The git ceiling means a check cannot discover the worktree's repository from inside the run temp folder. That is the
  point, and a copied repo under temp still works.

## Next-phase notes

- Phase 3 is the last phase. The close-out should note that reuse is proven for gate-to-gate and agent-to-gate passes,
  that the final gate always runs fresh, and that the env profile now carries the git ceiling as part of its key.
- When running the checks after this turn, `test` has a recorded agent pass on the current tree, unless a file under its
  `paths` changed. A gate built from this code should show `test ✓ reused`.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `internal/cli/cli.go`
- `internal/cli/verify.go`
- `internal/cli/verify_test.go`
- `internal/gate/gate.go`
- `internal/gitx/worktree.go`
- `internal/orchestrate/env.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompt_checks_test.go`
- `internal/orchestrate/prompt_templates_test.go`
- `internal/orchestrate/state.go`

## Run log

- Mode: 
- Checkpoints: task-4, task-5
- Verify: verify passed: lint 3.3s, test 30.1s, docs 0s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
