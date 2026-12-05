# Task 3 notes

## Done

- `GateState` now saves `Reviewed`, the tree the last review round judged, and `Findings`, each with its bracketed category and the reviewer that raised it; `GateVerdict` also saves its verdict file path.
- From round 2 the gate writes a `final-r<k>-fix` packet from `Reviewed` to the current tree and renders the previous findings, their verdict files, and the fix packet in both the reviewer and docs pass turns, with the confirm-fix, review-the-fix, and Correctness-only-elsewhere rules.
- The docs pass in a follow-up round computes impact from the fix diff only, re-judges the docs the fix touched or whose covered code it touched, and carries the previous still-true verdict for every other doc. A resumed docs pass now sends its docs map only on a fresh session.
- Added `implement.final.effort` (default `high`), saved it on the run, passed it as `Request.Effort`, and mapped it to Claude's `--effort` in both start and print mode.
- Added tests for the follow-up prompt, narrow fix packet, docs carry-forward, default effort, Claude argv, and config validation; updated the final gate sections of `docs/concepts/orchestrated-runs.md`, `docs/reference/config.md`, and `internal/config/defaults.toml`.

## Deviations

- I saved effort in `RunSettings` so a resume keeps the level the run started with, the same way it saves `FinalVerify`. The design named only the config key.
- The docs pass map is now sent only when the docs pass starts a fresh conversation. Task 2 listed that slimming as phase 2 work; the follow-up round was the natural place to do it.
- `Reviewed` is a `write-tree` id from `Worktree.Tree()`, not a hidden checkpoint ref. It uses the same staging and tree write a checkpoint does, and `DiffSince` accepts it directly.

## Open issues

- The review round number in prompts is `FinalReviews`, the run-wide count that names files, while `GateState.Round` stays the loop's round budget and resets on resume. Later blocking rules should pick one explicitly.
- A follow-up prompt lists the saved verdict paths when the state has them and falls back to `final-review-r<prior>-<n>.md` only when it does not.

## Next-phase notes

- Task 4 can use `GateState.Findings` directly: `Category` is already extracted by `findingCategory`, and an empty one means no readable category.
- `finalReview` calls `finalFollowUpContext` for the fix packet and `ensureFollowUpVerdicts` for old state; add the blocking rules there or just above it, not in the templates.
- The docs pass carry-forward is `carryForwardDocVerdicts`; a deferred-findings change should leave stale verdicts out of it.

## Commit

feat(gate): run final review follow-ups on the fix

Later final rounds re-read the whole change, so they repeated old findings and could miss whether a fix worked. They now check the prior findings against a focused fix packet while keeping the reviewer's conversation and the configured effort level.
