# Task 1 notes

## Done

- Added `harness.TurnEnder` and an OpenCode implementation that confirms a turn from the newest exported session: an
  `idle` message after the prompt time with `outcome: succeeded`, after an assistant message with `finish: stop`.
- Shared OpenCode's session lookup between `SessionUsage` and `TurnEnded`, and read both the older nested `info` export
  shape and the newer top-level shape.
- Taught `settleGuard` a per-agent confirmer, a 2s confirmed window, and the 15s fallback. A wake restarts the settle,
  new processes hold the turn in either window, and blocked returns at once. A record read error warns once and leaves
  that agent on the fallback window for the run.
- Registered the confirmer from `roleAdapter` before each prompt with the agent name, worktree, session pin, and send
  time.
- Tested the guard with fake hosts, confirmer, and process tables; tested registration through `roleAdapter`; tested the
  OpenCode confirmer against fixture exports.
- Added the settle paragraph to `docs/concepts/orchestrated-runs.md` and corrected the related Herdr guide section.

## Deviations

- The concept doc had no existing settle paragraph, so the new one went in the Runners section after agent names.
- `docs/guides/herdr.md` also described every turn as costing 15s, so its quiet-window section was updated to name the 2s
  confirmed window and the fallback.

## Open issues

- OpenCode ignores the session pin and reads the newest session for the worktree. If a warm spare creates a session
  before its first prompt, both the ledger and the confirmer read the spare's session. Confirm this against a real spare
  before relying on OpenCode warm starts.
- The OpenCode lookup still trusts `session list` to put the newest session first; the confirmer and ledger share that
  assumption.
- The confirmer runs `opencode session export` on every settle poll while idle and unconfirmed, once a second by
  default. That is the designed behavior, but it makes the export command part of the hot path.
- A single record read error permanently disables confirmation for that agent for the rest of the run, per the design.

## Next-phase notes

- `coreHost.registerTurn` and the `turnRegistrar` seam already let a caller register a confirmer; warm adoption needs no
  new settle plumbing.
- When warming an OpenCode spare, keep it from creating a session before the first prompt or make the ledger and
  confirmer read by pin. This is the design's newest-session risk.
- A later Claude confirmer can reuse the same guard path; only its start command's disallowed self-wake tools are still
  outstanding.
