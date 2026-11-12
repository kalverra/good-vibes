# Task 4 note

## Done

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

## Deviations

- The next-worker search skips `Docs: none` tasks, because they run no worker turn. A phase whose remaining tasks are
  all `Docs: none` therefore warms the next phase instead of a same-phase worker that would never run.
- A group lane warms only inside its own phase. At its last task it warms no later phase, because another lane owns
  that phase and would otherwise get a spare under its role name.

## Open issues

- The OpenCode newest-session risk from Task 1 still applies to warm adoption: a spare that creates a session before its
  first prompt makes the ledger and confirmer read the spare's session. Verify against a real spare before relying on
  OpenCode warm starts.
- A reviewer spare started before a review that is then skipped (tests and docs only) stays idle until the run ends. The
  cost is one agent start.
- Group lanes' spares close at run end, not when a lane finishes. A long parallel run can keep a lane's unused spare
  alive until the whole run ends.

## Next-phase notes

- The panel work only needs `gv.warm=1` filtering in role pills; the runner already labels every spare, and adoption
  clears the label.
- `SetWarmer` exists only in `export_test.go`, so production code cannot inject a fake. Wire new tests through it rather
  than building a Herdr runner.
- The warm point is in `lane.task` immediately after `workerTurn`. Phase fix turns do not call it, because the last task
  turn already warmed the next phase. An integration round also skips it, so the first worker of a phase after an
  integration round starts cold.
- `runner.closeWarmers` is deferred in `orchestrate.Start`. Any new run entry path must close warmers the same way.
