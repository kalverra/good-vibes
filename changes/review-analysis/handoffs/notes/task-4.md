# Task 4: Add the levers and the guard inventory

## Done

- Added `Digest.Levers` with `defer-check`, `order-checks`, `coarser-review-cadence`, and `guard-cluster`. Each lever has a citable ID, a status, a summary, and structured evidence.
- `defer-check` emits one lever per check, with share of verify time, per-turn gate and failure counts, the failures it caught, phase-end coverage, final-gate coverage, and failures that reached the final gate.
- Added `Digest.Inventory` covering the per-turn and final gate checks, configured lenses with stages, guidance bytes, a short flag, and load errors, plus a presence table for known guard files.
- Added `--min-count` and `--min-runs`, rejected negative values, and printed a lever table with the fired count in the text view.
- Extended the fixture with a project config, a lens and guidance, guard files, and a final verify log with a failure; regenerated the goldens.

## Deviations

- `Inventory.Checks` lists checks from both the per-turn and final gate with a `gates` list, rather than only verify checks with a final boolean. The agent needs final-only checks such as `race` to avoid proposing them.
- `defer-check` and `guard-cluster` emit one lever per subject (`defer-check:<name>`, `guard-cluster:<cluster-id>`) so each ID is citable. The design names only the four rules.
- `coarser-review-cadence` uses readable task reviews as its denominator and maps a rejection's findings by review file, so two reviewers on one task round keep their own findings.
- The "short" lens bound is 1200 bytes and appears as `thresholds.lens_guidance_short_bytes`.
- `order-checks` evidence includes `fix` so a reader can see the gate's fix-first rule, but the suggested order is still a plain failure-rate sort as the design says.

## Open issues

- `defer-check:test` fires on this repo: 52% of verify time and 11 failures in 269 per-turn gates (4.1%). Phase 3 must weigh those 11 catches and the final-gate coverage before advising it.
- `guard-cluster` savings are labeled estimates because per-round time is not recorded. The fixture's 40m figure assumes equal rounds.
- The guard-file table checks the project root. In a git worktree `.git` is a file, so hooks in the real git directory are not detected.
- Inventory merges checks by name and command, so a same-named check with a different command appears twice.

## Next-phase notes

- The skill should read `digest.inventory` before proposing a guard and `digest.levers` before speed advice. Cite `defer-check:test`, `guard-cluster:cluster-01`, or a cluster ID; never a suggestion without an ID.
- Lever statuses are exactly `fires`, `does not fire`, `insufficient data`, and `not applicable`.
- `Thresholds` now holds every lever line and the lens short bound. `--min-count` and `--min-runs` move only the recurrence line.
- `analyze.Build` reads `Options.Config` and `Options.ProjectDir`; the CLI loads the merged config so `--set` and the user layer apply.
- The fixture has 2 runs with verify logs and 7 gates: `test` has 3 (one final failure), `race` has one final gate, and the lens `accessibility` is listed with a missing-guidance error.

## Commit

Add analyze levers and guard inventory

The digest now says whether a check can move later, whether checks are ordered well, whether task reviews can thin out, and what a recurring finding costs. It also lists the checks, lenses, and guard files already in place so advice does not repeat them.
