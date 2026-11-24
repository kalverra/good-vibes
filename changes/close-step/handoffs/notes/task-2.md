## Done

- Added `internal/closing` with `State`, `Status`, `CloseoutStatus`, their transitions (`Closed`, `Skip`, `Fail`, `Done`), `Line`, `CloseoutLine`, `SkipReason`, `NextStep`, `CloseCommitBody`, and the `Tree` the later close steps take.
- `orchestrate.Run.Close` now holds `*closing.State`, and `CloseoutState.Status` is `closing.CloseoutStatus`; every JSON tag and status value is unchanged.
- Removed both `isAutoClosed` copies in favor of `Close.Closed()`, moved `CloseLine` and `CloseoutLine` callers onto `closing`, and replaced `closeHint` with `closing.NextStep`, which reads the configured `change.dir`.
- `autoClose` now uses `closing.SkipReason`, `State.Done/Fail/Skip`, and `CloseCommitBody`; `closeADRPath` keeps its `Run.ADRPath` fallback and drops the hard-coded `docs/decisions/<slug>.md`.
- Added `TestStoreLoadsStateWithoutTaskCounts` (old `state.json` with no counts still loads and prints the same line) and `TestNextStepReadsTheConfiguredChangesDir` (a non-default `change.dir` is honoured); moved the line tests into `internal/closing`.

## Deviations

None. The new transitions and `SkipReason` are wired into `autoClose` now, since the extraction made the old assignments duplicates; the rest of phase 3's `autoClose` rewrite is untouched.

## Open issues

- `closing.Tree.Worktree` is unused until phase 3's `Plan.Apply` adds the rollback. It exists now so `NextStep` and later `Apply` share one tree type.
- `autoClose` still owns `Prepare`-style work (docs scan, provenance, `PlanDone`, checkpoint, `Materialize`, rollback). Phase 3 moves it to `closing`.
- An old `state.json` with no task counts still reports `0/0` once on resume, as phase 1's risk note says.
- Non-interactive `land` still prints no `next:` line for a non-auto-closed run; only the interactive `printDone` and the closed path print `NextStep`. That matches today's behavior.

## Next-phase notes

- Phase 3 should build `closing.Prepare`, `Plan.Apply`, `Record`, `ForcedSkips`, and `Order` on `closing.Tree`, `closing.State`, `closing.Line`, `closing.CloseoutLine`, `closing.SkipReason`, and `closing.CloseCommitBody`.
- `orchestrate.Store.CloseFacts` is not added yet; phase 3 adds it for `done`.
- `closing.Tree.Worktree` is the hook for `Apply`'s pre-tree snapshot and rollback; keep `gitx` imported by `closing`.

## Commit

Move close state into one module

The close state lived in orchestrate and cli repeated its readers, so a status change meant touching two packages. The new closing package owns the state, the lines it renders, and the next-step hint, and Run.Close now points at it.
