# Close-out

## Overview

```mermaid
flowchart TD
  T[worker or reviewer turn] --> O{interruption}
  O -->|hosted agent blocked in its pane| H[hold: blocked]
  O -->|hosted agent wrote a request file| Q[hold: question]
  O -->|each_turn pre-check failed| P[hold: pre-check]
  O -->|transient harness error| R[retry with doubling backoff]
  O -->|headless request, guard stop, spent budget, or timeout| S[stop run]
  H & Q & P --> W[run stays running<br/>cursor saves hold, blocker, pending]
  W --> V[status, watch, dashboard, report,<br/>feed, and Herdr panel show the wait<br/>with a deadline and no Resume]
  V --> N[one notification per hold]
  W -->|dialog answered, question answered,<br/>or checks pass| T2[same turn settles once]
  W -->|wait deadline, run deadline, or halt| S
  R -->|tries left| T
  R -->|tries spent| S
  S --> X[resume settles the saved markers]
```

Each interruption is classified by code as hold, retry, or stop. A hold keeps the process and the run lock, saves the
same `Pending` and `Blocker` a stop saves, and settles the same turn when the cause clears. A retry pauses, reuses the
failed session, and spends no verify, round, or no-change budget. Anything that cannot be cleared in place stops at
once, with the resume path unchanged.

## Consequences

- **Easier:** a permission dialog, a question, or a failed per-turn pre-check no longer ends a run. A person answers
  where the agent is, and the run continues without a resume.
- **Easier:** a parallel group keeps its siblings working while one lane waits; only a stop still halts the group.
- **Easier:** transient rate limits and dropped connections recover on their own within a bounded budget.
- **Easier:** every surface words the wait from one read model, so a person sees the blocker, the waited time, the
  deadline, and the next step in the same terms everywhere.
- **Harder:** a hold keeps the run lock and worktree for up to `implement.wait.timeout`, so a long default holds
  resources that a stop would release.
- **Harder:** the Turn module now carries settle rules, prompt-once invariants, parallel lane coordination, and
  persisted markers at once. A small mistake in that path can double a prompt or hang a run.
- **Revisit:** the panel duplicates hold wording in JavaScript instead of consuming one shared string, which invites
  drift between the terminal views and the Herdr banner.

## Alternatives considered

- **Hold inside the runner.** Rejected because the runner would wait without touching the run record, so views would
  show a running turn rather than a person needed, and a group halt could not end the wait.
- **Re-prompt after a hold clears.** Rejected because a prompted turn would be sent twice. Re-running through
  `ResumePending` reuses the one path that already settles a turn exactly once.
- **Retry every failure.** Rejected because a real failure would spend the full try budget before stopping and could
  hide a persistent error. Patterns keep retries to errors the harness calls temporary.
- **Add a `waiting` run status.** Rejected because every view, the feed, the lock, and resume key on `running` and
  `stopped`. A hold record adds the detail without a third status every reader must learn.
- **Wait forever.** Rejected because a run left alone would hold its lock and worktree indefinitely.
- **Auto-resume after a stop.** Rejected because a status change cannot prove a person answered the prompt. It is also
  unnecessary here: the run never stops, so there is nothing to resume.
- **A longer stop message.** Rejected because it leaves the restart cost in place.

## Implementation notes

- The design drew a separate batch path for reviewers, but every blocked reviewer already passed through `holdBlocked`.
  The shipped loop dispatches on the block each re-run leaves, so a cleared dialog whose resumed turn asks a question
  becomes a `question` hold under the first hold's start and deadline.
- The design's `Answered` combined waiting and settling. The shipped holder splits them into `AnswerStarted` and
  `answerTurn`, so the answer turn settles under the run context rather than the hold deadline. A person's answer is
  therefore not cut off when the hold expires, and an answered turn is not bounded by `implement.call_timeout`.
- A retry saves no blocker, so the feed could not carry it on a blocker alone. The feed gained a run-level `hold`, and
  `resolveHold` prefers a live hold that needs a person over a retry, so an earlier retry never hides a later dialog or
  pairs a lane's blocker with another lane's wait.
- A blocked reviewer batch stops at its first expired hold instead of waiting out every blocked reviewer. The remaining
  blocked results settle into that stop, so the batch spends one timeout and the saved markers keep naming the first
  reviewer. Waiting each hold could risk re-sending a prompt on resume.
- Retry matching reads only the current try's transcript, after the last `--- retry n/m ---` marker, and strips the
  transcript path from the error text so a run id containing `429` cannot trigger a retry. The matched pattern is not
  saved, so the heading reads `transient failure · retry 2/3` rather than naming the pattern.
- A pre-check heading takes the failing check's name from the readiness report and falls back to `pre-check failed` when
  the report has no parseable name.
- The role duration recorded for an answered turn includes the time a person spent typing, and the answer turn opens the
  turn log with truncation, so the question turn's pane transcript is replaced. The question itself remains on the saved
  blocker.
- A crash during a retry pause leaves the `retry` hold in the record, but resume clears holds on load and the try count
  is not persisted, so the turn restarts from its first try.
- Pane dialogs and questions are covered by fake holders and panel scenarios. A real Herdr dialog still deserves a
  manual pass on both desktop and multiplexer.

## Follow-ups

- Save the matched retry pattern on `Hold` so the heading can say which transient error fired and lead with the cause
  instead of the generic `transient failure` wording.
- Persist retry progress across a crash, either by keeping the try count through resume or by treating a saved `retry`
  hold as the next try's starting point.
- Record an answered turn's role duration without the time a person spent answering, and keep or link the question
  turn's transcript instead of truncating it on the answer turn.
- Give the Herdr panel one shared source for hold wording, or add a test that its phrases stay equal to the `runview`
  headings, so the two cannot drift.
- Run the manual Herdr pass for a real permission dialog, an unanswered timeout, and a hosted reviewer question, and
  record any pane behavior the fakes miss.
