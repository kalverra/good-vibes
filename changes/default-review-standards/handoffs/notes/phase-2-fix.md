# Phase 2 fix note

## Done

- The `.Context` override guard is recorded per template in `promptSet.contextChecks`, next to the `.Rules` list, and
  lives in one `checkContext(stack)` method that both `loadReviewPrompts` and the base-sync reload in `loadReviewStack`
  call.
- A root `REVIEW.md` that lands on the base after prompt load now stops the run instead of being silently dropped by a
  custom reviewer or handoff template that never renders `.Context`.
- The guard's message names the missing input: the review standards or a root `REVIEW.md`; `contextError` replaces
  `reviewContextError`, and the reason is stored once as `contextRemedy`.
- `TestReviewStackReloadChecksContextGuard` covers both the reviewer and handoff templates across a base sync that adds
  a root `REVIEW.md`.
- `docs/reference/config.md` and its source in `internal/config/defaults.toml` record that both guards re-run after a
  base sync.

## Deviations

None. The `.Context` guard still covers only the reviewer and handoff templates, because the final reviewer's standards
live in its non-configurable system prompt.

## Open issues

- None.

## Next-phase notes

- `good-vibes standards` can read `review.Load` directly; the lane cache is only for a base that moved after prompt load.
- Adding a configurable reviewer template that reads `.Context` or `.Rules` means adding its label to `contextChecks` or
  `ruleChecks` in `loadReviewPrompts`, so the reload keeps guarding it.

## Commit

fix(review): recheck context guard after sync

A custom reviewer or handoff template loaded cleanly when the run had no standards, then silently dropped a root
`REVIEW.md` that arrived on a synced base. Re-running the guard with the reloaded stack keeps the load-time rule true
for the whole run.
