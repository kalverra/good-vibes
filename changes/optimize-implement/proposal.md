---
slug: optimize-implement
status: implementing
created: "2026-11-02"
---

# Optimize the orchestrated implement loop

## Context

Recent orchestrated runs (`20261103-002427-herdr-app`, 20 minutes, $1.48 across Phases 2 and 3) exposed five sources of
lost review feedback, wasted tokens, and redundant turns:

1. **Multi-line review findings are cut off at the first newline.** When a reviewer wraps a `blocker` or `nit` bullet
   across lines, the verdict parser keeps only the first line and drops the rest. In `herdr-app` Task 11 Round 1, nine
   of ten lines of the reviewer's blocker explanation were stripped before reaching the worker's feedback file, and the
   Round 2 nit was cut off mid-sentence in the run state and handoff log.
2. **Every resumed turn re-sends the full proposal, design, and handoff.** The worker and reviewer keep their harness
   sessions across turns, yet every prompt inlines the entire proposal, design, and latest handoff again. In Phase 3 of
   `herdr-app`, those documents were sent six times into the same worker conversation and five times into the same
   reviewer conversation, driving the worker's cached context over 200k tokens.
3. **Phase-scoped reviewer sessions carry prior task history into later reviews.** Because `reviewer_session` defaults
   to `phase`, a top-tier reviewer accumulates 60k–90k tokens of tool calls on the first big task of a phase and pays to
   re-read them on every later task. In Phase 3, reviewing a two-test addition cost $0.11, a docs edit cost $0.12, and
   the phase handoff check cost $0.14.
4. **Workers jump ahead and reviewers re-run git and test commands.** Seeing open tasks later in the phase, the worker
   in `herdr-app` implemented Tasks 11–14 during Task 11, leaving Tasks 12–14 as redundant cleanup turns. Reviewers also
   ran `git diff`, `git status`, and `go test` on every turn—spending up to 89 seconds and 38 steps on a single review—
   even though the exact diff and verification output were already in their prompt.
5. **No-op `Docs: none` tasks spin up a full worker and verify round.** Phases that need no documentation changes still
   require a `Docs: none (reason)` checkbox for grammar validation, and the loop runs a worker turn and test suite just
   to confirm nothing changed.

## Goals and non-goals

Improve feedback quality, cut token spend and context growth, and remove redundant agent work in orchestrated
`implement` runs.

- Preserve wrapped `blocker` and `nit` findings in full across feedback files, run state, and handoff logs.
- Send the proposal, design, and latest handoff only on the first turn of a conversation, omitting them when resuming an
  existing session.
- Default `reviewer_session` to `task` so a reviewer keeps context across rounds of the same task without carrying heavy
  tool history into later tasks.
- Auto-approve `Docs: none` tasks in the binary without spawning a worker, verify, or reviewer turn.
- Tighten worker and reviewer prompts so workers do not implement future tasks early and reviewers do not re-run
  `git diff` or `go test` when the diff and verification result are already supplied.

Non-goals: changing the state file schema, removing phase handoffs, or replacing the reviewer prompt template design in
`reviewer-prompt-templates`.

## Decision

Fix the loop in four small adjustments to the orchestrator and config defaults:

1. **Multi-line verdict parsing.** Teach the verdict parser to join indented continuation lines onto the active
   `blocker` or `nit` finding until the next bullet, heading, or blank line, matching how the TODO parser already reads
   wrapped task lines.
2. **First-turn-only static documents.** When a worker or reviewer turn starts a fresh conversation, inline the
   proposal, design, and handoff as today. When a turn resumes an existing session, omit those static sections and point
   to the design path on disk so follow-up turns carry only the new task, feedback, diff, and verification output.
3. **Task-scoped reviewer sessions by default.** Change the default `implement.reviewer_session` from `phase` to `task`
   and drop the end-of-phase reviewer check when `reviewer_session` is `task` in `simple` or `balanced` modes, keeping
   `phase` available in config for projects that want cross-task reviewer memory.
4. **Direct `Docs: none` approval and stricter turn rules.** Detect `Docs: none` tasks in the runner and approve them
   directly (ticking the checkbox and recording the checkpoint without calling the worker, verify, or reviewers). In the
   worker prompt, hide future tasks' text or mark them off-limits for the current turn; in the reviewer prompt, state
   that the diff and verification output in the prompt are authoritative and that `git diff` and test commands should
   not be re-run.
