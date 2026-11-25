# Close-out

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

- **Easier:** a closed host gate stops the run before a worker turn, with the check's own output and its `next:`
  remedy, instead of spending five denied turns and going idle.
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
  only writes a note counts as unchanged. The snapshot is `git status`-based, so a worker that changes only a
  gitignored file also counts as unchanged — the same blind spot the verify gate has.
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
