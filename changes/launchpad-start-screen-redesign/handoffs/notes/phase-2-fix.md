# Phase 2 fix

## Done

- `launchpadPhaseMeta` now reads a saved phase's result only when its state is not `runview.PhaseQueued`, so a queued
  phase keeps its `c:/r:` ratings and planned task count on resume.
- Added a queued-phase assertion to `TestRoleFormResumeLaunchpadShowsProgress` and rewrote the matching resume sentence
  in `docs/concepts/implement-sessions.md`.
- Both fold tests now assert the rendered frame fits the window height and keeps `esc cancel`, and a new
  `TestRoleFormLaunchpadPlanFoldsResumeWithPairAndStop` covers a resume whose pair and stop reason add reserved lines.
- Named every Launchpad height reserve (`launchpadChromeLines`, `pairHeaderLines`, `checksSourceLines`,
  `resumeProgressLines`, `mixedRosterLines`, `errorLines`, `discoveryLines`) with comments on what each covers.
- Reworded the `finalDocsPass` comment to say `ResumeInfo` carries the config the resumed run will execute with.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `launchpadPlanBudget` now reads named reserves, so a new header or footer line only needs one constant and comment.
- The fold tests assert `strings.Count(view, "\n")+1 <= height`; extend that check when a new screen line is added.

## Commit

fix(tui): keep queued phase ratings on resume

Queued phases lost their ratings on resume because every phase with tasks rendered run results, and the fold budget
had no frame test guarding the footer. The fix keeps plan data for untouched phases, names each height reserve, and
adds height assertions plus a pair-and-stop-reason resume case.
