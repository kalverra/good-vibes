---
id: adr-done-file-turns
title: End agent turns on a done file
type: decision
summary: A hosted agent's turn ends when the agent writes its done file and stops working, not when the runner guesses from processes and quiet timers.
area: orchestration
touched:
    - GLOSSARY.md
    - internal/harness
    - internal/harness/testdata
    - internal/orchestrate
    - internal/orchestrate/prompts
    - internal/runner
related:
    - glossary
    - herdr
    - implement-sessions
    - orchestrated-runs
    - run-state
closed: "2026-12-03"
---

# End agent turns on a done file

## Context

In the desktop app, an agent's turn does not end when its process exits. The agent stays alive, and Herdr reports `idle`
or `done` whenever the harness says so. A harness says so even while work the agent started is still running. Agents
often do this on purpose: they start a test run in the background, end their turn, and expect to be woken when it
finishes. Tests here can take 5 to 10 minutes.

The runner guesses whether such an idle state is real. Its settle guard has two parts:

- **Process diff.** Before each prompt it records the agent's descendant processes. After the turn it waits, up to 10
  minutes, for any process that appeared during the turn to exit.
- **Quiet window.** It then waits 2 seconds if a per-harness reader confirms the turn end from the harness's own
  records, and 15 seconds otherwise.

Both parts are guesses from the outside, and both are expensive to get right:

- The `adr-area-folders` run spent about 10 extra minutes on almost every worker turn. OpenCode's pty daemon starts on
  the first shell command and stays, so it looks like fresh work. One run went from minutes to 3h6m for 11 tasks.
- The proposed fix (`settle-guard-background-work`, now dropped) needed process start times, a read of OpenCode's daemon
  registration, a wait budget shared across wakes, and a new reporting seam, across three high-risk phases.
- Each harness needs its own turn-end reader and, for the process diff, its own exemptions.
- The diff still misses work outside the process tree, such as detached or shared processes.
- When the 10-minute cap passes, the runner warns and goes on to verify anyway.

The agent is the one party that knows whether its work is finished. Reviewers already say so: a reviewer's turn produces
a verdict file, and the runner reads it.

```mermaid
flowchart LR
  P[prompt] --> B[record processes]
  B --> A[agent turn]
  A --> I{harness says idle}
  I --> D{new processes?}
  D -->|yes| W[wait up to 10 min]
  W -->|cap: warn| Q
  D -->|no| Q{harness record confirms?}
  Q -->|yes| Q2[2s quiet]
  Q -->|no| Q15[15s quiet]
  Q2 --> V[verify]
  Q15 --> V
  style W fill:#fdd,stroke:#c33
  style Q fill:#fdd,stroke:#c33
```

## Goals and non-goals

Fix this now. The false wait costs hours per run, and the narrow fix was getting more complex, not less.

### Goals

- A hosted turn ends when the agent has written its done file and is no longer working. The runner does not guess from
  processes or timers.
- An agent can end its turn while background work runs, be woken when it finishes, and write the done file afterwards.
  Verify starts only after that.
- An agent that stays idle without a done file gets a short nudge, a limited number of times, and then the turn fails
  with a clear reason.
- Turns end the same way in every harness, with no per-harness exemptions or turn-end readers.
- `blocked`, `error`, and exit still come from Herdr status, as today.
- Turns that end with no background work cost about what a confirmed turn costs today: seconds, not a 15-second window.

### Non-goals

- Headless runs, where a turn ends when the process exits, and the legacy multiplexer, which has no settle guard.
- Detecting or killing work the agent leaves running after writing its done file. The prompt tells the agent not to;
  this change does not enforce it.
- Changing what a turn's output means: verdicts, handoffs, blocker requests, and the turn guard keep their current
  meaning.
- Changing warm spares, the call timeout, or how a person resumes a run.

## Decision

```mermaid
flowchart LR
  subgraph Before
    A1[agent idle] --> P1[process diff,<br/>up to 10 min]
    P1 --> R1[per-harness turn-end reader]
    R1 --> Q1[2s or 15s quiet]
    Q1 --> V1[verify]
  end
  subgraph After
    C2[clear done file] --> A2[agent turn]
    A2 --> F{done file written<br/>and not working?}
    F -->|yes| V2[verify]
    F -->|idle, no file| N[nudge, limited]
    N --> A2
    F -->|blocked, error, exit| S2[existing paths]
  end
  style P1 fill:#fdd,stroke:#c33
  style R1 fill:#fdd,stroke:#c33
  style Q1 fill:#fdd,stroke:#c33
  style F fill:#dfd,stroke:#2a2
  style N fill:#dfd,stroke:#2a2
```

Every hosted turn's prompt names one done file that the agent writes last, only after everything it started has
finished. A reviewer's verdict file already plays this part; other roles gain a small done file. The runner clears the
file before each prompt, so a stale copy never counts. The turn ends when the file exists and Herdr no longer reports
the agent as `working`. Just before verify, the runner checks that Herdr's turn counter has not moved since then, and
waits again if it has.

An idle agent without a done file may still be waiting on background work, or may have forgotten. A nudge after a short
idle period covers both cases: the agent either writes the file or says what it is waiting for and stops again. The
nudge count is limited, and the call timeout still bounds the whole turn.

The process diff, the background cap, the quiet windows, and the per-harness turn-end readers all go away. This keeps
the warm-spare half of `adr-faster-agent-switches` and replaces its "trust the harness's own end signal" half: the
agent's done file is a stronger signal than any harness record.

The alternatives are worse. Fixing the process diff (`settle-guard-background-work`) keeps a guess that needs exemptions
for each harness and still cannot see detached work. Dropping the process diff and trusting Herdr status alone races
verify against background tests, which is why the guard exists. Herdr itself offers no process tracking: status is
whatever the harness reports, and the only process field is the foreground process.

`complexity` is high: the turn-end contract touches every hosted role and has to fit with blocker requests, the pending
state a resume reads, warm spares, and the call timeout, while large parts of the runner are deleted. `risk` is high:
every desktop run depends on it, and whether a live harness wakes an idle agent when its background work finishes can
only be checked by hand, not by fakes.

The Herdr guide's "Background work after a turn" section becomes wrong, and the change rewrites it.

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
- **Merge the done file and the block request into one outcome file.** Fewer files, but it rewrites the blocker contract
  and the lane's request parsing for no gain in the turn end.
- **Parse a status line in the done file.** It adds a way for a finished turn to fail on format. Existence is enough.
- **Keep the quiet windows as a backstop.** The one confirming poll covers what they guarded, and keeping them keeps the
  per-harness readers and their exemptions alive.
- **Have the lane check the turn counter just before verify.** The lane has no Herdr handle; the confirming poll gives
  the same protection without a new seam.
- **Drop or shorten the nudge.** Without it, an agent that waits on work Herdr cannot see sits out the call timeout. The
  nudge is the only harness-agnostic way back.

## Implementation notes

- The plan said the confirming poll would catch an agent that writes the file and then wakes. Live checks showed it does
  not catch OpenCode's post-done final message, and the poll was also running before its own interval. The poll now
  sleeps one interval first, and `roleAdapter.finish` and `resume` settle a working agent that already wrote its file
  instead of failing the turn.
- The reviewer templates shipped in conflict with the runner: they called the verdict the only write and said to stop at
  once, so a correct verdict failed after five nudges. All four templates now name the verdict and, when present, the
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

## Docs checked

- docs/concepts/implement-sessions.md — still true: it covers session starts, read grants, and model discovery. It names
  `opencode_ledger` only for usage, which `SessionUsage` still reads, and it never described Claude's disallowed
  self-wake tools or the turn-end readers. (claude@claude-opus-5-5)
