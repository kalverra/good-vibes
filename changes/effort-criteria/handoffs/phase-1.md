# Phase 1 handoff

## Done

- Defined `easy`, `medium`, and `hard` by agent reasoning depth and context breadth in the `propose` and `design`
  skills, in both `internal/templates/files/skills/` and this repo's `.agents/skills/` copies.
- `propose` now says the rating drives `[implement.effort]` model routing, lists the three levels, and requires the
  Decision justification to name reasoning and context demands instead of files, lines, or human hours.
- `design` now carries the same rubric and tells the author to give a phase its own `Effort:` line when its cognitive
  load or context scope differs from the design.
- Added the same reminder to the scaffold comments in `internal/templates/files/proposal.md` and `design.md`.
- Matched every embedded template change in `internal/templates/testdata/golden/`.
- Rewrote `docs/concepts/change-lifecycle.md#effort-ratings` around the rubric, with reasoning-and-context examples
  (`subtle state-machine invariants across resume and lanes`, `follows the existing front-matter parser in one package`)
  in place of volume-based ones. Updated `docs/concepts/orchestrated-runs.md` so the rating prose explains the rubric
  and why it ranks above `implement.profile`.
- `go test ./internal/templates/...` and `good-vibes docs lint` pass. `good-vibes check effort-criteria` reports no
  errors.

## Deviations

None. The phase followed the design.

## Open issues

- `.agents/skills/propose/SKILL.md` already differed from `internal/templates/files/skills/propose/SKILL.md` at the
  phase's base commit: the repo copy documents `depends_on` in the step and rules, and the embedded template does not.
  This phase preserved the drift because it is outside the effort-rubric task; the rubric text itself is identical in
  both copies. A later change should decide which copy is right and sync them.
- `good-vibes check` reports four stale-doc warnings in `docs/concepts/implement-sessions.md`,
  `docs/guides/docs-site.md`, `docs/guides/getting-started.md`, and `docs/guides/markdown.md`. They predate this phase
  and none of their sources changed here.

## Next-phase notes

- Phase 1 is the only phase in this design, so the next step is close-out.
- Any later edit to an embedded skill or scaffold must update three copies: `internal/templates/files/...`, its golden
  under `internal/templates/testdata/golden/...`, and, for skills, the repo copy in `.agents/skills/...`.
- The rubric now lives in four places and should stay worded the same: the two skills, the two scaffold comments, and
  the two docs pages.

## Files touched

- `.agents/skills/design/SKILL.md`
- `.agents/skills/propose/SKILL.md`
- `docs/concepts/change-lifecycle.md`
- `docs/concepts/orchestrated-runs.md`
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
- Verify: verify passed: docs 0s; skipped: lint (no matching files), test (no matching files)
- Rounds used: 1 of 2; verify failures: 0
