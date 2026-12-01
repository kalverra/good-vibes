# Task 3

## Done

- Removed `change.DateLayout` and `change.ValidDate` from `change/proposal.go`.
- `check` now reads `docs.ValidDate` and `docs.DateLayout`; `change/done.go`, `cli/change_cmds.go`, and the
  `templates.Data.Date` comment use `docs.DateLayout`.
- `change/provenance.go` compares the doc type against `docs.DecisionType` in both the `buildsOnIDs` map and the
  living-doc filter.
- `closing/prepare.go` builds its missing-decision-type error with `docs.DecisionType`, so the message text stays the
  same.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `cli/change_cmds.go` now imports `docs`.
- `cli/docs_cmds.go` still parses dates with `time.Parse(docs.DateLayout, ...)` in `parseSince` and `closedOnOrAfter`;
  Phase 3 should move those onto `docs.ParseDate`.
- `cli/done.go` still repeats the `no "decision" doc type ...` text as a literal. Task 3 named only
  `closing/prepare.go`, so it is untouched.

## Commit

Replace change date helpers with docs versions

The date layout and validity rule now live only in the decision-record module, so
callers cannot drift from the record's format. Provenance and close planning also
read the shared decision type instead of repeating the literal.
