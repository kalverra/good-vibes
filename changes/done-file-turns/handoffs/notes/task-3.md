# Task 3 handoff

## Done

- Removed `claudeSelfWakeTools`, the `--disallowedTools` branch in `claudeAdapter.Start`, and `Request.Hosted`, including
  the runner and warm-spare assignments and the old hosted-start runner test.
- `TestStartCommands` now expects Claude starts with no disallowed-tools flag, and the self-wake paragraph and table row
  are gone from `docs/concepts/orchestrated-runs.md`.
- Ran the four live checks in an isolated core (scratch `HC_SESSION`, `XDG_STATE_HOME`, and `XDG_CACHE_HOME`; real
  `HOME`, `XDG_CONFIG_HOME`, and `XDG_DATA_HOME` so Claude and OpenCode kept their auth). The person's core was never
  used.
  - Check 1, OpenCode short shell: failed. OpenCode wrote the done file but reported `blocked` while its shell tool ran,
    so the runner ended the turn early; the follow-up read then saw it `working` and failed the turn after about 15s.
  - Check 2, Claude 5-minute background job: passed. It logged one nudge warning and settled after 8m59s; the done
    file was written at 21:59:42 and the verify marker ran 3.3s later.
  - Check 3, OpenCode 2-minute background job: **OpenCode wakes itself when the job finishes; no nudge was needed.** It
    reported working at 2m01s and wrote the done file. The runner then failed the turn because OpenCode reported
    `working` again after writing the file.
  - Check 4, Claude told not to write the done file: passed. One nudge, then `errNoDoneFile` after 44s; verify did not
    run.

## Deviations

- The design said the one confirming poll catches an agent that writes the file and then wakes. The live checks showed
  it does not catch OpenCode's post-done final message, and that OpenCode reports `blocked` during a normal tool call.
  Corrected the Approach sentence and the Risks in `design.md` in place.
- The isolated core used scratch `HC_SESSION`, `XDG_STATE_HOME`, and `XDG_CACHE_HOME` only. Keeping `HOME`,
  `XDG_CONFIG_HOME`, and `XDG_DATA_HOME` real preserved harness login, which scratch XDG paths would have broken.
- The checks used a temporary Go driver that wrapped the real adapters through `runner.Wrap`, then deleted it. That
  exercised the runner's turn-end path directly; a verify marker was written only after `Run` succeeded.

## Open issues

- OpenCode v2.4.4 is not reliable under the done-file contract yet. It reports `blocked` while a normal shell tool
  runs, so the loop returns a blocked turn before the done file, and it reports idle then working while writing its
  final message after the done file, so `finish` fails a settled turn. Live checks 1 and 3 failed for these reasons.
  A runner fix (ignore a transient block, or wait out a post-done working state) is needed before hosted OpenCode runs
  can use the contract reliably.
- Check 2 shows nudges work for Claude, but it does not prove whether Claude used its restored `ScheduleWakeup` or was
  only nudged. It did need one nudge.

## Next-phase notes

- This is the last task in the phase. The binary owns the checkboxes, verify, and commit.
- `docs/concepts/orchestrated-runs.md` lost three lines, so its budget is slightly looser.
- If a reviewer wants live check 1 to pass, fix the OpenCode status handling first; the done files were written
  correctly in both OpenCode checks.

## Commit

Drop Claude's self-wake tools from hosted starts

A hosted turn now ends on the done file alone, so orchestrated Claude sessions can keep the tools that wake them after
background work. Removing Request.Hosted drops the last flag that existed only to enforce the old turn-end contract.
