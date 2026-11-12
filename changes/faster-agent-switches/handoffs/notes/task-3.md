# Task 3 note

## Done

- `Runner.Warm` starts one background spare per role under the role's alternate `-b` name, labeled `gv.warm=1`, bounded by the ready start limit and never failing the run.
- `roleAdapter.ensure` adopts a ready spare when harness, model, permissions, and the `Starter` command match, takes its pin, sets a fresh session token, resets the usage baseline, clears `gv.warm`, and stops the old agent in the background.
- A mismatched or failed spare is discarded and the turn starts fresh as before; a blocked spare is adopted and returns an unprompted block.
- `Runner.Close` cancels starts in flight and stops every spare; `runner.New` sweeps `hc ls --label gv.run=<id> --label gv.warm=1` and stops what a crash left behind.
- `fakeHC` now answers `ls` and `label`, tracks terminal labels, and can hold a `run` so the "awaited, not duplicated" path is tested.

## Deviations

- A discarded or failed spare is only stopped when its start actually succeeded. A failed start may have no terminal, and stopping the name blindly could kill an unrelated agent that holds it; the next `New` sweep removes a half start.
- A `ResumePending` turn also looks under the alternate name when the base name is missing, so an adopted spare that survived a process restart can still settle its turn.
- Fresh starts always use the role's base name; only spares alternate. This keeps the next-turn name deterministic after adoption.

## Open issues

- The lane does not call `Warm` or `Close` yet; that is the next task, so no run uses spares today.
- The OpenCode newest-session risk from Task 1 still applies to warm adoption: a spare that creates a session before its first prompt makes the ledger and confirmer read the spare's session. Verify against a real spare before relying on OpenCode warm starts.
- `Close` is only exercised by tests until the lane shutdown path calls it.
- The panel's `gv.warm=1` filter lives in herdr-app and is not part of this change.

## Next-phase notes

- `Runner.Warm(ctx, role, inner, req)` and `Runner.Close(ctx) error` already match the design's `warmer` interface; `Warm` never returns an error.
- Warm with the role name of the turn that will adopt the spare. For a next-phase roster, pass that phase's role (for example `worker-p3`) or the next adapter looks under a different name and starts fresh.
- Pass `Dir`, `Model`, and `Permissions` from the next turn. A change in any of them (or in the start command) discards the spare.
- Call `Close` on the run's shutdown path with a fresh 15s context, not the canceled run context.
