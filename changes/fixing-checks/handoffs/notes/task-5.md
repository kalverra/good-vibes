# Task 5: Docs update the config and command references, orchestrated-run concepts, init config template and golden, redefine **Gate** and add **Fixing check** in `GLOSSARY.md`, document that `paths` cover rewrites, and run docs lint.

## Done

- Rewrote the `implement.verify` gate section in `docs/reference/config.md`: one ordered named-check list, fixing checks first and serial, gating on exit status, evolving changed-file applicability, named rewrite reporting, and post-run reuse. Removed the `implement.verify.fix` key row and documented the gate-level `fix` migration for task, final, and profile-final configs.
- Documented the `paths` contract that a fixing check's patterns cover every file it reads and writes, with the stale-output cost spelled out, and noted that the final gate keeps no store and runs fresh.
- Updated `docs/reference/commands.md` so `verify` explains config-order selection, named rewrite output, and reuse of a fixing check's post-run pass.
- Updated `docs/concepts/orchestrated-runs.md`: the loop, check rows, reuse, review cadence, run environment, worker and reviewer prompts, verify safety, final verify shape, and verify log all describe the one check list.
- Added a verify block with a `fix = true` lint check to `internal/templates/files/config.toml`, refreshed its golden, redefined **Gate** and added **Fixing check** in `GLOSSARY.md`. `good-vibes docs lint` and `good-vibes check fixing-checks` pass.

## Deviations

- Task 4 said the init template had no verify block and left its golden unchanged. This task explicitly names the template and golden, so I added the block and refreshed the golden, and corrected the design's living-docs sentence to match.

## Open issues

- None.

## Next-phase notes

- This is the last task in the design. Every phase checkbox is done after the binary ticks this one; the change is ready for close-out.
- The init template now gives new projects a fixing `lint` check and a reading `test` check. It does not pin a toolchain, so a new project whose `paths` or commands differ still needs an edit.
