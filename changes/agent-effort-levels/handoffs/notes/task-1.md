# Task 1: Role effort parsing and shared validation

## Done

- Exported `config.EffortLevels` and `config.ValidateEffort` and routed config validation through them.
- Added `Effort` to `orchestrate.Role` with `#<effort>` parsing in `ParseRole` and formatting in `Role.String`.
- Added `Effort` to `feed.Role` and copied it from resolved worker and reviewer roles.
- Added tests for role parsing (valid, invalid, and empty suffixes), formatting, effort equality, reviewer deduplication, JSON round-trips, feed output, and shared config validation.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Effort is parsed and stored only; no turn builder or adapter reads it yet, so `Request.Effort` still comes from the existing final-gate and consult paths.
- `Role.String()` includes `#<effort>`, which makes same-model reviewers at different efforts distinct in validation and equality. Phase 2 UI can rely on that when labeling mixed buffers.
- `config.EffortLevels` is an exported mutable slice. Treat it as read-only; use `config.ValidateEffort` for checks.

## Commit

feat(roles): Parse effort suffixes on agent roles

Roles now carry an optional reasoning level so a pair can put a worker and
reviewer on the same model at different effort. The shared validation and feed
field give later turn builders and adapters one place to read it from.
