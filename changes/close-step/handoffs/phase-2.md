# Phase 2: Phase 2: One close state and next step

## Done

### Task 2: Create `internal/closing` with `State`, `Status`, `CloseoutStatus`, their transitions, `Line`, `CloseoutLine`, `SkipReason`, `NextStep`, and `CloseCommitBody`; point `Run.Close` and `CloseoutState.Status` at them with the same JSON; replace both `isAutoClosed` copies, `CloseLine`, `CloseoutLine`, `closeHint`, and the `closeADRPath` fallback; add a test that an old `state.json` loads and a `NextStep` test with a non-default `change.dir`

- Added `internal/closing` with `State`, `Status`, `CloseoutStatus`, their transitions (`Closed`, `Skip`, `Fail`, `Done`), `Line`, `CloseoutLine`, `SkipReason`, `NextStep`, `CloseCommitBody`, and the `Tree` the later close steps take.
- `orchestrate.Run.Close` now holds `*closing.State`, and `CloseoutState.Status` is `closing.CloseoutStatus`; every JSON tag and status value is unchanged.
- Removed both `isAutoClosed` copies in favor of `Close.Closed()`, moved `CloseLine` and `CloseoutLine` callers onto `closing`, and replaced `closeHint` with `closing.NextStep`, which reads the configured `change.dir`.
- `autoClose` now uses `closing.SkipReason`, `State.Done/Fail/Skip`, and `CloseCommitBody`; `closeADRPath` keeps its `Run.ADRPath` fallback and drops the hard-coded `docs/decisions/<slug>.md`.
- Added `TestStoreLoadsStateWithoutTaskCounts` (old `state.json` with no counts still loads and prints the same line) and `TestNextStepReadsTheConfiguredChangesDir` (a non-default `change.dir` is honoured); moved the line tests into `internal/closing`.

## Deviations

### Task 2

None. The new transitions and `SkipReason` are wired into `autoClose` now, since the extraction made the old assignments duplicates; the rest of phase 3's `autoClose` rewrite is untouched.

## Open issues

### Task 2

- `closing.Tree.Worktree` is unused until phase 3's `Plan.Apply` adds the rollback. It exists now so `NextStep` and later `Apply` share one tree type.
- `autoClose` still owns `Prepare`-style work (docs scan, provenance, `PlanDone`, checkpoint, `Materialize`, rollback). Phase 3 moves it to `closing`.
- An old `state.json` with no task counts still reports `0/0` once on resume, as phase 1's risk note says.
- Non-interactive `land` still prints no `next:` line for a non-auto-closed run; only the interactive `printDone` and the closed path print `NextStep`. That matches today's behavior.

## Next-phase notes

### Task 2

- Phase 3 should build `closing.Prepare`, `Plan.Apply`, `Record`, `ForcedSkips`, and `Order` on `closing.Tree`, `closing.State`, `closing.Line`, `closing.CloseoutLine`, `closing.SkipReason`, and `closing.CloseCommitBody`.
- `orchestrate.Store.CloseFacts` is not added yet; phase 3 adds it for `done`.
- `closing.Tree.Worktree` is the hook for `Apply`'s pre-tree snapshot and rollback; keep `gitx` imported by `closing`.

## Files touched

- `internal/cli/change_cmds.go`
- `internal/cli/cli_test.go`
- `internal/cli/commit.go`
- `internal/cli/export_test.go`
- `internal/cli/land.go`
- `internal/cli/land_test.go`
- `internal/closing/commit.go`
- `internal/closing/nextstep_test.go`
- `internal/closing/state.go`
- `internal/closing/state_test.go`
- `internal/orchestrate/autoclose.go`
- `internal/orchestrate/autoclose_test.go`
- `internal/orchestrate/closeout.go`
- `internal/orchestrate/closeout_test.go`
- `internal/orchestrate/commit.go`
- `internal/orchestrate/commit_test.go`
- `internal/orchestrate/report.go`
- `internal/orchestrate/report_build_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/state_test.go`
- `internal/orchestrate/summary.go`
- `internal/orchestrate/summary_test.go`

## Run log

- Mode: 
- Checkpoints: task-2
- Verify: verify passed: lint 6.3s, test 59.3s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
