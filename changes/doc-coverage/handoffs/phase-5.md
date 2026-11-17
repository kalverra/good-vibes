# Phase 5: Phase 5: Record the verdicts

## Done

### Task 7: Save `GateState.Impact` across rounds and `GateState.Checked` at approval, render `## Docs checked` in `summary.md`, and have `good-vibes done` append that section to the ADR; update the Run summary section of `docs/concepts/orchestrated-runs.md` and the close section of `docs/concepts/change-lifecycle.md`

- `GateState` gained `Impact`, the sorted union of every final review round's impact docs, and `Checked`, the per-doc
  outcome set at approval. `GateVerdict` now persists each reviewer's `Docs` verdicts.
- `approveFinalGate` reads the final diff once, marks an impact doc `updated` when the diff edits it, and otherwise
  keeps the reviewing round's still-true reasons as `reason (reviewer)`. A doc with neither is `not judged`.
- `BuildSummary` renders `## Docs checked` after `## Final gate` when `Checked` is non-empty:
  `path — updated`, `path — still true: reason (reviewer)`, or `path — not judged`.
- `Store.Done` reads `## Docs checked` from `summary.md` and appends that body as the ADR's last section. A change with
  no summary, or a summary without the section, produces the same ADR as before.
- `docs/concepts/orchestrated-runs.md` lists the new Run summary bullet and says `done` carries the section into the
  ADR; `docs/concepts/change-lifecycle.md` describes the carry in the close step and the Decisions section.

### Task 8: Tell the `close` skill that `done` carries `## Docs checked` into the ADR, in both skill copies, and refresh the golden files

- Both copies of the `close` skill (`.agents/skills/close/SKILL.md` and
  `internal/templates/files/skills/close/SKILL.md`) now say that `done` carries the run summary's `## Docs checked`
  section into the ADR, and that the close-out mentions a doc only when a judgment needs explaining.
- The wording matches the close step in `docs/concepts/change-lifecycle.md`, which task 7 already updated.
- `internal/templates/testdata/golden/skills/close/SKILL.md` was refreshed from the template; the golden test passes and
  no other golden file changed.

## Deviations

None.

## Open issues

### Task 7

- A custom final reviewer template that never renders `.ImpactDocs` still has an empty `GateState.Impact` unless a
  default-template round ran in the same gate, so its summary has no `## Docs checked` section at all rather than
  `not judged` lines. The design's "not judged" case is reached through the default template's re-ask path.
- The ADR section is prose carried from the summary. `doc-principles` line budgets for ADRs would count it against the
  decision doc's budget.

## Next-phase notes

### Task 7

- Task 8 owns the `close` skill wording in both copies and the golden files; the binary behavior it describes is in
  place now.
- Phase 6 adds `covers` to this repo's docs. Any doc added there will appear in later runs' impact lists and summary
  sections with no further code change.
- `## Docs checked` is rendered from `GateState.Checked` alone, so an old `state.json` without the field keeps
  rendering a summary with no section.

### Task 8

- Phase 6 adds `covers` to this repo's docs. Any doc added there will appear in later runs' impact lists and summary
  sections with no further code change, and its verdicts will land in the ADR through the section this task documents.
- The skill files are plain Markdown copies, not generated at runtime. A later edit to the close template must also
  update `.agents/skills/close/SKILL.md` and the golden file in the same change.

## Files touched

- `.agents/skills/close/SKILL.md`
- `docs/concepts/change-lifecycle.md`
- `docs/concepts/orchestrated-runs.md`
- `internal/change/done.go`
- `internal/change/done_test.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/final_internal_test.go`
- `internal/orchestrate/review.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/summary.go`
- `internal/orchestrate/summary_test.go`
- `internal/templates/files/skills/close/SKILL.md`
- `internal/templates/testdata/golden/skills/close/SKILL.md`

## Run log

- Mode: 
- Checkpoints: task-7, task-8
- Verify: verify passed: test 42.4s; skipped: lint (no matching files), mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
