# Task 3: Docs go in the behavior task

## Done

- The `gv-design` skill source and its installed copy now put doc updates in the task that changes the behavior, including glossary and architecture edits, and reserve a separate `Docs:` task for a rewrite large enough to need its own session.
- The design scaffold drops the `- [ ] Docs: update the doc this phase changes` line, its TODO comment states the new rule, and both scaffold goldens match.
- `TestStatus` now expects the scaffold's single task.
- `docs/reference/change-files.md` and `docs/concepts/change-lifecycle.md` say the same, and the reference example shows docs folded into a behavior task plus a `Docs:` task for a concept rewrite.
- The `Docs:` grammar and `Docs: none (reason)` still work unchanged.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

Tie docs to the task that changes behavior

The design skill asked for a Docs task whenever docs spanned a phase, which pushed writers toward a separate step even when one task could carry both. The rule now keeps docs beside the behavior they describe and leaves a Docs task for rewrites that need their own session.
