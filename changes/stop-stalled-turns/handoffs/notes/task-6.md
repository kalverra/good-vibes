# Task 6: Amend the high-level docs for per-turn pre-checks

## Done

- `ARCHITECTURE.md`: the orchestration paragraph under "Entry and flow" now says `orchestrate` repeats the pre-checks opted into `each_turn` before each worker turn.
- `GLOSSARY.md`: the Pre-check definition runs before `implement` starts an agent and again before each worker turn when its config sets `each_turn`.
- `good-vibes docs lint` passes.

## Deviations

None.

## Open issues

None.

## Next-phase notes

`ARCHITECTURE.md` and `GLOSSARY.md` are high-level docs and guarded; both are inside the change's `amends` list, so the edit is expected. `docs/reference/config.md` already carries the field detail, so the high-level docs only restate the timing and rely on that reference.

## Commit

Document per-turn pre-checks in the high-level docs

The architecture and glossary still said a pre-check runs only before `implement` starts. They now name the per-turn repeat so the overview matches the config reference and the runner.
