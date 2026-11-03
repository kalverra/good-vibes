---
slug: final-gate
status: implementing
created: "2026-11-03"
accepted_by:
    - Adam
accepted_at: "2026-11-03T17:41:42Z"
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
