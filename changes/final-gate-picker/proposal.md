---
slug: final-gate-picker
status: proposed
created: 2026-11-04
---

# Pick final gate agents at the gate boundary

## Context

An orchestrated run asks for agents at every phase boundary when the picker is on (`--pick-phases`, or the dashboard
picker over a running run). Each phase gets a form with its worker and reviewers, prefilled from the roster, and the
answer is written back to the roster.

The final gate is the exception. When the last phase ends, the gate starts with the lineup saved at the start screen —
or resolved from config — and no picker ever opens for it. A person who watches the run reach the gate and wants a
different final reviewer (say a stronger model for the whole-change review, or a cheaper one because the diff turned out
small) has no way to say so. The only fixes are to stop the run and edit config, or to have predicted the right lineup
before the run started. The start screen's final gate row helps only before the run begins.

## Goals and non-goals

**Why now:** the picker already covers every other moment agents are chosen. The final gate is the one boundary where
the lineup is fixed at start time, and it is also the boundary where the choice matters most — the final reviewers judge
the whole change, not one phase.

**Success looks like:** when the run reaches the final gate and the picker is on, the same agent form opens for the
gate's worker and reviewers, prefilled with the saved final lineup. Confirming or editing replaces the saved lineup;
dismissing keeps it. A resume into the gate behaves the same way. `--no-pick` and non-terminal runs keep today's
behavior exactly.

**Non-goals:**

- Changing how the final lineup is resolved from config, or what the start screen's final gate row already does.
- Editing final verify commands or `final.max_rounds` in the picker; run settings own those, as with phases.
- Picking agents mid-gate (between fix rounds). The choice happens once, when the gate begins.

## Decision

Treat the final gate as one more lineup boundary. When the gate begins and a role picker is set, the run asks for the
gate's lineup through the same picker the phases use, prefilled with the saved final lineup. The answer replaces the
saved final worker and reviewers; a dismissed picker keeps them. The run then proceeds through verify, fix, and review
with whatever lineup it holds, unchanged.

The alternative — extending the phase-boundary form with a final row like the start screen has — was rejected. The start
screen needs that row because it plans every boundary up front; the boundary picker answers one boundary at a time, and
the gate is simply the last one. Reusing the same picker keeps one form, one code path, and one mental model: every time
agents are chosen, the same screen appears.
