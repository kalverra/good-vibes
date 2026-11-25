# Task 5: Docs: replace the lint pre-check example

## Done

- Replaced the `lint` pre-check example in `docs/reference/config.md` with a focus-gate check (opted into `each_turn`) and a tool-present check.
- Replaced the same example in the `defaults.toml` comment and renamed the disabled-override example to match.
- Documented that a pre-check reads machine state and never the project's code, that `each_turn` checks are capped at 5s and may not repeat a verify or final-gate command, and that any check over two seconds prints a warning.

## Deviations

None.

## Open issues

None.

## Next-phase notes

`docs/reference/config.md` is back at its 900-line budget exactly, so the next addition there needs a trim or a renewed budget reason.

## Commit

Document focus-gate pre-check examples

The old example ran a linter with a 120s timeout, which teaches the exact pattern the per-turn limits reject. The new examples show a readiness probe and how far a per-turn check may go.
