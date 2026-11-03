---
slug: optimize-review-loop
status: implementing
created: "2026-11-02"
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
