---
slug: decision-record
run: 20261201-010112-decision-record
outcome: done
generated: 2026-12-01T01:42:18Z
---

# Run summary: decision-record

## Outcome

- Status: done
- Branch: decision-record
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 2
- Duration: 16m39s
- Cost: $0.67
- Fresh input tokens: 213778
- Cache read tokens: 15267398
- Cache write tokens: 100408
- Output tokens: 98749

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 1063564 | $0.41 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 14616769 | $0.26 |

## Phases

### Phase 1: Add the ADR record module and move lint onto it

Tasks:

- [x] Add `internal/docs/adr.go` with `DecisionType`, `IsADR`, `Scan.ADRs`, `DateLayout`, `ParseDate`, `ValidDate`, and `AreaProblem`, with plain-value table tests. Replace every `"decision"` literal and `NoFrontMatter || Type` guard in `docs` with them, drop `CloseDateLayout` and `validCloseDate`, and have `lintArea` report `AreaProblem`'s sentence; update `areas_test.go` to the new wording.

Phase totals: 0 checkpoints, 0s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: None. Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `internal/docs/adr.go` with `DecisionType`, `IsADR`, `Scan.ADRs`, `DateLayout`, `ParseDate`, `ValidDate`, and `AreaProblem`, with plain-value table tests. Replace every `"decision"` literal and `NoFrontMatter || Type` guard in `docs` with them, drop `CloseDateLayout` and `validCloseDate`, and have `lintArea` report `AreaProblem`'s sentence; update `areas_test.go` to the new wording.

- Added `internal/docs/adr.go` with `DecisionType`, `DateLayout`, `IsADR`, `Scan.ADRs`, `ParseDate`, `ValidDate`, and
  `AreaProblem`, plus plain-value table tests in `adr_test.go`.
- Replaced every non-test `"decision"` literal and `NoFrontMatter || Type` guard in package `docs` with the new
  constant, `IsADR`, or `DecisionType`.
- Dropped `CloseDateLayout` and `validCloseDate`; `docs` now uses `DateLayout` and `ValidDate`.
- `lintArea` reports `AreaProblem`'s single sentence, and `areas_test.go` asserts the new wording.

### Phase 2: Point the proposal check and close plan at the record

Tasks:

- [x] Make the proposal area check in `check` and `CheckArea` in the close plan call `docs.AreaProblem`, the close plan appending `; --force skips this check`; assert the same sentence in `check_test.go` and `done_test.go`.
- [x] Remove `change.DateLayout` and `change.ValidDate`; use `docs.DateLayout` and `docs.ValidDate` in `check`, `change/done.go`, `cli/change_cmds.go`, and the templates comment, and `docs.DecisionType` in `change/provenance.go` and `closing/prepare.go`.

Phase totals: 0 checkpoints, 0s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: None. Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Make the proposal area check in `check` and `CheckArea` in the close plan call `docs.AreaProblem`, the close plan appending `; --force skips this check`; assert the same sentence in `check_test.go` and `done_test.go`.

- `check` now reports the proposal's area problem through `docs.AreaProblem`, so its line reads `area: no area; set one of …` or `area: area "x" is not declared; set one of …`.
- `PlanDone`'s `CheckArea` uses the same sentence and appends `; --force skips this check`.
- `check_test.go` and `done_test.go` assert those exact sentences, including the close plan's skip note.

### Task 3: Remove `change.DateLayout` and `change.ValidDate`; use `docs.DateLayout` and `docs.ValidDate` in `check`, `change/done.go`, `cli/change_cmds.go`, and the templates comment, and `docs.DecisionType` in `change/provenance.go` and `closing/prepare.go`.

- Removed `change.DateLayout` and `change.ValidDate` from `change/proposal.go`.
- `check` now reads `docs.ValidDate` and `docs.DateLayout`; `change/done.go`, `cli/change_cmds.go`, and the
  `templates.Data.Date` comment use `docs.DateLayout`.
- `change/provenance.go` compares the doc type against `docs.DecisionType` in both the `buildsOnIDs` map and the
  living-doc filter.
- `closing/prepare.go` builds its missing-decision-type error with `docs.DecisionType`, so the message text stays the
  same.

### Phase 3: Move the CLI's ADR logic into the record

Tasks:

- [x] Add `ListFilter`, `Scan.List`, and `TicketMatches` with table tests; `docs list` builds the filter from flags and `parseSince` uses `docs.ParseDate`. Delete `ticketMatches` and `closedOnOrAfter` from `cli`.
- [x] Add `Scan.PlanDates` over a `FirstAdded` function and `Scan.AddHistoryMatches` over a `HistorySlugs` function, with stubbed tests; `docs dates` and `docs for` pass `gitx` adapters. Shrink `cli/docs_dates_test.go` to one wiring test and delete `appendGitHistoryMatches`.
- [x] Docs: amend `ARCHITECTURE.md` (code map `docs` node and its paragraph) to say `docs` owns the ADR record that `check`, `change`, and `cli` ask; re-check `docs/reference/doc-front-matter.md` and `docs/reference/commands.md` for the area message and list filters.

Phase totals: 2 checkpoints, 15m54s, $0.65, 15172162 input / 93814 output / 14887872 cache read / 100408 cache write tokens

Checkpoints: sync, final Review fixes: 0 Integration checks: 0

#### Done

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

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: main 6ca4ab6 → 0e70264; resolved changes/decision-record/design.md, changes/decision-record/proposal.md; folded 6 checkpoint(s)
- Recipe: ask

## Docs checked

- docs/concepts/change-lifecycle.md — still true: it says the close area check and `check` both reject a missing or undeclared area, which still holds. It quotes no message wording. (claude@claude-sonnet-5-5)
- docs/concepts/living-docs.md — still true: it describes ADR maps, area maps, and git-history lookup, and none of that changed. It names no moved helper. (claude@claude-sonnet-5-5)
- docs/guides/git-hooks.md — still true: it covers hook snippets and what `check` runs, and does not quote area or date message text. (claude@claude-sonnet-5-5)
- docs/guides/reorganize-adr-areas.md — still true: it describes `docs area` reports and the `set` and `rename` flow. Area moves are unchanged and keep their own error text. (claude@claude-sonnet-5-5)
- docs/reference/doc-front-matter.md — still true: the lint rules (`area` declared, `closed` as a YYYY-MM-DD date, decision-only fields) match the new rules. It does not quote the old messages. (claude@claude-sonnet-5-5)
