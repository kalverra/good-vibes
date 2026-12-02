---
id: adr-optimize-review-loop
title: Optimize the review loop and run efficiency
type: decision
summary: 'Optimize the review loop and run accounting in five focused adjustments: First, send the review context only on the first turn of a conversation, matching the existing first-turn-only rule for proposals and designs.'
area: review
closed: "2026-11-03"
---

# Optimize the review loop and run efficiency

## Context

In run `20261103-020738-tui-hybrid-views` (51 minutes, 19 tasks across 4 phases), the single reviewer accounted for
nearly half the total run time (22.2 minutes), 755k input tokens, and 12.2M cache-read tokens across 19 turns. Analysis
showed several sources of wasted time, repeated tokens, and blind spots:

1. **Review context is re-sent on every resumed turn.** While proposals and designs are omitted on resumed turns, the
   review context (e.g. coding standards) is still injected into every prompt.
2. **Reviewers run redundant commands and read back their own verdict files.** Reviewers repeatedly ran test suites that
   were already verified in the prompt, ran into backgrounding delays on long commands, and followed almost every
   verdict write with an unnecessary read of the file they just wrote.
3. **Phase handoff reviews run unconditionally.** Even in `simple` and `balanced` modes where reviewer sessions are
   task-scoped, every phase boundary still spawns a fresh reviewer conversation to check the worker's handoff document,
   adding delay for rubber-stamp approvals.
4. **Reviewer spend and handoff costs are missing from run state.** Token counts from harnesses that do not report USD
   amounts are recorded as zero cost, and handoff turns run outside task tracking, leaving `state.json` showing only a
   fraction of real spend.
5. **No warning when running a stale orchestrator binary.** Runs can execute against older compiled binaries without
   knowing that recent orchestrator fixes in the repository are missing.

## Goals and non-goals

**Goals:**

- Omit review context on resumed reviewer sessions, matching the behavior of proposal and design documents.
- Tighten reviewer prompts and permissions to stop redundant shell commands and eliminate verdict read-back turns.
- Skip end-of-phase handoff reviewer turns in `simple` and `balanced` modes when task-scoped reviewer sessions are
  active.
- Track token metrics and estimate costs in run checkpoints and phase handoffs, including end-of-phase turns.
- Warn the operator when `good-vibes implement` runs with a binary built from a commit behind the repository HEAD.

**Non-goals:**

- Replacing the reviewer harness adapters or removing reviewers from task verification.
- Changing `design.md` schema or task syntax.
- Removing phase handoffs themselves; workers will still write handoff notes.

## Decision

Optimize the review loop and run accounting in five focused adjustments:

First, send the review context only on the first turn of a conversation, matching the existing first-turn-only rule for
proposals and designs. Resumed turns will carry only the new task, verify output, and diff.

Second, instruct reviewers explicitly not to re-run shell commands or test suites, and not to read back the verdict file
once written. In addition, support launching reviewers in read-only mode so harnesses do not allow project
modifications.

Third, skip end-of-phase handoff reviews in `simple` and `balanced` modes, reserving handoff reviews for `careful` mode
or explicit configuration.

Fourth, capture token counts (input, output, cache-read) in checkpoint state even when USD cost is missing, and track
worker handoff turns so total run cost reflects actual consumption.

Fifth, compare the running binary's build revision against the project git commit at startup and warn the operator if
the binary is out of date.

## Consequences

Reviewer turns now cost less. The review standards go out once per reviewer session instead of on every resumed turn,
the prompts forbid re-running verification and reading back the verdict, and `simple` and `balanced` runs with
task-scoped reviewers skip the phase-boundary handoff review. Run state also tells the truth about spend: checkpoints
carry input, output, and cache-read tokens even when the harness reports no USD amount, and each phase's final
checkpoint absorbs the worker handoff turn.

What got harder:

- In `simple` and `balanced` modes, phase-boundary quality now depends only on the task reviews. A handoff review no
  longer catches a problem that spans several tasks before the phase ends.
- The final checkpoint of a phase mixes task and handoff spend. Phase totals attribute that checkpoint to the phase's
  last task, so the figure is real but no longer strictly per-task.
- A reviewer session that compacts its history loses the standards text, because the context is no longer resent.

We would revisit the mode-name check: a custom mode that extends `balanced` still runs handoff reviews, which is safe
but surprising.

## Alternatives considered

- **Keep sending review context on every turn.** Rejected: the context is static, and resending it burns input and
  cache-read tokens on every resumed turn.
- **Enforce reviewer behavior with harness permissions instead of prompt text.** Rejected for this change: there is no
  read-only seam in the harness adapters today. Prompt instructions plus the binary's existing worktree reset cover the
  behavior without a new adapter contract.
- **Keep unconditional handoff reviews.** Rejected: in modes where every task already had its own reviewer, the handoff
  review mostly rubber-stamped work and added a fresh conversation at every phase boundary.
- **Store handoff spend in new run-level fields.** Rejected: the phase's final checkpoint already absorbs the handoff
  tree and design corrections, so folding spend into that same snapshot avoids new schema fields and keeps resume
  simple.
- **Treat a missing USD amount as zero spend.** Rejected: tokens are still consumed and, for several harnesses, are the
  only usage signal available.
- **Compare the binary revision for equality with HEAD, or check that the binary was built from the same checkout.**
  Rejected: equality warns on every new commit even when the binary is ahead, and the build checkout is not knowable.
  Git ancestry answers "does this binary contain HEAD" and stays silent when the revision is unknown.

## Implementation notes

- The design named a `careful` mode that does not exist. The presets are `simple`, `balanced`, `intense`, and `extreme`.
  Handoff reviews are skipped only for `simple` and `balanced` with task-scoped reviewers; `intense`, `extreme`, custom
  modes, and phase-scoped reviewers still run them.
- The first-turn context test is a template-level contract test, not a run-level one. It pins the rendered prompts but
  would not fail if `session.go` started sending context on a resumed turn again.
- `harness.Usage` gained `CacheReadTokens` as the cached subset of `InputTokens`, not a separate total, so existing
  token displays and totals do not change.
- The stale-binary warning goes through the run's report stream, like the run's other warnings. A caller that sets
  neither `Stdout` nor an observer will not see it. The check stays silent when the binary carries no VCS stamping, and
  when the revision is unknown to the repository, such as after a history rewrite.
- The proposal's read-only reviewer idea was not implemented. Reviewers still run with harness edit permission, and the
  binary enforces read-only behavior by resetting worktree changes after each review.
- Handoff reviewer turns still run outside task and handoff accounting, so run spend omits them when a handoff review
  runs. A phase with no checkpoint drops its handoff usage because there is no phase snapshot to fold it into.
- Existing `state.json` files load unchanged: every new checkpoint field is `omitempty`.

## Follow-ups

- Add a run-level test in `internal/orchestrate/run_test.go` that asserts review context is omitted on a resumed turn,
  so the rule is covered through `session.go` and not only through the templates.
- Decide whether a custom mode that extends `balanced` should inherit the handoff-review skip, or replace the mode-name
  check with a policy carried by the mode itself.
- Add read-only reviewer permissions to the harness adapters, so the prompt rule is backed by the sandbox rather than
  only by the binary's worktree reset.
- Fold handoff reviewer turn spend into phase accounting when a handoff review runs.
