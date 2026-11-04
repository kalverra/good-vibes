---
slug: tui-implement-view
status: implementing
created: "2026-11-04"
---

# Two-column master-detail layout for the implement start screen

## Context

When a developer runs `good-vibes implement`, the terminal start screen presents a vertical stack of unbordered text
blocks. Today this layout creates five usability problems:

- **Missing spatial hierarchy.** Everything is left-aligned in a single vertical stream separated only by empty lines.
  Read-only context, interactive controls, and status summaries look identical.
- **Disconnected master-detail relationship.** The plan tasks appear at the top, the phase list sits below the plan, and
  the worker and reviewer roles sit at the bottom. Connecting which phase is selected to its assigned agents and tasks
  forces the eye to scan up and down repeatedly.
- **Ambiguous focus.** Both the selected phase and the active agent role show a pink `▸` cursor at the same time. A user
  cannot tell whether arrow keys will move through phases or agent roles.
- **Ragged metadata.** In the phase list, titles, task counts, and agent summaries are concatenated with spaces on one
  line. Because titles vary in length, counts and badges zig-zag across rows. The run mode repeats on two consecutive
  lines, and trailing labels like "worker" duplicate section headers.
- **Unscoped footer hotkeys.** The bottom help bar dumps nine hotkeys into one flat line. Keys like `a` (add reviewer)
  and `d` (remove reviewer) display even when the cursor is on the run mode or worker.

## Goals and non-goals

**Goals:**

- Convert the start screen into a two-column master-detail layout: phases and final gate on the left, agent
  configuration and phase task preview on the right.
- Consolidate change metadata, run mode selection, round limits, and total task progress into a single top header box.
- Make focus unambiguous with pane-level active states and distinct cursor styles between active and parent selections.
- Format agent rows into scannable primary identity and secondary telemetry lines.
- Show contextual footer keybinds that change based on which pane has focus.
- Keep narrow terminals working with a graceful single-column fallback.

**Success looks like:** a developer can see the phase list and the selected phase's agents and tasks side by side,
switch between panes with Tab, configure roles without conflicting cursors, and start with `s`.

**Non-goals:**

- Changing the runtime dashboard shown during an active run.
- Changing model discovery, pricing lookups, or execution mechanics.
- Replacing the full-screen role editor modal used to choose exact models.

## Decision

Restructure the start screen into three distinct visual regions: a full-width run header, a two-column master-detail
split, and a contextual footer.

The top header box merges the change name, overall task count, round limits, and the interactive run mode selector
(`◂ Orchestrated ▸`) into a single bordered container. This eliminates duplicate mode text and anchors run-level
settings in one place.

Below the header, the screen splits horizontally into two bordered panels:

- The **left pane** (master view) lists the change's phases and the final gate. Each phase row displays its index,
  title, task count badge, and agent tier summary across two clean lines.
- The **right pane** (detail view) displays the active assignment for the selected phase: worker role, reviewer roles,
  add-reviewer button, and a task checklist preview for that phase.

Focus operates on two levels: active pane and item cursor. Pressing Tab cycles focus between Header, Phases, and Agents.
The active pane gains an accent border. When the user navigates inside the Agents pane, the selected phase in the left
pane keeps a subtle indicator bar rather than a duplicate `▸` cursor. The footer updates dynamically to show only the
actions available in the active pane, and Artificial Analysis attribution moves into the role editor modal.

This beats the existing vertical stack because it groups related controls spatially and keeps context visible while
editing. It beats a multi-step setup wizard because it preserves quick one-key starts for the common path while making
per-phase inspection clear.
