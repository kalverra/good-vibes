# Phase 3: Phase 3: Move the CLI's ADR logic into the record

## Done

### Task 4: Add `ListFilter`, `Scan.List`, and `TicketMatches` with table tests; `docs list` builds the filter from flags and `parseSince` uses `docs.ParseDate`. Delete `ticketMatches` and `closedOnOrAfter` from `cli`.

- `docs.ListFilter` with `Match` and `Scan.List` now owns the `docs list` filter rules; a doc with no front matter
  never matches, and a malformed closed date is dropped under `Since`.
- `docs.TicketMatches` holds the exact-or-`<system>:key` rule.
- `cli/docs_cmds.go` builds a `ListFilter` from the flags and prints `scan.List(filter)`; `parseSince` calls
  `docs.ParseDate` and keeps the `invalid --since` error text.
- Deleted `ticketMatches` and `closedOnOrAfter` from `cli`.
- Table tests cover `TicketMatches`, `ListFilter.Match` on each field and combinations, and `Scan.List` order.

### Task 5: Add `Scan.PlanDates` over a `FirstAdded` function and `Scan.AddHistoryMatches` over a `HistorySlugs` function, with stubbed tests; `docs dates` and `docs for` pass `gitx` adapters. Shrink `cli/docs_dates_test.go` to one wiring test and delete `appendGitHistoryMatches`.

- `docs.Scan.PlanDates` owns the `docs dates` planning loop over a `FirstAdded` seam; `DatePlan` carries the
  `CloseDate` rows (now with `Rel`) and the skipped ADR paths.
- `docs.Scan.AddHistoryMatches` owns the git-history merge over a `HistorySlugs` seam, labels new matches
  `git history`, skips duplicates and unknown slugs, and sorts the result.
- `cli/docs_cmds.go` passes `gitx.Repo.FirstAddedDate` and a `DecisionSlugsForPaths` closure; `appendGitHistoryMatches`
  is deleted.
- Stubbed tests cover `PlanDates` (dated, skipped, error with doc path, already dated, living docs) and
  `AddHistoryMatches` (new, duplicate, unknown, order, error).
- `cli/docs_dates_test.go` is one wiring test: outside a git repo every ADR is skipped and `--check` exits 0.

### Task 6: Docs: amend `ARCHITECTURE.md` (code map `docs` node and its paragraph) to say `docs` owns the ADR record that `check`, `change`, and `cli` ask; re-check `docs/reference/doc-front-matter.md` and `docs/reference/commands.md` for the area message and list filters.

- `ARCHITECTURE.md`'s code map now labels `docs` as `tree, lint, index, and the ADR record`, and its paragraph says
  `docs` owns the ADR record that `check`, `change`, and `cli` ask for.
- Re-checked `docs/reference/doc-front-matter.md`: its area and `closed` rules still match the code, so it is unchanged.
- Re-checked `docs/reference/commands.md`: its area wording still matches, and `--since` now says it drops a malformed
  `closed` as well as a missing one.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 4

- `appendGitHistoryMatches` in `cli/docs_cmds.go` still filters with `doc.NoFrontMatter || doc.Meta.Type != "decision"`
  and builds its own slug map. The later task moves it onto `scan.AddHistoryMatches` and `docs.IsADR`.
- `docs dates` still plans in the CLI over `scan.MissingClosed()` and `repo.FirstAddedDate`; the later task moves that
  onto `Scan.PlanDates`.
- `parseSince` keeps the CLI's `invalid --since %q: use YYYY-MM-DD` wrapper rather than surfacing `docs.ParseDate`'s
  message directly.

### Task 5

- `docs.Scan.PlanDates` builds `DatePlan.Dates` in scan order and leaves every already-closed ADR out before calling
  the seam, so a caller never asks git about a dated ADR.
- `AddHistoryMatches` returns the seam's error unwrapped; the CLI adds no path context because the git call names the
  paths it searched.
- `relSlash` and `loaded.Config.DecisionsDir` stay in the CLI; `docs` still imports no `gitx`.

### Task 6

- The architecture paragraph names `check`, `change`, and `cli` as the ADR-record callers. `closing` reaches the record
  through `change`, so the map's `CLOSING --> DOCS` edge is unchanged.
- `doc-front-matter.md` describes the area rule as behavior, not as the exact message, so the shared sentence needs no
  doc edit there.

## Files touched

- `ARCHITECTURE.md`
- `docs/reference/commands.md`
- `internal/cli/docs_cmds.go`
- `internal/cli/docs_dates_test.go`
- `internal/docs/adr.go`
- `internal/docs/adr_test.go`
- `internal/docs/closedate.go`

## Run log

- Mode: 
- Checkpoints: task-4, task-5, task-6
- Verify: verify passed: markdown 200ms, docs 1.2s; skipped: lint (no matching files), test (no matching files), mod (no matching files), tidy (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
