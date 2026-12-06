# Phase 3 fix handoff

## Done

- `verifyLogName` now prefers the failing check's log, then a running check's, then any check with a log, so the compact verify row points at the right log on failure instead of the first log it finds.
- `verifyTailRows` is the single source for trimming blank lines and applying `verifyTailMaxLines`; `renderVerifyTail` styles its rows and `agentStripMinRows` counts them, and `countVerifyTailLines` is gone.
- `compactLayout` now owns the whole compact frame budget: plan and lane visibility, the agent row limit, and the drawer rows. `renderCompact` and `compactInspectorViewport` read it, and `compactDrawerRows` is gone.
- `trimAgentStripFixed` replaces the sort-and-priority scheme with arithmetic: verify and gate rows last, then failure tail lines, then the header if room remains, capped to the limit.
- Tests cover strip limits 1 through 5 (header absent through 3, failure tail from 3, header back at 4) and a verify row whose passed and failed checks carry different logs.

## Deviations

- None.

## Open issues

- The planned final-gate baseline is still rebuilt from a fresh `Draft` once per render. A `Draft` gate-reset helper would remove the remaining replan.
- `m rounds` still has no `orchestrate.Draft` setter, so neither the Launchpad nor the Phase Customizer shows a rounds control.
- The `PickForPhase` boundary picker still uses the old card layout; it was deferred from task 2 and remains a docs/close-out item.
- `docs/concepts/implement-sessions.md` and the second half of `docs/reference/commands.md` still describe the old two-pane start screen.

## Next-phase notes

- `compactLayout` is now the only place that decides which compact sections fit and how many rows each gets. Add any new compact section there so scrolling clamps stay aligned with what the frame draws.
- `agentStripMinRows` still counts the header, verify row, failure tails, and gate row. Update it whenever a fixed roster row is added or removed.
- `verifyLogName` returns one log per strip. If separate logs for multiple failures are wanted, the row budget and rendering need to change together.

## Commit

fix(tui): point verify at failing log

Show the failing check's log on the compact verify row so a short terminal still leads to the useful output. The tail budget now shares one trimming helper with the rendered rows, and the compact layout budget has one owner.
