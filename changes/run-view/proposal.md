---
slug: run-view
status: designed
created: "2026-11-04"
accepted_by:
    - Adam
accepted_at: "2026-11-04T15:01:24Z"
depends_on:
    - usage-rollup
---

# Build one run view for status, watch, and the panel

## Context

Four parts of the binary work out "what is this run doing" from raw files: the status feed behind `status --json` and
the Herdr panel, `good-vibes watch`, `good-vibes status`, and the `implement` preview. Each one picks which copy of the
change to read, counts done tasks, and works out phase state on its own, and their rules differ:

- **Which copy to read.** Three rules decide between the main copy and the run's worktree copy of the change. The feed
  compares run status and done counts. The implement preview checks unfinished runs and whether the worktree exists.
  Watch always picks the worktree, even for a finished run.
- **Done tasks.** The feed and `status` count tasks that parallel lanes have ticked in their own worktrees. Watch does
  not. So during a parallel group, `good-vibes watch` shows fewer done tasks than `status` and the panel.
- **Copied code.** The done-task helpers are copied word for word between the feed and the CLI.
- **Wasted reads.** The feed loads the run, then calls watch's loader, which loads the same run again, parses the design
  again, and reads a log tail the feed throws away.
- **Phase state lives in JavaScript.** Only the Herdr panel decides whether a phase is done, active, or queued. No Go
  code can reuse that rule.

Every new run feature touches all four places. The last three changes to the run display each edited the feed, watch,
and the panel together.

## Goals and non-goals

**Goals:**

- One Go module answers "what is this run doing": run record, which copy of the change, task and phase progress
  including lane ticks, phase state, lane rows, latest reviews, and spend.
- The feed, watch, `status`, and the implement preview show the same progress for the same run.
- The panel shows the phase state the binary sends instead of working it out.

**Success looks like:** during a parallel group, `watch`, `status`, `status --json`, and the panel report the same done
counts and phase states. One test suite pins those rules, and the consumer tests only check formatting.

**Non-goals:**

- Changing what each surface looks like, beyond fixing counts that were wrong.
- Changing the TUI dashboard. `tui-run-view` handles that.
- Changing how the orchestrator writes run state.

## Decision

Add one run view module that takes a project and a change and returns a single read-only view of the run. It reads the
run record, the lane records, and both copies of the change once. It decides which copy to show, counts progress with
lane ticks, gives each phase a state, builds lane rows with their latest reviews, and takes spend from the
`usage-rollup` rollup.

The feed becomes a JSON shape over that view. Watch and `status` render it. The implement preview uses its copy rule.
The panel reads phase state from the feed and drops its own rule.

This beats patching each consumer, because the four copies would drift again on the next feature. It also beats making
the feed the shared source and having watch parse JSON: the feed is a wire format for the panel, and Go callers should
not pay for a JSON round trip or be limited to its fields. It takes spend from the usage rollup and fits the
`herdr-panel-consolidate` decision that the status feed does the aggregating.
