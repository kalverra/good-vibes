# Phase 3: Phase 3: Docs go in the behavior task

## Done

### Task 3: Change the `gv-design` skill source and its installed copy so docs go in the task that changes the behavior and a separate `Docs:` task is only for a large rewrite. Drop the `Docs:` line from the design scaffold and update its comment and goldens. Update `docs/reference/change-files.md` and `docs/concepts/change-lifecycle.md` to match.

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

## Files touched

- `.agents/skills/gv-design/SKILL.md`
- `docs/concepts/change-lifecycle.md`
- `docs/reference/change-files.md`
- `internal/cli/cli_test.go`
- `internal/templates/files/design.md`
- `internal/templates/files/skills/design/SKILL.md`
- `internal/templates/testdata/design-lenses.golden.md`
- `internal/templates/testdata/design.golden.md`

## Run log

- Mode: 
- Checkpoints: task-3
- Verify: verify passed: lint 1.9s, markdown reused, test reused, tidy 0s, docs reused; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 1
