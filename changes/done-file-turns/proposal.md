---
slug: done-file-turns
status: implementing
created: "2026-12-02"
summary: A hosted agent's turn ends when the agent writes its done file and stops working, not when the runner guesses from processes and quiet timers.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-03T01:45:01Z"
area: orchestration
complexity: high
risk: high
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
