# Task 4

## Done

- `endPhase`'s legacy handoff branch now calls `l.abandonTurn("worker")`, which drops a stale worker pending marker,
  its blocker, and its open window unless the step is `close-out`.
- `runner.beginPhase` calls `l.resetMarkers()` on the run lane instead of writing `Pending` and `Blocker` itself.
- Added tests for the legacy handoff marker reset, the close-out exception that keeps both markers, and the phase
  boundary reset.
- Extended the "Pending and blocker" section of `docs/reference/run-state.md` with the phase-boundary reset and the
  close-out exception.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 2 is the last phase in the design. The only remaining `.Pending` and `.Blocker` writes sit in `turn.go`,
  `state.go`, and the status read models that clone a blocker for display.

## Commit

Route the last marker writes through turn.go

The turn helpers now own every cursor marker write, so a future rule change has one home. The legacy handoff reset and
the phase boundary reset keep their old behavior, including the close-out exception that leaves a live turn's markers
for the resume.
