# Task 2 notes

## Done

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

## Deviations

- `errNoDoneFile` itself cannot name the role: the turn-end loop holds only the agent name. The existing role adapter
  wrappers (`prompt <role> in <agent>` and `wait for <role>`) add the role, so the error a person sees names it. Runner
  tests assert the full adapter message for this reason.

## Open issues

- Live Herdr checks were not run. The 3-minute interval and cap of 5 are the design's defaults, not measured against
  Claude or OpenCode turns that end while background work runs. Task 3 owns the isolated-core checks.

## Next-phase notes

- Task 3 still owns removing `claudeSelfWakeTools` and `Request.Hosted`, plus the sentence in
  `docs/concepts/orchestrated-runs.md` that says an orchestrated Claude start loses its self-wake tools.
- If live runs show OpenCode does not wake after its background work, the nudge interval is the knob to shorten; the
  cap already turns an agent that never writes the file into a visible failure.
- The docs for both guides are at their line budgets, so any further prose needs a trim elsewhere or a budget override.

## Commit

Add nudges and a no-done-file failure

An idle hosted agent could sit out the whole call timeout when it never wrote its done file. Nudging it back as a
normal turn, then failing after the cap, surfaces the stuck turn early and keeps verify from running on unfinished work.
