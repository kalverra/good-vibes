# Close-out

## Overview

A hosted turn now ends on a file the agent writes, not on the runner's guess from process trees and timers.

```mermaid
flowchart TD
  L[lane names turns/turn.done<br/>on harness.Request] --> A[roleAdapter clears the file<br/>and appends the done section]
  A --> T[agent turn in Herdr]
  T --> S{turn-end loop}
  S -->|done file| P[one confirming poll<br/>same turn, still idle]
  P --> V[verify]
  S -->|block request| BR[lane reads it<br/>run blocked]
  S -->|blocked, error, exit| BP[existing paths]
  S -->|idle, no file| N[nudge each 3m]
  N -->|5 nudges| E[errNoDoneFile<br/>turn fails, no verify]
  N --> T
  R[resume of a pending turn] -->|file already there| P
  subgraph Removed
    X[process diff and 10m cap]
    Y[2s / 15s quiet windows]
    Z[per-harness turn-end readers]
    K[Claude self-wake tool ban]
  end
  style X fill:#fdd,stroke:#c33
  style Y fill:#fdd,stroke:#c33
  style Z fill:#fdd,stroke:#c33
  style K fill:#fdd,stroke:#c33
  style P fill:#dfd,stroke:#2a2
  style N fill:#dfd,stroke:#2a2
```

`harness.Request` carries the done and block paths. The runner clears the done file and adds its instructions before a
prompt; a resume records the files without clearing them. The deleted settle guard, its process table, its quiet
windows, and the Claude self-wake ban leave one contract for every harness.

## Consequences

- **Easier:** a turn with no background work settles in about one poll instead of a 2- or 15-second window, and a long
  background test no longer costs a 10-minute process wait. The `adr-area-folders`-style stall from OpenCode's pty
  daemon is gone.
- **Easier:** there is one harness-agnostic turn end. A new harness needs no turn-end reader and no process exemption.
- **Easier:** hosted Claude sessions keep `Monitor` and `ScheduleWakeup`, because only the done file ends a turn.
- **Easier:** an agent that forgets the file now fails after five visible nudges instead of running out the call timeout
  silently.
- **Harder:** every hosted role and reviewer template has to write the done file. A template that says "this is your
  only write" contradicts the runner, as the reviewer templates did until the final fix.
- **Harder:** harness status quirks now surface directly. OpenCode's `blocked` during a tool call and its post-done
  `working` state both land in the turn-end loop instead of being smoothed over by a timer.
- **Revisit:** a done file written too early still lets verify race background work. The prompt says to write it last,
  and the confirming poll catches an immediate wake, but not work that starts later.

## Alternatives considered

- **Fix the process diff (`settle-guard-background-work`).** It needed process start times, a read of OpenCode's daemon
  registration, a wait budget shared across wakes, and a new reporting seam across three high-risk phases, and it still
  could not see detached or shared work. Rejected as more guesswork at higher cost.
- **Trust Herdr status alone.** Herdr reports idle while background work runs, so verify would race it. That is the race
  the settle guard existed to prevent.
- **Merge the done file and the block request into one outcome file.** Fewer files, but it rewrites the blocker
  contract and the lane's request parsing for no gain in the turn end.
- **Parse a status line in the done file.** It adds a way for a finished turn to fail on format. Existence is enough.
- **Keep the quiet windows as a backstop.** The one confirming poll covers what they guarded, and keeping them keeps
  the per-harness readers and their exemptions alive.
- **Have the lane check the turn counter just before verify.** The lane has no Herdr handle; the confirming poll gives
  the same protection without a new seam.
- **Drop or shorten the nudge.** Without it, an agent that waits on work Herdr cannot see sits out the call timeout.
  The nudge is the only harness-agnostic way back.

## Implementation notes

- The plan said the confirming poll would catch an agent that writes the file and then wakes. Live checks showed it
  does not catch OpenCode's post-done final message, and the poll was also running before its own interval. The poll
  now sleeps one interval first, and `roleAdapter.finish` and `resume` settle a working agent that already wrote its
  file instead of failing the turn.
- The reviewer templates shipped in conflict with the runner: they called the verdict the only write and said to stop
  at once, so a correct verdict failed after five nudges. All four templates now name the verdict and, when present, the
  done file as their only writes, and `TestDefaultReviewPromptsAllowDoneFile` pins it.
- OpenCode v2.4.4 remains unreliable under the contract. It reports `blocked` while a normal shell tool runs, so the
  loop returns a blocked turn before the file; live check 1 failed for that reason. Live check 3 failed on the post-done
  `working` state, which the finish fix addresses, but it has not been re-run live.
- `errNoDoneFile` cannot name the role itself: the loop holds only the agent name. The adapter wrappers add the role, so
  the message a person sees is complete.
- Live checks ran in an isolated core with scratch `HC_SESSION`, `XDG_STATE_HOME`, and `XDG_CACHE_HOME`, but real
  `HOME`, `XDG_CONFIG_HOME`, and `XDG_DATA_HOME` so Claude and OpenCode kept their auth. A temporary driver wrapped the
  real adapters and wrote a verify marker only after `Run` succeeded.

## Follow-ups

- Handle OpenCode's transient `blocked` in the turn-end loop: a blocked status that clears within one poll should not
  end the turn, and the turn should keep waiting for the done file. Re-run live check 1 after the fix.
- Re-run live check 3 against OpenCode once the `blocked` handling lands, and record that the post-done `working` state
  settles rather than fails.
- Measure whether Claude uses its restored `ScheduleWakeup` or always needs a nudge, then tune `defaultNudgeAfter`
  against a real background run. Live check 2 needed one nudge at the 3-minute default.
