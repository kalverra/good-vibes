---
id: adr-final-gate
title: Add a final gate to orchestrated runs
type: decision
summary: Add a final stage to the orchestrated loop that runs after the last phase's handoff and before the run is marked done.
area: review
closed: "2026-11-03"
---

# Add a final gate to orchestrated runs

## Context

An orchestrated run checks work in small pieces. Verify runs after every worker turn, and reviewers check each task or
each phase. Nothing checks the whole change once the last phase is done. Three gaps follow from that:

1. **No whole-run verify.** `implement.verify` runs on every turn, so it has to be fast. Slow, thorough checks such as
   `go test ./... -race`, a full lint, or an end-to-end suite either slow every round or never run inside the run. A
   parallel group gets one combined verify, but a sequential run never verifies the finished change as a whole.
2. **No whole-change review.** Reviewers see one task or one phase diff. Problems that only show across phases slip
   through: duplicated helpers, a seam added in phase 1 and bypassed in phase 4, docs that contradict each other, or a
   result that drifts from the proposal's goals. Nobody gives the change as a whole an approval or a rejection.
3. **No run summary.** The record of what happened is spread across one handoff per phase, each with its own run log,
   rounds, nits, and reviewer notes. To see what the run built, what it cost, and where it struggled, a person reads
   every handoff and `state.json`. The close-out skill does the same digging again.

Landing the work is also more manual than it should be. When a run finishes, the person runs a second command,
`good-vibes commit <slug> --merge`. That merge often fails on the first try: the change folder usually sits untracked in
the main tree, because the run copies it into the worktree without committing it, and `git merge` refuses to overwrite
untracked files the branch adds. The person then has to move or delete their own copy of the change folder before the
merge works. Nothing at the end of a run gives a single, clear next step.

## Goals and non-goals

Runs now cover whole changes without a person watching, and parallel groups make them longer. The longer a run goes
unwatched, the more the last check matters. A run should end with one clear outcome: approved and ready to land, or
rejected with reasons.

**Goals:**

- After the last phase, run a final gate once on the whole change: a final verify, a final fix turn when that verify
  fails, and a final review of the full diff since the run's base.
- Make each final role configurable on its own: the final verify commands, the final worker, and the final reviewers.
  Profiles can set them like the per-phase roles. A run with no final settings keeps today's behavior.
- Have the final reviewers approve or reject the whole change. Blockers go back to the final worker, bounded by a round
  budget, and a run that runs out of rounds stops with the reason, like any other stopped review.
- Build a run summary from the handoffs, run logs, checkpoints, and gate results, with no agent writing it. It covers
  what each phase did, the cost, time, and tokens, the rounds and blockers, the nits that are left, and the final
  verdict. Show it at the end of the run, keep it with the change, and let `status` and the close-out read it.
- Make landing one obvious step. When the gate approves, offer to land the work; let config choose to land it
  automatically, ask first, or leave it for later. Handle the untracked change folder in the main tree so the merge does
  not fail on it.
- Resume a run stopped inside the final gate at the final step, without redoing any phase.

**Non-goals:**

- Changing the per-task or per-phase loop, verify, or review.
- Writing the summary with an agent, or replacing the close-out. The close-out stays a person-reviewed write-up; the
  summary gives it facts.
- Pushing branches or opening pull requests.
- Resolving merge conflicts against a main branch that moved on during the run. A real conflict still stops and leaves
  the branch for a person.
- Running the gate in a single interactive session (`--style session`).

## Decision

Add a final stage to the orchestrated loop that runs after the last phase's handoff and before the run is marked done.
It reuses the parts the loop already has instead of adding new kinds of steps. The final verify runs the final commands
on the run worktree. A failure goes to the final worker as feedback, the same way a failed task verify does. The final
reviewers then get the proposal, design, all handoffs, and the full diff since the run's base, and write a verdict. A
blocker starts a fix round; an approval writes one last checkpoint. The final roles live beside the per-phase roles in
`[implement]` and in profiles, and the start screen shows them as one more row in the roster. Keeping the final roles
separate lets a project run a cheap, fast per-phase loop and spend its strongest reviewer and slowest checks once, at
the end.

The binary writes the run summary itself from data it already owns: the run state, checkpoints, handoff run logs, and
gate verdicts. A fixed template gives the same summary for the same run, costs no tokens, and cannot invent results. The
summary goes in the change folder, so it lands with the branch, prints when the run ends, and gives the close-out its
facts.

Landing becomes the gate's last step instead of a separate command a person has to remember. After an approval the run
lands, asks, or stops with the exact command, as configured. `commit` stays the manual path and gets the same fix for
the untracked change folder: when the main tree's copy matches what the branch brings, the merge clears it first.
Otherwise it stops and names the files. Putting the gate, summary, and landing in one change keeps the end of a run one
design: the summary needs the gate's verdict, and landing needs the approval.

## Consequences

A run now ends with one answer instead of a handoff. The final verify and the final review judge the whole change, the
summary says what the run did and cost, and landing is a step the run can take itself. Before, the last phase's handoff
was the end, and a person had to remember `commit --merge` and then clear the untracked change folder before the merge
would work.

Easier: a project can keep the per-phase loop cheap and spend its slow verify and strongest reviewer once, at the end.
The final roles live beside the phase roles, so a profile can set them without a second mechanism. A finished run leaves
`summary.md` for the close-out and for `status`, so nobody reconstructs the story from `state.json` and every handoff.

Harder: runs can take much longer, because final verify runs on the whole tree and a fix round runs it again. The final
worker sees every file and can undo an earlier phase, so the whole-change review and the separate `final` checkpoint
carry more weight. Landing now moves files in the main tree and leaves a backup, which a person should not have to
discover after the fact. Two new surfaces, `summary.md` and the gate state, have to stay in step with the checkpoints
they report.

Revisit: the 200 KB diff cap, the rule that any landing mismatch stops the merge, and whether a resume should keep the
fix-round count it already spent instead of starting a fresh budget.

## Alternatives considered

- **A final phase in the design.** Rejected: a phase needs tasks, ticked boxes, and a handoff, so the gate would land as
  work and appear in the roster. The gate has none of those.
- **An agent-written summary.** Rejected: it costs tokens and can invent results. The binary renders the summary from
  the run state and handoffs, so the same run always gives the same file.
- **Leaving landing as a separate command.** Rejected: the end of a run had no single next step, and the untracked
  change folder made the merge fail on the first try.
- **Comparing the branch with `HEAD..branch` to find landing blockers.** Rejected during implementation: it listed files
  only the main checkout changed and refused merges that would have been clean. The merge base is the right comparison.
- **Saving the gate as another cursor field.** Rejected: the gate has its own stage, round, feedback, and verdicts, and
  a crash in the middle must resume at that stage without redoing the last handoff.

## Implementation notes

- A resume gives the gate a fresh fix budget. `GateState.Round` counts fix turns in the current invocation, so a run
  that fixes, stops, and resumes can spend more rounds than one uninterrupted run, and the `final` checkpoint covers
  only the last invocation's usage.
- The summary's `generated` time is the last save before `finish`. The save that marks the run done does not rewrite it.
- The generated summary must match the docs linter's paragraph shape. `rumdl` joins consecutive metric lines and drops
  the trailing blank line, so `BuildSummary` emits the joined line and ends with one newline. A layout change must move
  the golden files and the generator together.
- A done run's `status` reads the run through its worktree. Once a real-commit run or landing removes the worktree, the
  gate stage and summary path lines may not print, even though `summary.md` stays in the change folder.
- Checkout does not run the landing backup move; only merge protects a matching main-tree change folder.
- A run saved before this change has no `Gate`, `Final`, or `ChangeCopy`. It finishes as before, and landing falls back
  to comparing against the branch blob.

## Follow-ups

- Persist the gate's fix rounds across resumes, so the round budget and the `final` checkpoint cover the whole gate.
- Make `status` find a finished run without its worktree, for example by saving the gate stage and summary path on the
  change record.
- Print the configured landing mode for a stopped run, and show a planned summary path only once the file exists.
- Add a timeout for verify commands, separate from `call_timeout`, so a stuck final suite does not hold the run until
  `max_run_duration`.
- Make `change.HandoffSection` check the heading level, or correct its comment, so a nested `#### Done` cannot be read
  as the `## Done` section.
