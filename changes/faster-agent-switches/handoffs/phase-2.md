# Phase 2: Phase 2: Warm the next agent during verify

## Done

### Task 3: Add `Runner.Warm` and `Runner.Close`: a spare per role under the alternate name with `gv.warm=1`, adoption in `ensure` when harness, model, permissions, and start command match, background stop of the old agent, mismatch discard, a blocked spare reported as an unprompted block, and a startup sweep of leftover spares in `New`. Test each path with a fake `hc`.

- `Runner.Warm` starts one background spare per role under the role's alternate `-b` name, labeled `gv.warm=1`, bounded by the ready start limit and never failing the run.
- `roleAdapter.ensure` adopts a ready spare when harness, model, permissions, and the `Starter` command match, takes its pin, sets a fresh session token, resets the usage baseline, clears `gv.warm`, and stops the old agent in the background.
- A mismatched or failed spare is discarded and the turn starts fresh as before; a blocked spare is adopted and returns an unprompted block.
- `Runner.Close` cancels starts in flight and stops every spare; `runner.New` sweeps `hc ls --label gv.run=<id> --label gv.warm=1` and stops what a crash left behind.
- `fakeHC` now answers `ls` and `label`, tracks terminal labels, and can hold a `run` so the "awaited, not duplicated" path is tested.

### Task 4: Have the lane warm the next fresh worker after a settled worker turn, using the current lineup within a phase and the next phase's roster lineup at a phase's last task, and warm task-cadence reviewers the same way. Call `Close` on every way a run ends. Test with a fake warmer: warm points, fix rounds, the final gate, and stop paths. Docs: the runners section of `docs/concepts/orchestrated-runs.md`.

- The lane warms the next fresh worker after every settled, unblocked task turn. A later real task in the phase uses the
  current lineup; a phase's last real task uses the next sequential phase's roster lineup and phase role name.
- It warms task-cadence reviewers when the next review starts a new reviewer conversation, and a fix round that reuses a
  live reviewer conversation warms nothing.
- `orchestrate` now has the design's `warmer` seam, implemented by `*runner.Runner` in production, with a test-only
  `SetWarmer` hook. `Start` registers each lane's runner and defers `Close` with a fresh 15s context on every return
  path.
- Tests cover in-phase warm, the next phase's roster model, a `Docs: none` skip, a fix round that keeps the live worker,
  nothing before the final gate, and close on finish, a blocked stop, and context cancel.
- Docs: the runner warm-ahead paragraph in `docs/concepts/orchestrated-runs.md`.

### Task 5: Hide `gv.warm=1` agents from the panel's role pills and note the spare pane in `docs/guides/herdr.md`. Validate with `herdr-app check internal/herdr/mod`.

- `matchTerminal` in `internal/herdr/mod/panel.js` now skips a terminal labeled `gv.warm=1`, so the panel joins a role
  only to its live agent. Agent pills and the blocked-agent banner therefore never bind to a spare.
- `docs/guides/herdr.md` names the spare's alternate `-b` name, its `gv.warm=1` label, its temporary pane in the wall,
  and the label clearing on adoption.
- The mod check passes; `good-vibes docs lint` passes.

## Deviations

### Task 3

- A discarded or failed spare is only stopped when its start actually succeeded. A failed start may have no terminal, and stopping the name blindly could kill an unrelated agent that holds it; the next `New` sweep removes a half start.
- A `ResumePending` turn also looks under the alternate name when the base name is missing, so an adopted spare that survived a process restart can still settle its turn.
- Fresh starts always use the role's base name; only spares alternate. This keeps the next-turn name deterministic after adoption.

### Task 4

- The next-worker search skips `Docs: none` tasks, because they run no worker turn. A phase whose remaining tasks are
  all `Docs: none` therefore warms the next phase instead of a same-phase worker that would never run.
- A group lane warms only inside its own phase. At its last task it warms no later phase, because another lane owns
  that phase and would otherwise get a spare under its role name.

### Task 5

- The task says to validate with `herdr-app check internal/herdr/mod`. `docs/guides/herdr.md` already warns that
  checking the source folder writes `herdr.d.ts`, `gpui-kit.d.ts`, and `jsconfig.json` into it, where `//go:embed`
  would pick them up. I ran the `mod` check instead, `GOOD_VIBES_HERDR_CHECK=1 go test -count=1 -run
  '^TestCheckEmbeddedMod$' ./internal/herdr/`, which installs the embedded mod into a temp home and runs `herdr-app
  check` on that copy.

## Open issues

### Task 3

- The lane does not call `Warm` or `Close` yet; that is the next task, so no run uses spares today.
- The OpenCode newest-session risk from Task 1 still applies to warm adoption: a spare that creates a session before its first prompt makes the ledger and confirmer read the spare's session. Verify against a real spare before relying on OpenCode warm starts.
- `Close` is only exercised by tests until the lane shutdown path calls it.
- The panel's `gv.warm=1` filter lives in herdr-app and is not part of this change.

### Task 4

- The OpenCode newest-session risk from Task 1 still applies to warm adoption: a spare that creates a session before its
  first prompt makes the ledger and confirmer read the spare's session. Verify against a real spare before relying on
  OpenCode warm starts.
- A reviewer spare started before a review that is then skipped (tests and docs only) stays idle until the run ends. The
  cost is one agent start.
- Group lanes' spares close at run end, not when a lane finishes. A long parallel run can keep a lane's unused spare
  alive until the whole run ends.

### Task 5

- A spare is hidden from role pills but still visible as a pane in the run's wall for the length of verify and review,
  as the design's "Two agents per role on screen" risk says.
- The check against a real OpenCode spare still stands: the spare's session may be read before its first prompt.

## Next-phase notes

### Task 3

- `Runner.Warm(ctx, role, inner, req)` and `Runner.Close(ctx) error` already match the design's `warmer` interface; `Warm` never returns an error.
- Warm with the role name of the turn that will adopt the spare. For a next-phase roster, pass that phase's role (for example `worker-p3`) or the next adapter looks under a different name and starts fresh.
- Pass `Dir`, `Model`, and `Permissions` from the next turn. A change in any of them (or in the start command) discards the spare.
- Call `Close` on the run's shutdown path with a fresh 15s context, not the canceled run context.

### Task 4

- The panel work only needs `gv.warm=1` filtering in role pills; the runner already labels every spare, and adoption
  clears the label.
- `SetWarmer` exists only in `export_test.go`, so production code cannot inject a fake. Wire new tests through it rather
  than building a Herdr runner.
- The warm point is in `lane.task` immediately after `workerTurn`. Phase fix turns do not call it, because the last task
  turn already warmed the next phase. An integration round also skips it, so the first worker of a phase after an
  integration round starts cold.
- `runner.closeWarmers` is deferred in `orchestrate.Start`. Any new run entry path must close warmers the same way.

### Task 5

- The only panel seam for role agents is `matchTerminal`; any new view that joins roles to terminals should use it (or
  apply the same `gv.warm` filter) or a spare can appear as the role.
- No script test covers the panel JS. Validation for mod changes is the `mod` verify check, not a direct `herdr-app
  check` on the source folder.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/guides/herdr.md`
- `internal/herdr/mod/panel.js`
- `internal/orchestrate/export_test.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/progress.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/warm.go`
- `internal/orchestrate/warm_test.go`
- `internal/runner/core.go`
- `internal/runner/core_test.go`
- `internal/runner/runner.go`
- `internal/runner/warm.go`
- `internal/runner/warm_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, task-5
- Verify: verify passed: mod 2s, docs 800ms; skipped: lint (no matching files), test (no matching files)
- Rounds used: 1 of 2; verify failures: 0
