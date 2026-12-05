## Done

- The panel banner words a live hold like `runview`: `Worker needs you · waiting 2m, gives up at 16:40`, a pre-check hold names the failing check, and a retry hold gets the transient-failure wording if a feed ever carries one.
- A live hold keeps **Open**, hides **Resume**, and leaves the run's saved question and remedy in the banner. Once the hold passes its `until`, the same banner falls back to stopped wording and offers **Resume**, because the process that waited is gone.
- The panel raises one `notify` per hold, keyed by run, lane, role, and `since`, so repeated feed polls and redraws do not notify twice.
- `docs/guides/herdr.md` now describes the hold banner, its notification, the no-Resume wait, and the timeout that turns a hold back into a stop.

## Deviations

- The design says the panel shows a banner during a hold. The feed still carries `hold` only on blockers, so a retry hold, which has no blocker, cannot reach the panel. The panel's heading code already handles `retry`; the feed needs a run or lane hold field before it fires.

## Open issues

- Retry holds remain invisible in the panel for the same feed reason, matching the Task 6 open issue. Blocked, question, and pre-check holds all arrive on a blocker and render.
- The notification set lives for the panel's lifetime. Holds are few and keys are scoped to their start, so it stays small, but it is not pruned on a feed change.
- An expired saved hold on a `running` run now offers **Resume** from both the banner and the change header. This is the crash-recovery path the design describes; ordinary stopped and failed runs are unchanged.

## Next-phase notes

- Panel wording is duplicated in `internal/herdr/mod/panel.js` (`holdHeading`, `holdClock`, `holdWait`, `preCheckName`). Keep it in step with `internal/runview/hold.go`; the exact phrases are `needs you · waiting`, `rechecking, gives up at`, and `transient failure · retry`.
- Expired-hold recovery lives in `actions.js` (`savedHoldExpired`). It resumes only when every saved hold has passed its deadline and none is open-ended.
- Panel tests run through `node` with stubbed Herdr exports. The `hold` scenario exercises a live 2099-style deadline, and `hold-expired` covers Resume; both are in `internal/herdr/mod_panel_test.go`.
- `docs/guides/herdr.md` is at its 500-line guide budget. Compress an existing paragraph before adding a new one, and run `rumdl check` after editing.

## Commit

feat(herdr): Show held runs in the panel banner

The panel now reports a live hold as a wait with a deadline instead of a stopped run, so a person knows to answer the agent without resuming. An expired hold falls back to the stopped banner and offers resume, and each hold raises one notification.
