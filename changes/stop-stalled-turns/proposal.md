---
slug: stop-stalled-turns
status: implementing
created: "2026-11-25"
accepted_by:
    - adam
accepted_at: "2026-11-25T16:24:58Z"
amends:
    - architecture
    - glossary
complexity: medium
risk: medium
---

# Stop implement runs that cannot make progress

## Context

An implement run stops on budgets, not on evidence that a turn cannot help. A blocked or no-op turn repeats until the
verify-failure budget runs out.

On 2026-11-25, a `grading-model-v2` run in a personal Go repo spent about ten minutes and 5.95M input tokens (94%
cached) on one task that could not finish. Three blind spots let it:

- **The environment is read once.** The host's focus gate had a two-hour allow that expired at 11:00:59. The task's
  training run finished at 11:01:18. Every edit the worker tried after that was denied, including the blocker file it
  writes to ask a person. The worker asked in prose and went idle, and the run read that as a finished turn. Pre-checks
  already carry a remedy, but they run once, before the run starts, so a lapse mid-run is invisible.
- **A turn that changes nothing counts as a fix turn.** Five of the six retries left the tree unchanged. Each one still
  spent a model turn, and the run then ran the verify gate again.
- **Identical failures look different.** All sixteen tests failed the same way on every attempt, but in a different
  order, because the package runs tests in parallel. The failure fingerprint already strips timings, but it hashes the
  output in order. Every hash differed, the repeat count stayed at one, and the "same failure came back three times"
  stop never fired. The feedback note has the opposite flaw: it says "same failure as your last attempt" on any second
  failure, whether or not it matches.

The one exit that would have worked, a short `focus allow` time-box, needs a person to choose it. The run never asked,
because the ask channel is a file inside the same worktree the gate guards.

```mermaid
flowchart TD
  PRECHECK["pre-check: once, before the run"] -.-> RUN[run]
  RUN --> TURN[worker turn]
  TURN --> VERIFY[verify gate]
  VERIFY -->|pass| NEXT[review or next task]
  VERIFY -->|fail| FB[feedback, same task]
  FB --> TURN
  TURN -.->|write denied| NOCHANGE[tree unchanged]
  NOCHANGE -.->|"ask channel is a file<br/>inside the same gate"| TURN
  VERIFY -.->|hash of the output, in order| REPEAT[repeat guard]
  REPEAT -.->|order changes every run| TURN
```

Dashed edges are the three blind spots.

## Goals and non-goals

Runs are meant to work hands-off, so a loop that spends money without progress is worse than a fast stop.

Success looks like this:

- A closed host write gate stops the run before a worker turn, not after five of them. The stop names the remedy and any
  expiry the check reports. The start check stays; the per-turn check repeats it.
- Two fix turns in a row that leave the tree unchanged stop the run with "worker made no changes". The unchanged turn
  skips the verify gate, which would only repeat the last failure.
- Three identical failures stop the run even when the output order or cached package lines differ.
- Every new stop says what was detected and what a person must do next, and a plain resume works once the person has
  done it.

Non-goals:

- Do not run the host gate's exit automatically, and never bypass a write gate. A person still decides.
- Do not infer a question from an agent's prose, and do not move the blocker file. The blocker contract stays as it is.
- Do not change what a check does, its pass/fail meaning, or the existing budget defaults. A pre-check that does not opt
  in behaves as today.
- Do not auto-resume a stopped run.

## Decision

Add three guards to the round loop, cheapest first: environment, progress, fingerprint.

1. **Environment.** A pre-check can opt in to run before every worker turn. On a failure the run stops with the check's
   own output and remedy. The focus gate is the model case: its status command reports the verdict and expiry, and the
   stop hands the person the exact exit. A passing check costs one read-only command per worker turn.
2. **Progress.** Compare the worktree when a fix turn starts and when it ends. The run record, the blocker file, and a
   fixing check's own writes do not count as worker changes. A single read-only turn can be legitimate, so the run
   tolerates one and stops at two in a row. A turn that does change something resets the count.
3. **Fingerprint.** Keep the existing failure fingerprint and make it order-proof: the failing check names plus the
   sorted, deduplicated lines of each check's output, with timing and cache markers removed. The "same failure as your
   last attempt" note keys off the same fingerprint, so it stops claiming sameness when the failure changed.

```mermaid
flowchart TD
  RUN[run] --> PRE{opt-in pre-checks pass?}
  PRE -->|no| STOP1[stop: remedy and expiry]
  PRE -->|yes| TURN[worker turn]
  TURN --> SNAP{"worktree changed?<br/>(fix turns only)"}
  SNAP -->|"no, first time"| FB[feedback: no changes]
  SNAP -->|"no, second in a row"| STOP2[stop: worker made no changes]
  SNAP -->|yes| VERIFY[verify gate]
  VERIFY -->|pass| NEXT[review or next task]
  VERIFY -->|fail| FP[order-proof fingerprint]
  FP --> SEEN{seen three times?}
  SEEN -->|yes| STOP3[stop: same failure came back]
  SEEN -->|no| FB
  FB --> PRE
  classDef new stroke-width:3px
  class PRE,STOP1,SNAP,STOP2,FP,SEEN,STOP3 new
```

This beats the obvious alternatives:

- **Start-only pre-checks.** They miss a time-boxed window that lapses mid-run, which is this incident.
- **Per-turn checks for every pre-check.** It would silently add latency to checks written for a one-time start. Opting
  in keeps each existing check as it is.
- **Parsing `--- FAIL` lines.** It fixes Go and leaves every other stack alone. A sorted line set is harness- and
  language-agnostic.
- **A new "signature" beside the fingerprint.** Two near-identical concepts would drift. One fingerprint, fixed.
- **Retrying an unchanged turn again.** A retry costs a full model turn and meets the same denial.
- **Auto-running the gate exit.** It removes the human decision the gate exists to force. The run's job is to surface
  that decision at once, not to make it.

`medium` complexity fits: the change coordinates three seams (the pre-check lifecycle, the round loop, and the failure
feedback), and a wrong snapshot or fingerprint either misses a stall or stops a healthy run. `medium` risk fits: a false
stop disrupts a run without losing data, the loop is well covered by unit tests, and the host gate itself can only be
exercised through a configured command.

This change edits `ARCHITECTURE.md` because pre-checks gain a per-turn role in the orchestration loop, and `GLOSSARY.md`
because the Pre-check definition says a pre-check runs only before `implement` starts an agent.
