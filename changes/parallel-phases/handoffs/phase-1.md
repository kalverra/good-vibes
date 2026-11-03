# Phase 1 handoff: Parallel groups in the TODO grammar

## Done

- `ParseTodo` reads a top-level `Parallel: <name>` line before a phase's first task and stores the name in
  `Phase.Group`. A line after the first task, an indented line, or an empty name stays prose, so existing TODOs parse as
  before.
- Added `change.Group{Name, Phases}` and `Todo.Groups()`. Groups are returned in the order their names first appear.
- `Todo.Validate` reports the three group rules: a group needs at least two phases, its phases must be next to each
  other, and a name may mark only one group.
- Parser and validation tests cover group assignment, late and empty `Parallel:` lines, group ordering, valid groups,
  and each rule failure.
- The design skill now explains when and how to mark a group, in both the repo copy and the embedded template.
- `docs/concepts/change-lifecycle.md` documents the `Parallel:` syntax, the three rules, and that TODOs without the line
  keep their old behavior.

## Deviations

- `Todo.Groups()` groups phases by name in first-appearance order rather than returning only contiguous runs. `Validate`
  checks that a group's phases are adjacent, so a valid design still yields contiguous groups. This keeps each of the
  three validation rules observable and testable. The Approach section says this now.
- The parser accepts the `Parallel:` line anywhere before a phase's first task, not only on the line immediately after
  the heading. Blank lines or prose between the heading and the marker do not break the group. A marker after the first
  task is ignored.

## Open issues

- Phase 4 should call `Todo.Groups()` only on a TODO that passed `Validate`. On a malformed TODO a group may contain
  non-adjacent phases; `check` rejects those designs before a run starts.
- Group name matching is exact and case-sensitive after trimming. `Surfaces` and `surfaces` are different groups.

## Files touched

- `internal/change/todo.go`
- `internal/change/todo_test.go`
- `.agents/skills/design/SKILL.md`
- `internal/templates/files/skills/design/SKILL.md`
- `internal/templates/testdata/golden/skills/design/SKILL.md`
- `docs/concepts/change-lifecycle.md`
- `changes/parallel-phases/design.md` (clarified the `Groups()` description in Approach)

## Next-phase notes

- Phase 2 is a behavior-free refactor. The new `Group` type and `Phase.Group` field are inert until phase 4; no
  orchestrate code reads them yet.
- `validate` still runs through `internal/check`, so the new group errors appear as ordinary `todo` findings.
- Tests run: `go test ./internal/change/`, `go test ./internal/check/`, `go test ./internal/templates/`,
  `go vet ./internal/change/`, `good-vibes docs lint`, and `good-vibes check parallel-phases`. The check reports only
  two pre-existing stale-doc warnings for `docs/guides/herdr.md` and `docs/guides/markdown.md`.

## Run log

- Mode:
- Checkpoints: task-1, task-2, task-3
- Verify: passed
- Rounds used: 1 of 2
