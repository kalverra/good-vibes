---
slug: stop-stalled-turns
status: proposed
created: 2026-11-25
complexity: medium
risk: medium
amends: [architecture, glossary]
---

# Stop implement runs that cannot make progress

## Context

An implement run stops on budgets, not on evidence that a turn cannot help. That lets a blocked or no-op turn repeat
until the verify-failure budget runs out.

On 2026-11-25, a `grading-model-v2` run in a personal Go repo showed all three blind spots at once:

- The host's focus gate had a two-hour allow that expired at 11:00:59. The final task's training run finished at
  11:01:18, just past it. Every fix edit the worker tried after that was denied, including the file it writes to ask a
  person. The worker asked in prose and went idle; the run read that as a finished turn.
- The run retried the same failing task six times. Five of those turns changed nothing. The task spent about ten minutes
  and 5.95M input tokens (94% cached) before the verify-failure budget stopped it.
- All sixteen tests failed identically on every attempt, but in a different order, because the package runs its tests in
  parallel. The repeat guard hashes the whole check output. Every hash differed, the repeat count stayed at one, and the
  "same failure came back three times" stop never fired.
- Readiness pre-checks already exist and can carry a remedy. They run once, before the run starts, so a time-boxed allow
  that lapses mid-run is invisible.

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
  VERIFY -.->|hash of the whole output| REPEAT[repeat guard]
  REPEAT -.->|order changes every run| TURN
```

Dashed edges are the three blind spots: the environment is never re-checked, a turn that changes nothing is counted as a
fix turn, and identical failures look different.

## Goals and non-goals

Success looks like this:

Runs are meant to work hands-off, so a loop that spends money without progress is worse than a fast stop.

- A closed host write gate stops the run before a worker turn, not after five of them. The stop names the remedy and any
  expiry the check reports. The start check stays; the per-turn check repeats it.
- A worker turn that leaves the tree unchanged is noticed. After a small limit of them, the run stops with "worker made
  no changes" instead of spending the remaining verify budget.
- Three identical failures stop the run even when the output order, timings, or cached package lines differ.
- Every new stop says what was detected and what a person must do next.

Non-goals:

- Do not run the host gate's exit automatically, and never bypass a write gate. A person still decides.
- Do not infer a question from an agent's prose, and do not move the blocker file. The blocker contract stays as it is.
- Do not change what a check does, its pass/fail meaning, or the existing budget defaults.
- Do not auto-resume a stopped run.

## Decision

Add three guards to the round loop, cheapest first: environment, progress, signature.

1. **Environment.** Readiness pre-checks gain a per-turn mode. Before each worker turn, the run repeats the checks the
   project marked for it and stops on a failure, using the remedy the check already carries. The focus gate is one such
   check: its status command reports the verdict, and the stop hands the person the exact exit and expiry. A check that
   passes costs one read-only command per turn.
2. **Progress.** Snapshot the worktree when a turn starts and compare it when the turn ends. A fixing check's own
   writes, the run record, and the blocker file do not count as worker progress. After a small limit of unchanged turns,
   stop with the reason and the last feedback. A single read-only turn can be legitimate; two in a row after a failed
   verify are not.
3. **Signature.** Compare failures by a signature built from the failing check names plus a sorted set of each check's
   failure lines, with timing and cache markers removed. Reset the count when the signature changes. The "same failure
   as your last attempt" note keys off the same signature, so it stops claiming sameness when the failure changed.

```mermaid
flowchart TD
  RUN[run] --> PRE{pre-check passes?}
  PRE -->|no| STOP1[stop: remedy and expiry]
  PRE -->|yes| TURN[worker turn]
  TURN --> SNAP{worktree changed?}
  SNAP -->|no, under limit| FB[feedback: no changes]
  SNAP -->|no, limit reached| STOP2[stop: worker made no changes]
  SNAP -->|yes| VERIFY[verify gate]
  VERIFY -->|pass| NEXT[review or next task]
  VERIFY -->|fail| SIG[canonical failure signature]
  SIG --> SEEN{seen three times?}
  SEEN -->|yes| STOP3[stop: same failure came back]
  SEEN -->|no| FB
  FB --> PRE
  classDef new stroke-width:3px
  class PRE,STOP1,SNAP,STOP2,SIG,SEEN,STOP3 new
```

This beats the obvious alternatives:

- **Start-only pre-checks.** They miss a time-boxed window that lapses mid-run, which is this incident. Running the same
  named check before each turn is one read-only command and catches the expiry before the turn is spent.
- **Parsing `--- FAIL` lines.** It fixes Go and leaves every other stack alone. A sorted signature over check names and
  stable excerpts is harness- and language-agnostic, and it also fixes the misleading "same failure" note.
- **Retrying an unchanged turn once more.** A retry costs a full model turn and meets the same denial. A small limit
  tolerates one read-only turn and stops before the waste compounds.
- **Auto-running the gate exit.** It would remove the human decision the gate exists to force. The run's job is to
  surface the decision immediately, not to make it.

`medium` complexity fits: the change coordinates three seams (the pre-check lifecycle, the round loop, and the failure
feedback), and a wrong snapshot or signature either misses a stall or stops a healthy run. `medium` risk fits: a false
stop or an over-eager pre-check disrupts a run without losing data, the loop is well covered by unit tests, and the host
gate itself can only be exercised through a configured command.

This change edits `ARCHITECTURE.md` because readiness pre-checks gain a per-turn role, and `GLOSSARY.md` because the
Pre-check definition says a pre-check runs before `implement` starts an agent.
