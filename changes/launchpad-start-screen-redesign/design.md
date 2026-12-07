# Design: Fix start screen role display and show full phase plan, models, and resume progress

## Context

The start screen (Launchpad) is rendered by `roleForm.viewLaunchpad` in `internal/tui/form.go` and launched from
`internal/cli/implement.go` (`openPreview`) for both fresh starts and resumes.

```mermaid
flowchart LR
  CLI[internal/cli/implement.go<br/>openPreview + ResumeInfo] --> FORM[internal/tui/form.go<br/>roleForm]
  DRAFT[orchestrate.Draft<br/>preset, roster, final gate] --> FORM
  FORM --> LP["viewLaunchpad<br/>(capped at contentMaxWidth=88)"]
  LP -->|p| CUST[viewCustomizer]
  LP -->|w / r| PICK[Model Picker]
```

Three concrete defects in `internal/tui/form.go` and `internal/cli/implement.go` cause the issues:

1. **Stale/empty `runRoles` in `loadRun`:** `loadRun()` populates `f.runRoles` from `f.firstRunLineup()` (Phase 1). When
   a `Pair` preset is active or when Phase 1 has `change` cadence (deferring its review to the final gate) while later
   phases review per phase, `f.firstRunLineup()` can carry an empty `Worker` or empty `Reviewers`. `launchpadRoles()`
   then hands those empty roles to `launchpadWorkerValue` and `launchpadReviewerValue`, which print `none` and
   `no review` directly under a banner naming the pair's build and review models.
2. **Hard 88-column width cap:** `viewLaunchpad` clamps its layout to `contentMaxWidth` (`88` in
   `internal/tui/styles.go`), truncating the change slug in the header and the reviewer's model name in the pair banner
   even on wide terminals.
3. **Hidden phase schedule & missing resume telemetry:** `viewLaunchpad` renders `Cadence: custom` and a two-line
   `Next up` raw task excerpt (`renderNextUp`), hiding which phases review per phase vs at the final gate behind `p`. On
   resume, `tui.ResumeInfo` carries only `{ID, Phase, Task, Round, Stage, StopReason}` and no completed-phase outcomes,
   durations, or costs.

## Approach

### 1. Fix effective role resolution for Launchpad controls

Add an effective-role helper on `roleForm` (`effectivePhaseLineup(phase)` / `effectiveRunRoles()`) that resolves a
phase's actual worker, reviewers, and cadence the same way `orchestrate.Draft` executes them:

- When a `Pair` preset is selected and a phase has no explicit override, resolve the pair's `Worker` and `Reviewers`
  rather than returning empty roles.
- For the Launchpad's summary `Worker` row, resolve the active run worker across phases (falling back from the first
  non-empty phase lineup to the active style/pair's worker) so it never displays `none` when a worker is configured.
- For the Launchpad's summary `Reviewers` row:
  - When `runCadence()` is `custom` (mixed cadences across phases), look across all phases with active phase/task review
    and the final gate to display the resolved reviewer model(s) (plus override count if they differ), rather than
    reading only Phase 1's empty list and printing `no review`.
  - Display `no review` only when neither any phase nor the final gate has a reviewer.

### 2. Responsive width on the start screen

Drop the tight `contentMaxWidth` (88-column) clamp in `viewLaunchpad` (and `viewBoundary`):

- Allow the Launchpad to expand up to a wide reading ceiling (`140` columns) so the header slug, full friendly model
  names (harness + model), and inline phase schedule columns never truncate on standard or wide terminals.
- On narrow terminals (`< 80` columns), drop secondary metadata columns (ratings, subtle notes) before truncating model
  names.
- Remove the duplicate pair summary line when its worker and reviewer models are already shown in full on the `Worker`
  and `Reviewers` rows (keeping only the preset source badge, e.g. `used` / `suggested`, and checks source line).

### 3. Inline Phase & Final Gate Schedule (replacing `Next up` on fresh runs)

```mermaid
flowchart TD
  HDR["Header: Implement <full-slug> · 3 phases · 0/5 tasks · c:med r:med · max 2 rounds"]
  CTRL["Controls: Preset · Worker (full model) · Reviewers (full model) · Cadence · Rounds · [Teams]"]
  PLAN["Inline Phase Schedule (new):<br/>  P1  Expose parsed review findings  c:low r:low   DeepSeek V4.1 Flash   final gate<br/>  P2  Stage bar & active components  c:med r:med   DeepSeek V4.1 Flash   per phase · Claude Sonnet 5.5<br/>  P3  Cost & stats, responsive       c:med r:med   DeepSeek V4.1 Flash   per phase · Claude Sonnet 5.5<br/>  FG  Final gate                     whole change  DeepSeek V4.1 Flash   Claude Sonnet 5.5 + docs"]
  RES["Resume only: completed phases show ✓/✗, duration, cost + concise Resume-at line"]
  HINT["Footer: [ enter Start ]  w worker  r reviewer  c cadence  m rounds  p phases  esc cancel"]
  HDR --> CTRL --> PLAN --> HINT
  PLAN -. "when resuming" .-> RES
```

Add `renderLaunchpadPlan(width int) string` to `internal/tui/form.go`:

- Lists every phase (`P1`..`Pn`) with aligned columns:
  1. **Status / Phase:** `P1` + short title (on resume: `✓` for done phases, `▸` for active/resuming phase, `○` for
     queued phases).
  2. **Ratings or Result:** on fresh runs, `c:<lvl> r:<lvl>` (plus task count); on resume for completed phases, outcome
     - duration + spend (`✓ 2/2 · 18m · $0.62`).
  3. **Worker model:** full friendly model name (or `same` / explicit name, never truncated when width allows).
  4. **Review timing & model:** `final gate` (muted) when deferred to the final gate, `per phase · <model>` or
     `per task · <model>` when reviewed inline, or `no review` (warn) if none.
- Appends a **Final gate** row (`FG`) whenever a final gate is configured, showing its worker model (for final fixes),
  reviewer model(s), and whether docs verification runs—making the difference between phase review and final gate
  immediately obvious.
- On fresh runs, omit `renderNextUp` (no truncated raw task markdown).
- On resume, keep a single concise `Resume at` line (phase, task, round or final-gate stage, and stop reason if present)
  plus a run-totals summary line (`Spent $X.XX · <active time> · <done>/<total> tasks`) above the schedule.

### 4. Thread resume telemetry into `tui.ResumeInfo`

In `internal/tui/form.go` and `internal/cli/implement.go`:

- Extend `tui.ResumeInfo` with an optional `View *runview.View` (populated in `internal/cli/implement.go` via
  `runview.Load` / `runview.Build` when opening the resume preview).
- `renderLaunchpadPlan` reads completed-phase status, task counts, duration, and spend—plus overall run spend and active
  time—directly from `f.opts.resume.View` when present, falling back cleanly when nil.

### Trade-offs and rejected options

- **Keep the phase schedule hidden behind `p` and only add a text summary to `Cadence` (rejected):** A text summary like
  `1 final, 2 per phase` still does not tell the person *which* phases get reviewed or *which* models run on each phase
  and the final gate. Showing the compact table directly on the Launchpad answers all three questions without extra
  navigation while keeping `p` for editing per-phase overrides.
- **Show full raw model IDs instead of friendly names (rejected):** Friendly display names from the catalog (with
  harness prefix only when ambiguous) are shorter and far easier to scan; widening the Launchpad to 140 columns lets
  full friendly names fit without truncation.

## Verification

- Standard suite and checks: `go test -short ./...`, `go test ./internal/cli/`, `golangci-lint run ./...`, and
  `good-vibes docs lint`.
- Unit and frame tests in `internal/tui/tui_test.go`:
  - Selecting a `Pair` preset on a multi-phase change with mixed cadences (e.g. Phase 1 `change`, Phases 2–3 `phase`)
    shows the pair's real worker and reviewer model names on `Worker` and `Reviewers` (never `none` or `no review`).
  - Wide (`130x36`), medium (`100x36`), and narrow (`72x24`) Launchpad frames render full model names without clipping
    and include the inline Phase Schedule and Final Gate row.
  - Fresh runs omit the `Next up` raw task markdown; resumed runs with `ResumeInfo.View` render completed phases with
    status, duration, and cost alongside remaining phases and the concise resume point.
  - Pressing `w`, `r`, `c`, `m`, `p`, and `enter` preserves all existing editing and `Selection` contracts.
- CLI resume preview test in `internal/cli/implement_test.go`: verifies `ResumeInfo.View` is populated when opening the
  resume preview for a partially completed run.

## Risks

- **Long phase lists on short terminals:** A change with 8+ phases could push the footer off a short terminal. Mitigated
  by folding contiguous completed phases on resume or capping visible rows to the available height budget with a quiet
  `+N more (press p for all)` summary line.
- **Pair-to-draft synchronization regressions:** Changing `loadRun` / `launchpadRoles` must not alter what `Selection`
  commits when pressing `enter` or round-tripping through `p` (Phase Customizer). Mitigated by keeping `Draft` as the
  source of truth and adding characterization assertions on `Selection` after preset switches and customizer edits.

## TODO

### Phase 1: Fix Launchpad role resolution and widen start screen layout

Complexity: medium (resolves the `loadRun`/`launchpadRoles` mismatch across `Pair` presets and mixed cadences while
preserving `Draft` and `Selection` invariants in `internal/tui/form.go`)

Risk: medium (mistakes in role resolution could display or submit the wrong worker/reviewer lineup, checked by TUI
selection and frame tests)

- [x] Fix `loadRun`, `launchpadRoles`, and `launchpadReviewerValue` in `internal/tui/form.go` so `Pair` presets and
      mixed-cadence runs always display the real resolved worker and reviewer models (never `none` or `no review` when
      reviewers exist), with tests covering pair selection, mixed cadences, and `Selection` output.
- [x] Relax `viewLaunchpad` and `viewBoundary` width caps (up to 140 columns with graceful narrow fallback) so slugs and
      full model names render without truncation, and drop the redundant pair summary duplication and fresh-run
      `Next up` raw task text, with multi-width frame tests.

### Phase 2: Inline phase schedule and resume progress stats

Complexity: medium (threads `runview.View` into `tui.ResumeInfo` from `internal/cli/implement.go` and renders the
aligned inline phase-and-final-gate schedule across fresh and resumed runs)

Risk: medium (touches CLI resume preview wiring and start-screen height budgets, verified by CLI and TUI frame tests)

- [x] Add `renderLaunchpadPlan` in `internal/tui/form.go` showing every phase's worker model, review timing (`final
      gate`, `per phase`, `per task`), reviewer model, and an explicit Final Gate row, with height-budget folding for
      long plans and frame tests.
- [x] Pass `runview.View` through `tui.ResumeInfo` in `internal/cli/implement.go`, render completed phases with status,
      duration, and cost plus run totals and a concise resume-at line on resumed Launchpads, and add CLI and TUI resume
      tests.

## Reviews

- [x] Phase 1 review: claude@claude-sonnet-5-5
- [x] Phase 2 review: claude@claude-sonnet-5-5
