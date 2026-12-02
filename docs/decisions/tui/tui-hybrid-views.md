---
id: adr-tui-hybrid-views
title: Hybrid DAG and Live Inspector TUI Views
type: decision
summary: Adopt a two-mode hybrid TUI layout that balances pipeline visualization with deep agent inspection.
area: tui
closed: "2026-11-03"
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

## Consequences

The dashboard has two layouts. Overview Mode keeps the plan and the horizontal pipeline, puts a Gate Consensus card at
the end of the pipeline, and splits the bottom drawer between Global Activity and a Live Inspector. Focus Mode collapses
the plan to one line, turns the pipeline into a vertical minimap, and gives the inspector the full height. `v` switches,
`1`-`9` pin an agent, `f` resumes auto-follow, `esc` returns to Overview, and `j`/`k` or the arrows scroll.

Agent cards no longer carry clipped prose. They show status, a 5-bar throughput sparkline, and task verdict pills, while
tool calls and thoughts stream into the inspector. Auto-follow marks the working agent with `★`; a pinned agent shows
`[PINNED]`. Rework rounds flip the connectors and badge the worker with its fixing round.

Harder: `1`-`9` used to attach to a numbered agent. They now pin, and `a` is the only attach key, so existing muscle
memory changes. The inspector keeps tools and thoughts in separate buffers, so it renders tool history followed by
thought prose rather than a true chronological interleave. Thought prose has no markdown renderer beyond inline code
spans.

Buffers are bounded: 200 tool entries and 200 verdicts per agent, and the newest 16 KiB of thoughts on whole-line
boundaries. Below 80 columns or 20 lines both modes stack into one column; the frame floor is 20 columns.

Revisit the buffer split if the inspector's ordering starts to mislead, and the markdown renderer if headings or lists
in agent thoughts become common.

## Alternatives considered

- **Modal popups or tabbed pages for agent detail.** Rejected: the operator would lose sight of the pipeline while
  inspecting an agent, which is the problem the change set out to fix.
- **A terminal emulator or PTY inside the dashboard.** Rejected: attaching with `a` remains the way to interact with an
  agent directly.
- **Persist inspector buffers across runs.** Rejected: the existing transcript files already cover that, and it would
  widen the state file.
- **Keep the 30/70 Focus split at every size.** Rejected: the panes clamp to a 16-column minimum and the single-column
  fallback takes over below the thresholds, because a strict ratio clips both panes on a narrow terminal.
- **Keep the 40-column frame floor.** Rejected: it forced terminals narrower than 40 columns wider than they really are.
  The floor is now 20.
- **Keep the vertical minimap in compact Focus.** Rejected: in one column it would clip or consume most of the
  inspector, so compact Focus uses a one-line pipeline chip row instead.

## Implementation notes

- `compactViewport` treats zero dimensions as unknown, not narrow, so tests and callers that have not received a resize
  keep the split layouts.
- The compact row budget is shared by the renderer and the scroll clamp (`compactDrawerRows`,
  `compactInspectorViewport`). If one changes, the other must change with it or the `↑N` label and the visible rows
  disagree.
- Scrolling is wired in both layouts because both draw the same inspector buffer. Offsets are stored per agent, so
  switching away without re-pinning keeps the old position. `f` and `esc` return the newly focused stream to the live
  tail.
- `setRoles` preserves inspector buffers only for slots whose role did not change; a new lineup starts with empty
  streams.
- The verdict breakdown shows the last five verdicts so a pinned header does not crowd out the stream.
- The Gate Consensus card shares the agent-card grid rather than a fixed third stage. It uses the leftover column when
  readable and stacks under the row when a card would fall below 18 columns.
- Rework reverses all pipeline connectors, not only the reviewer-to-worker link, because the pipeline is a linear chip
  row rather than a graph edge.
- Terminals under roughly five rows have no final hard clamp, and terminals narrower than 20 columns render at 20. Both
  are outside the tested range (narrow and short down to 12 rows are covered).

## Follow-ups

- Render headings, lists, and fences in agent thoughts, so the inspector is not limited to inline code spans.
- Hard-clamp the frame for terminals shorter than the header plus footer.
- Decide whether tools and thoughts should interleave chronologically; today the inspector shows one buffer after the
  other.
- Keep a gate-only summary in compact Overview when the height budget hides the Gate Consensus row.
