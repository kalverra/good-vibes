# Phase 2: Phase 2: Make final rounds converge

## Done

### Task 3: Add follow-up rounds: save `Reviewed` and `Findings` on `GateState` after each review round. From round 2, render the previous findings, their verdict paths, and a `final-r<k>-fix` packet from the reviewed tree to the current tree, with the confirm-fix, review-the-fix, and Correctness-only-elsewhere rules. Have the docs pass judge only the impact docs the fix touched. Add `implement.final.effort` (default `high`) passed as `Request.Effort`, which Claude maps to `--effort`. Update the final gate section of `docs/concepts/orchestrated-runs.md`.

- `GateState` now saves `Reviewed`, the tree the last review round judged, and `Findings`, each with its bracketed category and the reviewer that raised it; `GateVerdict` also saves its verdict file path.
- From round 2 the gate writes a `final-r<k>-fix` packet from `Reviewed` to the current tree and renders the previous findings, their verdict files, and the fix packet in both the reviewer and docs pass turns, with the confirm-fix, review-the-fix, and Correctness-only-elsewhere rules.
- The docs pass in a follow-up round computes impact from the fix diff only, re-judges the docs the fix touched or whose covered code it touched, and carries the previous still-true verdict for every other doc. A resumed docs pass now sends its docs map only on a fresh session.
- Added `implement.final.effort` (default `high`), saved it on the run, passed it as `Request.Effort`, and mapped it to Claude's `--effort` in both start and print mode.
- Added tests for the follow-up prompt, narrow fix packet, docs carry-forward, default effort, Claude argv, and config validation; updated the final gate sections of `docs/concepts/orchestrated-runs.md`, `docs/reference/config.md`, and `internal/config/defaults.toml`.

### Task 4: Defer late findings: add `implement.final.blocking_after` and `implement.final.late_blocking`, move non-blocking findings to `GateState.FollowUps`, approve a round with none blocking, and treat a finding without a category as blocking. On a spent budget, name `good-vibes implement <slug> --accept-findings` as the remedy; the flag moves open findings to follow-ups and approves. Carry the accept command in the feed and offer **Accept findings** in the panel's stop banner beside **Resume**, sent the same way, and describe it in `docs/guides/herdr.md`. List follow-ups in the closeout prompt and the run summary. Add **Follow-up** to `GLOSSARY.md`, and document the keys and the flag where the final gate and commands are described.

- Added `implement.final.blocking_after` (default `2`) and `implement.final.late_blocking` (default `Correctness` and `Docs`), with validation and a resume that keeps the rules the run saved.
- A final review round now splits its findings. Through `blocking_after` every finding blocks; later only a `late_blocking` category blocks, a finding with no readable `[Category]` always blocks, and a round with nothing blocking approves.
- Deferred findings move to `GateState.FollowUps`, which the close-out prompt lists under `## Follow-ups` and the run summary shows as `- Follow-ups:` instead of `- Open issues:`.
- A spent final review budget stops with every open finding in the reason and names `good-vibes implement <slug> --accept-findings`. That resume flag (`--accept-findings`, which implies a resume) moves the findings to follow-ups and approves without another reviewer turn.
- The feed carries `accept_findings` only for that stop, and the Herdr stop banner shows **Accept findings** beside **Resume**, sending the feed's command the same way. Documented the keys, flag, feed field, glossary term, and panel behavior.

## Deviations

### Task 3

- I saved effort in `RunSettings` so a resume keeps the level the run started with, the same way it saves `FinalVerify`. The design named only the config key.
- The docs pass map is now sent only when the docs pass starts a fresh conversation. Task 2 listed that slimming as phase 2 work; the follow-up round was the natural place to do it.
- `Reviewed` is a `write-tree` id from `Worktree.Tree()`, not a hidden checkpoint ref. It uses the same staging and tree write a checkpoint does, and `DiffSince` accepts it directly.

### Task 4

- The design named only the two config keys. I also saved `blocking_after` and `late_blocking` in `RunSettings`, the way `FinalEffort` is saved, so a resume keeps the rule the run started with. `blocking_after` is a pointer in the saved settings so an explicit zero survives; old runs with no saved value keep reading config.
- The late-round test counts the visible review round (`GateState.Round + 1`). `GateState.Round` counts fix rounds and starts at zero, so using it directly would have made round 3 use the round-2 rules. A resume still resets the count, as the design says.
- The panel's accept action shares the resume send path in `actions.js`; the feed field is the only thing that decides whether the button appears, so the panel still never changes a run itself.

## Open issues

### Task 3

- The review round number in prompts is `FinalReviews`, the run-wide count that names files, while `GateState.Round` stays the loop's round budget and resets on resume. Later blocking rules should pick one explicitly.
- A follow-up prompt lists the saved verdict paths when the state has them and falls back to `final-review-r<prior>-<n>.md` only when it does not.

### Task 4

- `--accept-findings` is a resume choice and is not saved on the run; a new-run invocation ignores it. It only approves when the saved gate has open `Findings`, so a verify-stage stop with the flag still runs its gate.
- Follow-ups are deduped by text and category. A reviewer that rephrases the same deferred finding can add a second close-out entry.
- The stop reason embeds the full finding text, so a very long round can make a multi-line stop reason; status and the feed carry it as one string.

## Next-phase notes

### Task 3

- Task 4 can use `GateState.Findings` directly: `Category` is already extracted by `findingCategory`, and an empty one means no readable category.
- `finalReview` calls `finalFollowUpContext` for the fix packet and `ensureFollowUpVerdicts` for old state; add the blocking rules there or just above it, not in the templates.
- The docs pass carry-forward is `carryForwardDocVerdicts`; a deferred-findings change should leave stale verdicts out of it.

### Task 4

- `Policy.FinalBlockingAfter` and `Policy.FinalLateBlocking` hold the effective rule; `splitFinalFindings` and `blocksFinalFinding` in `policy.go` are the only split points, and `finalBudgetStop`/`acceptFinalFindings` in `final.go` own the spent-budget remedy.
- A later change that moves cadence into the final worker suggestion should leave these settings alone; they are final-gate only.
- The feed field is additive and did not bump `feed.Version`.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/guides/herdr.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `docs/reference/run-state.md`
- `internal/cli/implement.go`
- `internal/cli/reference.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/feed/feed.go`
- `internal/feed/feed_test.go`
- `internal/harness/claude.go`
- `internal/harness/harness.go`
- `internal/harness/harness_test.go`
- `internal/herdr/mod/actions.js`
- `internal/herdr/mod/panel.js`
- `internal/herdr/mod_panel_test.go`
- `internal/orchestrate/closeout.go`
- `internal/orchestrate/doc.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/final_blocking_test.go`
- `internal/orchestrate/policy.go`
- `internal/orchestrate/policy_test.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompt_templates_test.go`
- `internal/orchestrate/prompts/closeout.md`
- `internal/orchestrate/prompts/final-docs.md`
- `internal/orchestrate/prompts/final-reviewer.md`
- `internal/orchestrate/resume.go`
- `internal/orchestrate/round.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/summary.go`
- `internal/orchestrate/turn.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: gv-fix changed: docs/reference/config.md, docs/reference/run-state.md, lint 6.8s, markdown 0s, test 1m2.5s, test-runs 1m24.4s, mod 31s, tidy 0s, docs 300ms; skipped: actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
