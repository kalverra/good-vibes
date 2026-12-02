---
id: adr-stop-stalled-turns
title: Stop implement runs that cannot make progress
type: decision
summary: 'Add three guards to the round loop, cheapest first: environment, progress, fingerprint.'
touched:
    - ARCHITECTURE.md
    - GLOSSARY.md
    - internal/cli
    - internal/config
    - internal/gate
    - internal/implement
    - internal/orchestrate
related:
    - architecture
    - commands
    - config
    - glossary
    - implement-sessions
    - orchestrated-runs
    - run-state
area: orchestration
closed: "2026-11-25"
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

## Overview

An implement run now stops when a turn cannot help, at the seam that already owned the fact. Three guards, cheapest
first: an opt-in per-turn pre-check, a no-change stop after two unchanged fix turns, and an order-proof failure
fingerprint.

```mermaid
flowchart TD
  START["run start and resume:<br/>every enabled pre-check"] --> TURN{"opted-in each_turn<br/>pre-checks pass?"}
  TURN -->|no| STOP1["stop: check output and remedy<br/>cursor stays at work, resume reruns the turn"]
  TURN -->|yes| WORK[worker turn]
  WORK --> SAME{"fix turn,<br/>worktree changed?"}
  SAME -->|"no, first"| FB["feedback: last failure plus<br/>'you changed nothing'; gate skipped"]
  SAME -->|"no, second in a row"| STOP2["stop: worker made no changes"]
  SAME -->|yes| VERIFY[verify gate]
  VERIFY -->|pass| NEXT[review or next task]
  VERIFY -->|fail| FP["order-proof fingerprint:<br/>sorted, deduped, normalized lines"]
  FP --> SEEN{seen three times?}
  SEEN -->|yes| STOP3[stop: same failure came back]
  SEEN -->|no| FB
  FB --> TURN
  classDef new stroke-width:3px
  class TURN,STOP1,SAME,STOP2,FP,SEEN,STOP3 new
```

## Consequences

- **Easier:** a closed host gate stops the run before a worker turn, with the check's own output and its `next:` remedy,
  instead of spending five denied turns and going idle.
- **Easier:** an unchanged fix turn spends an attempt but no verify failure and no second gate run, so a blocked worker
  costs two turns instead of the whole verify budget.
- **Easier:** parallel test output no longer defeats the repeat stop, and the "same failure as your last attempt" note
  appears only when the failure actually matches.
- **Easier:** a check slower than two seconds says so, naming itself and its time, so a slow check does not read as a
  stall.
- **Harder:** every worker turn now pays the opted-in checks, up to five seconds each, and a flaky per-turn check can
  stop a healthy run.
- **Harder:** the round loop has one more counter (`no_change`) and one more judged state — first turn, fix turn, and
  turn after a review rejection behave differently — so changes to `runRounds` need care.
- **Harder:** a worker that legitimately needs two read-only turns after a failed gate is stopped; the recovery is a
  transcript read and a resume.
- **Harder:** tests and fixtures that simulate a stuck worker by leaving the tree alone no longer reach the verify
  budget; they must write a progress marker first.
- **Revisit:** whether two unchanged turns is the right threshold, now that the config-load limits keep per-turn checks
  cheap.
- **Revisit:** whether dropping repeated output lines hides a real difference, since two failures with the same line set
  but a different count of one line now look identical.
- **Revisit:** whether an exact command-string match is the right duplicate rule, since an `each_turn` wrapper script
  that runs the verify command passes config load.

## Alternatives considered

- **Start-only pre-checks.** They miss a time-boxed window that lapses mid-run, which is the incident this change comes
  from.
- **Per-turn checks for every pre-check.** It would silently add latency to checks written for a one-time start, so the
  per-turn role is opt-in and existing configs keep their meaning.
- **Parsing `--- FAIL` lines.** It fixes Go and leaves every other stack alone.
- **A new "signature" beside the fingerprint.** Two near-identical concepts would drift, so the one fingerprint gained
  order-proofing instead.
- **Retrying an unchanged turn again.** A retry costs a full model turn and meets the same denial.
- **Auto-running the gate's exit, or bypassing the write gate.** It removes the human decision the gate exists to force.
  The run surfaces the decision at once; a person still makes it.
- **A `focus`-specific hook.** The pre-check already carries a command and a remedy for any host gate.
- **The per-turn check in `runRoundWork` only.** It would miss the note-ask turn and any future caller of
  `workerAttempt`, so the check sits in `workerAttempt`.
- **Matching `test` or `lint` in an `each_turn` command.** Keyword rules are brittle and tied to one language; a time
  cap plus an exact-command match needs no knowledge of the project's tools.
- **Capping start-only checks too.** It would change what existing checks do.
- **A no-change budget that counts any turn.** It would stop a task whose first turn is already complete, so only fix
  turns are judged.

## Implementation notes

- The design named the snapshot helper `gate.worktreeSnapshot`; the exported pair that shipped is `gate.Snapshot` and
  `gate.ChangedPaths`.
- The design's context said pre-checks run only at start and resume. An opted-in check also runs before each worker
  turn, and that sentence was corrected.
- The progress guard ignores writes under the change folder's `handoffs/` and under the run's notes root, so a turn that
  only writes a note counts as unchanged. The snapshot is `git status`-based, so a worker that changes only a gitignored
  file also counts as unchanged — the same blind spot the verify gate has.
- The guard fails open. A snapshot error counts as a change and prints a warning, and a resumed loop has no failed
  result in memory, so it runs the gate once before the guard starts judging.
- The unchanged turn skips the gate and does not spend a verify failure, but it does spend an attempt so the next
  transcript gets a new name.
- `each_turn` limits are checked at config load on the merged config. A timeout over five seconds, or a command that
  equals a verify or final-gate command after whitespace collapsing, fails load and names both entries. Start-only
  checks are exempt.
- Per-turn checks run from the run worktree, not the project root, because that tree is what a write gate guards. A
  check written against the project root can behave differently.
- `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md` sit exactly at their line budgets, so the next
  addition to either needs a trim or a renewed reason.
- Fingerprints saved by an earlier build mismatch once on resume, which only delays a repeat stop by one attempt.

## Follow-ups

- Watch how often the no-change stop fires in finished runs. If it stops legitimate diagnosis, add a `no_change` setting
  or raise the limit from two.
- Propose moving the blocker request outside the gated worktree. This change left the blocker contract as-is, but the
  incident showed a worker cannot file a request when the gate it needs opened is the one denying the write.
- Consider keeping per-line repetition counts in the fingerprint so two failures with the same line set but a different
  count of one line stop reading as identical.
- Consider a `each_turn` duplicate rule that catches a wrapper script or alias that runs a verify command, not only an
  exact command string.
- Trim or re-budget `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md` before the next doc addition
  lands there.

## Docs checked

- docs/reference/commands.md — still true: it says a start and a resume run every enabled pre-check from the project
  root, and that is unchanged. The per-turn pass is an extra, opt-in run from the worktree, and the section already
  links to `config.md#pre-checks` for the fields, which now cover `each_turn`. (claude@claude-sonnet-5-5)
