---
slug: launchpad-start-screen-redesign
status: implementing
created: "2026-12-07"
summary: Fix the start screen's misleading worker and reviewer rows, remove its narrow width cap so model names never truncate, and replace verbose next-task text with a clear inline schedule of phases, models, review timing, and resume stats.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-07T16:05:41Z"
area: tui
complexity: medium
risk: medium
---

# Fix start screen role display and show full phase plan, models, and resume progress

## Context

The `implement` start screen (Launchpad) currently hides or contradicts the most important facts a person needs before
starting or resuming a run:

```mermaid
flowchart TD
  CAP["Tight width cap (~76 cols)"] --> CUT["Header slug & Pair summary truncate<br/>('implement-dashboard-redes...', 'review claude · Clau...')"]
  PAIR["Preset: Pair: flash selected"] --> BUG["Worker: none · Reviewers: no review<br/>(contradicts the selected pair)"]
  CAD["Cadence: custom"] --> OPAQUE["No visibility into which phases review per phase<br/>vs defer to final gate, or what final gate runs"]
  NEXT["Next up: 2 lines of truncated task markdown"] --> NOISE["Spends vertical space on task prose<br/>instead of the phase plan or resume history"]
```

- **Contradictory role display.** When a `Pair` preset is selected, the summary banner names its build and review models
  while the `Worker` and `Reviewers` rows directly underneath display `none` and `no review` (`verify still runs`),
  making it look like nothing will work or review.
- **Truncated model names and narrow framing.** The Launchpad caps its content width tightly even on wide terminals,
  chopping off the change slug and the reviewer's model name—the single most important piece of configuration on the
  screen.
- **Opaque review plan.** Showing `Cadence: custom` does not explain whether each phase is reviewed independently,
  deferred to the final gate, or reviewed with a different model, forcing the person to press `p` just to see what will
  happen.
- **Missing resume context and noisy next-task prose.** Fresh runs spend two lines on truncated raw task markdown
  (`Next up: [ ] Extend ...`) instead of showing the phase schedule, while resumed runs do not summarize which phases
  already completed or what they cost and how long they took.

## Goals and non-goals

**Why now:** People start every orchestrated run through this screen. Fixing the misleading `none`/`no review` state,
showing untruncated model names, and putting the phase-by-phase plan and resume history front and center makes the
decision to press Enter confident instead of guesswork.

**Goals:**

- **Show accurate, untruncated models and roles.** Ensure `Worker`, `Reviewers`, and `Final gate` always reflect the
  active preset or pair's resolved harness and full model names—never `none` or `no review` when a pair supplies them.
- **Make the phase and review plan obvious at a glance.** Show a compact inline **Plan** table right on the start
  screen: every phase that will run, its ratings, its worker model, its review timing (`final gate` vs `per phase` vs
  `per task`) and reviewer model, plus an explicit **Final gate** row so differences between phase review and final
  review are unmistakable.
- **Show completed progress on resume.** When resuming an existing run, display completed phases with their status,
  duration, and cost/stats (plus run totals so far), alongside the remaining phases and where execution will resume.
- **Remove verbose next-task prose on fresh runs.** Drop the `Next up` full task text when starting a new run; keep a
  concise resume pointer only when resuming a stopped run.
- **Use available terminal width.** Relax the narrow width cap so model names, phase titles, and columns expand cleanly
  to fit the terminal while still degrading gracefully on narrow screens.

**Non-goals:**

- Changing start-plan or resume-plan resolution rules, pair selection logic, or review cadence suggestions.
- Removing the Phase Customizer (`p`) or Model Picker (`w`/`r`) sub-views; they remain the editing controls for
  per-phase overrides.
- Changing the live `implement` dashboard (covered separately in `implement-dashboard-redesign`).

## Decision

### Before

```mermaid
flowchart TD
  B1["Header (narrow cap: slug cut off)"]
  B2["Pair summary line (reviewer model cut off)"]
  B3["Controls: Preset · Worker ('none') · Reviewers ('no review') · Cadence ('custom')"]
  B4["Next up: truncated task markdown"]
  B5["Phase Customizer (hidden behind 'p')"]
  B1 --> B2 --> B3 --> B4
  B3 -. "press p" .-> B5
```

### After

```mermaid
flowchart TD
  A1["Header (uses available width: full slug · phases · ratings · rounds)"]:::new
  A2["Controls: Preset · Resolved Worker · Resolved Reviewers · Cadence · Rounds<br/>(full model names, no stale 'none')"]:::new
  A3["Inline Phase Schedule:<br/>P1..Pn (state/ratings · worker · review cadence & model)<br/>+ Final gate row (worker · reviewer · docs pass)"]:::new
  A4["On Resume: completed phases with ✓/✗, duration, cost + resume point"]:::new
  A5["Phase Customizer ('p') & Model Picker ('w'/'r') for edits"]
  A1 --> A2 --> A3
  A3 -. "resume" .-> A4
  A2 -. "edit" .-> A5

  classDef new fill:#d4f4dd,stroke:#2a7
```

Fix the Launchpad's role state synchronization so selecting a pair or preset always populates the displayed worker and
reviewer rows with full model names, expand the start screen's width budget so model names and columns use the available
terminal space, and replace the verbose `Next up` task excerpt with an inline phase-and-final-gate schedule (including
completed phase results, durations, and costs when resuming).

This beats only fixing the `none` bug while leaving the phase schedule hidden behind `p` because a run with mixed
suggested cadences (such as Phase 1 deferred to the final gate and Phases 2–3 reviewed per phase) is inherently
ambiguous when summarized as `Cadence: custom`. Showing the compact phase table directly on the Launchpad answers "what
models run when, doing what job, and what already ran on resume" in one glance while keeping `p` for editing overrides.

- **Complexity: medium** — fixing pair-to-launchpad role synchronization, threading resume phase stats from the run view
  into the start screen, and rendering a responsive inline phase schedule without breaking existing Launchpad,
  Customizer, and Model Picker transitions requires coordinating state across the start screen and CLI resume wiring.
- **Risk: medium** — regressions in preset/pair resolution or keybindings affect how runs launch and resume, and visual
  truncation/layout quality is only partially verified by string and model-frame tests, though no run state or git
  history is mutated before confirmation.
