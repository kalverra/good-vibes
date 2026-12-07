## Done

- `dashModel` now tracks `stageStarted`/`stageStopped`, `verifyStarted`/`verifyElapsed`, the failed stage, and the newest
  warning, error, hold, or conflict forecast in `alertBanner`.
- Added `renderStageBar`: phase/task context, the Work → Verify → Review → Fix → Approve loop, the round, and a live
  stage timer under the header. Below 80 columns it collapses to `P2/3 · Fix ● 17s · R2/3`.
- Compacted `renderPlan` to numbered `P1` rows, folding runs of three or more done or queued phases, folding completed
  tasks into one quiet `✓ 1–2 done · $0.57 · 21m51s` line, and showing only the active or next task on one line.
- Rendered `alertBanner` as a warning strip beneath the Stage bar so it survives the Event Log pane.
- Updated the plan tests and added frame tests for the Stage bar, verify timer, phase/task folding, alert banner, and
  hosted/compact frame budgets.

## Deviations

- The Final gate row still uses the expanded `renderFinalGate` with its detail and check chips. Compacting it now would
  remove the only visible gate checks until `renderComponents` lands, so that cleanup moves to the components phase.

## Open issues

- `verifyElapsed` is tracked and tested but not yet rendered. `renderComponents` should show it on the verify row.
- The Final gate plan row still carries its old detail line. The components phase should compact it once reviewer and
  gate detail lives in `renderComponents`.
- The narrow Stage bar omits the task position, matching the design's narrow example; the full task count stays on the
  wide bar.

## Next-phase notes

- Reuse `renderStageBlock` when restructuring the responsive layouts; it already returns the bar plus any alert strip.
- `stageContext`, `stageRound`, and `inFinalGate` already read the final gate, so the compact gate row can lean on them.
- `alertBanner` is re-raised from a loaded hold or conflict forecast on every `applyView`. Note-raised alerts clear on a
  new task, a passing verify, approval, and run completion.

## Commit

feat(tui): add stage bar and compact plan

The live dashboard hid the loop's current step, round, and elapsed time,
and its plan expanded every task. A timed stage bar and folded plan keep
the run's position and work visible without crowding the other signals.
