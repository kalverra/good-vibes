# Task 5

## Done

- `docs.Scan.PlanDates` owns the `docs dates` planning loop over a `FirstAdded` seam; `DatePlan` carries the
  `CloseDate` rows (now with `Rel`) and the skipped ADR paths.
- `docs.Scan.AddHistoryMatches` owns the git-history merge over a `HistorySlugs` seam, labels new matches
  `git history`, skips duplicates and unknown slugs, and sorts the result.
- `cli/docs_cmds.go` passes `gitx.Repo.FirstAddedDate` and a `DecisionSlugsForPaths` closure; `appendGitHistoryMatches`
  is deleted.
- Stubbed tests cover `PlanDates` (dated, skipped, error with doc path, already dated, living docs) and
  `AddHistoryMatches` (new, duplicate, unknown, order, error).
- `cli/docs_dates_test.go` is one wiring test: outside a git repo every ADR is skipped and `--check` exits 0.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `docs.Scan.PlanDates` builds `DatePlan.Dates` in scan order and leaves every already-closed ADR out before calling
  the seam, so a caller never asks git about a dated ADR.
- `AddHistoryMatches` returns the seam's error unwrapped; the CLI adds no path context because the git call names the
  paths it searched.
- `relSlash` and `loaded.Config.DecisionsDir` stay in the CLI; `docs` still imports no `gitx`.

## Commit

Move docs dates and git history into the record

The dates planner and the history merge were the last ADR rules held in the CLI. Naming FirstAdded and HistorySlugs
seams keeps docs free of gitx while leaving git calls to the caller.
