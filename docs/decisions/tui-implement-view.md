---
id: adr-tui-implement-view
title: Two-column master-detail layout for the implement start screen
type: decision
summary: 'Restructure the start screen into three distinct visual regions: a full-width run header, a two-column master-detail split, and a contextual footer.'
area: tui
closed: "2026-11-04"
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

## Consequences

The implement start screen now has a stable spatial model: run settings in a header, phases on the left, and the
selected phase's lineup plus task preview on the right. A developer can inspect one phase while keeping the rest of the
plan visible.

Focus is explicit. Only one pane owns the keyboard and shows the active cursor, and the footer lists only the keys that
pane understands. The old dual-cursor ambiguity and the flat dump of nine hotkeys are gone.

Keyboard navigation changed. Tab and Shift-Tab move between panes, while the arrow keys move inside the active pane.
Anyone used to Tab stepping through phases must use up/down instead. Changing the run mode or team count now requires
the header pane, so those controls are one or two Tab presses away rather than global.

The screen falls back to a single column below 80 columns. Narrow terminals lose the side-by-side comparison but keep
every control and stay readable.

`internal/tui/form.go` carries more responsibility: focus state, pane layout, and two rendering formats. It stays in one
file because the form owns the state that drives all three, but it is the first place to look if the screen grows again.

Artificial Analysis attribution now lives only in the role editor. The start screen can show scores without repeating
the credit line, so a screenshot of the start screen does not carry attribution.

## Alternatives considered

**Multi-step wizard.** Staging phase selection, agent picking, and task review into separate screens hides context and
adds steps to the common one-key start. The master-detail split keeps everything visible.

**Collapsible phase accordions in one column.** Expanding phases in place pushes controls off screen and makes heights
jump. Two stable panes keep the controls in the same place.

**Keeping every hotkey global.** Keys like `a` and `d` would still act while the cursor sits on the header or phase
list, recreating the ambiguity the change set out to remove. Input is scoped to the focused pane instead.

**Changing mode with left/right from any pane.** That can discard agent edits from the agents pane. Mode changes belong
to the header.

**Hiding the phase pane whenever there is no multi-phase plan.** A single-phase change can still have a final gate. The
pane keeps one phase row and the final gate row so the left selection matches the right detail.

## Implementation notes

- Tests that used Tab to move between phase rows were rewritten to use up/down, matching the new pane navigation.
- The agents footer keeps `s start` even though the design's footer sketch omitted it, so a run can start without
  leaving the agents pane.
- The telemetry provider comes from the model id's path prefix, such as `openai` in `openai/gpt-5`. The catalog and
  pricing entries do not expose a provider separately, so tier-only roles show no provider.
- The phase task preview counts the selected phase; the header's total task count remains the run total.
- The final gate keeps the phase task preview visible while its assignment is selected.
- Below roughly 70 columns the header metadata wraps to a second line. It stays readable, and the panes still stack
  below 80.

## Follow-ups

- Consider splitting the pane rendering out of `internal/tui/form.go` if another screen reuses the master-detail
  components.
- Add a first-class way to abandon a stopped orchestrated run. This change was finished by hand on `main`, and the stale
  run had to be marked done before `good-vibes done` would close it.
- Decide whether selecting the final gate should hide the phase task preview.
