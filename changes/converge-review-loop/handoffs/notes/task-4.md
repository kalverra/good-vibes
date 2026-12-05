# Task 4 notes

## Done

- Added `implement.final.blocking_after` (default `2`) and `implement.final.late_blocking` (default `Correctness` and `Docs`), with validation and a resume that keeps the rules the run saved.
- A final review round now splits its findings. Through `blocking_after` every finding blocks; later only a `late_blocking` category blocks, a finding with no readable `[Category]` always blocks, and a round with nothing blocking approves.
- Deferred findings move to `GateState.FollowUps`, which the close-out prompt lists under `## Follow-ups` and the run summary shows as `- Follow-ups:` instead of `- Open issues:`.
- A spent final review budget stops with every open finding in the reason and names `good-vibes implement <slug> --accept-findings`. That resume flag (`--accept-findings`, which implies a resume) moves the findings to follow-ups and approves without another reviewer turn.
- The feed carries `accept_findings` only for that stop, and the Herdr stop banner shows **Accept findings** beside **Resume**, sending the feed's command the same way. Documented the keys, flag, feed field, glossary term, and panel behavior.

## Deviations

- The design named only the two config keys. I also saved `blocking_after` and `late_blocking` in `RunSettings`, the way `FinalEffort` is saved, so a resume keeps the rule the run started with. `blocking_after` is a pointer in the saved settings so an explicit zero survives; old runs with no saved value keep reading config.
- The late-round test counts the visible review round (`GateState.Round + 1`). `GateState.Round` counts fix rounds and starts at zero, so using it directly would have made round 3 use the round-2 rules. A resume still resets the count, as the design says.
- The panel's accept action shares the resume send path in `actions.js`; the feed field is the only thing that decides whether the button appears, so the panel still never changes a run itself.

## Open issues

- `--accept-findings` is a resume choice and is not saved on the run; a new-run invocation ignores it. It only approves when the saved gate has open `Findings`, so a verify-stage stop with the flag still runs its gate.
- Follow-ups are deduped by text and category. A reviewer that rephrases the same deferred finding can add a second close-out entry.
- The stop reason embeds the full finding text, so a very long round can make a multi-line stop reason; status and the feed carry it as one string.

## Next-phase notes

- `Policy.FinalBlockingAfter` and `Policy.FinalLateBlocking` hold the effective rule; `splitFinalFindings` and `blocksFinalFinding` in `policy.go` are the only split points, and `finalBudgetStop`/`acceptFinalFindings` in `final.go` own the spent-budget remedy.
- A later change that moves cadence into the final worker suggestion should leave these settings alone; they are final-gate only.
- The feed field is additive and did not bump `feed.Version`.

## Commit

feat(gate): defer late review findings to follow-ups

A final review could not converge when every late naming or design note kept the gate open. Late rounds now block only correctness and docs by default, carry the rest to the close-out, and a spent budget offers a resume flag that accepts the remaining findings without another review.
