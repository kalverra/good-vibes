---
slug: tui-hybrid-views
status: implementing
created: "2026-11-02"
---

# Hybrid DAG and Live Inspector TUI Views

## Context

The implement dashboard renders four fixed-width agent cards in a single row above a full-width activity log. When runs
execute with multiple reviewers, this layout breaks down in three ways:

1. **Truncated agent prose.** Cards cram model output into a single clipped line, discarding reviewer reasoning, blocker
   notes, and tool details.
2. **Wasted screen space.** The bottom activity log spans the full terminal width, leaving blank horizontal space on
   wide monitors while hiding rich agent output.
3. **Unclear review pipeline state.** Multi-reviewer consensus, task verdicts, and blocker loopbacks are difficult to
   parse from isolated card counters. Inspecting live thoughts requires attaching to an external harness session.

## Goals and non-goals

**Goals:**

- Add two layout modes: Overview Mode (horizontal DAG pipeline above a 50/50 split of global activity and live
  inspector) and Focus Mode (1-line phase summary, 30% vertical pipeline minimap, 70% full-height live inspector).
- Switch modes with `v` or `1`-`9`, return with `esc`, and toggle auto-follow with `f`.
- Display full, unclipped agent tool calls, markdown thoughts, and task verdict breakdowns in the live inspector.
- Auto-follow the active working agent by default, tag it with `★`, and support manual agent pinning marked with
  `[PINNED]`.
- Upgrade DAG cards with 5-bar throughput sparklines, task verdict pills, a Gate Consensus node, and loopback rework
  arrows when blockers trigger a worker fix round.
- Keep the dashboard responsive on terminal resize and degrade gracefully on narrow viewports.

**Non-goals:**

- Running a full terminal emulator or PTY inside the dashboard. External session attach with `a` remains the way to
  interact directly with an agent.
- Modifying orchestrator review logic, consensus criteria, or checkpoint persistence.
- Persisting inspector stream buffers across separate runs beyond existing transcript files.

## Decision

Adopt a two-mode hybrid TUI layout that balances pipeline visualization with deep agent inspection. Overview Mode keeps
the horizontal DAG pipeline on top, replaces the single activity block with a split bottom drawer, and pairs global
activity on the left with a live inspector on the right that follows the active agent. Focus Mode collapses the task
list to one line, arranges the pipeline as a vertical minimap on the left, and gives 70% of the screen to a deep-dive
inspector with scrollable tool history and streaming thoughts.

Remove truncated prose snippets from DAG cards. Cards show status, 5-bar Unicode throughput sparklines, and task verdict
pills, while all prose streams into the inspector. A dedicated Gate Consensus node summarizes reviewer convergence, and
blocker rounds flip connector arrows to show the rework loop.

This beats modal popups or tabbed pages because the operator never loses context on the overall pipeline while
inspecting an active or suspect agent.
