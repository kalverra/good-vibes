---
id: adr-run-view
title: Build one run view for status, watch, and the panel
type: decision
summary: Add one run view module that takes a project and a change and returns a single read-only view of the run.
area: tui
closed: "2026-11-04"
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

## Consequences

- `status` text, `status --json`, `watch`, and the Herdr panel now read one run view from `internal/runview`. Progress,
  phase state, spend, lanes, and reviews therefore agree by construction instead of through four separate readers.
- The panel gets the same numbers as the JSON feed without re-deriving phase state or folding ranges in JavaScript. The
  binary owns those rules, and Go tests cover them.
- `status --json` goes to version 3. An installed panel at version 2 refuses the feed until `good-vibes herdr setup`
  runs, which is the intended upgrade path.
- A done run that has landed now reads the main tree, so `status` stops reporting a run and its land command once the
  work is merged. Before, a stale worktree copy could keep showing `(run)`.
- The feed reads a run once instead of twice, so `status --json` does less work per change.

## Alternatives considered

- **The feed as the shared source, with watch parsing JSON.** Rejected because Go readers would pay for a JSON round
  trip and be limited to the wire fields.
- **The view inside `internal/orchestrate`.** Rejected because it would put a cross-copy file reader into the run loop's
  package. No reader needs the view there.
- **Keeping `watch.Load` as a thin wrapper.** Rejected because it would be a pass-through with renamed types, leaving
  one more loader to update.
- **Keeping phase state and folding in `panel.js`.** Rejected because that leaves the one rule no Go code can test or
  share, and the panel would drift from `status`.

## Implementation notes

- The design's `runview.Lane` omitted the attempt and verify counters the panel's lane round label needs. The
  implementation added them, and `Position` gained `MaxVerifyFails` so `watch` keeps its verify budget without reading
  config.
- A done run with no extra ticks is treated as landed: `status` hides its run line and land command. This preserves the
  old `changeForRun` behavior through the new copy rule.
- A run record that cannot be read makes `runview.Load` fail. The feed reports the error on that change and shows no
  progress, where the old feed still counted the design's ticks.
- The 35-phase segment scenario is a direct view test rather than a checked-in fixture; the parallel fixture covers file
  loading, copy choice, lane ticks, and reviews.

## Follow-ups

- Check the panel by hand in Herdr against a live parallel run: folded ranges, unlanded notes, and active cards should
  match `status --json` segments.
- Consider whether a corrupt run record should degrade to the main copy's tick counts in the feed instead of showing no
  progress.
