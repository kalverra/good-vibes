---
slug: done-file-turns
run: 20261203-015418-done-file-turns
outcome: done
generated: 2026-12-03T05:06:54Z
---

# Run summary: done-file-turns

## Outcome

- Status: done
- Branch: done-file-turns
- Close-out: written
- Close: pending
- Final verdict: claude@claude-opus-5-5 approved (issues: 0)

## Totals

- Tasks: 3 of 3
- Phases: 1
- Checkpoints: 4
- Duration: 1h23m
- Cost: $1.58
- Fresh input tokens: 599797
- Cache read tokens: 41306066
- Cache write tokens: 95567
- Output tokens: 166925

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-opus-5-5 | 1628148 | $0.97 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 40540207 | $0.61 |

## Phases

### Phase 1: End hosted turns on a done file

Tasks:

- [x] Add `harness.TurnFiles` on the request and have `callHarness` name the done file beside the block request. Replace the settle guard's process diff, quiet windows, background limit, and `TurnEnder` registration with the turn-end loop: the runner clears the file and appends the done section before a prompt, settles on the done file after one confirming poll or on the block request file, and resumes a pending turn without clearing its file. Delete `harness.TurnEnder` and both readers. Cover the runner, resume, blocker, and orchestration cases in Verification, add **Done file** to `GLOSSARY.md`, and rewrite the turn-end text in `docs/guides/herdr.md` and `docs/concepts/orchestrated-runs.md`.
- [x] Add nudges: after `NudgeAfter` of continuous idle without either file, send the nudge as a turn, warn once per nudge, and return `errNoDoneFile` at `MaxNudges`. Cover the idle-clock reset, background wake, cap, lost nudge, and no-verify failure cases, and document nudges and the failure in both docs.
- [x] Remove `claudeSelfWakeTools` and `Request.Hosted`, update the Claude start tests, and drop the self-wake row from `docs/concepts/orchestrated-runs.md`. Run the four live checks in an isolated Herdr core and record the OpenCode wake result in the phase handoff.

Phase totals: 4 checkpoints, 1h12m, $1.56, 41697228 input / 161876 output / 41030920 cache read / 95567 cache write tokens

Checkpoints: task-1, task-2, task-3, final Review fixes: 0 Integration checks: 0

#### Done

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

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/implement-sessions.md — still true: it covers session starts, read grants, and model discovery. It names `opencode_ledger` only for usage, which `SessionUsage` still reads, and it never described Claude's disallowed self-wake tools or the turn-end readers. (claude@claude-opus-5-5)
