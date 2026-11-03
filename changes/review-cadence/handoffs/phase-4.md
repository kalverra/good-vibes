# Phase 4 handoff: Vertical task scoping

## Done

- `Todo.Validate` no longer requires a `Docs:` task. A phase with only real tasks is valid; a Docs task is optional, and
  a malformed one, such as `Docs: none` without a reason, is still rejected.
- Added `TestTodoValidateDocsTaskIsOptional` for phases with a Docs task, without one, and with a mix of both.
- Updated tests that used a missing Docs task as their grammar error to use an empty phase or a malformed Docs task
  instead: `internal/check/check_test.go`, `internal/cli/cli_test.go`, and `internal/implement/implement_test.go`.
- Both copies of the design skill now ask for 1–3 vertical tasks per phase, with behavior and tests landing together, no
  standalone "add tests" tasks, no horizontal layers, docs in the task that changes behavior or one phase-ending `Docs:`
  task, and no `Docs: none` placeholders.
- Refreshed the design skill golden and updated the design scaffold comment in both the template and its golden.
- Updated `docs/concepts/change-lifecycle.md` with the optional Docs task and vertical-task rules.
- Updated the implement skill, `README.md`, the getting-started guide, the git-hooks guide, and the implement E2E
  fixture so no user-facing text still says every phase needs a Docs task.

## Deviations

- Task 9 only named `internal/change/todo.go` and parser tests, but three existing tests asserted that a missing Docs
  task was a grammar error. They now use an empty phase or `Docs: none` without a reason, so they still test grammar
  failures without contradicting the optional task.
- The E2E `broken` variant used a phase with no Docs task to prove `implement` refuses to start. That is now valid, so
  the variant uses a phase with no tasks instead, and its README, reset comment, and fixture context say so.
- Closing the phase also refreshed docs and skills that still described the Docs task as mandatory. They were not in the
  task text, but leaving them would contradict the parser and the new design guidance.

## Open issues

- Loop fixtures still use `Docs: none (test)` tasks to end phases. They are valid and auto-approved, but they no longer
  demonstrate the recommended shape.
- The global task numbering and verify-log names in the loop tests still depend on those placeholder tasks. Changing the
  fixtures would shift the expected numbers and is not needed for this change.
- `.agents/skills/implement/SKILL.md` still says `--mode` in an orchestrated run, while its template copy says
  `--style orchestrated`. That mismatch predates this phase and was left alone.

## Files touched

- `internal/change/todo.go`
- `internal/change/todo_test.go`
- `internal/check/check_test.go`
- `internal/cli/cli_test.go`
- `internal/implement/implement_test.go`
- `.agents/skills/design/SKILL.md`
- `.agents/skills/implement/SKILL.md`
- `internal/templates/files/design.md`
- `internal/templates/files/skills/design/SKILL.md`
- `internal/templates/files/skills/implement/SKILL.md`
- `internal/templates/testdata/golden/design.md`
- `internal/templates/testdata/golden/skills/design/SKILL.md`
- `internal/templates/testdata/golden/skills/implement/SKILL.md`
- `docs/concepts/change-lifecycle.md`
- `docs/guides/getting-started.md`
- `docs/guides/git-hooks.md`
- `README.md`
- `test/e2e/implement/README.md`
- `test/e2e/implement/reset.sh`
- `test/e2e/implement/change/design-bad-grammar.md`

## Next-phase notes

- Phase 4 is the last phase. The close-out should carry the optional Docs task and the vertical-task rules into the ADR.
- If a later change removes the placeholder Docs tasks from loop fixtures, update the expected global task numbers and
  verify-log names in `internal/orchestrate/run_test.go` at the same time.

## Run log

- Mode: balanced
- Checkpoints: task-9, task-10, task-11
- Verify: passed
- Rounds used: 1 of 3
