# Phase 1: Write and check ratings

## Done

- `internal/change/effort.go` adds `Effort` with `easy`, `medium`, and `hard`, `ParseEffort`, and `Badge`. `ParseEffort`
  trims, folds case, treats an empty string as unrated, and returns an unknown level trimmed but otherwise unchanged so
  the error can show what the author wrote. `Badge` maps medium to `med`.
- `change.Meta` gains `Effort` behind the strict `effort` front matter key. `LoadProposal` normalizes a known level, and
  leaves an unknown one in place for `check`.
- `ParseTodo` reads a design-level `Effort: <level> (<reason>)` line under `## TODO` before the first phase, and a
  phase-level line under a phase heading before its tasks. Either line can come before or after `Parallel:` in any
  order. It stores the raw level, the reason, and the 1-based line on `Todo` and `Phase`. A line after the first task,
  or one with no level, stays prose.
- `Todo.PhaseEffort` falls back from the phase rating to the design rating. `change.EffectiveEffort` falls back from the
  design rating to the proposal rating.
- `check` reports an unknown level with rule `effort`, the file path, and the line for the proposal front matter, the
  design rating, and each phase rating. An unrated change passes.
- Tests cover the effort parser and badge, proposal load and round trip with case folding, an unknown proposal level
  surviving load, design and phase lines with both orders against `Parallel:`, prose after tasks, a missing level, a bad
  level kept raw, `PhaseEffort`, `EffectiveEffort`, and check findings for each of the three rating positions.
- The proposal template gains the commented `effort` line, the design template's TODO comment describes the rating
  lines, and the propose and design skills in `.agents/skills/` and `internal/templates/files/skills/` ask for the
  ratings and reasons. The template golden files match.
- `docs/concepts/change-lifecycle.md` documents the proposal key, the design and phase syntax, inheritance, and where a
  line stops being a rating.

## Deviations

- The design names the fallback helper `ChangeEffort`. It is implemented as `change.EffectiveEffort`, which says what it
  returns and avoids reading like a method on `Change`. The design's approach section now uses that name. The phase 1
  task text still says `ChangeEffort` because tasks were not reworded.
- The design did not mention line tracking. `Todo.EffortLine` and `Phase.EffortLine` were added so `check` can meet the
  verification requirement that an error names the file and line. Proposal line lookup scans the front matter again
  with `proposalEffortLine`, since the YAML decoder does not expose positions.
- The runview `parallel-change` fixture under `internal/runview/testdata/project/.good-vibes/` and the `.gitignore`
  exception that unignores it are outside this phase's design. They were added because that fixture lives under the
  ignored `.good-vibes/` path, so a fresh worktree had no run records and `internal/runview` tests failed. The fixture
  content matches what the tests already expect.

## Open issues

- The phase 1 task text and the `EffectiveEffort` helper use different names. Phase 2 and later should call
  `change.EffectiveEffort`; if the task is ever edited, align the name.
- The fixture and `.gitignore` change are unrelated to ratings. Keep them, but a reviewer may want them split into their
  own change rather than carried through this one.
- `ParseEffort` preserves the original case of an unknown level (`EPIC` stays `EPIC`), while known levels fold to lower
  case. `check` compares through `ParseEffort`, so both behave the same; views should use `Badge`, which returns empty
  for an unknown level.
- The `.gitignore` exception matches only the one fixture directory. Any other testdata under a `.good-vibes/` path
  will still be ignored.

## Next-phase notes

- Phase 2 starts from `change.EffectiveEffort` for the change rating and `Todo.PhaseEffort` for a phase. Both return raw
  levels, so validate with `ParseEffort` before mapping through `implement.effort`.
- The config map, profile precedence, `by effort` roster, and `PhaseLineup.Profile` do not exist yet. Nothing in this
  phase reads ratings to pick run settings.
- Keep the new `EffortLine` fields populated when changing the TODO parser; `check` uses them for error locations.
- Phase 3 can use `Effort.Badge()` directly for the `status` column, feed fields, and panel chips. Unrated returns an
  empty badge.
- Do not re-ignore `internal/runview/testdata/project/.good-vibes/`; the runview tests load the fixture from there.

## Files touched

- `.agents/skills/design/SKILL.md`
- `.agents/skills/propose/SKILL.md`
- `.gitignore`
- `docs/concepts/change-lifecycle.md`
- `internal/change/change_test.go`
- `internal/change/effort.go`
- `internal/change/effort_test.go`
- `internal/change/proposal.go`
- `internal/change/todo.go`
- `internal/change/todo_test.go`
- `internal/check/check.go`
- `internal/check/check_test.go`
- `internal/runview/testdata/project/.good-vibes/runs/20261104-120000-parallel-change/handoff-p3-r1-1.md`
- `internal/runview/testdata/project/.good-vibes/runs/20261104-120000-parallel-change/review-p2-t3-r1.md`
- `internal/runview/testdata/project/.good-vibes/runs/20261104-120000-parallel-change/state.json`
- `internal/runview/testdata/project/.good-vibes/worktrees/parallel-change/changes/parallel-change/design.md`
- `internal/runview/testdata/project/.good-vibes/worktrees/parallel-change/changes/parallel-change/proposal.md`
- `internal/templates/files/design.md`
- `internal/templates/files/proposal.md`
- `internal/templates/files/skills/design/SKILL.md`
- `internal/templates/files/skills/propose/SKILL.md`
- `internal/templates/testdata/golden/design.md`
- `internal/templates/testdata/golden/proposal.md`
- `internal/templates/testdata/golden/skills/design/SKILL.md`
- `internal/templates/testdata/golden/skills/propose/SKILL.md`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: test 13.4s, docs 500ms; skipped: lint (no matching files)
- Rounds used: 1 of 2; verify failures: 1
