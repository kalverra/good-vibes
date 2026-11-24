# Task 2 notes

## Done

- `docs/reference/commands.md` says a `commit` or `sign` replay of a stopped run keeps its worktree and saves the new
  branch tip, so the replay survives a resume instead of the branch rewinding.
- `GLOSSARY.md` defines `Materialize` as the one operation that writes a run's checkpoints to its branch, naming its
  callers.
- `docs/concepts/orchestrated-runs.md` names the saved tip a resume starts from and drops a handoff paragraph that
  repeated the usage text, leaving it at 1219 written lines under the 1220 budget.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 2 and Phase 3 change callers but not the user-facing command behavior, so these docs should still hold. Re-run
  `good-vibes docs lint` after edits to the concept doc, which sits one line under its budget.

## Commit

Document the saved replay and materialize

A replay of a stopped run now saves its branch tip, but the docs never told a person that a resume keeps it. Naming
Materialize in the glossary gives the one operation behind commit, sign, landing, and the run loop a common name.
