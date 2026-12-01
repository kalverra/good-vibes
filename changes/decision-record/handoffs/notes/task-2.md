# Task 2 notes

## Done

- `check` now reports the proposal's area problem through `docs.AreaProblem`, so its line reads `area: no area; set one of …` or `area: area "x" is not declared; set one of …`.
- `PlanDone`'s `CheckArea` uses the same sentence and appends `; --force skips this check`.
- `check_test.go` and `done_test.go` assert those exact sentences, including the close plan's skip note.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `done.go` no longer imports `slices`, and `planDone`'s area block is a single `AreaProblem` call guarded by `Skips[CheckArea]`.
- `areaops.requireDeclaredArea` still owns the `docs area` command's own error text, as task 1 noted.

## Commit

Point area checks at the shared record

The proposal check and the close plan each carried their own copy of the area rule, so their wording drifted and only lint used the new module. Both call `docs.AreaProblem` now, and the close plan adds its `--force` hint in one place.
