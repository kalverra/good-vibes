## Done

- Added `orchestrate.ResumeDraft` and `recomputeResumeFinal` in `internal/orchestrate/draft.go`, keeping a resumed final
  gate as saved until a run-wide edit and following or pinning it according to `ReviewersFrom`, `finalWorkerFromRun`,
  and `finalWorkerEdited`.
- Extracted `lastTaskPhase(phases []change.Phase)` in `internal/orchestrate/run.go` so `lastPhaseWithTasks` (used by
  `resumeFinal`) and `Draft.lastApplicableLineup` share one "last phase with tasks" lookup.
- Switched `tui.roleForm` resume previews (`opts.plan != nil`) to `orchestrate.ResumeDraft`, and deleted
  `lastApplicableLineup`, `recomputeResumeFinal`, `recomputeFinalAfterEdit`, `initRoster`, `initFinal`,
  `finalWorkerEdited`, `finalWorkerFromRun`, and the non-draft roster/final fallback paths from `internal/tui/form.go`.
- Added `TestResumeDraftGateAndEdits` in `internal/orchestrate/draft_test.go` covering saved, following,
  trailing-empty-phase, pinned, and legacy-no-roster resume cases, and updated `internal/tui/tui_test.go`.
- Amended the "Entry and flow" and "Orchestration and adapters" sections of `ARCHITECTURE.md` to state that
  `orchestrate` owns the start plan and the resume plan, and `tui` renders and edits a draft it does not compute.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- All draft edit paths (new run and resume) now live in `orchestrate.Draft`; remaining boundary pickers
  (`opts.plan == nil && opts.start == nil`) edit a single `Roles` value directly.

## Commit

Move resume draft editing and gate rules into orchestrate

Resume previews previously duplicated final-gate inheritance and last-task-phase lookup inside tui.roleForm. Moving both
into orchestrate.ResumeDraft lets the TUI render and edit one draft model for both new runs and resumes.
