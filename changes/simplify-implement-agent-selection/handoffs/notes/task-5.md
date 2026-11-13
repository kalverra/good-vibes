# Task 5 notes

## Done

- Documented run-wide agent selection as the default: a multi-phase orchestrated run opens on **All phases** with the
  agents pane focused and the worker under the cursor, the right pane reads **Run Assignment**, and `tab` moves from the
  agent controls to the phase list.
- Documented individual phases and the final gate as the exceptions: a phase edit changes only that phase and keeps `c`
  and `A`, while an explicit final worker or reviewer list stays independent of later run-wide edits. A one-phase run
  focuses the same controls without a redundant All phases row.
- Documented mixed by-effort and resumed rosters: the run row and cards read `mixed across phases`, opening, navigating,
  refreshing discovery, canceling, and starting unchanged leave the saved lineup alone, and a confirmed run-wide edit
  replaces every phase's agents, keeps cadence, clears profile markers, and replans an inherited final gate.
- Updated the implement reference, config reference, session and orchestrated-run concepts, and README key hints that
  still said `tab` moved between phases and `A` was the primary way to edit the run.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- The picker flow is now described in `docs/concepts/orchestrated-runs.md#picking-agents`,
  `docs/concepts/implement-sessions.md#before-it-starts`, `docs/reference/commands.md` under `implement`,
  `docs/reference/config.md`, and the README orchestrated-run paragraph. Keep those five places in step when scope keys
  or the initial focus change.
- Historical ADRs in `docs/decisions/` still describe the picker as it was when they were written; they were left alone.
