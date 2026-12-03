# Phase 1: Phase 1: End hosted turns on a done file

## Done

### Task 1: Add `harness.TurnFiles` on the request and have `callHarness` name the done file beside the block request. Replace the settle guard's process diff, quiet windows, background limit, and `TurnEnder` registration with the turn-end loop: the runner clears the file and appends the done section before a prompt, settles on the done file after one confirming poll or on the block request file, and resumes a pending turn without clearing its file. Delete `harness.TurnEnder` and both readers. Cover the runner, resume, blocker, and orchestration cases in Verification, add **Done file** to `GLOSSARY.md`, and rewrite the turn-end text in `docs/guides/herdr.md` and `docs/concepts/orchestrated-runs.md`.

- `harness.Request` now carries `TurnFiles` with a done path and block request path, and `callHarness` names
  `<run folder>/turns/<turn>.done` beside `blockers/<turn>.json` without touching the done file.
- The desktop runner clears the done file and appends the done instructions before a prompt. A resume records the
  turn's files without clearing them or sending the prompt again.
- The settle guard is replaced by one `turnEnd` loop that settles on the done file after one confirming poll, on the
  block request, or at once when Herdr reports blocked. Process diffing, quiet windows, the background limit, and the
  per-harness `TurnEnder` readers are gone.
- Runner tests cover the confirming poll, a wake after the file, block requests, blocked status, fallback without
  registration, context cancellation, stale-file clearing, resume, and the multiplexer. Orchestration tests cover the
  named turn files per turn, reviewer, and lane, the headless prompt, and the turn guard ignoring the done file for
  reviewers and close-outs.
- `GLOSSARY.md` gains **Done file**, and the turn-end text in `docs/guides/herdr.md`,
  `docs/concepts/orchestrated-runs.md`, and `docs/reference/run-state.md` describes the new contract.

### Task 2: Add nudges: after `NudgeAfter` of continuous idle without either file, send the nudge as a turn, warn once per nudge, and return `errNoDoneFile` at `MaxNudges`. Cover the idle-clock reset, background wake, cap, lost nudge, and no-verify failure cases, and document nudges and the failure in both docs.

- The turn-end loop nudges an agent that stays idle without either turn file for `NudgeAfter` (3 minutes by default)
  by sending the nudge as a normal turn through `sendTurn`, so the lost-prompt resend applies.
- The idle clock starts at the first idle state with no file and resets on work, a moved turn, or a nudge, so an agent
  woken by its own background job is never nudged mid-work.
- Each nudge writes one warning line naming the agent, file, and count. The `MaxNudges` cap (5 by default) returns
  `errNoDoneFile`, which names the agent, file, and nudge count and is wrapped by the role adapter so the role is in
  the message.
- A negative `MaxNudges` settles at the first idle state instead of waiting for the file.
- Runner tests cover the nudge, idle-clock reset, self-wake, cap and warnings, lost-nudge resend, and the negative cap.
  An orchestrate test pins that a failed worker turn stops the round before verify.
- `docs/guides/herdr.md` and `docs/concepts/orchestrated-runs.md` now describe nudges and the no-done-file failure.

### Task 3: Remove `claudeSelfWakeTools` and `Request.Hosted`, update the Claude start tests, and drop the self-wake row from `docs/concepts/orchestrated-runs.md`. Run the four live checks in an isolated Herdr core and record the OpenCode wake result in the phase handoff.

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

### Task 2

- `errNoDoneFile` itself cannot name the role: the turn-end loop holds only the agent name. The existing role adapter
  wrappers (`prompt <role> in <agent>` and `wait for <role>`) add the role, so the error a person sees names it. Runner
  tests assert the full adapter message for this reason.

### Task 3

- The design said the one confirming poll catches an agent that writes the file and then wakes. The live checks showed
  it does not catch OpenCode's post-done final message, and that OpenCode reports `blocked` during a normal tool call.
  Corrected the Approach sentence and the Risks in `design.md` in place.
- The isolated core used scratch `HC_SESSION`, `XDG_STATE_HOME`, and `XDG_CACHE_HOME` only. Keeping `HOME`,
  `XDG_CONFIG_HOME`, and `XDG_DATA_HOME` real preserved harness login, which scratch XDG paths would have broken.
- The checks used a temporary Go driver that wrapped the real adapters through `runner.Wrap`, then deleted it. That
  exercised the runner's turn-end path directly; a verify marker was written only after `Run` succeeded.

## Open issues

### Task 1

- Nudges, `errNoDoneFile`, and the nudge-cap failure are not implemented yet; the loop waits for the done file until
  the call deadline. Task 2 owns them.
- `good-vibes docs area sync` moved two pre-existing mis-filed ADRs to clear a docs lint failure on the base:
  `adr-area-folders.md` to `docs/decisions/docs/`, and `decision-areas.md` to `docs/decisions/docs/replaced/`. The
  change itself does not alter either ADR.
- Live Herdr checks were not run; task 3 owns the isolated-core checks.

### Task 2

- Live Herdr checks were not run. The 3-minute interval and cap of 5 are the design's defaults, not measured against
  Claude or OpenCode turns that end while background work runs. Task 3 owns the isolated-core checks.

### Task 3

- OpenCode v2.4.4 is not reliable under the done-file contract yet. It reports `blocked` while a normal shell tool
  runs, so the loop returns a blocked turn before the done file, and it reports idle then working while writing its
  final message after the done file, so `finish` fails a settled turn. Live checks 1 and 3 failed for these reasons.
  A runner fix (ignore a transient block, or wait out a post-done working state) is needed before hosted OpenCode runs
  can use the contract reliably.
- Check 2 shows nudges work for Claude, but it does not prove whether Claude used its restored `ScheduleWakeup` or was
  only nudged. It did need one nudge.

## Next-phase notes

### Task 1

- Add `NudgeAfter`, `MaxNudges`, `errNoDoneFile`, and the warning path inside `turnEnd.settle`. The idle clock starts
  when the loop first sees idle with neither file, and resets whenever `get` or `waitTurn` reports work or a moved
  turn.
- Task 3 still owns removing `claudeSelfWakeTools` and `Request.Hosted`; `docs/concepts/orchestrated-runs.md` keeps one
  sentence naming the self-wake tools for that task to drop.

### Task 2

- Task 3 still owns removing `claudeSelfWakeTools` and `Request.Hosted`, plus the sentence in
  `docs/concepts/orchestrated-runs.md` that says an orchestrated Claude start loses its self-wake tools.
- If live runs show OpenCode does not wake after its background work, the nudge interval is the knob to shorten; the
  cap already turns an agent that never writes the file into a visible failure.
- The docs for both guides are at their line budgets, so any further prose needs a trim elsewhere or a budget override.

### Task 3

- This is the last task in the phase. The binary owns the checkboxes, verify, and commit.
- `docs/concepts/orchestrated-runs.md` lost three lines, so its budget is slightly looser.
- If a reviewer wants live check 1 to pass, fix the OpenCode status handling first; the done files were written
  correctly in both OpenCode checks.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/decisions/areas/docs.txt`
- `docs/decisions/docs/adr-area-folders.md`
- `docs/decisions/docs/replaced/decision-areas.md`
- `docs/guides/herdr.md`
- `docs/reference/run-state.md`
- `internal/harness/claude.go`
- `internal/harness/claude_ledger.go`
- `internal/harness/claude_ledger_test.go`
- `internal/harness/harness.go`
- `internal/harness/harness_test.go`
- `internal/harness/opencode_ledger.go`
- `internal/harness/opencode_ledger_test.go`
- `internal/harness/testdata/claude-session.jsonl`
- `internal/orchestrate/blocker.go`
- `internal/orchestrate/blocker_internal_test.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/turn_internal_test.go`
- `internal/runner/core.go`
- `internal/runner/core_test.go`
- `internal/runner/runner.go`
- `internal/runner/runner_test.go`
- `internal/runner/settle.go`
- `internal/runner/settle_test.go`
- `internal/runner/warm.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: lint 9.3s, markdown 100ms, test 1m57.6s, tidy 0s, docs 200ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
