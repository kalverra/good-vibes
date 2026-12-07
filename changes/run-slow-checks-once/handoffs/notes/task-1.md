# Task 1: Nudge a worker that ran a configured check by hand

## Done

- Added `HandRun` and `Cursor.HandRuns` (`hand_runs`), plus exact and family matching in `matchHandRun`. A command equal to a check's full run counts at any duration; a family match needs the 60s floor. The longest family wins, configured `quick` forms are skipped, and extra flags such as `-count=1` are recorded.
- A worker turn saves its hand runs on the lane cursor, and the task, gate-fix, phase fix, integration, and final worker prompts render `## Checks you ran by hand` from one writer. The field is cleared when the prompt is built and the clear rides with the next step save.
- Added tests for matching, grouping, final-only marking, extra-flag detection, and the prompt section, and documented the nudge in `docs/concepts/orchestrated-runs.md`. The generated run-state reference now lists `hand_runs`.

## Deviations

None.

## Open issues

A custom `implement.prompts.final_worker` template gets the nudge only when it includes `{{.HandRunsText}}`; the other worker prompts are built in Go and always carry it.

## Next-phase notes

Phase 2 changes the final gate's cache behavior only. It needs no hand-run state beyond the new `hand_runs` cursor field.

## Commit

feat(orchestrate): nudge hand-run checks

A worker that runs a gate check in its own shell spends time the gate cannot
reuse. The next worker prompt now names the command's cost and the verify form
to use instead, so repeated slow checks turn into one cacheable run.
